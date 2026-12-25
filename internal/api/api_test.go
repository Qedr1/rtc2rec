package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Qedr1/rtc2rec/internal/app"
)

func TestMiddlewareAuth(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	tests := []struct {
		name       string
		remoteAddr string
		localAuth  bool
		user, pass string
		setAuth    bool
		status     int
	}{
		{"lan without auth", "192.168.1.10:5000", false, "", "", false, http.StatusUnauthorized},
		{"lan wrong password", "192.168.1.10:5000", false, "admin", "wrong", true, http.StatusUnauthorized},
		{"lan password prefix", "192.168.1.10:5000", false, "admin", "secre", true, http.StatusUnauthorized},
		{"lan wrong user", "192.168.1.10:5000", false, "root", "secret", true, http.StatusUnauthorized},
		{"lan valid", "192.168.1.10:5000", false, "admin", "secret", true, http.StatusOK},
		{"loopback skips auth", "127.0.0.1:5000", false, "", "", false, http.StatusOK},
		{"loopback with local_auth", "127.0.0.1:5000", true, "", "", false, http.StatusUnauthorized},
		{"loopback with local_auth valid", "127.0.0.1:5000", true, "admin", "secret", true, http.StatusOK},
	}

	handler := middlewareAuth("admin", "secret", false, ok)
	handlerLocal := middlewareAuth("admin", "secret", true, ok)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/streams", nil)
			r.RemoteAddr = tt.remoteAddr
			if tt.setAuth {
				r.SetBasicAuth(tt.user, tt.pass)
			}
			w := httptest.NewRecorder()
			if tt.localAuth {
				handlerLocal.ServeHTTP(w, r)
			} else {
				handler.ServeHTTP(w, r)
			}
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestLogHandlerRequiresAdmin(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			r := httptest.NewRequest(method, "/api/log", nil)
			w := httptest.NewRecorder()
			logHandler(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestLogHandlerAdminAccess(t *testing.T) {
	previous := app.MemoryLog
	app.MemoryLog.Reset()
	t.Cleanup(func() { app.MemoryLog = previous })

	r := httptest.NewRequest(http.MethodHead, "/api/log", nil)
	r = r.WithContext(context.WithValue(r.Context(), adminKey{}, true))
	w := httptest.NewRecorder()
	logHandler(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("HEAD status = %d, want %d", w.Code, http.StatusNoContent)
	}

	r = httptest.NewRequest(http.MethodDelete, "/api/log", nil)
	r = r.WithContext(context.WithValue(r.Context(), adminKey{}, true))
	w = httptest.NewRecorder()
	logHandler(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		remote string
		want   string
	}{
		{"192.0.2.10:4321", "192.0.2.10"},
		{"[2001:db8::10]:4321", "2001:db8::10"},
		{"local", "local"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tt.remote
		if got := clientIP(r); got != tt.want {
			t.Errorf("clientIP(%q) = %q, want %q", tt.remote, got, tt.want)
		}
	}
}

func TestSafeRequestURI(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/stream?src=rtsp%3A%2F%2Fuser%3Asecret%40127.0.0.1&token=secret&name=camera", nil)
	if got := safeRequestURI(r); got != "/api/stream?name=camera&src=%5Bredacted%5D&token=%5Bredacted%5D" {
		t.Fatalf("safeRequestURI() = %q", got)
	}
}
