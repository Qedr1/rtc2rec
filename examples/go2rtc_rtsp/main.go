package main

import (
	"github.com/Qedr1/rtc2rec/internal/app"
	"github.com/Qedr1/rtc2rec/internal/rtsp"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/shell"
)

func main() {
	app.Init()
	streams.Init()

	rtsp.Init()

	shell.WaitForSignal()
}
