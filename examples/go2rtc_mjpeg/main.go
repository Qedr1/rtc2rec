package main

import (
	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/internal/api/ws"
	"github.com/Qedr1/rtc2rec/internal/app"
	"github.com/Qedr1/rtc2rec/internal/ffmpeg"
	"github.com/Qedr1/rtc2rec/internal/mjpeg"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/internal/v4l2"
	"github.com/Qedr1/rtc2rec/pkg/shell"
)

func main() {
	app.Init()
	streams.Init()

	api.Init()
	ws.Init()

	ffmpeg.Init()
	mjpeg.Init()
	v4l2.Init()

	shell.WaitForSignal()
}
