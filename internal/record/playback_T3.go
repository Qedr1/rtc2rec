package record

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AlexxIT/go2rtc/internal/api/ws"
	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/internal/webrtc"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/mp4"
)

// A playback producer is private to one viewer and never registered as a camera.
type playback struct {
	core.Connection
	recording        *mp4.Recording
	active           func() bool
	subscribed       atomic.Bool
	mu               sync.Mutex
	duration         time.Duration
	keys             []keyframe
	lastID           uint64
	mseSeek, rtcSeek chan playbackSeek
}

func (p *playback) Start() error { return errors.New("playback requires a connected viewer") }

func servePlayback(w http.ResponseWriter, r *http.Request, f *os.File, rec *mp4.Recording, active func() bool) {
	p := &playback{recording: rec, active: active, mseSeek: make(chan playbackSeek, 1), rtcSeek: make(chan playbackSeek, 1)}
	p.Medias = rec.Medias
	tracks := make(map[uint32]*core.Receiver)
	var codecs []*core.Codec
	for _, media := range p.Medias {
		c := media.Codecs[0]
		codecs = append(codecs, c)
		track, _ := p.GetTrack(media, c)
		tracks[rec.GetTrackID(c)] = track
	}
	stream := streams.NewStream(nil)
	stream.AddProducer(p)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	mse, stopMSE := context.WithCancel(ctx)
	defer stopMSE()
	rtc, stopRTC := context.WithCancel(ctx)
	defer stopRTC()
	var started sync.Once
	handlers := webrtc.PlaybackHandlers(stream, func(tr *ws.Transport) {
		started.Do(func() {
			go p.play(rtc, tr, "rtc", func(frame mp4.Fragment, b []byte) error {
				packet := &core.Packet{Payload: frame.Payload(b)}
				packet.Timestamp = frame.Timestamp
				packet.Marker = true
				tracks[frame.Track].Input(packet)
				return nil
			})
		})
	})
	// Only the archive viewer subscribes. Thumbnails need just the first frame.
	handlers["timeline"] = func(tr *ws.Transport, msg *ws.Message) error {
		if !p.subscribed.CompareAndSwap(false, true) {
			return errors.New("already subscribed")
		}
		return p.timeline(ctx, tr, f)
	}
	handlers["seek"] = p.seek
	handlers["select"] = func(tr *ws.Transport, msg *ws.Message) error {
		if msg.String() == "rtc" {
			stopMSE()
		} else {
			stopRTC()
		}
		return nil
	}
	var sent atomic.Bool
	handlers["mse"] = func(tr *ws.Transport, msg *ws.Message) error {
		if !sent.CompareAndSwap(false, true) {
			return errors.New("already playing")
		}
		supported := strings.Split(msg.String(), ",")
		video, _, _ := strings.Cut(mp4.MimeCodecs(codecs[:1]), ".")
		if !slices.ContainsFunc(supported, func(c string) bool { return strings.HasPrefix(c, video+".") }) {
			return errors.New("unsupported video codec")
		}
		selected, init := codecs, rec.Init
		// Recordings have video on track 1 and optionally audio on track 2.
		// Preview requests and browsers without the recorded audio codec need
		// a matching video-only initialization segment and fragments.
		if audio := mp4.MimeCodecs(codecs[1:]); len(codecs) > 1 && (audio == "" || !slices.Contains(supported, audio)) {
			selected = codecs[:1]
			var mux mp4.Muxer
			mux.AddTrack(selected[0])
			var err error
			if init, err = mux.GetInit(); err != nil {
				return err
			}
		}
		tr.Write(&ws.Message{Type: "mse", Value: mp4.ContentType(selected)})
		out := tr.Writer()
		if _, err := out.Write(init); err != nil {
			return err
		}
		p.play(mse, tr, "mse", func(frame mp4.Fragment, b []byte) error {
			if frame.Track > uint32(len(selected)) {
				return nil
			}
			_, err := out.Write(b)
			return err
		})
		return nil
	}
	ws.Serve(w, r, handlers)
}

