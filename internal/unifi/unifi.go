package unifi

import (
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/core"
	"github.com/Qedr1/rtc2rec/pkg/unifi"
)

func Init() {
	streams.HandleFunc("unifi", func(source string) (core.Producer, error) {
		return unifi.Dial(source)
	})
}
