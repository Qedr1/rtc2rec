package multitrans

import (
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/multitrans"
)

func Init() {
	streams.HandleFunc("multitrans", multitrans.Dial)
}
