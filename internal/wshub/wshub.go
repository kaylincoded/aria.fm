// Package wshub is a small WebSocket fan-out hub. It accepts client
// connections and broadcasts JSON-framed events to all of them. It
// implements app.Emitter (Emit == Broadcast) so the headless HTTP server
// can push the same events the Wails runtime would have emitted to the
// frontend.
//
// The wire frame is {"event": <name>, "data": <payload>}, matching what a
// Wails-style frontend event listener expects.
package wshub

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// frame is the JSON envelope broadcast to every client.
type frame struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

// client wraps a single live connection with a buffered send channel so a
// slow reader can't block the broadcaster. When the buffer overflows the
// client is dropped.
type client struct {
	conn *websocket.Conn
	send chan []byte
}

// Hub fans out events to all connected WebSocket clients.
type Hub struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
}

// New constructs an empty Hub.
func New() *Hub {
	return &Hub{clients: make(map[*client]struct{})}
}

// Broadcast marshals {"event":event,"data":data} and queues it to every
// connected client. Marshalling failures are logged and dropped.
func (h *Hub) Broadcast(event string, data any) {
	msg, err := json.Marshal(frame{Event: event, Data: data})
	if err != nil {
		log.Printf("wshub: marshal %q: %v", event, err)
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			// Slow client; drop this frame for it rather than block the
			// whole broadcast. Its writeLoop will keep going.
			log.Printf("wshub: client send buffer full, dropping frame %q", event)
		}
	}
}

// Emit satisfies app.Emitter.
func (h *Hub) Emit(event string, data any) { h.Broadcast(event, data) }

func (h *Hub) register(c *client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
}

// ServeHTTP upgrades the request to a WebSocket and serves the client until
// it disconnects. Works with any net/http-compatible router (Iris adapts a
// std handler via iris.FromStd).
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Local desktop server; the only origin is the bundled frontend on
		// the same host. Skip strict origin checks so a packaged Electron
		// renderer (which may present an app:// or file-based origin) can
		// connect.
		InsecureSkipVerify: true,
	})
	if err != nil {
		log.Printf("wshub: accept: %v", err)
		return
	}

	c := &client{conn: conn, send: make(chan []byte, 64)}
	h.register(c)
	defer h.unregister(c)

	// readLoop drains inbound frames (we don't expect any) so the
	// connection's close/ping handling stays alive, and signals the writer
	// to stop when the client goes away.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			conn.Close(websocket.StatusNormalClosure, "")
			return
		case msg, ok := <-c.send:
			if !ok {
				conn.Close(websocket.StatusNormalClosure, "")
				return
			}
			wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				log.Printf("wshub: write: %v", err)
				return
			}
		}
	}
}