type keyframe struct {
	at  time.Duration
	pos int64
}

type playbackSeek struct {
	ID     uint64
	Mode   string
	Time   *float64
	Paused bool
	key    keyframe
}

// Read only complete new fragments. HLS and WebSocket playback share the
// same decode clock and random access points, without loading frame payloads.
type recordingIndex struct {
	pos      int64
	duration time.Duration
	keys     []keyframe
}

func (idx *recordingIndex) scan(ctx context.Context, rec *mp4.Recording, size int64, growing bool) error {
	if idx.pos == 0 {
		idx.pos = int64(len(rec.Init))
	}
	for idx.pos < size {
		if err := ctx.Err(); err != nil {
			return err
		}
		frame, err := rec.Fragment(idx.pos)
		if err != nil || frame.Next > size {
			if growing && (err == nil || errors.Is(err, io.EOF)) {
				break
			}
			return errors.New("invalid recording")
		}
		if frame.Key {
			idx.keys = append(idx.keys, keyframe{frame.Time, idx.pos})
		}
		idx.duration = max(idx.duration, frame.Time+frame.Duration)
		idx.pos = frame.Next
	}
	return nil
}

func (p *playback) timeline(ctx context.Context, tr *ws.Transport, f *os.File) error {
	var idx recordingIndex
	for {
		growing := p.active()
		info, err := f.Stat()
		if err != nil {
			return errors.New("recording unavailable")
		}
		before := idx.duration
		if err = idx.scan(ctx, p.recording, info.Size(), growing); err != nil {
			return err
		}
		if idx.duration != before || !growing {
			// Previously published entries never change as the file grows.
			p.mu.Lock()
			p.duration, p.keys = idx.duration, idx.keys
			p.mu.Unlock()
			tr.Write(&ws.Message{Type: "timeline", Value: map[string]any{"duration": idx.duration.Seconds(), "growing": growing}})
		}
		if !growing {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (p *playback) seek(_ *ws.Transport, msg *ws.Message) error {
	var req playbackSeek
	if msg.Unmarshal(&req) != nil || req.Time == nil || *req.Time < 0 || req.ID == 0 || (req.Mode != "rtc" && req.Mode != "mse") {
		return errors.New("invalid seek")
	}
	ch := p.mseSeek
	if req.Mode == "rtc" {
		ch = p.rtcSeek
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if *req.Time > p.duration.Seconds() || len(p.keys) == 0 {
		return errors.New("outside recording")
	}
	// WS handlers can run out of order. Keep only the latest drag position.
	if req.ID <= p.lastID {
		return nil
	}
	p.lastID = req.ID
	i := sort.Search(len(p.keys), func(i int) bool { return p.keys[i].at.Seconds() > *req.Time })
	req.key = p.keys[max(i-1, 0)]
	select {
	case <-ch:
	default:
	}
	ch <- req
	return nil
}

// Pace by the recorded decode clock. A seek interrupts the wait even at EOF.
func (p *playback) play(ctx context.Context, tr *ws.Transport, mode string, send func(mp4.Fragment, []byte) error) {
	requests := p.mseSeek
	if mode == "rtc" {
		requests = p.rtcSeek
	}
	start := time.Now()
	pos := int64(len(p.recording.Init))
	var target, report time.Duration
	var seq uint64
	var stopped bool
	var nextRTP, baseRTP time.Duration
	for ctx.Err() == nil {
		var frame mp4.Fragment
		var b []byte
		var wake <-chan time.Time
		if !stopped {
			var err error
			frame, b, err = p.recording.ReadFragment(pos)
			switch {
			case err == nil:
				wait := frame.Time - target - time.Since(start)
				if mode == "mse" {
					wait -= 500 * time.Millisecond
				}
				wake = time.After(wait)
			case errors.Is(err, io.EOF) && p.active():
				wake = time.After(100 * time.Millisecond)
			case errors.Is(err, io.EOF):
				tr.Write(&ws.Message{Type: "ended", Value: mode})
				stopped = true
			default:
				if ctx.Err() == nil {
					tr.Write(&ws.Message{Type: "error", Value: mode + ": invalid recording"})
				}
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case req := <-requests:
			target = time.Duration(*req.Time * float64(time.Second))
			seq, pos, start = req.ID, req.key.pos, time.Now()
			stopped = mode == "rtc" && req.Paused
			baseRTP, report = nextRTP, target
			tr.Write(&ws.Message{Type: "seek", Value: map[string]any{"id": seq, "time": *req.Time}})
		case <-wake:
			if b == nil {
				continue
			}
			pos = frame.Next
			if mode == "rtc" {
				// Preserve a forward RTP clock across jumps. Decode the preceding
				// GOP immediately, without playing its pre-roll audio.
				if frame.Time < target && frame.Track != 1 {
					continue
				}
				at := baseRTP + frame.Time - target
				if frame.Track == 1 {
					at = max(at, nextRTP)
					nextRTP = at + time.Millisecond
					if frame.Time >= report && p.subscribed.Load() {
						tr.Write(&ws.Message{Type: "position", Value: map[string]any{"id": seq, "time": frame.Time.Seconds()}})
						report = frame.Time + 200*time.Millisecond
					}
				}
				if seq != 0 {
					if frame.Track == 0 || frame.Track > uint32(len(p.Medias)) {
						return
					}
					rate := p.Medias[frame.Track-1].Codecs[0].ClockRate
					frame.Timestamp = uint32(at.Seconds() * float64(rate))
				}
			}
			if send(frame, b) != nil {
				return
			}
		}
	}
}

func servePlaylist(w http.ResponseWriter, r *http.Request, f *os.File, rec *mp4.Recording, active func() bool) {
	q := r.URL.Query()
	q.Del("format")
	uri := "records?" + q.Encode()
	start := int64(len(rec.Init))
	var body strings.Builder
	fmt.Fprintf(&body, "#EXT-X-MAP:URI=\"%s&end=%d\",BYTERANGE=\"%d@0\"\n", uri, start, start)
	var begin time.Duration
	target := 2 * time.Second
	segment := func(to int64, until time.Duration) {
		duration := until - begin
		if duration <= 0 || to <= start {
			return
		}
		// Distinct immutable URLs prevent native players from reusing a
		// cached, shorter snapshot when they seek past its original end.
		target = max(target, duration)
		fmt.Fprintf(&body, "#EXTINF:%.6f,\n#EXT-X-BYTERANGE:%d@%d\n%s&end=%d\n", duration.Seconds(), to-start, start, uri, to)
		start, begin = to, until
	}
	var idx recordingIndex
	// EVENT segments already in a client playlist cannot change on refresh.
	// Publish only complete intervals. Hold a new clip until its first one is ready.
	deadline := time.Now().Add(10 * time.Second)
	for {
		growing := active()
		info, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		previous := len(idx.keys)
		if err = idx.scan(r.Context(), rec, info.Size(), growing); err != nil {
			http.Error(w, "Invalid recording", 422)
			return
		}
		for _, k := range idx.keys[previous:] {
			segment(k.pos, k.at)
		}
		if !growing {
			segment(idx.pos, idx.duration)
			body.WriteString("#EXT-X-ENDLIST\n")
			break
		}
		if begin > 0 {
			break
		}
		if time.Now().After(deadline) {
			http.Error(w, "Waiting for video", 503)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	fmt.Fprintf(w, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-PLAYLIST-TYPE:EVENT\n#EXT-X-START:TIME-OFFSET=0\n#EXT-X-TARGETDURATION:%d\n%s", (target+time.Second-1)/time.Second, body.String())
}
