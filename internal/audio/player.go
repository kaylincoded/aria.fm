// Package audio is Aria's local audio output. It exposes a byte-pipe
// interface: callers Write s16le interleaved stereo @ 44.1 kHz packets, the
// platform backend consumes from the pipe at hardware rate, and Write blocks
// when the pipe is full. That blocking is the backpressure path that throttles
// upstream producers — specifically librespot's Player thread via the
// CallbackSink → purego trampoline.
//
// The sink itself is per-platform (see backend.go): oto on macOS/Windows, a
// purego ALSA backend on Linux. The whole binary stays cgo-free on every
// platform, which is what lets the sidecar cross-compile to linux/arm64 with
// CGO_ENABLED=0 and no C toolchain.
package audio

import (
	"errors"
	"io"
	"sync"

	"aria.fm/internal/audio/eq"
)

// Format constants for the only audio shape Aria's playback path emits.
// Match the Rust CallbackSink output (see librespot-ffi/src/callback_sink.rs).
const (
	SampleRate   = 44100
	ChannelCount = 2
	BytesPerSec  = SampleRate * ChannelCount * 2 // s16 = 2 B/sample
)

// Player streams s16le stereo @ 44.1 kHz to the system audio output.
// Write blocks when the internal pipe is full — that's the backpressure
// path. Pause/Resume route to the backend without affecting the pipe.
type Player struct {
	be    backend
	pipeW *io.PipeWriter
	eq    *eq.Equalizer

	mu     sync.Mutex
	closed bool
}

// New creates a Player on the platform backend, opens the internal pipe, and
// starts the backend consuming from it. Returns ready to accept Write calls.
func New() (*Player, error) {
	r, w := io.Pipe()
	be, err := newBackend(r)
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	be.start()
	return &Player{be: be, pipeW: w, eq: eq.New(SampleRate)}, nil
}

// Write pushes PCM bytes through the EQ (a no-op bypass when all bands are
// flat) into the pipe the backend reads from. Blocks until the backend drains
// enough space. Returns io.ErrClosedPipe after Close.
//
// The EQ stage sits upstream of the pipe, so it is independent of which
// platform backend consumes from the other end (see backend.go).
//
// Safe to call from any goroutine (io.Pipe is concurrency-safe).
func (p *Player) Write(b []byte) (int, error) {
	p.eq.ProcessS16LE(b)
	return p.pipeW.Write(b)
}

// SetEQ applies per-band gains (dB, ordered low→high, see eq.BandFrequencies).
// Fewer values than eq.BandCount leaves the remaining bands flat; extras
// are ignored. Thread-safe against in-flight Write calls — the new curve
// takes effect on the next buffer.
func (p *Player) SetEQ(gains []float64) {
	var g [eq.BandCount]float64
	copy(g[:], gains)
	p.eq.SetGains(g)
}

// ResetEQ zeroes the EQ delay lines (called on Drain) so stale filter
// state can't thump into fresh PCM after a pause/seek.
func (p *Player) ResetEQ() {
	p.eq.Reset()
}

// Pause halts playback without closing the pipe. Resume picks up at the
// next available byte.
func (p *Player) Pause() {
	p.be.pause()
}

// Drain clears audio already queued in the device and pauses the player. Aria
// calls this on librespot's PlayerEvent::Paused so the next Resume starts
// from fresh PCM rather than replaying ~100ms of pre-pause samples that
// otherwise sit in the queue (aria.fm-zh8).
//
// io.Pipe is unbuffered so no separate pipe drain is needed; the only stale
// audio lives in the backend's device queue. The EQ's delay lines are cleared
// too, so filter state from before the pause can't thump into fresh PCM.
func (p *Player) Drain() {
	p.be.reset()
	p.eq.Reset()
}

// Resume restarts a paused player. No-op if already playing.
func (p *Player) Resume() {
	p.be.resume()
}

// SetVolume applies a 0.0-1.0 gain at the audio device layer. This is
// post-decode, post-ring-buffer — the change is audible immediately, unlike
// librespot's SoftMixer which only affects samples that haven't been decoded
// yet (still leaves ~500ms of pre-buffered PCM at the old level). Callers
// should still update librespot's Spirc.set_volume in parallel so the Connect
// state + cache stay in sync; this just kills the audible delay on the local
// audio.
func (p *Player) SetVolume(gain float64) {
	if gain < 0 {
		gain = 0
	} else if gain > 1 {
		gain = 1
	}
	p.be.setVolume(gain)
}

// IsPlaying reports whether the backend is currently pulling from the pipe.
func (p *Player) IsPlaying() bool {
	return p.be.isPlaying()
}

// Close shuts down the pipe (the backend's read side gets EOF and stops
// consuming) and tears down the backend's device handle.
func (p *Player) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	closeErr := p.pipeW.Close()
	beErr := p.be.close()
	if closeErr != nil && !errors.Is(closeErr, io.ErrClosedPipe) {
		return closeErr
	}
	return beErr
}

// Err returns any error the backend encountered on its read goroutine. Use
// this to surface backend failures (e.g. audio device disappearing).
func (p *Player) Err() error {
	return p.be.err()
}
