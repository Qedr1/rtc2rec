package record

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/internal/app"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/creds"
	"github.com/Qedr1/rtc2rec/pkg/onvif"
)

type manager struct {
	mu sync.Mutex
	config
	running       map[string]*worker
	draining      map[string]<-chan struct{}
	probes        map[string]*motionProbe
	probing       int
	closed        bool
	cancelCleanup context.CancelFunc
	cleanupDone   chan struct{}
}

type motionProbe struct {
	checked   time.Time
	available bool
}

type status struct {
	State      string     `json:"state"`
	Filename   string     `json:"file,omitempty"`
	Last       *time.Time `json:"last_motion,omitempty"`
	Connection string     `json:"onvif_state"`
	EventError string     `json:"onvif_error,omitempty"`
	Error      string     `json:"error,omitempty"`
	Buffered   float64    `json:"buffer_seconds"`
}
type view struct {
	Camera
	Effective       Intervals `json:"effective"`
	MotionAvailable bool      `json:"motion_available"`
	status
}

func Init() {
	var cfg struct {
		Record config `yaml:"record"`
	}
	cfg.Record.Retention = "24*7"
	cfg.Record.Intervals = Intervals{Segment: "10m", Pre: "10s", Post: "10s"}
	app.LoadConfig(&cfg)
	m := &manager{config: cfg.Record, running: make(map[string]*worker), draining: make(map[string]<-chan struct{})}
	m.probes = make(map[string]*motionProbe)
	if m.Streams == nil {
		m.Streams = make(map[string]Camera)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelCleanup = cancel
	m.cleanupDone = make(chan struct{})
	go func() {
		defer close(m.cleanupDone)
		m.cleanupLoop(ctx)
	}()
	app.OnShutdown(m.stop)
	streams.Observe(&streams.Observer{Changed: m.changed, Probe: m.probe})
	for name := range m.Streams {
		m.changed(name)
	}
	api.HandleFunc("api/records", m.records)
	api.HandleFunc("api/record", m.handle)
	api.HandleFunc("api/record/config", m.settings)
}

func (m *manager) stop() {
	m.mu.Lock()
	m.closed = true
	m.cancelCleanup()
	for name, w := range m.running {
		w.cancel()
		m.draining[name] = w.done
	}
	pending := append(slices.Collect(maps.Values(m.draining)), m.cleanupDone)
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	for _, done := range pending {
		select {
		case <-done:
		case <-ctx.Done():
			return
		}
	}
}

func (m *manager) camera(name string) Camera {
	c := m.Streams[name]
	if c.Mode == "" {
		c.Mode = "off"
	}
	return c
}
func (m *manager) changed(name string) {
	app.Logger.Debug().Str("stream", name).Msg("[record] camera configuration changed")
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.probes, name)
	m.reconcile(name)
}

func (m *manager) reconcile(name string) {
	if m.closed {
		return
	}
	c := m.camera(name)
	app.Logger.Debug().Str("stream", name).Str("mode", c.Mode).Msg("[record] reconcile camera")
	d := m.effective(c)
	s := streams.Get(name)
	var sources []string
	if s != nil {
		sources = s.Sources()
	}
	previous := m.draining[name]
	if old := m.running[name]; old != nil {
		if old.mode == c.Mode && old.settings == d && old.address == c.ONVIF && old.stream == s && slices.Equal(old.sources, sources) {
			return
		}
		old.cancel()
		previous = old.done
		m.draining[name] = previous
		go func(done <-chan struct{}) {
			<-done
			m.mu.Lock()
			if m.draining[name] == done {
				delete(m.draining, name)
			}
			m.mu.Unlock()
		}(previous)
		delete(m.running, name)
	}
	if s == nil || c.Mode == "off" || c.validate(name, m.Defaults) != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &worker{
		name: name, mode: c.Mode, address: c.ONVIF, settings: d, stream: s, sources: sources,
		cancel: cancel, done: make(chan struct{}), status: status{State: "starting", Connection: "off"},
	}
	m.running[name] = w
	go func() {
		defer close(w.done)
		if previous != nil {
			<-previous
		}
		if ctx.Err() == nil {
			w.run(ctx)
		}
	}()
}

func (m *manager) view(name string) view {
	c := m.camera(name)
	var sources []string
	if s := streams.Get(name); s != nil && c.ONVIF == "" {
		sources = s.Sources()
	}
	v := view{Camera: c.public(sources), Effective: m.effective(c).Intervals, status: status{State: "off", Connection: "off"}}
	if w := m.running[name]; w != nil {
		w.mu.Lock()
		v.status = w.status
		w.mu.Unlock()
	} else if c.Mode != "off" {
		if err := c.validate(name, m.Defaults); err != nil {
			v.State = "error"
			v.Error = err.Error()
		}
	}
	if c.Mode == "motion" {
		v.MotionAvailable = v.Connection == "connected"
	} else if probe := m.probes[name]; probe != nil {
		v.MotionAvailable = probe.available
	}
	return v
}

