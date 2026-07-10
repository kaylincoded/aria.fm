package wshub

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const testHost = "127.0.0.1:34115"

// A cross-origin browser request to /ws must be rejected with 403 before any
// WebSocket upgrade happens — a malicious page must not be able to open the
// event stream and read playback/session state.
func TestServeHTTPRejectsCrossOrigin(t *testing.T) {
	h := New(testHost)
	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/ws", nil)
	r.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin /ws: status = %d, want %d", w.Code, http.StatusForbidden)
	}
	if got := w.Header().Get("Upgrade"); got != "" {
		t.Errorf("cross-origin /ws should not attempt upgrade, got Upgrade=%q", got)
	}
}
