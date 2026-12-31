package librespot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// PCMHandler receives s16le interleaved stereo PCM @ 44.1 kHz from the
// Rust CallbackSink. The slice is a fresh Go-owned copy; the handler may
// retain it.
//
// The callback runs synchronously on librespot's player thread, so blocking
// here throttles decode. That is the contract: internal/audio.Player blocks
// when its device queue is full, which paces librespot to wall-clock rate.
type PCMHandler func(pcm []byte)

// RegisterPCMCallback installs (or clears) the PCM consumer. Pass nil to
// unregister. Re-registering replaces the prior handler.
//
// Each non-nil call registers a purego.NewCallback trampoline, which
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

// Kinds of PCMMark, as the sink numbers them.
const (
	MarkStart = 1 // a track starts: its first bytes follow
	MarkEnd   = 2 // the track playing has no more bytes
	MarkSeek  = 3 // the track playing jumps to PositionMs
)

// PCMMark is where in the samples a track starts, ends or jumps, told on
// the PCM thread in order with the samples, so it falls between the bytes
// it is about (aria.fm-0hrx.12). URI, Album (the key two tracks of one
// album share) and DurationMs are a start's; PositionMs is where a start
// or a seek begins in the track.
type PCMMark struct {
	Kind       int
	URI        string
	Album      string
	DurationMs uint32
	PositionMs uint32
}

// MarkHandler receives PCM marks: a PCMMark's kind, album, duration and
// position (the uri stays here; nothing past the engine needs it). It runs
// on the PCM thread, between two PCM callbacks, and must not block for
// long. A plain func, so a caller names no type of this package.
type MarkHandler = func(kind int, album string, durationMs, positionMs uint32)

// CanMarkPCM reports whether the loaded engine tells PCM marks; the
// v0.1.21 release does not.
func (s *Session) CanMarkPCM() bool { return s.r.registerPCMMarks != nil }

// RegisterPCMMarks installs (or, with nil, clears) the mark consumer.
// Returns false, installing nothing, when the engine has no marks.
func (s *Session) RegisterPCMMarks(fn MarkHandler) bool {
	if !s.CanMarkPCM() {
		return false
	}
	s.mu.Lock()
	s.markHandler = fn
	s.mu.Unlock()
	if fn == nil {
		s.r.registerPCMMarks(0)
		return true
	}
	s.r.registerPCMMarks(purego.NewCallback(markTrampoline))
	return true
}

// markTrampoline is the C-ABI shim for marks: kind, two NUL-terminated
// strings valid only during the call, the duration and the position.
func markTrampoline(kind int32, uri, album unsafe.Pointer, durationMs, positionMs uint32) uintptr {
	globalMu.RLock()
	s := global
	globalMu.RUnlock()
	if s == nil {
		return 0
	}
	s.mu.Lock()
	handler := s.markHandler
	s.mu.Unlock()
	if handler == nil {
		return 0
	}
	m := PCMMark{Kind: int(kind), URI: cString(uri), Album: cString(album), DurationMs: durationMs, PositionMs: positionMs}
	handler(m.Kind, m.Album, m.DurationMs, m.PositionMs)
	return 0
}
