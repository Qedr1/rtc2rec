package mpeg

import (
	"net/http"

	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/pkg/aac"
	"github.com/Qedr1/rtc2rec/pkg/core"
	"github.com/Qedr1/rtc2rec/pkg/format"
	"github.com/Qedr1/rtc2rec/pkg/h264/annexb"
	"github.com/Qedr1/rtc2rec/pkg/mpeg"
	"github.com/Qedr1/rtc2rec/pkg/mpegts"
	"github.com/Qedr1/rtc2rec/pkg/xnet"
)

func Init() {
	format.Register(annexb.StartCode, func(rd core.PeekReader) (core.Producer, error) {
		return mpeg.Open(rd)
	})
	format.Register("\xff\xf1", func(rd core.PeekReader) (core.Producer, error) {
		return aac.Open(rd)
	})
	format.Register("\xff\xf9", func(rd core.PeekReader) (core.Producer, error) {
		return aac.Open(rd)
	})
	format.Register("\x47", func(rd core.PeekReader) (core.Producer, error) {
		return mpegts.Open(rd)
	})

	api.HandleFunc("api/stream.ts", apiHandle)
	api.HandleFunc("api/stream.aac", apiStreamAAC)
}

func apiHandle(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		outputMpegTS(w, r)
	} else {
		inputMpegTS(w, r)
	}
}

func outputMpegTS(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("src")
	stream := streams.Get(src)
	if stream == nil {
		http.Error(w, api.StreamNotFound, http.StatusNotFound)
		return
	}

	cons := mpegts.NewConsumer()
	cons.WithRequest(r)

	if err := stream.AddConsumer(cons); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Add("Content-Type", "video/mp2t")

	_, _ = cons.WriteTo(w)

	stream.RemoveConsumer(cons)
}

func inputMpegTS(w http.ResponseWriter, r *http.Request) {
	dst := r.URL.Query().Get("dst")
	stream := streams.Get(dst)
	if stream == nil {
		http.Error(w, api.StreamNotFound, http.StatusNotFound)
		return
	}

	body := xnet.NewRequestBody(w, r)
	rd := core.NewTimeoutReaderSize(body, core.ConnDeadline, core.BufferSize)
	client, err := mpegts.Open(rd)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	stream.AddProducer(client)
	defer stream.RemoveProducer(client)

	if err = client.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func apiStreamAAC(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("src")
	stream := streams.Get(src)
	if stream == nil {
		http.Error(w, api.StreamNotFound, http.StatusNotFound)
		return
	}

	cons := aac.NewConsumer()
	cons.WithRequest(r)

	if err := stream.AddConsumer(cons); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Add("Content-Type", "audio/aac")

	_, _ = cons.WriteTo(w)

	stream.RemoveConsumer(cons)
}
