package librespot

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ErrAlreadyRunning signals that a librespot session is already active.
// The Rust side rejects re-entry; the caller should treat this as benign
// (existing session continues; no need to schedule a reconnect).
var ErrAlreadyRunning = errors.New("librespot: session already running")

// EventHandler is the Go-side receiver for Rust events. Type indicates
// which kind (see EventInitialized, EventCredentialsReceived, ...), and
// Payload is JSON whose shape depends on Type.
//
// Implementations must return quickly — the callback runs on a Rust
// Tokio worker thread crossed into Go via purego. Hand off any heavy
// work to a goroutine + channel.
type EventHandler func(eventType int, payload string)

// Session is the Go-facing handle to the loaded cdylib. One per process
// — the Rust side is single-session by design (memory
// aria-playback-architecture-path-c).
type Session struct {
	libPath   string
	libHandle uintptr
	r         *raw

	mu         sync.Mutex
	handler    EventHandler
	pcmHandler PCMHandler
}

// global is used so the C trampoline (which has no closure state) can
// route events back to the active Session. There's only ever one
// Session per process; if Open is called twice the second wins.
var (
	globalMu sync.RWMutex
	global   *Session
)

// Open locates the cdylib, dlopens it, and binds the FFI surface.
// Does not call lrs_init — caller must call Init separately so they
// can wire RegisterEventHandler first (and see EventInitialized).
func Open() (*Session, error) {
	path, err := Locate()
	if err != nil {
		return nil, err
	}
	handle, err := dlopen(path)
	if err != nil {
		return nil, err
	}
	s := &Session{
		libPath:   path,
		libHandle: handle,
		r:         bind(handle),
	}

	globalMu.Lock()
	global = s
	globalMu.Unlock()
	return s, nil
}

// Path returns the resolved cdylib path. Useful for diagnostics.
func (s *Session) Path() string { return s.libPath }

// Version returns the FFI crate version string (CARGO_PKG_VERSION of
// librespot-ffi).
func (s *Session) Version() string {
	p := s.r.version()
	return cString(p)
}

// RegisterEventHandler installs the Go callback for FFI events. Replaces
// any prior handler. Pass nil to unregister.
//
// Internally wires a purego.NewCallback trampoline once per Session.
func (s *Session) RegisterEventHandler(fn EventHandler) {
	s.mu.Lock()
	s.handler = fn
	s.mu.Unlock()

	cb := purego.NewCallback(eventTrampoline)
	s.r.registerEventCallback(cb)
}

// Init initializes the FFI runtime (Tokio + Session config). Idempotent.
func (s *Session) Init() error {
	if code := s.r.init(); code != ffiOK {
		return fmt.Errorf("librespot.Init: %s", ffiErrorString(code))
	}
	return nil
}

// StartWithToken launches the Spotify Connect session in controller mode
// using the user's OAuth access token. Aria registers under `name` and
// becomes the active playback device on the account — no Zeroconf, no
// device-picker handshake. Non-blocking; events drive the rest.
//
// cacheDir, when non-empty, enables librespot's audio + volume cache rooted
// at that path. Empty string disables caching (every track re-streams from
// Spotify). Caller is responsible for ensuring the directory exists.
//
// audioCacheLimitBytes caps the LRU-evicted audio cache. 0 means unlimited
// (librespot keeps everything until the disk fills); ignored when
// cacheDir is empty.
//
// Returns ErrAlreadyRunning when a session is already active — callers
// should treat that as benign rather than triggering a reconnect.
func (s *Session) StartWithToken(name, accessToken, cacheDir string, audioCacheLimitBytes uint64) error {
	code := s.r.startWithToken(name, accessToken, cacheDir, audioCacheLimitBytes)
	switch code {
	case ffiOK:
		return nil
	case ffiErrAlreadyRunning:
		return ErrAlreadyRunning
	default:
		return fmt.Errorf("librespot.StartWithToken(%q): %s", name, ffiErrorString(code))
	}
}

// Stop signals the live Spirc session to shut down gracefully. Returns
// immediately; the spirc_task on the Rust side completes asynchronously
// and fires EventPlaybackEnded once done. Safe to call when no session
// is running (no-op on the Rust side).
//
// Used by the Preferences "Apply" path to restart the session under a
// new cache cap. Callers must wait for EventPlaybackEnded before
// invoking StartWithToken again — otherwise ErrAlreadyRunning will
// briefly fire while the previous session winds down.
func (s *Session) Stop() error {
	code := s.r.stop()
	if code != ffiOK {
		return fmt.Errorf("librespot.Stop: %s", ffiErrorString(code))
	}
	return nil
}

// eventTrampoline is the C-ABI shim purego registers. It dispatches to
// the active Session's handler. Must not block.
func eventTrampoline(eventType int32, payloadPtr uintptr) uintptr {
	globalMu.RLock()
	s := global
	globalMu.RUnlock()
	if s == nil {
		return 0
	}
	s.mu.Lock()
	handler := s.handler
	s.mu.Unlock()
	if handler == nil {
		return 0
	}
	payload := cString(payloadPtr)
	handler(int(eventType), payload)
	return 0
}

// cString converts a NUL-terminated C string pointer to a Go string by
// copy. Returns "" for a nil pointer.
//
// We control both sides of the boundary and bound payloads with serde
// JSON output, so no length cap is enforced here.
func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var n int
	for {
		b := *(*byte)(unsafe.Pointer(p + uintptr(n)))
		if b == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return ""
	}
	buf := make([]byte, n)
	src := unsafe.Slice((*byte)(unsafe.Pointer(p)), n)
	copy(buf, src)
	return string(buf)
}
