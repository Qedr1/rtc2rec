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
		user, pass string
		setAuth    bool
		status     int
	}{
		{"lan without auth", "192.168.1.10:5000", "", "", false, http.StatusUnauthorized},
		{"lan wrong password", "192.168.1.10:5000", "admin", "wrong", true, http.StatusUnauthorized},
		{"lan password prefix", "192.168.1.10:5000", "admin", "secre", true, http.StatusUnauthorized},
		{"lan wrong user", "192.168.1.10:5000", "root", "secret", true, http.StatusUnauthorized},
		{"lan valid", "192.168.1.10:5000", "admin", "secret", true, http.StatusOK},
		{"loopback without auth", "127.0.0.1:5000", "", "", false, http.StatusUnauthorized},
		{"loopback valid", "127.0.0.1:5000", "admin", "secret", true, http.StatusOK},
	}

	handler := middlewareAuth("admin", "secret", ok)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/streams", nil)
			r.RemoteAddr = tt.remoteAddr
			if tt.setAuth {
				r.SetBasicAuth(tt.user, tt.pass)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestMiddlewareAuthSessionCookie(t *testing.T) {
	called := 0
	handler := middlewareAuth("admin", "secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusNoContent)
	}))

	first := httptest.NewRequest(http.MethodGet, "/stream.html", nil)
	first.SetBasicAuth("admin", "secret")
	first.RemoteAddr = "192.168.1.10:5000"
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, first)
	if firstResponse.Code != http.StatusNoContent {
		t.Fatalf("first status = %d, want %d", firstResponse.Code, http.StatusNoContent)
	}
	cookies := firstResponse.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != authCookieName || cookies[0].Value == "" {
		t.Fatalf("session cookie = %#v", cookies)
	}
	if !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].MaxAge <= 0 {
		t.Fatalf("session cookie attributes = %#v", cookies[0])
	}

	second := httptest.NewRequest(http.MethodGet, "/api/ws?src=a", nil)
	second.AddCookie(cookies[0])
	second.RemoteAddr = "192.168.1.10:5000"
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, second)
	if secondResponse.Code != http.StatusNoContent {
		t.Fatalf("cookie status = %d, want %d", secondResponse.Code, http.StatusNoContent)
	}
	if called != 2 {
		t.Fatalf("handler calls = %d, want 2", called)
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
	if got := SafeRequestURI(r); got != "/api/stream?name=camera&src=%5Bredacted%5D&token=%5Bredacted%5D" {
		t.Fatalf("SafeRequestURI() = %q", got)
	}
}
