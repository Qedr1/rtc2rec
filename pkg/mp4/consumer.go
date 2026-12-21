package mp4

import (
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/AlexxIT/go2rtc/pkg/aac"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/AlexxIT/go2rtc/pkg/transcode"
	"github.com/pion/rtp"
)

type Consumer struct {
	core.Connection
	wr     *core.WriteBuffer
	muxer  *Muxer
	mu     sync.Mutex
	start  bool
	sample func(byte, *rtp.Packet, bool)

	Rotate int `json:"-"`
	ScaleX int `json:"-"`
	ScaleY int `json:"-"`
}

func NewConsumer(medias []*core.Media) *Consumer {
	if medias == nil {
		// default local medias
		medias = []*core.Media{
			{
				Kind:      core.KindVideo,
				Direction: core.DirectionSendonly,
				Codecs: []*core.Codec{
					{Name: core.CodecH264},
					{Name: core.CodecH265},
				},
			},
			{
				Kind:      core.KindAudio,
				Direction: core.DirectionSendonly,
				Codecs: []*core.Codec{
					{Name: core.CodecAAC},
				},
			},
		}
	}

	// AAC and FLAC without a sample rate describe output capabilities.
	// Allow native encoding when no compatible source codec can be copied.
	for _, media := range medias {
		if media.Kind != core.KindAudio {
			continue
		}
		for _, codec := range media.Codecs {
			if (codec.Name == core.CodecFLAC || codec.Name == core.CodecAAC) && codec.ClockRate == 0 {
				media.AllowTranscode = true
				break
			}
		}
	}

	wr := core.NewWriteBuffer(nil)
	return &Consumer{
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: "mp4",
			Medias:     medias,
			Transport:  wr,
		},
		muxer: &Muxer{},
		wr:    wr,
	}
}

// NewSampleConsumer exposes the same depacketized access units as MP4
// streaming, before a recording decides which file owns each sample.
// The callback must copy any payload it keeps after returning.
func NewSampleConsumer(fn func(byte, *rtp.Packet, bool)) *Consumer {
	c := NewConsumer(ParseQuery(map[string][]string{"mp4": {"all"}}))
	c.FormatName = "record"
	c.sample = fn
	return c
}

func (c *Consumer) AddTrack(media *core.Media, dst *core.Codec, track *core.Receiver) error {
	trackID := byte(len(c.Senders))

	codec := track.Codec.Clone()
	handler := core.NewSender(media, codec)

	handler.Handler = func(packet *rtp.Packet) {
		key := false
		switch track.Codec.Name {
		case core.CodecH264:
			key = h264.IsKeyframe(packet.Payload)
		case core.CodecH265:
			key = h265.IsKeyframe(packet.Payload)
		}
		if c.sample != nil {
			c.sample(trackID, packet, key)
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if !c.start && !key {
			return
		}
		c.start = true
		if n, err := c.wr.Write(c.muxer.GetPayload(trackID, packet)); err == nil {
			c.Send += n
		}
	}
	switch track.Codec.Name {
	case core.CodecH264:
		if track.Codec.IsRTP() {
			handler.Handler = h264.RTPDepay(track.Codec, handler.Handler)
		} else {
			handler.Handler = h264.RepairAVCC(track.Codec, handler.Handler)
		}
	case core.CodecH265:
		if track.Codec.IsRTP() {
			handler.Handler = h265.RTPDepay(track.Codec, handler.Handler)
		} else {
			handler.Handler = h265.RepairAVCC(track.Codec, handler.Handler)
		}
	default:
		src := track.Codec
		if dst == nil || dst.Name == core.CodecAny || dst.Name == core.CodecAll {
			dst = src
		}

		// MP4 uses FLAC to carry PCM, G.711 and G.722 audio.
		// Preserve the source sample rate and channel count.
		switch dst.Name {
		case core.CodecG722, core.CodecPCM, core.CodecPCML, core.CodecPCMA, core.CodecPCMU:
			dst = &core.Codec{Name: core.CodecFLAC}
		}

		// Copy supported audio codecs without reencoding. AAC needs raw
		// access units in MP4, so remove RTP packetization if necessary.
		if transcode.CanCopy(dst, src) {
			switch src.Name {
			case core.CodecAAC:
				if src.IsRTP() {
					handler.Handler = aac.RTPDepay(src, handler.Handler)
				}
			case core.CodecOpus, core.CodecMP3: // no changes
			default:
				handler.Handler = nil
			}
			break
		}

		// Resolve the requested output to a concrete AAC or FLAC format.
		out := transcode.OutputCodec(dst, src)
		if out == nil {
			return errors.New("mp4: unsupported audio conversion")
		}

		// Update the cloned codec in place: the sender already references it,
		// and the muxer must describe the encoded audio, not the input.
		*codec = *out
		// MP4 stores raw AAC access units, never RTP AU headers.
		if codec.Name == core.CodecAAC {
			codec.PayloadType = core.PayloadTypeRAW
		}
		handler.Handler = transcode.Handler(codec, src, handler.Handler)
	}

	if handler.Handler == nil {
		s := "mp4: unsupported codec: " + track.Codec.String()
		println(s)
		return errors.New(s)
	}

	c.mu.Lock()
	c.muxer.AddTrack(codec)
	c.mu.Unlock()

	handler.HandleRTP(track)
	c.Senders = append(c.Senders, handler)

	return nil
}

func (c *Consumer) WriteTo(wr io.Writer) (int64, error) {
	c.mu.Lock()
	if len(c.Senders) == 1 && c.Senders[0].Codec.IsAudio() {
		c.start = true
	}

	init, err := c.muxer.GetInit()
	c.mu.Unlock()
	if err != nil {
		return 0, err
	}

	if c.Rotate != 0 {
		PatchVideoRotate(init, c.Rotate)
	}
	if c.ScaleX != 0 && c.ScaleY != 0 {
		PatchVideoScale(init, c.ScaleX, c.ScaleY)
	}

	if _, err = wr.Write(init); err != nil {
		return 0, err
	}

	return c.wr.WriteTo(wr)
}

func (c *Consumer) MarshalJSON() ([]byte, error) {
	c.mu.Lock()
	snapshot := c.Connection
	c.mu.Unlock()
	return json.Marshal(snapshot)
}
