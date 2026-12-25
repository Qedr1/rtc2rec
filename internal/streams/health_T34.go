package streams

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/Qedr1/rtc2rec/internal/api"
	"github.com/Qedr1/rtc2rec/pkg/core"
)

const healthTimeout = core.ProbeTimeout * 3

func apiHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	streams := healthStreams()
	healthy := true
	for _, online := range streams {
		if online == nil || !*online {
			healthy = false
			break
		}
	}

	status := http.StatusOK
	result := map[string]any{
		"status":  "ok",
		"streams": streams,
	}
	if !healthy {
		status = http.StatusServiceUnavailable
		result["status"] = "error"
		result["error"] = "camera connection check failed"
	}

	if r.Method == http.MethodHead {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", api.MimeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

func healthStreams() map[string]*bool {
	all := snapshot()
	status := make(map[string]*bool, len(all))
	for name, stream := range all {
		status[name] = stream.videoOnline()
	}

	deadline := time.Now().Add(healthTimeout)
	for time.Now().Before(deadline) {
		pending := false
		for name, stream := range all {
			if status[name] == nil {
				status[name] = stream.videoOnline()
				pending = pending || status[name] == nil
			}
		}
		if !pending {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return status
}
