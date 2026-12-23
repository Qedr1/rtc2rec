package probe

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"

	"github.com/AlexxIT/go2rtc/pkg/core"
)

type Probe struct {
	core.Connection
	mu    sync.Mutex
	ready chan struct{}
}

// NewVideo signals the first nonempty video packet, not just track negotiation.
func NewVideo() (*Probe, <-chan struct{}) {
	p := Create("video probe", url.Values{"video": {""}})
	p.ready = make(chan struct{})
	return p, p.ready
}

func Create(name string, query url.Values) *Probe {
	medias := core.ParseQuery(query)

	for _, value := range query["microphone"] {
		media := &core.Media{Kind: core.KindAudio, Direction: core.DirectionRecvonly}

		for _, name := range strings.Split(value, ",") {
			name = strings.ToUpper(name)
			switch name {
			case "", "COPY":
				name = core.CodecAny
			}
			media.Codecs = append(media.Codecs, &core.Codec{Name: name})
		}

		medias = append(medias, media)
	}

	return &Probe{
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: name,
			Medias:     medias,
		},
	}
}

func (p *Probe) AddTrack(media *core.Media, codec *core.Codec, track *core.Receiver) error {
	sender := core.NewSender(media, track.Codec)
	sender.Handler = func(pkt *core.Packet) {
		p.mu.Lock()
		p.Send += len(pkt.Payload)
		if p.ready != nil && p.Send > 0 {
			close(p.ready)
			p.ready = nil
		}
		p.mu.Unlock()
	}
	sender.HandleRTP(track)
	p.Senders = append(p.Senders, sender)
	return nil
}

func (p *Probe) Start() error {
	return nil
}

func (p *Probe) MarshalJSON() ([]byte, error) {
	p.mu.Lock()
	snapshot := p.Connection
	p.mu.Unlock()
	return json.Marshal(snapshot)
}
