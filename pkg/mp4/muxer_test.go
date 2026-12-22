package mp4

import (
	"bytes"
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/flac"
	"github.com/AlexxIT/go2rtc/pkg/iso"
	"github.com/pion/rtp"
)

func TestMuxBufferedSample(t *testing.T) {
	for _, cts := range []uint16{0, 1, 65535} {
		p := &rtp.Packet{Payload: bytes.Repeat([]byte{0x42}, 4096)}
		p.Timestamp, p.ExtensionProfile = 1024, cts
		want := bytes.Clone(p.Payload)
		s := NewSample(p)
		clear(p.Payload)
		p.ExtensionProfile = 0

		var m Muxer
		m.AddTrack(&core.Codec{Name: core.CodecAAC, ClockRate: 48000})
		// A buffered sample may be replayed at a different position in a new clip.
		for _, seq := range []uint32{1, 2, 1} {
			if seq == 1 {
				m.Reset()
			}
			ref := iso.NewMovie(0)
			ref.WriteMovieFragment(seq, 1, 1024, uint32(len(want)), iso.SampleAudio, uint64(seq-1)*1024, uint32(cts))
			ref.WriteData(want)
			got := m.MuxSample(0, s)
			if !bytes.Equal(got, ref.Bytes()) || !bytes.Equal(s.Payload(), want) {
				t.Fatalf("changed fragment or payload: cts=%d seq=%d", cts, seq)
			}
			if &got[len(got)-len(want)] != &s.Payload()[0] {
				t.Fatal("muxing copied the buffered payload")
			}
		}
	}
}

func TestMuxerFLACDuration(t *testing.T) {
	const rate = 8000
	var m Muxer
	m.AddTrack(&core.Codec{Name: core.CodecFLAC, ClockRate: rate, Channels: 1})

	var want uint64
	h := flac.Encoder(core.CodecPCMA, rate, 1, func(p *rtp.Packet) {
		m.GetPayload(0, p)
		if got := m.dts[0]; got != want {
			t.Fatalf("DTS: got %d, want %d", got, want)
		}
		if got := m.pts[0]; got != p.Timestamp {
			t.Fatalf("PTS: got %d, want %d", got, p.Timestamp)
		}
	})
	for _, n := range []int{160, 32768, 8001, 8000, 1} {
		p := &rtp.Packet{Payload: make([]byte, n)}
		p.Timestamp = uint32(want)
		want += uint64(n)
		h(p)
	}

	// An unrecognized frame still uses the original timestamp fallback.
	p := &rtp.Packet{Payload: []byte{0}}
	p.Timestamp = m.pts[0] + rate + 1
	m.GetPayload(0, p)
	want += rate/1000 + 1
	if got := m.dts[0]; got != want {
		t.Fatalf("fallback DTS: got %d, want %d", got, want)
	}
}

func TestMuxerFLACStereoDuration(t *testing.T) {
	const rate = 96000
	var m Muxer
	m.AddTrack(&core.Codec{Name: core.CodecFLAC, ClockRate: rate, Channels: 2})

	var want uint64
	h := flac.Encoder(core.CodecPCML, rate, 2, func(p *rtp.Packet) {
		m.GetPayload(0, p)
		if got := m.dts[0]; got != want {
			t.Fatalf("DTS: got %d, want %d", got, want)
		}
	})
	for _, n := range []int{1920, 1921, 960, 32768} {
		p := &rtp.Packet{Payload: make([]byte, n*4)}
		p.Timestamp = uint32(want)
		want += uint64(n)
		h(p)
	}
}
