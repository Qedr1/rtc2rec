package record

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/AlexxIT/go2rtc/pkg/mp4"
	"github.com/pion/rtp"
)

type sample struct {
	at     time.Time
	track  byte
	key    bool
	packet rtp.Packet
}

// Keep complete groups of pictures, including the keyframe immediately
// before the requested start. Discard a broken or oversized GOP as a unit.
type history struct {
	frames []sample
	bytes  int
}

const maxHistory = 128 << 20

func (h *history) push(f sample, pre time.Duration) {
	if len(h.frames) == 0 && !f.key {
		return
	}
	h.frames = append(h.frames, f)
	h.bytes += len(f.packet.Payload)
	for len(h.frames) > 0 {
		next := 1
		for next < len(h.frames) && !h.frames[next].key {
			next++
		}
		if h.bytes <= maxHistory && len(h.frames) <= 65536 && (next == len(h.frames) || f.at.Sub(h.frames[next].at) < pre) {
			break
		}
		for i := range next {
			h.bytes -= len(h.frames[i].packet.Payload)
		}
		clear(h.frames[:next])
		h.frames = h.frames[next:]
	}
}

type archive struct {
	file  *os.File
	mux   mp4.Muxer
	start time.Time
}

func (a *archive) close() error {
	if a.file == nil {
		return nil
	}
	err := a.file.Close()
	*a = archive{}
	return err
}

// Prefer parameter sets on the actual random access frame over stale SDP.
func videoConfig(codec *core.Codec, payload []byte) (*core.Codec, error) {
	for _, inBand := range []bool{true, false} {
		c := codec
		if codec.Name == core.CodecH265 {
			if inBand {
				c = h265.AVCCToCodec(payload)
			}
			v, s, p := h265.GetParameterSet(c.FmtpLine)
			if len(v) > 0 && len(s) > 0 && len(p) > 0 && h265.DecodeSPS(s) != nil {
				return c, nil
			}
		} else {
			if inBand {
				c = h264.AVCCToCodec(payload)
			}
			s, p := h264.GetParameterSet(c.FmtpLine)
			if len(s) > 0 && len(p) > 0 && h264.DecodeSPS(s) != nil {
				return c, nil
			}
		}
	}
	return nil, errors.New("missing video parameter sets")
}

func (a *archive) open(root, name string, stamp time.Time, codecs []*core.Codec, first sample) error {
	if !first.key {
		return errors.New("missing keyframe")
	}
	var mux mp4.Muxer
	for i, c := range codecs {
		if i == int(first.track) {
			var err error
			if c, err = videoConfig(c, first.packet.Payload); err != nil {
				return err
			}
		}
		mux.AddTrack(c)
	}
	header, err := mux.GetInit()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0750); err != nil {
		return err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err = dir.Mkdir(name, 0750); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("archive location is not a directory")
	}
	base := stamp.Local().Format("2006-01-02_15-04-05")
	for n := 0; n < 1000; n++ {
		file := base + ".mp4"
		if n > 0 {
			file = fmt.Sprintf("%s_%02d.mp4", base, n)
		}
		path := filepath.Join(name, file)
		f, e := dir.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		if _, e = f.Write(header); e != nil {
			return errors.Join(e, f.Close(), dir.Remove(path))
		}
		*a = archive{file: f, mux: mux, start: first.at}
		return nil
	}
	return errors.New("archive filename collision")
}

func (a *archive) write(f sample) error {
	_, err := a.file.Write(a.mux.GetPayload(f.track, &f.packet))
	return err
}
