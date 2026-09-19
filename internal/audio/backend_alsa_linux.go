//go:build linux

// Audio sink for Linux, talking to ALSA through purego.
//
// Why not oto here: oto's unix driver is `#cgo pkg-config: alsa` with
// `#include <alsa/asoundlib.h>` and a build constraint of
// `!android && !darwin && !js && !windows && !nintendosdk && !playstation5` —
// there is no tag that selects a non-cgo path. Depending on it makes the whole
// sidecar a cgo binary on linux, which means CGO_ENABLED=0 fails outright and
// any linux/arm64 build needs a C cross-toolchain plus a foreign-arch ALSA
// sysroot (gcc-aarch64-linux-gnu + libc6-dev-arm64-cross + libasound2-dev:arm64).
// That cost lands on every packaging path forever.
//
// dlopen'ing libasound at runtime is the same shape aria already uses for the
// librespot cdylib (internal/librespot): no build-time dependency, no headers,
// no cross sysroot, and `CGO_ENABLED=0 GOARCH=arm64 go build` just works.
// libasound.so.2 is present on any Linux with working audio, and PipeWire and
// PulseAudio both ship ALSA plugins, so "default" routes through whichever
// sound server is running rather than seizing the raw device.
package audio

import (
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ALSA constants. These are enum values in <alsa/asoundlib.h>; they are ABI,
// not API, so they are safe to hardcode.
const (
	sndPCMStreamPlayback     = 0 // SND_PCM_STREAM_PLAYBACK
	sndPCMFormatS16LE        = 2 // SND_PCM_FORMAT_S16_LE
	sndPCMAccessRWInterleave = 3 // SND_PCM_ACCESS_RW_INTERLEAVED

	// Device buffer target. 100ms matches the ring depth the rest of the
	// player assumes (see Player.Drain), and is long enough to absorb
	// scheduling jitter without making pause feel laggy.
	alsaLatencyUs = 100_000

	// Frames handed to snd_pcm_writei per call (~23ms at 44.1kHz). This is
	// deliberately small: writei blocks until the device accepts the whole
	// chunk, and it runs while holding devMu, so the chunk size is also the
	// upper bound on how long pause/reset/close can be made to wait.
	alsaChunkFrames = 1024
	alsaChunkBytes  = alsaChunkFrames * ChannelCount * 2
)

// Negative returns from writei are -errno.
const (
	errEPIPE    = 32 // underrun
	errESTRPIPE = 86 // device suspended
)

// libasound entry points. Only the handful aria needs; all are real exported
// functions, not macros or inlines, so purego can bind them directly.
var alsa struct {
	once sync.Once
	err  error

	open      func(pcmp unsafe.Pointer, name string, stream, mode int32) int32
	setParams func(pcm uintptr, format, access int32, channels, rate uint32, softResample int32, latencyUs uint32) int32
	writei    func(pcm uintptr, buf unsafe.Pointer, frames uintptr) int
	recover   func(pcm uintptr, err, silent int32) int32
	prepare   func(pcm uintptr) int32
	drop      func(pcm uintptr) int32
	pause     func(pcm uintptr, enable int32) int32
	close     func(pcm uintptr) int32
	strerror  func(err int32) string
}

// loadALSA resolves libasound once per process. RTLD_NOW so a missing symbol
// surfaces here rather than at the first write, mirroring internal/librespot.
func loadALSA() error {
	alsa.once.Do(func() {
		var h uintptr
		var err error
		// .so.2 is the ABI-stable name shipped by every distro; the bare .so
		// is a -devel symlink that is usually absent on user machines.
		for _, name := range []string{"libasound.so.2", "libasound.so"} {
			h, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			alsa.err = fmt.Errorf("audio: dlopen libasound.so.2: %w (install alsa-lib / libasound2)", err)
			return
		}
		// A panic here means libasound exists but lacks a symbol we need,
		// which is a broken install rather than a normal error path.
		defer func() {
			if r := recover(); r != nil {
				alsa.err = fmt.Errorf("audio: binding libasound: %v", r)
			}
		}()
		purego.RegisterLibFunc(&alsa.open, h, "snd_pcm_open")
		purego.RegisterLibFunc(&alsa.setParams, h, "snd_pcm_set_params")
		purego.RegisterLibFunc(&alsa.writei, h, "snd_pcm_writei")
		purego.RegisterLibFunc(&alsa.recover, h, "snd_pcm_recover")
		purego.RegisterLibFunc(&alsa.prepare, h, "snd_pcm_prepare")
		purego.RegisterLibFunc(&alsa.drop, h, "snd_pcm_drop")
		purego.RegisterLibFunc(&alsa.pause, h, "snd_pcm_pause")
		purego.RegisterLibFunc(&alsa.close, h, "snd_pcm_close")
		purego.RegisterLibFunc(&alsa.strerror, h, "snd_strerror")
	})
	return alsa.err
}

func alsaErr(op string, code int32) error {
	return fmt.Errorf("audio: %s: %s (%d)", op, alsa.strerror(code), code)
}

// alsaBackend streams s16le stereo from src to an ALSA PCM device.
//
// Backpressure comes for free: snd_pcm_writei blocks until the device has room,
// so the reader goroutine stops pulling from src, so Player.Write blocks on the
// pipe — the same throttling path oto provided.
type alsaBackend struct {
	src io.Reader

	// devMu guards every libasound call on pcm. Held across writei, which is
	// why chunks are kept small (see alsaChunkFrames).
	devMu sync.Mutex
	pcm   uintptr

	// mu/cond gate the reader goroutine for pause/resume.
	mu      sync.Mutex
	cond    *sync.Cond
	paused  bool
	stopped bool

	// needPrepare is set when the stream was dropped (reset, or a pause the
	// device could not honour) and must be re-prepared before the next write.
	needPrepare bool

	// epoch counts resets. The reader snapshots it before pulling from src and
	// carries that snapshot down to writeAll; a mismatch means a reset landed
	// while those bytes were in hand, so by backend.go's reset contract they
	// are stale and must not reach the device. Bumped under devMu, and read
	// under devMu in writeAll, so the bump is ordered with the drop it
	// accompanies.
	epoch atomic.Uint64

	started atomic.Bool
	gain    atomic.Uint64 // math.Float64bits
	failure atomic.Pointer[error]
}

func newBackend(src io.Reader) (backend, error) {
	if err := loadALSA(); err != nil {
		return nil, err
	}

	var pcm uintptr
	if rc := alsa.open(unsafe.Pointer(&pcm), "default", sndPCMStreamPlayback, 0); rc < 0 {
		return nil, alsaErr("snd_pcm_open", rc)
	}
	if rc := alsa.setParams(pcm, sndPCMFormatS16LE, sndPCMAccessRWInterleave,
		ChannelCount, SampleRate, 1 /* allow resampling */, alsaLatencyUs); rc < 0 {
		alsa.close(pcm)
		return nil, alsaErr("snd_pcm_set_params", rc)
	}

	b := &alsaBackend{src: src, pcm: pcm}
	b.cond = sync.NewCond(&b.mu)
	b.gain.Store(math.Float64bits(1.0))
	return b, nil
}

func (b *alsaBackend) start() {
	if b.started.Swap(true) {
		return
	}
	go b.run()
}

// run is the single consumer of src. It is the only goroutine that reads from
// src, so no locking is needed around the read itself.
//
// It takes one Read per iteration rather than io.ReadFull. ReadFull parks
// holding whatever partial chunk it has already taken from the pipe, and
// producers do not hand over exact multiples of alsaChunkBytes — so on pause,
// when librespot stops feeding, the goroutine sat on up to a chunk of pre-pause
// PCM that reset() could not see and that was written verbatim ahead of the
// next track's first bytes (aria.fm-27lt). A plain Read blocks with nothing in
// hand, which is the state reset() needs it to be in.
func (b *alsaBackend) run() {
	const frameBytes = ChannelCount * 2
	buf := make([]byte, alsaChunkBytes)
	// Tail of a frame split across two reads. A Read returns whatever the
	// producer offered, which need not land on a frame boundary; carrying the
	// remainder keeps channel interleaving intact instead of dropping it.
	// carryGen is the reset generation those bytes were read under.
	var carry [frameBytes - 1]byte
	carried := 0
	carryGen := uint64(0)

	for {
		if !b.waitRunnable() {
			return
		}

		// The carry is the only thing held across a read, so it is the only
		// thing a reset can strand. Drop it rather than glue pre-reset bytes
		// onto the front of what comes next.
		if carried > 0 && b.epoch.Load() != carryGen {
			carried = 0
		}
		n := copy(buf, carry[:carried])
		carried = 0

		read, err := b.src.Read(buf[n:])
		n += read

		// Snapshot after the read, not before: a reset that lands while this
		// goroutine is parked in Read must not condemn the bytes the read then
		// returns, which are the next track's, not the last one's. What the
		// snapshot protects is the window from here to the end of writeAll,
		// where the bytes are in hand and reset cannot see them.
		gen := b.epoch.Load()

		if n > 0 {
			if tail := n % frameBytes; tail != 0 {
				carried = copy(carry[:], buf[n-tail:n])
				carryGen = gen
				n -= tail
			}
			applyGain(buf[:n], math.Float64frombits(b.gain.Load()))
			if werr := b.writeAll(buf[:n], gen); werr != nil {
				b.fail(werr)
				return
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				b.fail(err)
			}
			return
		}
	}
}

// waitRunnable blocks while paused. Reports false once the backend is closed.
func (b *alsaBackend) waitRunnable() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.paused && !b.stopped {
		b.cond.Wait()
	}
	return !b.stopped
}

