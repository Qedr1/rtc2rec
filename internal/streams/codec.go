package streams

import (
	"github.com/Qedr1/rtc2rec/pkg/core"
	"github.com/Qedr1/rtc2rec/pkg/ffmpeg"
)

func init() {
	// Use FFprobe-compatible metadata for all connection diagnostics, even
	// when the FFmpeg module is disabled. Install it before the API starts.
	core.CodecJSON = ffmpeg.MarshalCodec
}
