package record

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/mp4"
	"github.com/AlexxIT/go2rtc/pkg/yaml"
	"github.com/rs/zerolog"
)

func TestHourlyRetention(t *testing.T) {
	var logs bytes.Buffer
	previous := app.Logger
	app.Logger = zerolog.New(&logs)
	t.Cleanup(func() { app.Logger = previous })
	root := t.TempDir()
	external := t.TempDir()
	var mux mp4.Muxer
	mux.AddTrack(&core.Codec{Name: core.CodecH264, ClockRate: 90000})
	header, err := mux.GetInit()
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		exists := func(path string, want bool) {
			t.Helper()
			_, err := os.Lstat(path)
			if (want && err != nil) || (!want && !errors.Is(err, os.ErrNotExist)) {
				t.Fatalf("expected %s present=%t: %v", path, want, err)
			}
		}
		// Advance the virtual ticker while using real directories and MP4 headers.
		first := time.Now().Add(time.Hour)
		cutoff := first.Add(-168 * time.Hour)
		old := cutoff.Add(-time.Second)
		clip := func(base, stream, name string, modified time.Time) string {
			dir := filepath.Join(base, stream, "1999", "12", "24", "20")
			must(os.MkdirAll(dir, 0700))
			file := filepath.Join(dir, "1999-12-24_20-00-"+name+".mp4")
			must(os.WriteFile(file, header, 0600))
			must(os.Chtimes(file, modified, modified))
			return file
		}
		expired := clip(root, "cam", "00", old)
		boundary := clip(root, "cam", "01", cutoff)
		fresh := clip(root, "cam", "02", cutoff.Add(time.Second))
		active := clip(root, "cam", "03", old)
		linked := clip(root, "cam", "04", old)
		wrong := clip(root, "cam", "05", old)
		must(os.WriteFile(wrong, []byte("unrelated"), 0600))
		must(os.Chtimes(wrong, old, old))
		outside := clip(external, "other", "00", old)
		must(os.Link(linked, filepath.Join(external, "link")))
		symlink := filepath.Join(filepath.Dir(expired), "1999-12-24_20-00-06.mp4")
		must(os.Symlink(outside, symlink))
		must(os.Symlink(filepath.Join(external, "other"), filepath.Join(root, "other")))
		nested := filepath.Join(root, "cam", "1998")
		must(os.Symlink(external, nested))
		retired := clip(root, "retired", "00_01", old)
		w := &worker{settings: Defaults{Root: root}, status: status{Filename: filepath.Base(active)}}
		m := &manager{config: config{Defaults: Defaults{Root: root, Retention: "24*7"}}, running: map[string]*worker{"cam": w}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go m.cleanupLoop(ctx)
		synctest.Wait()
		<-time.After(time.Hour - time.Second)
		synctest.Wait()
		exists(expired, true)
		<-time.After(time.Second)
		synctest.Wait()
		exists(expired, false)
		exists(retired, false)
		if !bytes.Contains(logs.Bytes(), []byte(`"files":2`)) || !bytes.Contains(logs.Bytes(), []byte(fmt.Sprintf(`"bytes":%d,`, 2*len(header)))) {
			t.Fatalf("unexpected cleanup totals: %s", logs.String())
		}
		exists(filepath.Join(root, "retired", "1999"), false)
		exists(filepath.Join(root, "retired"), true)
		for _, path := range []string{boundary, fresh, active, linked, symlink, outside, wrong, nested} {
			exists(path, true)
		}
		for _, value := range []string{"0", "1/0", "1"} {
			m.mu.Lock()
			m.Retention = retentionHours(value)
			m.mu.Unlock()
			<-time.After(time.Hour)
			synctest.Wait()
			exists(boundary, value != "1")
			exists(active, true)
		}
		w.mu.Lock()
		w.Filename = ""
		w.mu.Unlock()
		<-time.After(time.Hour)
		synctest.Wait()
		exists(active, false)
		exists(wrong, true)
		exists(linked, true)
		exists(outside, true)
	})
}

func TestRetentionConfig(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  retentionHours
	}{
		{"root: /archive", "24*7"}, {"retention: 0", "0"}, {"retention: 168", "168"}, {"retention: 24*(2 + 5)", "24*(2 + 5)"},
		{"retention: null", ""}, {"retention: [24]", ""},
	} {
		c := config{Defaults: Defaults{Retention: "24*7"}}
		err := yaml.Unmarshal([]byte(tc.input), &c)
		if c.Retention != tc.want || (err != nil && tc.want != "") {
			t.Errorf("%s: got %q (%v)", tc.input, c.Retention, err)
		}
	}
}
