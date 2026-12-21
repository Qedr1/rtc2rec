package record

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"math/big"
	"os"
	"strings"
	"time"

	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/pkg/iso"
	"github.com/AlexxIT/go2rtc/pkg/mp4"
)

// Accept only decimal arithmetic. Exact fractions prevent roundoff from
// turning a zero or negative retention into a short deletion window.
func retentionDuration(input string) (time.Duration, error) {
	invalid := errors.New("Enter non-negative retention hours using numbers, +, -, *, / and parentheses")
	if len(input) > 128 {
		return 0, invalid
	}
	var parse func(int) *big.Rat
	parse = func(min int) *big.Rat {
		input = strings.TrimSpace(input)
		var v *big.Rat
		if strings.HasPrefix(input, "(") {
			input = input[1:]
			v = parse(0)
			if v == nil || !strings.HasPrefix(input, ")") {
				return nil
			}
			input = input[1:]
		} else {
			n := 0
			for n < len(input) && (input[n] >= '0' && input[n] <= '9' || input[n] == '.') {
				n++
			}
			if n == 0 {
				return nil
			}
			literal := input[:n]
			input = input[n:]
			if !strings.Contains(literal, ".") {
				literal += ".0"
			}
			var ok bool
			if v, ok = new(big.Rat).SetString(literal); !ok {
				return nil
			}
		}
		for {
			input = strings.TrimSpace(input)
			if input == "" || input[0] == ')' {
				return v
			}
			op := input[0]
			priority := strings.IndexByte("+-*/", op)
			if priority < 0 {
				return nil
			}
			priority /= 2
			if priority < min {
				return v
			}
			input = input[1:]
			rhs := parse(priority + 1)
			if rhs == nil {
				return nil
			}
			switch op {
			case '+':
				v.Add(v, rhs)
			case '-':
				v.Sub(v, rhs)
			case '*':
				v.Mul(v, rhs)
			case '/':
				if rhs.Sign() == 0 {
					return nil
				}
				v.Quo(v, rhs)
			}
		}
	}
	value := parse(0)
	if value == nil || input != "" || value.Sign() < 0 {
		return 0, invalid
	}
	value.Mul(value, big.NewRat(int64(time.Hour), 1))
	ns := new(big.Int).Quo(value.Num(), value.Denom())
	if !ns.IsInt64() || ns.Sign() != value.Sign() {
		return 0, errors.New("Retention is outside the supported duration range")
	}
	return time.Duration(ns.Int64()), nil
}

func (m *manager) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.cleanup(ctx, now)
		}
	}
}

type sweep struct {
	manager         *manager
	root, retention string
	cutoff          time.Time
	files           int
	bytes           int64
}

func (m *manager) cleanup(ctx context.Context, now time.Time) {
	m.mu.Lock()
	s := sweep{manager: m, root: m.Root, retention: string(m.Retention)}
	m.mu.Unlock()
	ttl, err := retentionDuration(s.retention)
	if err != nil {
		app.Logger.Error().Err(err).Msg("[record] invalid retention, skipping cleanup")
		return
	}
	if ttl == 0 || s.root == "" {
		return
	}
	s.cutoff = now.Add(-ttl)
	dir, err := openArchiveDir(s.root, nil, false)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			app.Logger.Error().Err(err).Msg("[record] open archive for cleanup")
		}
		return
	}
	defer dir.Close()
	s.walk(ctx, dir, "", "")
	app.Logger.Info().Int("files", s.files).Int64("bytes", s.bytes).Msg("[record] archive cleanup")
}

// Only descend the recorder's stream/year/month/day/hour layout. Never
// remove a stream directory or recursively delete a directory's contents.
func (s *sweep) walk(ctx context.Context, dir *os.Root, stream, path string) bool {
	items, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		app.Logger.Error().Err(err).Msg("[record] read archive for cleanup")
		return false
	}
	empty := true
	for _, item := range items {
		if ctx.Err() != nil {
			return false
		}
		name := item.Name()
		next := strings.TrimPrefix(path+"/"+name, "/")
		removed := false
		var err error
		switch {
		case item.IsDir() && ((stream == "" && validateName(name) == nil) || (stream != "" && calendar(next))):
			var child *os.Root
			child, err = subdir(dir, name, false)
			if err == nil {
				if stream == "" {
					s.walk(ctx, child, name, "")
				} else if s.walk(ctx, child, stream, next) {
					var info os.FileInfo
					info, err = child.Stat(".")
					if err == nil {
						removed, err = s.remove(dir, stream, name, info, nil)
					}
				}
				child.Close()
			}
		case stream != "" && len(path) == len(hourLayout) && item.Type().IsRegular() && validClip(path, name):
			removed, err = s.clip(dir, stream, name)
		}
		if err != nil {
			app.Logger.Error().Err(err).Msg("[record] clean archive entry")
		}
		empty = empty && removed
	}
	return empty
}

func (s *sweep) clip(dir *os.Root, stream, name string) (bool, error) {
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(s.cutoff) {
		return false, err
	}
	f, err := openClip(dir, name)
	if err != nil {
		if err == fs.ErrPermission {
			return false, nil
		}
		return false, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return false, err
	}
	rec, err := mp4.OpenRecording(f)
	if err != nil {
		var ioErr *os.PathError
		if errors.As(err, &ioErr) {
			return false, err
		}
		return false, nil
	}
	// A foreign MP4 can have the same timestamped name.
	typ := iso.NewMovie(32)
	typ.WriteFileType()
	if !bytes.HasPrefix(rec.Init, typ.Bytes()) {
		return false, nil
	}
	return s.remove(dir, stream, name, actual, f)
}

// Serialize the final identity check and unlink with settings changes,
// worker replacement and opening a new clip in a previously empty folder.
func (s *sweep) remove(dir *os.Root, stream, name string, info os.FileInfo, f *os.File) (bool, error) {
	m := s.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.Root != s.root || string(m.Retention) != s.retention || m.draining[stream] != nil {
		return false, nil
	}
	if w := m.running[stream]; w != nil {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.Filename == name {
			return false, nil
		}
	}
	actual, err := dir.Lstat(name)
	if err != nil || !os.SameFile(info, actual) {
		return false, err
	}
	if !actual.IsDir() && (!singleLink(f, actual) || !actual.ModTime().Before(s.cutoff) || actual.Size() != info.Size()) {
		return false, nil
	}
	if err = dir.Remove(name); err != nil {
		return false, err
	}
	if !actual.IsDir() {
		s.files++
		s.bytes += actual.Size()
	}
	return true, nil
}
