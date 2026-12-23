package main

import (
	"slices"

	"github.com/Qedr1/rtc2rec/internal/alsa"
	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/internal/api/ws"
	"github.com/Qedr1/rtc2rec/internal/app"
	"github.com/Qedr1/rtc2rec/internal/bubble"
	"github.com/Qedr1/rtc2rec/internal/debug"
	"github.com/Qedr1/rtc2rec/internal/doorbird"
	"github.com/Qedr1/rtc2rec/internal/dvrip"
	"github.com/Qedr1/rtc2rec/internal/echo"
	"github.com/Qedr1/rtc2rec/internal/eseecloud"
	"github.com/Qedr1/rtc2rec/internal/exec"
	"github.com/Qedr1/rtc2rec/internal/expr"
	"github.com/Qedr1/rtc2rec/internal/ffmpeg"
	"github.com/Qedr1/rtc2rec/internal/flussonic"
	"github.com/Qedr1/rtc2rec/internal/gopro"
	"github.com/Qedr1/rtc2rec/internal/hass"
	"github.com/Qedr1/rtc2rec/internal/hls"
	"github.com/Qedr1/rtc2rec/internal/homekit"
	"github.com/Qedr1/rtc2rec/internal/http"
	"github.com/Qedr1/rtc2rec/internal/isapi"
	"github.com/Qedr1/rtc2rec/internal/ivideon"
	"github.com/Qedr1/rtc2rec/internal/kasa"
	"github.com/Qedr1/rtc2rec/internal/mjpeg"
	"github.com/Qedr1/rtc2rec/internal/mp4"
	"github.com/Qedr1/rtc2rec/internal/mpeg"
	"github.com/Qedr1/rtc2rec/internal/multitrans"
	"github.com/Qedr1/rtc2rec/internal/nest"
	"github.com/Qedr1/rtc2rec/internal/ngrok"
	"github.com/Qedr1/rtc2rec/internal/onvif"
	"github.com/Qedr1/rtc2rec/internal/record"
	"github.com/Qedr1/rtc2rec/internal/ring"
	"github.com/Qedr1/rtc2rec/internal/roborock"
	"github.com/Qedr1/rtc2rec/internal/rtmp"
	"github.com/Qedr1/rtc2rec/internal/rtsp"
	"github.com/Qedr1/rtc2rec/internal/srtp"
	"github.com/Qedr1/rtc2rec/internal/streams"
	"github.com/Qedr1/rtc2rec/internal/tapo"
	"github.com/Qedr1/rtc2rec/internal/tuya"
	"github.com/Qedr1/rtc2rec/internal/unifi"
	"github.com/Qedr1/rtc2rec/internal/v4l2"
	"github.com/Qedr1/rtc2rec/internal/webrtc"
	"github.com/Qedr1/rtc2rec/internal/webtorrent"
	"github.com/Qedr1/rtc2rec/internal/wyoming"
	"github.com/Qedr1/rtc2rec/internal/wyze"
	"github.com/Qedr1/rtc2rec/internal/xiaomi"
	"github.com/Qedr1/rtc2rec/internal/yandex"
	"github.com/Qedr1/rtc2rec/pkg/shell"
)

func main() {
	// version will be set later from -buildvcs info, this used only as fallback
	app.Version = "1.11.0"

	type module struct {
		name string
		init func()
	}

	modules := []module{
		{"", app.Init},    // init config and logs
		{"api", api.Init}, // init API before all others
		{"ws", ws.Init},   // init WS API endpoint
		{"", streams.Init},
		// Main sources and servers
		{"http", http.Init},     // rtsp source, HTTP server
		{"rtsp", rtsp.Init},     // rtsp source, RTSP server
		{"webrtc", webrtc.Init}, // webrtc source, WebRTC server
		// Main API
		{"mp4", mp4.Init},     // MP4 API
		{"hls", hls.Init},     // HLS API
		{"mjpeg", mjpeg.Init}, // MJPEG API
		// Other sources and servers
		{"hass", hass.Init},             // hass source, Hass API server
		{"homekit", homekit.Init},       // homekit source, HomeKit server
		{"onvif", onvif.Init},           // onvif source, ONVIF API server
		{"rtmp", rtmp.Init},             // rtmp source, RTMP server
		{"webtorrent", webtorrent.Init}, // webtorrent source, WebTorrent module
		{"wyoming", wyoming.Init},
		// Exec and script sources
		{"echo", echo.Init},
		{"exec", exec.Init},
		{"expr", expr.Init},
		{"ffmpeg", ffmpeg.Init},
		// Hardware sources
		{"alsa", alsa.Init},
		{"v4l2", v4l2.Init},
		// Other sources
		{"bubble", bubble.Init},
		{"doorbird", doorbird.Init},
		{"dvrip", dvrip.Init},
		{"eseecloud", eseecloud.Init},
		{"flussonic", flussonic.Init},
		{"gopro", gopro.Init},
		{"isapi", isapi.Init},
		{"ivideon", ivideon.Init},
		{"kasa", kasa.Init},
		{"mpeg", mpeg.Init},
		{"multitrans", multitrans.Init},
		{"nest", nest.Init},
		{"ring", ring.Init},
		{"roborock", roborock.Init},
		{"tapo", tapo.Init},
		{"tuya", tuya.Init},
		{"unifi", unifi.Init},
		{"wyze", wyze.Init},
		{"xiaomi", xiaomi.Init},
		{"yandex", yandex.Init},
		// Helper modules
		{"debug", debug.Init},
		{"ngrok", ngrok.Init},
		{"srtp", srtp.Init},
		// Start
		{"record", record.Init},
		{"", streams.Start},
	}

	for _, m := range modules {
		if app.Modules == nil || m.name == "" || slices.Contains(app.Modules, m.name) {
			m.init()
		}
	}

	shell.WaitForSignal()
	app.Shutdown()
}
