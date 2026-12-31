package audio

import (
	"math"
	"sync"
	"testing"
	"time"
)

// sink is an output that plays speed times faster than a device, keeping
// what it was given.
type sink struct {
	mu    sync.Mutex
	got   []byte
	speed float64
}

func (s *sink) emit(b []byte) error {
	if s.speed > 0 {
		time.Sleep(time.Duration(float64(len(b)) / BytesPerSec / s.speed * float64(time.Second)))
	}
	s.mu.Lock()
	s.got = append(s.got, b...)
	s.mu.Unlock()
	return nil
}

func (s *sink) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.got...)
}

// tone is d of a track whose samples count up from first, both channels
// alike, so where each sample went can be read back.
func tone(d time.Duration, first int) []byte {
	b := make([]byte, bytesOf(d))
	for i := 0; i < len(b); i += frameBytes {
		v := float64(int16(first + i/frameBytes))
		putS16(b[i:], v)
		putS16(b[i+2:], v)
	}
	return b
}

// level is d of a track at one level.
func level(d time.Duration, v int16) []byte {
	b := make([]byte, bytesOf(d))
	for i := 0; i < len(b); i += 2 {
		putS16(b[i:], float64(v))
	}
	return b
}

// play writes b in packets the size the engine sends.
func play(t *testing.T, m *mixer, b []byte) {
	t.Helper()
	for len(b) > 0 {
		n := min(len(b), 4096)
		if err := m.write(b[:n]); err != nil {
			t.Fatal(err)
		}
		b = b[n:]
	}
}

// settled waits until the pump has handed the output back.
func settled(t *testing.T, m *mixer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		m.mu.Lock()
		done := !m.tail
		m.mu.Unlock()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the pump never finished")
		}
		time.Sleep(time.Millisecond)
	}
}

func startOf(album string, d time.Duration) Mark {
	return Mark{Kind: MarkStart, Album: album, DurationMs: uint32(d.Milliseconds())}
}

func TestTheFadeIsEqualPowerFromOneSongToTheNext(t *testing.T) {
	for i := 0; i <= 100; i++ {
		out, in := fadeGains(float64(i) / 100)
		if p := out*out + in*in; math.Abs(p-1) > 1e-9 {
			t.Fatalf("at %d%%: power %v", i, p)
		}
	}
	if out, in := fadeGains(0); out != 1 || in != 0 {
		t.Fatalf("start: %v %v", out, in)
	}
	if out, in := fadeGains(1); math.Abs(out) > 1e-9 || in != 1 {
		t.Fatalf("end: %v %v", out, in)
	}
	if out, in := fadeGains(0.5); math.Abs(out-in) > 1e-9 {
		t.Fatalf("middle: %v %v", out, in)
	}
}

// Without crossfade, one track's last sample is followed by the next
// track's first: nothing put between, nothing lost (gapless).
func TestTracksFollowSampleForSampleWithoutCrossfade(t *testing.T) {
	s := &sink{}
	m := newMixer(s.emit)
	a, b := tone(3*time.Second, -20000), tone(3*time.Second, 1000)
	m.mark(startOf("A", 3*time.Second))
	play(t, m, a)
	m.mark(Mark{Kind: MarkEnd})
	m.mark(startOf("B", 3*time.Second))
	play(t, m, b)
	assertBytes(t, s.bytes(), append(append([]byte(nil), a...), b...))
}

// Inside one album a crossfade set still runs the songs on into each
// other, sample for sample.
func TestSongsOfOneAlbumRunOnWithCrossfadeSet(t *testing.T) {
	s := &sink{speed: 40}
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return true })
	a, b := tone(6*time.Second, -20000), tone(3*time.Second, 1000)
	m.mark(startOf("Dark Sun", 6*time.Second))
	play(t, m, a)
	m.mark(Mark{Kind: MarkEnd})
	m.mark(startOf("Dark Sun", 3*time.Second))
	play(t, m, b)
	settled(t, m)
	assertBytes(t, s.bytes(), append(append([]byte(nil), a...), b...))
}

// With a crossfade of 2 s, the next song starts 2 s before the last one
// ends, the two at equal power: the whole is 2 s shorter, the overlap
// begins at the first song's level and ends at the second's, and its
// middle is both at cos 45°.
func TestTheNextSongOverlapsTheLastByTheCrossfade(t *testing.T) {
	s := &sink{speed: 40}
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return true })
	a, b := level(6*time.Second, 10000), level(4*time.Second, 10000)
	m.mark(startOf("A", 6*time.Second))
	play(t, m, a)
	m.mark(Mark{Kind: MarkEnd})
	m.mark(startOf("B", 4*time.Second))
	play(t, m, b)
	settled(t, m)
	got := s.bytes()
	if want := len(a) + len(b) - bytesOf(2*time.Second); len(got) != want {
		t.Fatalf("played %d bytes, want %d (%.3f s more)", len(got), want, float64(len(got)-want)/BytesPerSec)
	}
	at := func(d time.Duration) int16 { return getS16(got[bytesOf(d):]) }
	for _, c := range []struct {
		at   time.Duration
		want float64
	}{
		{3 * time.Second, 10000},                           // before the fade
		{4*time.Second + 2*time.Millisecond, 10000},        // it begins
		{5 * time.Second, 10000 * 2 * math.Cos(math.Pi/4)}, // its middle
		{6*time.Second - 2*time.Millisecond, 10000},        // it ends
		{7 * time.Second, 10000},                           // after
	} {
		if v := float64(at(c.at)); math.Abs(v-c.want) > 60 {
			t.Errorf("at %v: %v, want %v", c.at, v, c.want)
		}
	}
}

