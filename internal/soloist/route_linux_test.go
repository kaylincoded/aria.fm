package soloist

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheProgramPlaysIntoTheRoute(t *testing.T) {
	h, b := installed(t)
	p, err := h.Start(t.Context(), b, "aria.fm", Options{Route: &Route{name: "eq-1"}, Loudness: "quiet"}, func(Status) {})
	if err != nil {
		t.Fatal(err)
	}
	p.Stop()
	args, _ := os.ReadFile(filepath.Join(h.data(), "args"))
	if !strings.Contains(string(args), "--volume-normalization quiet") {
		t.Errorf("started with %s", args)
	}
	props, _ := os.ReadFile(filepath.Join(h.data(), "props"))
	if !strings.Contains(string(props), "target.object = eq-1 ") {
		t.Errorf("its stream's properties are %s", props)
	}
}

func TestWhatTheRouteIsToldOfASound(t *testing.T) {
	for _, c := range []struct {
		s    Sound
		want []string
	}{
		{Sound{}, []string{`"band0L:Gain" 0.000000`, `"outL:Gain 1" 1.000000`, `"outL:Gain 2" 0.000000`, `"outR:Gain 1" 0.000000`, `"outR:Gain 2" 1.000000`}},
		{Sound{Mono: true}, []string{`"outL:Gain 1" 0.500000`, `"outL:Gain 2" 0.500000`, `"outR:Gain 1" 0.500000`, `"outR:Gain 2" 0.500000`}},
		// A cut is not made up for, and no gain goes past what a band takes.
		{Sound{Gains: []float64{-99}}, []string{`"band0L:Gain" -12.000000`, `"band0R:Gain" -12.000000`, `"outL:Gain 1" 1.000000`}},
	} {
		got := routeParams(c.s)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%+v: no %s in %s", c.s, w, got)
			}
		}
	}
	// A boost is, so that it does not clip.
	if got := routeParams(Sound{Gains: []float64{0, 0, 0, 0, 0, 6}}); !strings.Contains(got, `"outL:Gain 1" 0.501`) {
		t.Errorf("a boost of 6 dB: %s", got)
	}
}

// TestLiveRoute measures a real route with a tone nobody hears:
// ARIA_ROUTE_LIVE=1 go test ./internal/soloist -run LiveRoute -v
func TestLiveRoute(t *testing.T) {
	if os.Getenv("ARIA_ROUTE_LIVE") == "" {
		t.Skip("needs PipeWire")
	}
	const sink = "aria_route_test"
	mod, err := exec.Command("pactl", "load-module", "module-null-sink", "sink_name="+sink).Output()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = exec.Command("pactl", "unload-module", strings.TrimSpace(string(mod))).Run() }()
	t.Setenv("PIPEWIRE_NODE", sink) // the route's way out
	r, err := Home{Root: t.TempDir()}.OpenRoute(t.Context(), Sound{}, nil, nil)
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	defer r.Close()

	// 1 kHz on the left alone.
	raw := make([]byte, 0, 48000*4*30)
	for i := range 48000 * 30 {
		raw = binary.LittleEndian.AppendUint16(raw, uint16(int16(3000*math.Sin(2*math.Pi*1000*float64(i)/48000))))
		raw = append(raw, 0, 0)
	}
	tone := filepath.Join(t.TempDir(), "tone.raw")
	_ = os.WriteFile(tone, raw, 0o600)
	play := exec.CommandContext(t.Context(), "pw-cat", "-p", "--raw", "--format", "s16", "--rate", "48000", "--channels", "2", "--target", r.name, tone)
	play.Env = append(os.Environ(), "PIPEWIRE_NODE="+r.name)
	if err := play.Start(); err != nil {
		t.Fatal(err)
	}
	level := func() (l, r float64) {
		time.Sleep(700 * time.Millisecond)
		rec := exec.Command("timeout", "0.8", "parecord", "-d", sink+".monitor", "--format=s16le", "--rate=48000", "--channels=2", "--raw", "--latency-msec=50")
		out, _ := rec.Output()
		out = out[len(out)/2&^3:]
		for i := 0; i+4 <= len(out); i += 4 {
			a, b := float64(int16(binary.LittleEndian.Uint16(out[i:]))), float64(int16(binary.LittleEndian.Uint16(out[i+2:])))
			l, r = l+a*a, r+b*b
		}
		db := func(sum float64) float64 {
			return 10 * math.Log10(sum/float64(len(out)/4)/(3000*3000/2)+1e-9)
		}
		return db(l), db(r)
	}
	check := func(what string, wl, wr float64) {
		t.Helper()
		l, r := level()
		t.Logf("%-28s left %6.2f dB, right %6.2f dB", what, l, r)
		if math.Abs(l-wl) > 0.3 || math.Abs(r-wr) > 0.3 && !(wr < -60 && r < -60) {
			t.Errorf("%s: %.2f and %.2f dB, want %.2f and %.2f", what, l, r, wl, wr)
		}
	}
	check("flat", 0, -90)
	r.Set(Sound{Gains: []float64{0, 0, 0, 0, 0, -9}})
	check("1 kHz down 9", -9, -90)
	r.Set(Sound{Gains: []float64{0, 0, 0, 0, 0, 6}})
	check("1 kHz up 6, made up for", 0, -90)
	r.Set(Sound{Mono: true})
	check("mono", -6.02, -6.02)
	if err := exec.Command("pkill", "-KILL", "-f", r.conf).Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	check("after its process was killed", -6.02, -6.02)
}
