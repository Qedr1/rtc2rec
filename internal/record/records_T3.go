package record

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/mp4"
)

const hourLayout = "2006/01/02/15"
const stampLayout = "2006-01-02_15-04-05"

var clipName = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2})(?:_(?:0[1-9]|[1-9][0-9]{1,2}))?\.mp4$`)

func calendar(path string) bool {
	switch len(path) {
	case 0:
		return true
	case 4, 7, 10, 13:
		layout := hourLayout[:len(path)]
		t, err := time.Parse(layout, path)
		return err == nil && t.Year() > 0 && t.Format(layout) == path
	}
	return false
}

func validClip(hour, file string) bool {
	match := clipName.FindStringSubmatch(file)
	if match == nil {
		return false
	}
	stamp, err := time.Parse(stampLayout, match[1])
	return err == nil && stamp.Year() > 0 && stamp.Format(hourLayout) == hour
}

// Descend one component at a time, pinning each directory before using it.
// A name replaced between Lstat and OpenRoot must still identify the same directory.
func archiveDir(root, name, hour string, create bool) (*os.Root, error) {
	if validateName(name) != nil || !calendar(hour) {
		return nil, fs.ErrInvalid
	}
	parts := []string{name}
	if hour != "" {
		parts = append(parts, strings.Split(hour, "/")...)
	}
	return openArchiveDir(root, parts, create)
}

func openArchiveDir(root string, suffix []string, create bool) (*os.Root, error) {
	if !filepath.IsAbs(root) {
		return nil, fs.ErrInvalid
	}
	volume := filepath.VolumeName(root)
	dir, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	parts := strings.Split(filepath.ToSlash(root[len(volume):]), "/")
	parts = append(parts, suffix...)
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		child, err := subdir(dir, part, create)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = child
	}
	return dir, nil
}

func subdir(parent *os.Root, name string, create bool) (*os.Root, error) {
	if name == ".." {
		return nil, fs.ErrInvalid
	}
	info, err := parent.Lstat(name)
	if create && errors.Is(err, fs.ErrNotExist) {
		if err = parent.Mkdir(name, 0750); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fs.ErrPermission
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	actual, err := child.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		child.Close()
		return nil, fs.ErrPermission
	}
	return child, nil
}

type entry struct {
	Name      string `json:"name"`
	Recording bool   `json:"recording,omitempty"`
}

func (m *manager) current(root, name string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if worker := m.running[name]; worker != nil && worker.settings.Root == root {
		worker.mu.Lock()
		defer worker.mu.Unlock()
		return worker.Filename
	}
	return ""
}

func listArchive(dir *os.Root, hour, current string, firstClip bool) ([]entry, error) {
	items, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	result := []entry{}
	slices.Reverse(items)
	for _, item := range items {
		name := item.Name()
		if len(hour) < len(hourLayout) {
			if item.IsDir() && calendar(strings.TrimPrefix(hour+"/"+name, "/")) {
				result = append(result, entry{Name: name})
			}
		} else if item.Type().IsRegular() && validClip(hour, name) {
			// Don't advertise links or files that playback would refuse.
			f, err := openClip(dir, name)
			if err != nil {
				continue
			}
			f.Close()
			result = append(result, entry{Name: name, Recording: name == current})
			if firstClip {
				break
			}
		}
	}
	if len(hour) == len(hourLayout) {
		slices.SortFunc(result, func(a, b entry) int {
			// Collision counters grow from two to three digits after _99.
			if a.Name[:len(stampLayout)] == b.Name[:len(stampLayout)] && len(a.Name) != len(b.Name) {
				return len(b.Name) - len(a.Name)
			}
			return strings.Compare(b.Name, a.Name)
		})
	}
	return result, nil
}

type archiveCalendar struct {
	Path   string      `json:"path"`
	Levels [4][]string `json:"levels"`
}

// Walk the selected branch newest first. For siblings, stop as soon as one
// accessible clip establishes that the period belongs in the navigator.
func calendarBranch(ctx context.Context, dir *os.Root, prefix string, depth int, wanted []string, view *archiveCalendar) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	items, err := listArchive(dir, prefix, "", true)
	if err != nil {
		return false, err
	}
	if len(prefix) == len(hourLayout) {
		if view != nil && len(items) != 0 {
			view.Path = prefix
		}
		return len(items) != 0, nil
	}
	for _, item := range items {
		child, err := subdir(dir, item.Name, false)
		if errors.Is(err, fs.ErrNotExist) {
			continue // Retention removed the directory after ReadDir.
		}
		if err != nil {
			return false, err
		}
		var branch *archiveCalendar
		if view != nil && (depth < len(wanted) && item.Name == wanted[depth] ||
			depth >= len(wanted) && len(view.Levels[depth]) == 0) {
			branch = view
		}
		path := strings.TrimPrefix(prefix+"/"+item.Name, "/")
		ok, err := calendarBranch(ctx, child, path, depth+1, wanted, branch)
		child.Close()
		if err != nil {
			return false, err
		}
		if !ok {
			continue
		}
		if view == nil {
			return true, nil
		}
		view.Levels[depth] = append(view.Levels[depth], item.Name)
	}
	if view == nil {
		return false, nil
	}
	slices.Reverse(view.Levels[depth])
	return len(view.Levels[depth]) != 0, nil
}

func openClip(dir *os.Root, name string) (*os.File, error) {
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrPermission
	}
	f, err := dir.OpenFile(name, readFlags, 0)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !singleLink(f, actual) {
		f.Close()
		return nil, fs.ErrPermission
	}
	return f, nil
}

func (m *manager) records(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", 405)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	for k, v := range q {
		if len(v) != 1 || (k != "src" && k != "path" && k != "format" && k != "end") {
			err = fs.ErrInvalid
		}
	}
	name, hour, format := q.Get("src"), q.Get("path"), q.Get("format")
	file := ""
	if len(hour) > len(hourLayout) && hour[len(hourLayout)] == '/' {
		file = hour[len(hourLayout)+1:]
		hour = hour[:len(hourLayout)]
		if !validClip(hour, file) {
			err = fs.ErrInvalid
		}
	}
	navigate := file == "" && format == "calendar"
	validFormat := format == "" || navigate || file != "" && (format == "hls" || format == "download")
	var end int64
	if q.Has("end") {
		n, parseErr := strconv.ParseInt(q.Get("end"), 10, 64)
		if parseErr != nil || n <= 0 || file == "" || format != "" || r.Header.Get("Upgrade") != "" {
			err = fs.ErrInvalid
		}
		end = n
	}
	if err != nil || validateName(name) != nil || !calendar(hour) || !validFormat {
		http.Error(w, "invalid archive request", 400)
		return
	}
	if streams.Get(name) == nil {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	root := m.Root
	m.mu.Unlock()
	if !filepath.IsAbs(root) {
		http.Error(w, "Archive root is not configured", 403)
		return
	}
	folder := hour
	if navigate {
		folder = ""
	}
	dir, err := archiveDir(root, name, folder, false)
	if err != nil {
		if navigate && errors.Is(err, fs.ErrNotExist) {
			api.ResponseJSON(w, archiveCalendar{})
		} else if file == "" && hour == "" && errors.Is(err, fs.ErrNotExist) {
			api.ResponseJSON(w, []entry{})
		} else {
			http.NotFound(w, r)
		}
		return
	}
	defer dir.Close()
	if navigate {
		var view archiveCalendar
		var wanted []string
		if hour != "" {
			wanted = strings.Split(hour, "/")
		}
		if _, err := calendarBranch(r.Context(), dir, "", 0, wanted, &view); err != nil {
			http.Error(w, "Cannot read archive", 500)
			return
		}
		api.ResponseJSON(w, view)
		return
	}
	if file == "" {
		items, err := listArchive(dir, hour, m.current(root, name), false)
		if err != nil {
			http.Error(w, "Cannot read archive", 500)
			return
		}
		api.ResponseJSON(w, items)
		return
	}
	f, err := openClip(dir, file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	rec, err := mp4.OpenRecording(f)
	if err != nil {
		http.Error(w, "Invalid recording", 422)
		return
	}
	active := func() bool { return m.current(root, name) == file }
	if format == "hls" {
		servePlaylist(w, r, f, rec, active)
	} else if format == "download" {
		serveDownload(w, r, file, f, rec, active())
	} else if r.Header.Get("Upgrade") != "" {
		servePlayback(w, r, f, rec, active)
	} else {
		w.Header().Set("Content-Type", "video/mp4")
		if end > 0 {
			st, err := f.Stat()
			if err != nil || end > st.Size() {
				http.Error(w, "Invalid range", 416)
				return
			}
			http.ServeContent(w, r, file, time.Time{}, io.NewSectionReader(f, 0, end))
			return
		}
		http.ServeContent(w, r, file, time.Time{}, f)
	}
}

func serveDownload(w http.ResponseWriter, r *http.Request, name string, f *os.File, rec *mp4.Recording, active bool) {
	var content io.ReadSeeker = f
	if active {
		// Freeze the upper bound before scanning. A concurrent write may have
		// published only the beginning of the final moof/mdat pair.
		info, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		end := int64(len(rec.Init))
		for end < info.Size() {
			if r.Context().Err() != nil {
				return
			}
			frame, err := rec.Fragment(end)
			if errors.Is(err, io.EOF) || frame.Next > info.Size() {
				break
			}
			if err != nil {
				http.Error(w, "Invalid recording", 422)
				return
			}
			end = frame.Next
		}
		if end == int64(len(rec.Init)) {
			http.Error(w, "Waiting for video", 503)
			return
		}
		content = io.NewSectionReader(f, 0, end)
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, time.Time{}, content)
}
