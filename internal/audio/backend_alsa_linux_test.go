//go:build linux

package audio

import (
	"encoding/binary"
	"io"
	"math"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// s16 builds a little-endian s16 buffer from samples.
func s16(samples ...int16) []byte {
	b := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[i*2:], uint16(s))
	}
	return b
}

func read16(t *testing.T, b []byte) []int16 {
	t.Helper()
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out
}

func TestApplyGain(t *testing.T) {
	tests := []struct {
		name string
		gain float64
		in   []int16
		want []int16
	}{
		{
			// Unity must be bit-exact and is short-circuited in applyGain —
			// every sample of normal playback takes this path.
			name: "unity is a no-op",
			gain: 1.0,
			in:   []int16{0, 1, -1, math.MaxInt16, math.MinInt16},
			want: []int16{0, 1, -1, math.MaxInt16, math.MinInt16},
		},
		{
			name: "half scales toward zero",
			gain: 0.5,
			in:   []int16{1000, -1000, 32766},
			want: []int16{500, -500, 16383},
		},
		{
			name: "zero silences",
			gain: 0.0,
			in:   []int16{1234, -32768, 32767},
			want: []int16{0, 0, 0},
		},
		{
			// Player.SetVolume clamps to 0..1, but the backend must not
			// produce wrapped garbage if it ever sees gain > 1: int16
			// overflow flips sign, turning a loud sample into a loud
			// opposite-phase one, which is audible as a hard click.
			name: "above unity clips instead of wrapping",
			gain: 4.0,
			in:   []int16{20000, -20000},
			want: []int16{math.MaxInt16, math.MinInt16},
		},
		{
			name: "min int16 does not overflow on negation",
			gain: 2.0,
			in:   []int16{math.MinInt16},
			want: []int16{math.MinInt16},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf := s16(tc.in...)
			applyGain(buf, tc.gain)
			got := read16(t, buf)
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("sample %d: got %d, want %d", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// applyGain walks the buffer two bytes at a time; an odd-length tail would be
// a partial sample. It must be left alone rather than read out of bounds.
func TestApplyGainOddLengthBufferDoesNotPanic(t *testing.T) {
	buf := []byte{0x10, 0x27, 0x55} // one whole sample + a stray byte
	applyGain(buf, 0.5)
	if got := int16(binary.LittleEndian.Uint16(buf)); got != 5000 {
		t.Errorf("whole sample: got %d, want 5000", got)
	}
	if buf[2] != 0x55 {
		t.Errorf("trailing partial byte was modified: got %#x", buf[2])
	}
}

// --- reset contract -------------------------------------------------------
//
// backend.go says no byte read from the source before a reset() may reach the
// device after it. aria.fm-zh8 was closed on an ear test and came back as
// aria.fm-27lt when linux got its own backend, so the contract is asserted here
// instead: libasound is swapped for a recorder, and the tests check what the
// device was told, in order, either side of the drop.

// fakePCM stands in for libasound. It records every byte handed to
// snd_pcm_writei and where in that record each snd_pcm_drop landed, which is
// what lets a test say "nothing after the drop came from before it".
type fakePCM struct {
	mu      sync.Mutex
	written []byte
	dropAt  []int
	calls   int

	// maxFrames caps each writei, forcing writeAll's short-write loop. Zero
	// means accept everything in one call.
	maxFrames uintptr

	// onWrite runs after call n has been recorded, with devMu still held by
	// writeAll — the state reset reaches the instant an in-flight writei
	// returns. Used to land a reset in the middle of one buffer.
	onWrite func(call int)
}

func (f *fakePCM) writei(_ uintptr, p unsafe.Pointer, frames uintptr) int {
	if f.maxFrames > 0 && frames > f.maxFrames {
		frames = f.maxFrames
	}
	n := int(frames) * ChannelCount * 2

	f.mu.Lock()
	f.calls++
	call := f.calls
	f.written = append(f.written, unsafe.Slice((*byte)(p), n)...)
	f.mu.Unlock()

	if f.onWrite != nil {
		f.onWrite(call)
	}
	return int(frames)
}

func (f *fakePCM) drop(uintptr) int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropAt = append(f.dropAt, len(f.written))
	return 0
}

// sinceDrop returns everything written after the first drop. Bytes written
// before it are legitimate — they were already on their way to the speakers.
func (f *fakePCM) sinceDrop(t *testing.T) []byte {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.dropAt) == 0 {
		t.Fatal("snd_pcm_drop was never called: reset did not reach the device")
	}
	return append([]byte(nil), f.written[f.dropAt[0]:]...)
}

// installFakePCM points the package's libasound bindings at f for one test.
// The fields are restored individually because the surrounding struct holds a
// sync.Once and cannot be copied.
func installFakePCM(t *testing.T, f *fakePCM) {
	t.Helper()
	sw, sd, sp, spa, sr, sc, se := alsa.writei, alsa.drop, alsa.prepare, alsa.pause, alsa.recover, alsa.close, alsa.strerror
	t.Cleanup(func() {
		alsa.writei, alsa.drop, alsa.prepare, alsa.pause, alsa.recover, alsa.close, alsa.strerror = sw, sd, sp, spa, sr, sc, se
	})
	alsa.writei = f.writei
	alsa.drop = f.drop
	alsa.prepare = func(uintptr) int32 { return 0 }
	alsa.pause = func(uintptr, int32) int32 { return 0 }
	alsa.recover = func(uintptr, int32, int32) int32 { return 0 }
	alsa.close = func(uintptr) int32 { return 0 }
	alsa.strerror = func(int32) string { return "fake" }
}

// testBackend builds a backend without opening a device. newBackend cannot be
// used: it dlopens libasound and claims the real PCM.
func testBackend(src io.Reader) *alsaBackend {
	b := &alsaBackend{src: src, pcm: 1}
	b.cond = sync.NewCond(&b.mu)
	b.gain.Store(math.Float64bits(1.0)) // unity: bytes reach writei unchanged
	return b
}

// feeder is a source the test hands data to one Read at a time. want is
// announced on entry to Read, so a test can know the backend is asking for
// bytes — and therefore holding none it has not been given — before it acts.
type feeder struct {
	want chan struct{}
	give chan []byte
}

func newFeeder() *feeder {
	return &feeder{want: make(chan struct{}, 8), give: make(chan []byte)}
}

func (f *feeder) Read(p []byte) (int, error) {
	f.want <- struct{}{}
	b, ok := <-f.give
	if !ok {
		return 0, io.EOF
	}
	return copy(p, b), nil
}

// awaitRead blocks until the backend has entered Read.
func (f *feeder) awaitRead(t *testing.T) {
	t.Helper()
	select {
	case <-f.want:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the backend to read")
	}
}

func fill(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

const (
	stale = 0xAA // bytes fed before the reset
	fresh = 0x55 // bytes fed after it
)

func awaitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the reader goroutine to exit")
	}
}

// The reported gesture (aria.fm-27lt): pause, then start a DIFFERENT track.
// app.go calls Player.Drain -> reset() on librespot's PlayerEvent::Paused while
// nothing is feeding the pipe, then Resume() on EventPlayerPlaying once the new
// track's PCM arrives. The reader is parked in a read across that whole window,
// and whatever it was already holding must not be played in front of the new
// track.
func TestResetDiscardsSourceBytesHeldAcrossIt(t *testing.T) {
	f := &fakePCM{}
	installFakePCM(t, f)

	src := newFeeder()
	b := testBackend(src)
	done := make(chan struct{})
	go func() { b.run(); close(done) }()

	// Playback: half a chunk of the old track, so the reader cannot have a
	// whole chunk's worth and must come back for more.
	src.awaitRead(t)
	src.give <- fill(stale, alsaChunkBytes/2)

	// The reader is asking again. Everything it has taken from the source so
	// far is pre-pause audio.
	src.awaitRead(t)

	// PlayerEvent::Paused -> Player.Drain -> reset.
	b.reset()

	// The new track starts and its PCM arrives.
	src.give <- fill(fresh, alsaChunkBytes/2)
	src.awaitRead(t)
	close(src.give)
	awaitDone(t, done)

	after := f.sinceDrop(t)
	for i, c := range after {
		if c == stale {
			t.Fatalf("byte %d of %d written after the reset is from before it: "+
				"%d stale bytes (~%dms) replayed ahead of the new track",
				i, len(after), countByte(after, stale),
				len(after)*1000/BytesPerSec)
		}
	}
	if len(after) == 0 || countByte(after, fresh) == 0 {
		t.Fatalf("the new track's audio never reached the device: %d bytes after the reset", len(after))
	}
}

// A reset can also land while writeAll is part-way through one buffer, which is
// the short-write path: writeAll re-acquires devMu between writei calls, so the
// drop happens between two chunks of the same read. The remainder is as stale
// as anything else read before the reset.
func TestResetDropsTheRestOfTheBufferInFlight(t *testing.T) {
	f := &fakePCM{maxFrames: alsaChunkFrames / 4} // four writei calls per chunk
	installFakePCM(t, f)

	src := newFeeder()
	b := testBackend(src)
	// Land the reset after the first quarter has gone to the device. devMu is
	// held by writeAll here, so this is reset's body rather than reset itself —
	// the same state reset reaches once it wins the mutex.
	f.onWrite = func(call int) {
		if call == 1 {
			b.resetLocked()
		}
	}

	done := make(chan struct{})
	go func() { b.run(); close(done) }()

	src.awaitRead(t)
	src.give <- fill(stale, alsaChunkBytes)
	src.awaitRead(t)
	close(src.give)
	awaitDone(t, done)

	if after := f.sinceDrop(t); len(after) != 0 {
		t.Fatalf("%d bytes (~%dms) of the pre-reset buffer were written after the drop",
			len(after), len(after)*1000/BytesPerSec)
	}
}

func countByte(b []byte, c byte) int {
	n := 0
	for _, x := range b {
		if x == c {
			n++
		}
	}
	return n
}
