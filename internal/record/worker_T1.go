package record

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"sync"
	"time"

	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/creds"
	"github.com/AlexxIT/go2rtc/pkg/mp4"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
	"github.com/pion/rtp"
)

type worker struct {
	name, mode, address string
	settings            Defaults
	stream              *streams.Stream
	sources             []string
	cancel              context.CancelFunc
	done                chan struct{}
	mu                  sync.Mutex
	status
}

// Resolve the same endpoint for settings, probes and recording. Only an
// inferred port may be replaced by a WS-Discovery result.
func onvifDevice(sources []string, address string) (device *url.URL, inferred bool, err error) {
	var camera *url.URL
	for _, src := range sources {
		u, err := url.Parse(src)
		if err != nil || u.Hostname() == "" {
			continue
		}
		if u.Scheme == "onvif" {
			camera = u
			break
		}
		if camera == nil && (u.Scheme == "rtsp" || u.Scheme == "rtsps") {
			camera = u
		}
	}
	switch {
	case address != "":
		device, err = parseONVIF(address)
		if err != nil {
			return nil, false, err
		}
	case camera == nil:
		return nil, false, errors.New("ONVIF address not found, configure it in Record")
	case camera.Scheme == "onvif":
		device = &url.URL{Scheme: "onvif", Host: camera.Host, Path: camera.Path}
	default:
		// RTSP and ONVIF have independent ports and paths.
		device = &url.URL{Scheme: "onvif", Host: camera.Host}
		inferred = true
	}
	if device.User == nil && camera != nil && camera.Hostname() == device.Hostname() {
		device.User = camera.User
	}
	inferred = inferred || device.Port() == ""
	if inferred {
		device.Host = net.JoinHostPort(device.Hostname(), "8899")
	}
	return device, inferred, nil
}

func subscribe(ctx context.Context, sources []string, address string, info *onvif.EventInfo) (*onvif.Subscription, error) {
	device, inferred, err := onvifDevice(sources, address)
	if err != nil {
		return nil, err
	}
	sub, err := onvif.Subscribe(ctx, device, info)
	if err == nil || !inferred || ctx.Err() != nil {
		return sub, err
	}
	devices, discoveryErr := onvif.DiscoveryStreamingDevices()
	if discoveryErr != nil {
		return nil, errors.Join(err, discoveryErr)
	}
	for _, candidate := range devices {
		u, parseErr := url.Parse(candidate.URL)
		if parseErr != nil || u.Scheme != "http" || u.Hostname() != device.Hostname() {
			continue
		}
		if u.Host == device.Host && onvif.GetPath(u.Path, onvif.PathDevice) == onvif.GetPath(device.Path, onvif.PathDevice) {
			continue
		}
		u.User = device.User
		*info = onvif.EventInfo{}
		return onvif.Subscribe(ctx, u, info)
	}
	return nil, err
}

