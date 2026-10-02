package wshub

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"aria.fm/internal/apicred"
)

// The hub is the production app.Emitter: every playback, session and queue
// event the frontend sees passes through Broadcast. It sat at 0% with one
// recorder-based origin test, so the entire fan-out — including the frame
// drop below — was unexercised (aria.fm-37w3).
//
// These drive a real socket against an httptest server rather than calling
// the hub's methods directly, because "does a connected client receive this"
// is the question, and only a client can answer it.

func dialHub(t *testing.T, h *Hub) (*websocket.Conn, func()) {
	t.Helper()
	srv := httptest.NewServer(h)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		Subprotocols: []string{apicred.Protocol, apicred.ProtocolPrefix + testCred},
	})
	if err != nil {
		srv.Close()
		t.Fatalf("dial: %v", err)
	}
	return conn, func() {
		conn.Close(websocket.StatusNormalClosure, "")
		srv.Close()
	}
}

func readFrame(t *testing.T, c *websocket.Conn) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var f frame
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("unmarshal %q: %v", data, err)
	}
	return f
}

// hubFor builds a hub that accepts the httptest server's own origin. The
// origin guard is tested elsewhere; here it must not get in the way.
func hubFor(t *testing.T) *Hub {
	t.Helper()
	h := newTestHub()
	h.allowedOrigins = []string{"*"}
	return h
}

func TestBroadcastReachesAConnectedClient(t *testing.T) {
	h := hubFor(t)
	conn, done := dialHub(t, h)
	defer done()

	// Give ServeHTTP a moment to register the client.
	waitForClients(t, h, 1)

	h.Broadcast("playback:state", map[string]any{"is_playing": true})

	f := readFrame(t, conn)
	if f.Event != "playback:state" {
		t.Fatalf("event = %q, want playback:state", f.Event)
	}
}

// Emit is what app.Emitter calls; it must be the same path as Broadcast, not
// a second one that could drift.
func TestEmitIsBroadcast(t *testing.T) {
	h := hubFor(t)
	conn, done := dialHub(t, h)
	defer done()
	waitForClients(t, h, 1)

	h.Emit("session:state", map[string]any{"state": "connected"})
	if f := readFrame(t, conn); f.Event != "session:state" {
		t.Fatalf("event = %q, want session:state", f.Event)
	}
}

// Two clients both receive; a hub that delivered to only the first would look
// fine to any single-client test.
func TestBroadcastReachesEveryClient(t *testing.T) {
	h := hubFor(t)
	c1, done1 := dialHub(t, h)
	defer done1()
	c2, done2 := dialHub(t, h)
	defer done2()
	waitForClients(t, h, 2)

	h.Broadcast("queue:state", map[string]any{"queued": 3})

	for i, c := range []*websocket.Conn{c1, c2} {
		if f := readFrame(t, c); f.Event != "queue:state" {
			t.Fatalf("client %d got %q, want queue:state", i, f.Event)
		}
	}
}

// A client that stops reading fills its 64-deep send buffer, and Broadcast
// drops frames for it rather than blocking. The property that matters is that
// a HEALTHY peer keeps receiving — verified by the healthy client's own
// count, not by reading the hub's logs, which are produced by the system
// under test.
func TestASlowClientDoesNotStallAHealthyOne(t *testing.T) {
	h := hubFor(t)
	slow, doneSlow := dialHub(t, h)
	defer doneSlow()
	healthy, doneHealthy := dialHub(t, h)
	defer doneHealthy()
	waitForClients(t, h, 2)

	// The slow client never reads. Send well past its buffer depth.
	const n = 200
	for i := 0; i < n; i++ {
		h.Broadcast("playback:state", map[string]any{"i": i})
	}

	// The healthy client must still be receiving, and in order.
	for i := 0; i < 10; i++ {
		f := readFrame(t, healthy)
		if f.Event != "playback:state" {
			t.Fatalf("healthy client got %q at %d", f.Event, i)
		}
	}
	_ = slow
}

// A disconnected client must be unregistered, or the hub broadcasts into a
// closed channel forever.
func TestClientIsUnregisteredOnClose(t *testing.T) {
	h := hubFor(t)
	conn, done := dialHub(t, h)
	waitForClients(t, h, 1)

	conn.Close(websocket.StatusNormalClosure, "")
	done()
	waitForClients(t, h, 0)
}

// A payload that cannot be marshalled is dropped rather than crashing the
// broadcast for everyone else.
func TestUnmarshalablePayloadDoesNotKillTheBroadcast(t *testing.T) {
	h := hubFor(t)
	conn, done := dialHub(t, h)
	defer done()
	waitForClients(t, h, 1)

	h.Broadcast("bad", make(chan int)) // channels cannot be JSON
	h.Broadcast("good", map[string]any{"ok": true})

	if f := readFrame(t, conn); f.Event != "good" {
		t.Fatalf("event = %q, want good — the bad frame should have been dropped, not queued", f.Event)
	}
}

func waitForClients(t *testing.T, h *Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.RLock()
		n := len(h.clients)
		h.mu.RUnlock()
		if n == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.RLock()
	n := len(h.clients)
	h.mu.RUnlock()
	t.Fatalf("hub has %d client(s), want %d", n, want)
}
