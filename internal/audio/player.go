// Package audio is the app's local audio output. It exposes a byte-pipe
// interface: callers Write s16le interleaved stereo @ 44.1 kHz packets, the
// platform backend consumes from the pipe at hardware rate, and Write blocks
// when the pipe is full. That blocking is the backpressure path that throttles
// upstream producers — specifically librespot's Player thread via the
// CallbackSink → purego trampoline.
//
// The sink itself is per-platform (see backend.go): oto on macOS/Windows, a
// purego ALSA backend on Linux. The whole binary stays cgo-free on every
// platform, which is what lets the app cross-compile to linux/arm64 with
// CGO_ENABLED=0 and no C toolchain.
package audio

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"aria.fm/internal/audio/eq"
)

// Format constants for the only audio shape the playback path emits.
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
	// mono is whether Write folds the two channels into one (mono.go).
	mono atomic.Bool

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

// Write pushes PCM bytes through the EQ (a bypass when all bands are flat)
// and, with mono on, the downmix, into the pipe the backend reads from. Blocks until the backend drains
// enough space. Returns io.ErrClosedPipe after Close. Safe to call from any
// goroutine.
func (p *Player) Write(b []byte) (int, error) {
	p.eq.ProcessS16LE(b)
	if p.mono.Load() {
		downmixS16LE(b)
	}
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

// Pause halts playback without closing the pipe. Resume picks up at the
// next available byte.
func (p *Player) Pause() {
	p.be.pause()
}

// Drain clears audio already queued in the device and the EQ's delay lines.
// Called on librespot's PlayerEvent::Paused so the next Resume doesn't replay
// ~100ms of pre-pause samples (aria.fm-zh8). io.Pipe is unbuffered, so the
// backend is the only place stale audio lives.
func (p *Player) Drain() {
	p.be.reset()
	p.eq.Reset()
}

// Resume restarts a paused player. No-op if already playing.
func (p *Player) Resume() {
	p.be.resume()
}

// SetVolume applies a 0.0-1.0 gain at the audio device layer, so the change
// is audible immediately; librespot's SoftMixer leaves ~500ms of buffered PCM
// at the old level. The app holds the Connect-side volume at 100%
// (app/volume_pin.go), so this gain is the only attenuation.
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