func (m *manager) settings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Query().Has("retention") {
		ttl, err := retentionDuration(r.URL.Query().Get("retention"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		api.ResponseJSON(w, map[string]float64{"hours": ttl.Hours()})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		http.Error(w, "shutting down", 503)
		return
	}
	switch r.Method {
	case "GET":
	case "PUT":
		d := m.Defaults
		if err := decode(w, r, &d); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if _, err := retentionDuration(string(d.Retention)); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := d.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if d.Root == "" {
			http.Error(w, "archive root is required", 400)
			return
		}
		if err := persist("", d, patch{}); err != nil {
			http.Error(w, "cannot save recording configuration", 500)
			return
		}
		app.Logger.Debug().Str("action", "update_defaults").Msg("[record] camera settings changed")
		m.Defaults = d
		for name := range m.Streams {
			m.reconcile(name)
		}
	default:
		http.Error(w, "method not allowed", 405)
		return
	}
	api.ResponseJSON(w, m.Defaults)
}
func (m *manager) handle(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("src")
	app.Logger.Debug().Str("stream", name).Str("method", r.Method).Msg("[record] camera request")
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		http.Error(w, "shutting down", 503)
		return
	}
	if name == "" && r.Method == "GET" {
		items := make(map[string]view)
		probe := r.URL.Query().Has("probe")
		for _, n := range streams.GetAllNames() {
			if probe {
				m.checkMotion(n)
			}
			items[n] = m.view(n)
		}
		api.ResponseJSON(w, items)
		return
	}
	if streams.Get(name) == nil {
		http.Error(w, "stream not found", 404)
		return
	}
	switch r.Method {
	case "GET":
	case "PUT":
		var p patch
		if err := decode(w, r, &p); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		current := m.camera(name)
		if p.Address != nil && current.ONVIF != "" {
			// Compare the saved address, so an explicit port can replace a default.
			if u, err := parseONVIF(current.ONVIF); err == nil {
				u.User = nil
				if *p.Address == u.String() {
					p.Address = nil
				}
			}
		}
		c, err := p.apply(current)
		if err == nil {
			err = c.validate(name, m.Defaults)
		}
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err = persist(name, m.Defaults, p); err != nil {
			http.Error(w, "cannot save recording configuration", 500)
			return
		}
		if c.ONVIF != current.ONVIF || c.Mode == "motion" || current.Mode == "motion" {
			delete(m.probes, name)
		}
		m.Streams[name] = c
		m.reconcile(name)
		app.Logger.Debug().Str("stream", name).Str("mode", c.Mode).Msg("[record] camera mode changed")
	default:
		http.Error(w, "method not allowed", 405)
		return
	}
	api.ResponseJSON(w, m.view(name))
}

// Called under m.mu. Bound background discovery across all open pages and
// use the worker's actual subscription while motion recording is enabled.
func (m *manager) checkMotion(name string) {
	if m.camera(name).Mode == "motion" || m.probing >= 4 {
		return
	}
	if p := m.probes[name]; p != nil && (p.checked.IsZero() || time.Since(p.checked) < time.Minute) {
		return
	}
	run := m.newProbe(name)
	m.probing++
	go func() {
		run(context.Background())
		m.mu.Lock()
		m.probing--
		m.mu.Unlock()
	}()
}

func (m *manager) probe(ctx context.Context, name string) any {
	m.mu.Lock()
	run := m.newProbe(name)
	m.mu.Unlock()
	return run(ctx)
}

// Each check owns its result. Replacing the entry invalidates late replies
// from a previous camera, credentials or probe without blocking the UI.
func (m *manager) newProbe(name string) func(context.Context) *onvif.EventInfo {
	address := m.camera(name).ONVIF
	p := &motionProbe{}
	if prev := m.probes[name]; prev != nil {
		p.available = prev.available
	}
	m.probes[name] = p
	return func(ctx context.Context) *onvif.EventInfo {
		s := streams.Get(name)
		if s == nil {
			return nil
		}
		info := probeEvents(ctx, s.Sources(), address)
		m.mu.Lock()
		p.available = info.Subscribed
		p.checked = time.Now()
		m.mu.Unlock()
		return info
	}
}

func probeEvents(ctx context.Context, sources []string, address string) *onvif.EventInfo {
	app.Logger.Debug().Str("address", creds.SecretString(address)).Msg("[record] probe camera motion")
	var info onvif.EventInfo
	sub, err := subscribe(ctx, sources, address, &info)
	if err == nil {
		err = sub.Close()
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		info.Error = creds.SecretString(err.Error())
	}
	app.Logger.Debug().Bool("subscribed", info.Subscribed).Msg("[record] camera motion probe result")
	return &info
}