// A skip under way cuts: what was left of the last song is not played,
// and the song skipped to starts at once.
func TestASkipDuringTheFadeCutsToTheSongSkippedTo(t *testing.T) {
	s := &sink{speed: 40}
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return true })
	a, b := tone(6*time.Second, -20000), tone(2*time.Second, 1000)
	m.mark(startOf("A", 6*time.Second))
	play(t, m, a)
	// No end: the listener pressed Next.
	m.mark(startOf("B", 2*time.Second))
	play(t, m, b)
	got := s.bytes()
	if len(got) >= len(a)+len(b) {
		t.Fatalf("played %d bytes: the cut kept the rest of the song", len(got))
	}
	assertBytes(t, got[len(got)-len(b):], b)
	assertBytes(t, got[:len(got)-len(b)], a[:len(got)-len(b)])
}

// The next song can only be late, never stall the sound: started after the
// pump passed where the fade was to begin, it overlaps what is left.
func TestALateNextSongOverlapsWhatIsLeftWithoutAStall(t *testing.T) {
	s := &sink{speed: 40}
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return true })
	a, b := level(6*time.Second, 10000), level(4*time.Second, 10000)
	m.mark(startOf("A", 6*time.Second))
	play(t, m, a)
	m.mark(Mark{Kind: MarkEnd})
	// Wait until the pump is inside where the fade would be.
	deadline := time.Now().Add(5 * time.Second)
	for {
		m.mu.Lock()
		past := m.tail && m.fadeAt < -bytesOf(500*time.Millisecond)
		m.mu.Unlock()
		if past {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the tail was never held, so no fade was under way")
		}
		time.Sleep(time.Millisecond)
	}
	m.mark(startOf("B", 4*time.Second))
	play(t, m, b)
	settled(t, m)
	got := s.bytes()
	short := len(a) + len(b) - len(got)
	if short <= 0 || short >= bytesOf(2*time.Second) {
		t.Fatalf("overlapped %.3f s, want some and less than 2 s", float64(short)/BytesPerSec)
	}
	for i := 0; i < len(got); i += frameBytes {
		if v := getS16(got[i:]); v < 9000 {
			t.Fatalf("a dip to %d at %.3f s", v, float64(i)/BytesPerSec)
		}
	}
}

// Lead says how long the next song's start is reported before it sounds:
// the tail still to play before the fade.
func TestLeadIsTheTailBeforeTheFade(t *testing.T) {
	s := &sink{speed: 4} // near real time: the pump stays near the start
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return true })
	if l := m.lead(); l != 0 {
		t.Fatalf("lead with nothing playing: %v", l)
	}
	m.mark(startOf("A", 6*time.Second))
	play(t, m, level(6*time.Second, 1000)[:bytesOf(3*time.Second+100*time.Millisecond)])
	l := m.lead()
	if l < 700*time.Millisecond || l > absorbLead {
		t.Fatalf("lead %v, want just under %v", l, absorbLead)
	}
	m.mark(Mark{Kind: MarkSeek, PositionMs: 0})
	if l := m.lead(); l != 0 {
		t.Fatalf("lead after a seek: %v", l)
	}
}

// When the next song would not fade in (none follows, or the setting is
// off), nothing is held back.
func TestNothingIsHeldWhenNoFadeIsComing(t *testing.T) {
	s := &sink{}
	m := newMixer(s.emit)
	m.setFade(2*time.Second, func() bool { return false })
	a := tone(6*time.Second, 0)
	m.mark(startOf("A", 6*time.Second))
	play(t, m, a)
	m.mu.Lock()
	tail := m.tail
	m.mu.Unlock()
	if tail {
		t.Fatal("the tail was held with no fade coming")
	}
	assertBytes(t, s.bytes(), a)
}

func assertBytes(t *testing.T, got, want []byte) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d bytes, want %d (%.4f s off)", len(got), len(want), float64(len(got)-len(want))/BytesPerSec)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("byte %d (%.4f s) differs: %d, want %d", i, float64(i)/BytesPerSec, got[i], want[i])
		}
	}
}
