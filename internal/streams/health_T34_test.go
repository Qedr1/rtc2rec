package streams

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIHealthWithoutStreams(t *testing.T) {
	resetTestStreams(t)

	w := httptest.NewRecorder()
	apiHealth(w, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var result struct {
		Status  string         `json:"status"`
		Streams map[string]any `json:"streams"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != "ok" || len(result.Streams) != 0 {
		t.Fatalf("health = %#v, want ok with no streams", result)
	}
}

func TestAPIHealthMethod(t *testing.T) {
	resetTestStreams(t)
	w := httptest.NewRecorder()
	apiHealth(w, httptest.NewRequest(http.MethodPost, "/api/health", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}
