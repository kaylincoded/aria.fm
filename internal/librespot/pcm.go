package librespot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// PCMHandler receives s16le interleaved stereo PCM @ 44.1 kHz from the
// Rust CallbackSink. The slice is a fresh Go-owned copy; the handler may
// retain it.
//
// Implementations should consume quickly: the callback runs synchronously
// on librespot's player thread, and blocking here propagates backpressure
// back through the FFI to throttle decode. That's the contract — a real
// audio backend (internal/audio.Player) is expected to block when its device
// queue is full so librespot's Player paces to wall-clock rate.
type PCMHandler func(pcm []byte)

// RegisterPCMCallback installs (or clears) the PCM consumer. Pass nil to
// unregister. Re-registering replaces the prior handler.
//
// Wires a single purego.NewCallback trampoline lazily; the trampoline
// dispatches to whatever handler is currently set on the active Session.
func (s *Session) RegisterPCMCallback(fn PCMHandler) {
	s.mu.Lock()
	s.pcmHandler = fn
	s.mu.Unlock()

	if fn == nil {
		s.r.registerPCMCallback(0)
		return
	}
	cb := purego.NewCallback(pcmTrampoline)
	s.r.registerPCMCallback(cb)
}

// pcmTrampoline is the C-ABI shim purego registers. Matches the Rust
// signature `extern "C" fn(*const u8, usize)`: the pointer comes across
// as unsafe.Pointer and the length as uintptr in Go.
//
// Must not block on Go-internal contention; calling into user code is
// fine and expected to block when the consumer's ring buffer is full.
func pcmTrampoline(ptr unsafe.Pointer, n uintptr) uintptr {
	globalMu.RLock()
	s := global
	globalMu.RUnlock()
	if s == nil || ptr == nil || n == 0 {
		return 0
	}
	s.mu.Lock()
	handler := s.pcmHandler
	s.mu.Unlock()
	if handler == nil {
		return 0
	}

	buf := make([]byte, n)
	src := unsafe.Slice((*byte)(ptr), n)
	copy(buf, src)
	handler(buf)
	return 0
}
