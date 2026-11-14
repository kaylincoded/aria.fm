//go:build !linux

// Audio sink for macOS and Windows, via ebitengine/oto, which is cgo-free on
// these platforms (CoreAudio and WASAPI through purego). Its linux driver is
// cgo; see backend_alsa_linux.go.
package audio

import (
	"io"
	"sync"

	"github.com/ebitengine/oto/v3"
)

var (
	ctxOnce sync.Once
	ctxRef  *oto.Context
	ctxErr  error
)

// initContext lazily opens the process-wide oto.Context and waits for it to be
// ready. oto.NewContext can only be called once across the lifetime of the
// binary, hence the sync.Once; every Player shares the returned Context.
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

type otoBackend struct{ p *oto.Player }

func newBackend(r io.Reader) (backend, error) {
	ctx, err := initContext()
	if err != nil {
		return nil, err
	}
	return &otoBackend{p: ctx.NewPlayer(r)}, nil
}

// start runs Play on a goroutine. oto's Windows driver runs Play()
// synchronously, pre-filling its buffer from the source, and our io.Pipe
// stays empty until playback streams PCM, so an inline Play() wedges the
// app's startup on Windows. Done everywhere for parity.
func (b *otoBackend) start() { go b.p.Play() }

func (b *otoBackend) pause()  { b.p.Pause() }
func (b *otoBackend) resume() { b.p.Play() }

// reset flushes oto's internal ring buffer. That buffer is the only place oto
// stages source bytes ahead of the device (resetImpl truncates p.buf), so this
// satisfies backend.go's rule that nothing read before a reset plays after it.
//
// oto/v3 Reset is tagged Deprecated as of 3.4.0 — kept as the lowest-risk drain
// mechanic; if oto removes it, switch to close+recreate of the underlying
// Player tied to the process-wide Context.
func (b *otoBackend) reset() { b.p.Reset() } //nolint:staticcheck // SA1019: Reset is the only call that drains oto's staged buffer; see above

func (b *otoBackend) setVolume(gain float64) { b.p.SetVolume(gain) }
func (b *otoBackend) isPlaying() bool        { return b.p.IsPlaying() }
func (b *otoBackend) err() error             { return b.p.Err() }

// close pauses the player. The oto.Context is process-scoped and stays alive.
func (b *otoBackend) close() error {
	b.p.Pause()
	return nil
}
