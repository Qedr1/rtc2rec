package mp4

import (
	"encoding/hex"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/flac"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/AlexxIT/go2rtc/pkg/iso"
	"github.com/pion/rtp"
)

type Muxer struct {
	index  uint32
	dts    []uint64
	pts    []uint32
	codecs []*core.Codec
	header iso.Movie
}

func (m *Muxer) AddTrack(codec *core.Codec) {
	m.dts = append(m.dts, 0)
	m.pts = append(m.pts, 0)
	m.codecs = append(m.codecs, codec)
}

func (m *Muxer) GetInit() ([]byte, error) {
	mv := iso.NewMovie(1024)
	mv.WriteFileType()

	mv.StartAtom(iso.Moov)
	mv.WriteMovieHeader()

	for i, codec := range m.codecs {
		switch codec.Name {
		case core.CodecH264:
			sps, pps := h264.GetParameterSet(codec.FmtpLine)
			// some dummy SPS and PPS not a problem for MP4, but problem for HLS :(
			if len(sps) == 0 {
				sps = []byte{0x67, 0x42, 0x00, 0x0a, 0xf8, 0x41, 0xa2}
			}
			if len(pps) == 0 {
				pps = []byte{0x68, 0xce, 0x38, 0x80}
			}

			var width, height uint16
			if s := h264.DecodeSPS(sps); s != nil {
				width, height = s.Size()
			}

			// Fall back when the SPS is missing or its dimensions are invalid.
			if width == 0 || height == 0 {
				width, height = 1920, 1080
			}

			mv.WriteVideoTrack(
				uint32(i+1), codec.Name, codec.ClockRate, width, height, h264.EncodeConfig(sps, pps),
			)

		case core.CodecH265:
			vps, sps, pps := h265.GetParameterSet(codec.FmtpLine)
			// some dummy SPS and PPS not a problem
			if len(vps) == 0 {
				vps = []byte{0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x01, 0x40, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x99, 0xac, 0x09}
			}
			if len(sps) == 0 {
				sps = []byte{0x42, 0x01, 0x01, 0x01, 0x40, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x99, 0xa0, 0x01, 0x40, 0x20, 0x05, 0xa1, 0xfe, 0x5a, 0xee, 0x46, 0xc1, 0xae, 0x55, 0x04}
			}
			if len(pps) == 0 {
				pps = []byte{0x44, 0x01, 0xc0, 0x73, 0xc0, 0x4c, 0x90}
			}

			var width, height uint16
			if s := h265.DecodeSPS(sps); s != nil {
				width, height = s.Size()
			}

			// Fall back when the SPS is missing or its dimensions are invalid.
			if width == 0 || height == 0 {
				width, height = 1920, 1080
			}

			mv.WriteVideoTrack(
				uint32(i+1), codec.Name, codec.ClockRate, width, height, h265.EncodeConfig(vps, sps, pps),
			)

		case core.CodecAAC:
			s := core.Between(codec.FmtpLine, "config=", ";")
			b, err := hex.DecodeString(s)
			if err != nil {
				return nil, err
			}

			mv.WriteAudioTrack(
				uint32(i+1), codec.Name, codec.ClockRate, uint16(codec.Channels), b,
			)

		case core.CodecOpus, core.CodecMP3, core.CodecPCMA, core.CodecPCMU, core.CodecFLAC:
			mv.WriteAudioTrack(
				uint32(i+1), codec.Name, codec.ClockRate, uint16(codec.Channels), nil,
			)
		}
	}

	mv.StartAtom(iso.MoovMvex)
	for i := range m.codecs {
		mv.WriteTrackExtend(uint32(i + 1))
	}
	mv.EndAtom() // MVEX

	mv.EndAtom() // MOOV

	return mv.Bytes(), nil
}

func (m *Muxer) Reset() {
	m.index = 0
	for i := range m.dts {
		m.dts[i] = 0
		m.pts[i] = 0
	}
}

// Sample owns a copy of the encoded payload with space for its fragment header.
type Sample struct {
	timestamp uint32
	cts       uint32
	buf       []byte
}

func NewSample(packet *rtp.Packet) Sample {
	// The MPEG-TS demuxer passes the composition offset in ExtensionProfile.
	cts := uint32(packet.ExtensionProfile)
	n := iso.FragmentHeaderSize(cts)
	buf := make([]byte, n+len(packet.Payload))
	copy(buf[n:], packet.Payload)
	return Sample{timestamp: packet.Timestamp, cts: cts, buf: buf}
}

func (s Sample) Payload() []byte {
	return s.buf[iso.FragmentHeaderSize(s.cts):]
}

func (m *Muxer) GetPayload(trackID byte, packet *rtp.Packet) []byte {
	return m.MuxSample(trackID, NewSample(packet))
}

// MuxSample returns the sample's own buffer. Finish writing it before
// muxing the same sample again, which replaces its header for the new clip.
func (m *Muxer) MuxSample(trackID byte, s Sample) []byte {
	codec := m.codecs[trackID]
	payload := s.Payload()

	m.index++

	delta := s.timestamp - m.pts[trackID]
	m.pts[trackID] = s.timestamp

	var duration uint32
	var flags uint32 // flags important for Apple Finder video preview

	switch codec.Name {
	case core.CodecH264:
		if h264.IsKeyframe(payload) {
			flags = iso.SampleVideoIFrame
		} else {
			flags = iso.SampleVideoNonIFrame
		}
	case core.CodecH265:
		if h265.IsKeyframe(payload) {
			flags = iso.SampleVideoIFrame
		} else {
			flags = iso.SampleVideoNonIFrame
		}
	case core.CodecAAC:
		duration = 1024         // important for Apple Finder and QuickTime
		flags = iso.SampleAudio // not important?
	case core.CodecFLAC:
		duration = flac.FrameSamples(payload)
		flags = iso.SampleAudio
	default:
		flags = iso.SampleAudio // important for FLAC on Android Telegram
	}

	// Minimum duration important for MSE in Apple Safari.
	if duration == 0 {
		duration = delta
		if duration == 0 || duration > codec.ClockRate {
			duration = codec.ClockRate/1000 + 1
			m.pts[trackID] += duration
		}
	}

	m.header.PutFragmentHeader(s.buf, m.index, uint32(trackID+1), duration, flags, m.dts[trackID], s.cts)
	m.dts[trackID] += uint64(duration)
	return s.buf
}
