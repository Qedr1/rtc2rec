package streams

import (
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/probe"
)

// Bound camera I/O across all open pages. No polling continues after they leave.
var videoSlots = make(chan struct{}, 4)

type videoCheck struct {
	started time.Time
	online  *bool
}

// A nil result means queued or checking. Stream aliases share the same check.
func (s *Stream) videoOnline() *bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c := s.check; c != nil && (c.online == nil || time.Since(c.started) < 30*time.Second) {
		return c.online
	}
	select {
	case videoSlots <- struct{}{}:
		c := &videoCheck{started: time.Now()}
		s.check = c
		go func() {
			defer func() { <-videoSlots }()
			online := s.checkVideo()
			s.mu.Lock()
			// A source replacement detaches the old check, including late results.
			c.online = &online
			s.mu.Unlock()
		}()
	default:
	}
	return nil
}

func (s *Stream) checkVideo() bool {
	cons, ready := probe.NewVideo()
	if err := s.AddConsumer(cons); err != nil {
		return false
	}
	defer s.RemoveConsumer(cons)
	select {
	case <-ready:
		return true
	case <-time.After(core.ProbeTimeout):
		return false
	}
}
