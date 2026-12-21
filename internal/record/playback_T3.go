package record

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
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
	recording *mp4.Recording
	active    func() bool
}

func (p *playback) Start() error { return errors.New("playback requires a connected viewer") }

func servePlayback(w http.ResponseWriter, r *http.Request, rec *mp4.Recording, active func() bool) {
	p := &playback{recording: rec, active: active}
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

// Pace by the recorded decode clock. At the end of a growing file only
// advance the cursor once the entire moof/mdat pair can be read.
func (p *playback) play(ctx context.Context, tr *ws.Transport, mode string, send func(mp4.Fragment, []byte) error) {
	start := time.Now()
	pos := int64(len(p.recording.Init))
	for ctx.Err() == nil {
		frame, b, err := p.recording.ReadFragment(pos)
		if err != nil {
			if errors.Is(err, io.EOF) {
				if p.active() {
					select {
					case <-ctx.Done():
						return
					case <-time.After(100 * time.Millisecond):
						continue
					}
				}
				tr.Write(&ws.Message{Type: "ended", Value: mode})
			} else if ctx.Err() == nil {
				tr.Write(&ws.Message{Type: "error", Value: mode + ": invalid recording"})
			}
			return
		}
		wait := frame.Time - time.Since(start)
		if mode == "mse" {
			wait -= 500 * time.Millisecond
		}
		if wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		if send(frame, b) != nil {
			return
		}
		pos = frame.Next
	}
}

func servePlaylist(w http.ResponseWriter, r *http.Request, f *os.File, rec *mp4.Recording, active func() bool) {
	q := r.URL.Query()
	q.Del("format")
	uri := "records?" + q.Encode()
	start := int64(len(rec.Init))
	var body strings.Builder
	fmt.Fprintf(&body, "#EXT-X-MAP:URI=\"%s\",BYTERANGE=\"%d@0\"\n", uri, start)
	var begin, end time.Duration
	segment := func(to int64, until time.Duration) {
		duration := until - begin
		if duration <= 0 || to <= start {
			return
		}
		fmt.Fprintf(&body, "#EXTINF:%.6f,\n#EXT-X-BYTERANGE:%d@%d\n%s\n", duration.Seconds(), to-start, start, uri)
		start, begin = to, until
	}
	pos := start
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
		for pos < info.Size() {
			if r.Context().Err() != nil {
				return
			}
			frame, err := rec.Fragment(pos)
			if err != nil || frame.Next > info.Size() {
				if growing && (err == nil || errors.Is(err, io.EOF)) {
					break
				}
				http.Error(w, "Invalid recording", 422)
				return
			}
			if frame.Key || frame.Time-begin >= time.Second {
				segment(pos, frame.Time)
			}
			end = max(end, frame.Time+frame.Duration)
			pos = frame.Next
		}
		if !growing {
			segment(pos, end)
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
	fmt.Fprintf(w, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-PLAYLIST-TYPE:EVENT\n#EXT-X-START:TIME-OFFSET=0\n#EXT-X-TARGETDURATION:2\n%s", body.String())
}