// writeAll pushes buf to the device, recovering from underruns and honouring
// short writes. gen is the reset generation buf was read under; a reset that
// lands mid-buffer makes the remainder stale and it is dropped.
func (b *alsaBackend) writeAll(buf []byte, gen uint64) error {
	frameBytes := ChannelCount * 2
	for len(buf) >= frameBytes {
		b.devMu.Lock()
		if b.stoppedLocked() {
			b.devMu.Unlock()
			return nil
		}
		if b.epoch.Load() != gen {
			// reset() dropped the device queue since these bytes were read.
			// Re-preparing and writing the rest of them would put back exactly
			// what the reset was called to throw away.
			b.devMu.Unlock()
			return nil
		}
		if b.needPrepare {
			if rc := alsa.prepare(b.pcm); rc < 0 {
				b.devMu.Unlock()
				return alsaErr("snd_pcm_prepare", rc)
			}
			b.needPrepare = false
		}
		got := alsa.writei(b.pcm, unsafe.Pointer(&buf[0]), uintptr(len(buf)/frameBytes))
		b.devMu.Unlock()
		// buf is Go memory handed to C for the duration of the call; keep it
		// reachable until writei returns.
		runtime.KeepAlive(buf)

		switch {
		case got >= 0:
			buf = buf[got*frameBytes:]
		case got == -errEPIPE || got == -errESTRPIPE:
			// Underrun or resume-from-suspend: recoverable, retry the chunk.
			b.devMu.Lock()
			rc := alsa.recover(b.pcm, int32(got), 1 /* silent */)
			b.devMu.Unlock()
			if rc < 0 {
				return alsaErr("snd_pcm_recover", rc)
			}
		default:
			return alsaErr("snd_pcm_writei", int32(got))
		}
	}
	return nil
}

