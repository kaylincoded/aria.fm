package soloist

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPairInFindsTheStereoChannels(t *testing.T) {
	for _, c := range []struct {
		two     [2]uint32
		streams []uint32
		want    pair
	}{
		{[2]uint32{1, 2}, []uint32{2}, pair{left: 0, right: 1}},
		{[2]uint32{3, 4}, []uint32{8}, pair{left: 2, right: 3}},
		{[2]uint32{3, 4}, []uint32{2, 2}, pair{stream: 1, left: 0, right: 1}},
		{[2]uint32{2, 3}, []uint32{2, 2}, pair{mixdown: true}},
		{[2]uint32{1, 1}, []uint32{1}, pair{mixdown: true}},
	} {
		if got := pairIn(c.two, c.streams); got != c.want {
			t.Errorf("%v in %v: %+v, want %+v", c.two, c.streams, got, c.want)
		}
	}
}

func TestOnlyASoundThatChangesSomethingNeedsATap(t *testing.T) {
	if !(Sound{}).plain() || !(Sound{Gains: make([]float64, 10)}).plain() {
		t.Error("a flat sound is not plain")
	}
	if (Sound{Mono: true}).plain() || (Sound{Gains: []float64{0, 1}}).plain() {
		t.Error("a shaped sound is plain")
	}
}

// TestLiveRoute shapes the Mac's own player and has another program say what
// the speakers get: ARIA_ROUTE_LIVE names it (scripts/mac-route-check.sh).
// It has to run inside an app the listener has let have the audio.
func TestLiveRoute(t *testing.T) {
	meter := os.Getenv("ARIA_ROUTE_LIVE")
	if meter == "" {
		t.Skip("ARIA_ROUTE_LIVE is not set")
	}
	if !CanRoute() {
		t.Fatal("no taps here")
	}
	// 1 kHz, quiet, the right side at half the left.
	const rate, secs, level = 48000, 60, 0.02
	var wav bytes.Buffer
	w := func(v any) { _ = binary.Write(&wav, binary.LittleEndian, v) }
	wav.WriteString("RIFF")
	w(uint32(36 + rate*secs*4))
	wav.WriteString("WAVEfmt ")
	w([]uint16{16, 0, 1, 2, rate & 0xffff, rate >> 16, rate * 4 & 0xffff, rate * 4 >> 16, 4, 16})
	wav.WriteString("data")
	w(uint32(rate * secs * 4))
	for i := range rate * secs {
		v := level * 32767 * math.Sin(2*math.Pi*1000*float64(i)/rate)
		w([]int16{int16(v), int16(v / 2)})
	}
	file := filepath.Join(t.TempDir(), "tone.wav")
	if err := os.WriteFile(file, wav.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	// Another tap still gets what ours has silenced at the speakers, so what
	// aria.fm plays is measured with the player's own left out.
	measure := func(what string, but ...string) (left, right float64) {
		t.Helper()
		out, err := exec.Command(meter, but...).CombinedOutput()
		f := strings.Fields(string(out))
		if err != nil || len(f) != 2 {
			t.Fatalf("%s: the meter: %v: %s", what, err, out)
		}
		left, _ = strconv.ParseFloat(f[0], 64)
		right, _ = strconv.ParseFloat(f[1], 64)
		t.Logf("%-24s left %7.2f dB, right %7.2f dB", what, left, right)
		return left, right
	}

	play := exec.Command("afplay", file)
	if err := play.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = play.Process.Kill(); _ = play.Wait() }()
	time.Sleep(time.Second)
	l0, r0 := measure("as it is")
	pid := strconv.Itoa(play.Process.Pid)

	blocked := make(chan bool, 8)
	r, err := Home{Root: t.TempDir()}.OpenRoute(t.Context(), Sound{Gains: []float64{0, 0, 0, 0, 0, -9, 0, 0, 0, 0}}, func(b bool) { blocked <- b }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.follow(play.Process.Pid)
	r.Playing(true)
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.3 {
			t.Errorf("%s: %.2f dB, want %.2f", what, got, want)
		}
	}
	time.Sleep(2 * time.Second)
	l, rr := measure("1 kHz down 9 dB", pid)
	near("left", l-l0, -9)
	near("right", rr-r0, -9)

	r.Set(Sound{Mono: true})
	time.Sleep(time.Second)
	l, rr = measure("mono", pid)
	near("left", l-l0, 20*math.Log10(0.75))
	near("right", rr-l, 0)

	// Taken at half volume, it is brought up; at the least the tone would be
	// louder than a song can be, and is kept back.
	r.Volume(50, 100)
	time.Sleep(time.Second)
	up, _ := measure("said to be at half", pid)
	near("left", up-l, -20*math.Log10(float64(volumeGain(50))))
	r.Volume(QuietVolume, 100)
	time.Sleep(time.Second)
	if up, _ = measure("said to be quiet", pid); up > -100 {
		t.Error("brought up far too loud")
	}
	r.Volume(100, 100)

	r.Set(Sound{})
	time.Sleep(time.Second)
	if l, _ = measure("switched off", pid); l > -100 {
		t.Error("aria.fm still plays it")
	}
	l, rr = measure("and the player itself")
	near("left", l-l0, 0)
	near("right", rr-r0, 0)

	select {
	case b := <-blocked:
		t.Errorf("said to be blocked: %v", b)
	default:
	}
}