func (w *worker) events(ctx context.Context, ticks chan<- time.Time) {
	for ctx.Err() == nil {
		w.mu.Lock()
		w.Connection = "connecting"
		w.mu.Unlock()
		sub, err := subscribe(ctx, w.sources, w.address, &onvif.EventInfo{})
		if err == nil {
			w.mu.Lock()
			w.Connection = "connected"
			w.EventError = ""
			w.mu.Unlock()
			err = sub.Listen(ctx, func(at time.Time) {
				select {
				case ticks <- at:
				case <-ctx.Done():
				}
			})
			err = errors.Join(err, sub.Close())
		}
		if err != nil && ctx.Err() == nil {
			w.mu.Lock()
			w.Connection = "error"
			w.EventError = creds.SecretString(err.Error())
			w.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}
}

func (w *worker) run(ctx context.Context) {
	var ticks chan time.Time
	if w.mode == "motion" {
		ticks = make(chan time.Time, 32)
		eventsDone := make(chan struct{})
		go func() { defer close(eventsDone); w.events(ctx, ticks) }()
		defer func() { <-eventsDone }()
	}
	for ctx.Err() == nil {
		err := w.capture(ctx, ticks)
		if err != nil {
			msg := creds.SecretString(err.Error())
			w.mu.Lock()
			w.State = "error"
			w.Filename = ""
			w.Error = msg
			w.Buffered = 0
			w.mu.Unlock()
			app.Logger.Error().Str("stream", creds.SecretString(w.name)).Msg("[record] " + msg)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

type input struct {
	*mp4.Consumer
	lost <-chan struct{}
}

func (in *input) WatchVideo(ch <-chan struct{}) { in.lost = ch }

// A tick exactly at the deadline starts a separate episode.
func expired(deadline, at time.Time) bool {
	return !deadline.IsZero() && !at.Before(deadline)
}

// One goroutine owns the archive, history, and deadline. Encoder callbacks
// only hand off private copies. Slow storage never waits inside a receiver.
func (w *worker) capture(parent context.Context, ticks <-chan time.Time) (err error) {
	ctx, cancel := context.WithCancel(parent)
	frames := make(chan sample, 128)
	consumer := &input{Consumer: mp4.NewSampleConsumer(func(id byte, p *rtp.Packet, key bool) {
		f := sample{track: id, at: time.Now(), key: key, data: mp4.NewSample(p)}
		select {
		case frames <- f:
		case <-ctx.Done():
		}
	})}
	if err = w.stream.AddConsumer(consumer); err != nil {
		cancel()
		return errors.Join(fmt.Errorf("subscribe video: %w", err), consumer.Stop())
	}
	defer w.stream.RemoveConsumer(consumer)
	defer cancel()
	codecs := consumer.Codecs()
	if len(codecs) == 0 || codecs[0].IsAudio() {
		return errors.New("need H.264 or H.265 video")
	}
	pre, _ := time.ParseDuration(w.settings.Pre)
	post, _ := time.ParseDuration(w.settings.Post)
	segment, _ := time.ParseDuration(w.settings.Segment)
	var a archive
	defer func() { err = errors.Join(err, a.close()) }()
	var h history
	var stamp, deadline time.Time
	var expiry <-chan time.Time
	watchdog := time.NewTimer(10 * time.Second)
	defer watchdog.Stop()
	closeClip := func() error {
		expiry = nil
		deadline = time.Time{}
		w.mu.Lock()
		defer w.mu.Unlock()
		w.Filename = ""
		w.Buffered = 0
		w.State = "waiting"
		return a.close()
	}
	openClip := func(first sample) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		if e := a.open(w.settings.Root, w.name, stamp, codecs, first); e != nil {
			return e
		}
		w.Filename = filepath.Base(a.file.Name())
		w.State = "recording"
		w.Error = ""
		return nil
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return nil
		case <-consumer.lost:
			return errors.New("video disconnected")
		case <-watchdog.C:
			return errors.New("video timeout")
		case <-expiry:
			// A notification received before the deadline can be queued
			// while we are writing the prebuffer to disk.
			if len(ticks) != 0 {
				expiry = time.After(0)
				continue
			}
			if err = closeClip(); err != nil {
				return err
			}
		case t := <-ticks:
			if expired(deadline, t) {
				if err = closeClip(); err != nil {
					return err
				}
			}
			if time.Since(t) >= post {
				continue
			}
			if deadline.IsZero() {
				stamp = t
			}
			deadline = t.Add(post)
			expiry = time.After(time.Until(deadline))
			w.mu.Lock()
			w.Last = &t
			w.mu.Unlock()
			if a.file == nil && len(h.frames) > 0 {
				if err = openClip(h.frames[0]); err != nil {
					return err
				}
				// Keep only the most recent GOP as a decoding dependency if
				// another episode starts before the next random access point.
				replay := h.frames
				h = history{}
				for _, f := range replay {
					h.push(f, 0)
					if err = a.write(f); err != nil {
						return err
					}
				}
			}
		case f := <-frames:
			if int(f.track) >= len(codecs) {
				return errors.New("stream tracks changed")
			}
			if !codecs[f.track].IsAudio() {
				watchdog.Reset(10 * time.Second)
			}
			if w.mode == "motion" {
				if expired(deadline, f.at) && len(ticks) == 0 {
					if err = closeClip(); err != nil {
						return err
					}
				}
				if deadline.IsZero() {
					h.push(f, pre)
					if len(h.frames) > 0 {
						w.mu.Lock()
						w.Buffered = f.at.Sub(h.frames[0].at).Seconds()
						w.State = "waiting"
						w.Error = ""
						w.mu.Unlock()
					}
					continue
				}
			} else if f.key && a.file != nil && f.at.Sub(a.start) >= segment {
				if err = a.close(); err != nil {
					return err
				}
			}
			if a.file == nil {
				if !f.key {
					continue
				}
				if w.mode == "full" {
					stamp = f.at
				}
				if err = openClip(f); err != nil {
					return err
				}
			}
			if w.mode == "motion" {
				h.push(f, 0)
			}
			if err = a.write(f); err != nil {
				return err
			}
		}
	}
	return nil
}
