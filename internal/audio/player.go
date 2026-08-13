// Package audio is Aria's local audio output. It wraps github.com/
// ebitengine/oto/v3 (pure-Go PulseAudio on Linux, CoreAudio on macOS,
// WASAPI on Windows)
// and exposes a byte-pipe interface: callers Write s16le interleaved
// stereo @ 44.1 kHz packets, oto consumes from the pipe at hardware
// rate, and Write blocks when the pipe is full. That blocking is the
// backpressure path that throttles upstream producers — specifically
// librespot's Player thread via the CallbackSink → purego trampoline.
//
// One oto.Context per process: NewContext can only be called once
// across the lifetime of the binary. We enforce that with a sync.Once
// and surface the same Context to every Player.
package audio

import (
	"errors"
	"io"
	"sync"

	"github.com/ebitengine/oto/v3"

	"aria.fm/internal/audio/eq"
)

// Format constants for the only audio shape Aria's playback path emits.
// Match the Rust CallbackSink output (see librespot-ffi/src/callback_sink.rs).
const (
	SampleRate   = 44100
	ChannelCount = 2
	BytesPerSec  = SampleRate * ChannelCount * 2 // s16 = 2 B/sample
)

var (
	ctxOnce sync.Once
	ctxRef  *oto.Context
	ctxErr  error
)

// initContext lazily opens the process-wide oto.Context and waits for it
// to be ready. Subsequent calls return the cached handle.
func initContext() (*oto.Context, error) {
	ctxOnce.Do(func() {
		ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   SampleRate,
			ChannelCount: ChannelCount,
			Format:       oto.FormatSignedInt16LE,
		})
		if err != nil {
			ctxErr = err
			return
		}
		<-ready
		ctxRef = ctx
	})
	return ctxRef, ctxErr
}

// Player streams s16le stereo @ 44.1 kHz to the system audio output.
// Write blocks when the internal pipe is full — that's the backpressure
// path. Pause/Resume route to oto.Player without affecting the pipe.
type Player struct {
	player *oto.Player
	pipeW  *io.PipeWriter
	eq     *eq.Equalizer

	mu     sync.Mutex
	closed bool
}

// New creates a Player tied to the process-wide oto.Context, opens the
// internal pipe, and starts oto consuming from it. Returns ready to
// accept Write calls.
func New() (*Player, error) {
	ctx, err := initContext()
	if err != nil {
		return nil, err
	}
	r, w := io.Pipe()
	op := ctx.NewPlayer(r)
	// oto's Windows WASAPI driver runs Play() synchronously: it pre-fills its
	// buffer by reading the source before returning (internal/mux Play →
	// playImpl, explicitly guarded by runtime.GOOS == "windows"). Our source
	// is an io.Pipe that stays empty until playback streams PCM, so a direct
	// op.Play() blocks forever on the first Read — wedging server startup on
	// Windows (the sidecar never binds :34115, so the Electron shell just
	// shows a black window). On other platforms oto already runs playImpl in a
	// goroutine and returns immediately; do that everywhere for parity, so
	// New() returns now and the pre-fill read drains once audio flows.
	go op.Play()
	return &Player{
		player: op,
		pipeW:  w,
		eq:     eq.New(SampleRate),
	}, nil
}

// Write pushes PCM bytes through the EQ (a no-op bypass when all bands
// are flat) into the pipe oto reads from. Blocks until oto's internal
// loop drains enough space. Returns io.ErrClosedPipe after Close.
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
	p.player.Pause()
}

// Drain clears oto's internal ring buffer and pauses the player. Aria
// calls this on librespot's PlayerEvent::Paused so the next Resume starts
// from fresh PCM rather than replaying ~100ms of pre-pause samples that
// otherwise sit in the ring (aria.fm-zh8).
//
// io.Pipe is unbuffered so no separate pipe drain is needed; the only
// stale audio lives in oto's internal queue, which Reset() flushes.
//
// oto/v3 Reset is tagged Deprecated as of 3.4.0 — kept as the lowest-risk
// drain mechanic; if oto removes it, switch to close+recreate of the
// underlying Player tied to the process-wide Context.
func (p *Player) Drain() {
	p.player.Reset()
	p.eq.Reset()
}

// Resume restarts a paused player. No-op if already playing.
func (p *Player) Resume() {
	p.player.Play()
}

// SetVolume applies a 0.0-1.0 gain at the audio device layer (oto). This
// is post-decode, post-ring-buffer — the change is audible immediately,
// unlike librespot's SoftMixer which only affects samples that haven't
// been decoded yet (still leaves ~500ms of pre-buffered PCM at the old
// level). Callers should still update librespot's Spirc.set_volume in
// parallel so the Connect state + cache stay in sync; this just kills
// the audible delay on the local audio.
func (p *Player) SetVolume(gain float64) {
	if gain < 0 {
		gain = 0
	} else if gain > 1 {
		gain = 1
	}
	p.player.SetVolume(gain)
}

// IsPlaying reports whether oto is currently pulling from the pipe.
func (p *Player) IsPlaying() bool {
	return p.player.IsPlaying()
}

// Close shuts down the pipe (oto's read side gets EOF and stops consuming)
// and pauses the underlying oto.Player. The oto.Context is process-scoped
// and stays alive — re-Create a Player to resume output.
func (p *Player) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	closeErr := p.pipeW.Close()
	p.player.Pause()
	if closeErr != nil && !errors.Is(closeErr, io.ErrClosedPipe) {
		return closeErr
	}
	return nil
}

// Err returns any error oto encountered on its read goroutine. Use this
// to surface backend failures (e.g. audio device disappearing).
func (p *Player) Err() error {
	return p.player.Err()
}