func (b *alsaBackend) stoppedLocked() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stopped
}

// applyGain scales s16le samples in place. ALSA has no per-stream volume in the
// PCM API (that lives in the mixer, which is device-wide), so gain is applied
// in software here — same position in the chain as oto's SetVolume.
func applyGain(buf []byte, gain float64) {
	if gain == 1.0 {
		return
	}
	for i := 0; i+1 < len(buf); i += 2 {
		s := int16(uint16(buf[i]) | uint16(buf[i+1])<<8)
		v := int32(float64(s) * gain)
		if v > math.MaxInt16 {
			v = math.MaxInt16
		} else if v < math.MinInt16 {
			v = math.MinInt16
		}
		buf[i] = byte(uint16(v))
		buf[i+1] = byte(uint16(v) >> 8)
	}
}

func (b *alsaBackend) pause() {
	b.mu.Lock()
	if b.paused || b.stopped {
		b.mu.Unlock()
		return
	}
	b.paused = true
	b.mu.Unlock()

	// Prefer a real device pause so queued audio survives and resume is
	// instant. Not every device supports it (snd_pcm_pause returns -ENOSYS);
	// fall back to dropping the queue, which costs the ~100ms already buffered
	// but is universally available.
	b.devMu.Lock()
	defer b.devMu.Unlock()
	if rc := alsa.pause(b.pcm, 1); rc < 0 {
		alsa.drop(b.pcm)
		b.needPrepare = true
	}
}

func (b *alsaBackend) resume() {
	b.mu.Lock()
	if !b.paused || b.stopped {
		b.mu.Unlock()
		return
	}
	b.paused = false
	b.mu.Unlock()

	b.devMu.Lock()
	if !b.needPrepare {
		if rc := alsa.pause(b.pcm, 0); rc < 0 {
			alsa.drop(b.pcm)
			b.needPrepare = true
		}
	}
	b.devMu.Unlock()

	b.cond.Broadcast()
}

// reset discards whatever the device still holds, and whatever the reader has
// already pulled from src but not yet handed over. The stream is left needing a
// prepare, which the writer performs before its next chunk.
func (b *alsaBackend) reset() {
	b.devMu.Lock()
	defer b.devMu.Unlock()
	b.resetLocked()
}

// resetLocked is reset's body with devMu already held — the state reset reaches
// the moment an in-flight writei returns.
func (b *alsaBackend) resetLocked() {
	alsa.drop(b.pcm)
	b.needPrepare = true
	// The bump is what makes in-flight source bytes stale; see the epoch field.
	// Note that the drop fallbacks in pause/resume deliberately do NOT bump:
	// they lose the device queue, but the bytes the reader holds are still the
	// correct next audio, not a replay.
	b.epoch.Add(1)
}

func (b *alsaBackend) setVolume(gain float64) {
	b.gain.Store(math.Float64bits(gain))
}

func (b *alsaBackend) isPlaying() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.started.Load() && !b.paused && !b.stopped
}

func (b *alsaBackend) err() error {
	if p := b.failure.Load(); p != nil {
		return *p
	}
	return nil
}

func (b *alsaBackend) fail(err error) {
	b.failure.CompareAndSwap(nil, &err)
}

func (b *alsaBackend) close() error {
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		return nil
	}
	b.stopped = true
	b.paused = false
	b.mu.Unlock()
	// Wake the reader so it observes stopped and exits instead of parking on
	// cond forever.
	b.cond.Broadcast()

	b.devMu.Lock()
	defer b.devMu.Unlock()
	alsa.drop(b.pcm)
	if rc := alsa.close(b.pcm); rc < 0 {
		return alsaErr("snd_pcm_close", rc)
	}
	return nil
}
