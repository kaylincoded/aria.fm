package wshub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"aria.fm/internal/apicred"
)

const (
	testHost = "127.0.0.1:34115"
	testCred = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// newTestHub is a hub that admits exactly testCred, the way aria-server wires
// it.
func newTestHub() *Hub {
	return New(func(r *http.Request) bool { return apicred.Valid(r, testCred) }, testHost)
}

// A cross-origin browser request to /ws must be rejected with 403 before any
// WebSocket upgrade happens — a malicious page must not be able to open the
// event stream and read playback/session state.
func TestServeHTTPRejectsCrossOrigin(t *testing.T) {
	h := newTestHub()
	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/ws", nil)
	r.Header.Set("Origin", "http://evil.example")
	// Even with the right credential: the origin check comes first.
	r.Header.Set("Sec-WebSocket-Protocol", apicred.Protocol+", "+apicred.ProtocolPrefix+testCred)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin /ws: status = %d, want %d", w.Code, http.StatusForbidden)
	}
	if got := w.Header().Get("Upgrade"); got != "" {
		t.Errorf("cross-origin /ws should not attempt upgrade, got Upgrade=%q", got)
	}
}

// The event stream needs the same credential as /api (aria.fm-hl3n.6): a
// local process with no Origin used to be let straight through.
func TestServeHTTPRequiresCredential(t *testing.T) {
	h := newTestHub()
	srv := httptest.NewServer(h)
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	dial := func(protocols ...string) (*websocket.Conn, *http.Response, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: protocols})
	}

	for name, protos := range map[string][]string{
		"no credential":    {apicred.Protocol},
		"wrong credential": {apicred.Protocol, apicred.ProtocolPrefix + strings.Repeat("0", 64)},
		"nothing at all":   nil,
	} {
		t.Run(name, func(t *testing.T) {
			conn, resp, err := dial(protos...)
			if err == nil {
				conn.Close(websocket.StatusNormalClosure, "")
				t.Fatal("connected without a valid credential")
			}
			if resp == nil || resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("want 401, got %v (err %v)", resp, err)
			}
		})
	}

	t.Run("valid credential, never echoed", func(t *testing.T) {
		conn, _, err := dial(apicred.Protocol, apicred.ProtocolPrefix+testCred)
		if err != nil {
			t.Fatalf("dial with credential: %v", err)
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		if got := conn.Subprotocol(); got != apicred.Protocol {
			t.Fatalf("selected subprotocol %q, want %q (the credential must not be echoed)", got, apicred.Protocol)
		}
	})
}

// A hub built without a credential check admits nobody.
func TestNilAuthorizeFailsClosed(t *testing.T) {
	h := New(nil, testHost)
	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/ws", nil)
	r.Header.Set("Sec-WebSocket-Protocol", apicred.Protocol+", "+apicred.ProtocolPrefix+testCred)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("nil authorize: status = %d, want 401", w.Code)
	}
}
