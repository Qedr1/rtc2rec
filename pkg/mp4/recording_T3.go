package mp4

import (
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/iso"
)

// Recording reads the one-sample fragments produced by Muxer.GetPayload.
// ReadAt allows independent readers for simultaneous MSE and RTC negotiation.
type Recording struct {
	source io.ReaderAt
	Init   []byte
	Medias []*core.Media
	Demuxer
}

var errRecording = errors.New("invalid fragmented recording")

func readBox(r io.ReaderAt, pos int64, kind string) ([]byte, error) {
	var header [8]byte
	if _, err := r.ReadAt(header[:], pos); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n < 8 || n > 1<<20 || string(header[4:]) != kind {
		return nil, errRecording
	}
	b := make([]byte, n)
	copy(b, header[:])
	_, err := r.ReadAt(b[8:], pos+8)
	return b, err
}

func OpenRecording(r io.ReaderAt) (*Recording, error) {
	head, err := readBox(r, 0, iso.Ftyp)
	if err != nil {
		return nil, err
	}
	moov, err := readBox(r, int64(len(head)), iso.Moov)
	if err != nil {
		return nil, err
	}
	rec := &Recording{source: r, Init: append(head, moov...)}
	rec.Medias = rec.Probe(rec.Init)
	if len(rec.Medias) == 0 || rec.Medias[0].Kind != core.KindVideo {
		return nil, errRecording
	}
	return rec, nil
}

type Fragment struct {
	Track, Timestamp uint32
	Time, Duration   time.Duration
	Key              bool
	Next             int64
	header           []byte
}

// Fragment reads only metadata, so building a playlist never loads video frames.
func (r *Recording) Fragment(pos int64) (Fragment, error) {
	b, err := readBox(r.source, pos, iso.Moof)
	if err != nil {
		return Fragment{}, err
	}
	atoms, err := iso.DecodeAtoms(b)
	if err != nil {
		return Fragment{}, err
	}
	var h *iso.AtomTfhd
	var d *iso.AtomTfdt
	for _, a := range atoms {
		switch a := a.(type) {
		case *iso.AtomTfhd:
			h = a
		case *iso.AtomTfdt:
			d = a
		}
	}
	if h == nil || d == nil || h.SampleSize == 0 || h.SampleSize > 128<<20 || h.SampleDuration == 0 {
		return Fragment{}, errRecording
	}
	c := r.codecs[h.TrackID]
	if c == nil || c.ClockRate == 0 || d.DecodeTime > 1<<48 {
		return Fragment{}, errRecording
	}
	var data [8]byte
	if _, err = r.source.ReadAt(data[:], pos+int64(len(b))); err != nil {
		return Fragment{}, err
	}
	if string(data[4:]) != iso.Mdat || binary.BigEndian.Uint32(data[:]) != 8+h.SampleSize {
		return Fragment{}, errRecording
	}
	rate := uint64(c.ClockRate)
	return Fragment{
		Track:     h.TrackID,
		Timestamp: uint32(d.DecodeTime),
		Time:      time.Duration(d.DecodeTime/rate)*time.Second + time.Duration(d.DecodeTime%rate)*time.Second/time.Duration(rate),
		Duration:  time.Duration(h.SampleDuration) * time.Second / time.Duration(rate),
		Key:       !c.IsAudio() && h.SampleFlags == iso.SampleVideoIFrame,
		Next:      pos + int64(len(b)) + 8 + int64(h.SampleSize),
		header:    append(b, data[:]...),
	}, nil
}

func (r *Recording) ReadFragment(pos int64) (Fragment, []byte, error) {
	f, err := r.Fragment(pos)
	if err != nil {
		return f, nil, err
	}
	data := make([]byte, f.Next-pos)
	n := copy(data, f.header)
	_, err = r.source.ReadAt(data[n:], pos+int64(n))
	return f, data, err
}

func (f Fragment) Payload(data []byte) []byte { return data[len(f.header):] }
