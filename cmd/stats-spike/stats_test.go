package main

import (
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// shots is where the spike's renders go, to be looked at without opening
// a window (aria.fm-gt8g.1).
var shots = os.Getenv("STATS_SPIKE_SHOTS")

// spikeEnd is the fixture's "now": the same plays on every run.
var spikeEnd = time.Date(2026, 12, 11, 21, 30, 0, 0, time.Local)

var spikeStore *history.Store

func spikeShell(t testing.TB) *Shell {
	t.Helper()
	RegisterFonts()
	if spikeStore == nil {
		st, err := statsLog(spikeEnd)
		if err != nil {
			t.Fatal(err)
		}
		spikeStore = st
	}
	return newShell(spikeStore, spikeEnd)
}

// settle runs frames until the Overview's answer has landed and nothing
// more is posted: the fetch runs on a goroutine of its own.
func settle(t testing.TB, tt *ui.Tester, s *Shell, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if s.wanted == s.drawn && !tt.FrameRequested() && (want == "" || tt.HasText(want)) {
			tt.Frame()
			if !tt.FrameRequested() {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %q after 5s; texts %q", want, tt.Texts())
		}
		runtime.Gosched()
	}
}

func save(t testing.TB, tt *ui.Tester, name string) {
	t.Helper()
	if shots == "" {
		return
	}
	if err := os.MkdirAll(shots, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(shots, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// The Overview draws its header, totals, top lists and charts from the
// play log, and its period and order switch it (aria.fm-gt8g.1).
func TestStatsOverviewRendersAndSwitches(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	defer tt.Close()
	settle(t, tt, s, "Top artists")
	for _, want := range []string{"Stats", "OVERVIEW", "4 weeks", "All time", "Plays", "Time", "MINUTES", "ALBUMS", "Top tracks", "Top albums", "Play top"} {
		if !tt.HasText(want) {
			t.Errorf("no %q on the Overview; texts %q", want, tt.Texts())
		}
	}
	save(t, tt, "overview-4w.png")

	if err := tt.Click("Time"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, s, " min")
	if s.by.Peek() != history.ByTime {
		t.Errorf("Time chose %v", s.by.Peek())
	}
	save(t, tt, "overview-4w-time.png")

	for _, sp := range statsSpans {
		if err := tt.Click(sp.label); err != nil {
			t.Fatal(err)
		}
		settle(t, tt, s, "Top artists")
		if s.span.Peek() != sp.span {
			t.Errorf("%s chose %v", sp.label, s.span.Peek())
		}
		if sp.before != "" && !tt.HasText(sp.before) {
			t.Errorf("%s: no %q; texts %q", sp.label, sp.before, tt.Texts())
		}
	}
	save(t, tt, "overview-alltime-time.png")

	// Scrolled to the charts.
	tt.Wheel(ui.Point{X: 800, Y: 600}, 0, 2000, true, 0)
	settle(t, tt, s, "")
	save(t, tt, "overview-alltime-scrolled.png")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %v", w)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %v", e)
	}
	big := 0
	for _, r := range tt.Remakes() {
		if r.Made > 100 {
			big++
		}
	}
	t.Logf("remakes: %d, of more than 100 nodes: %d", len(tt.Remakes()), big)
}

// TestStatsLoop is the v0.11 Stats tests' steps, 20 times over, for the
// test-speed comparison (aria.fm-gt8g.1): arrive on the Overview, switch
// Plays/Time, switch each period, read the texts after each.
func TestStatsLoop(t *testing.T) {
	n := 20
	frames := 0
	start := time.Now()
	for range n {
		s := spikeShell(t)
		tt := ui.NewTester(s.root, 1600, 1000)
		settle(t, tt, s, "Top artists")
		for _, by := range []string{"Time", "Plays"} {
			if err := tt.Click(by); err != nil {
				t.Fatal(err)
			}
			settle(t, tt, s, "Top artists")
			_ = tt.Texts()
		}
		for _, sp := range statsSpans {
			if err := tt.Click(sp.label); err != nil {
				t.Fatal(err)
			}
			settle(t, tt, s, "Top artists")
			if _, ok := tt.Find("Top tracks"); !ok {
				t.Fatalf("%s: no Top tracks", sp.label)
			}
			_ = tt.Texts()
		}
		tt.Wheel(ui.Point{X: 800, Y: 600}, 0, 900, true, 0)
		settle(t, tt, s, "")
		frames += tt.Stats().Frames
		tt.Close()
	}
	t.Logf("%d runs in %v, %v a run; %d frames that did work, %v a frame", n, time.Since(start), time.Since(start)/time.Duration(n), frames, time.Since(start)/time.Duration(max(frames, 1)))
}

// TestStatsDamageWalk scrolls the Overview in uneven steps, hovers rows and
// cards, toggles a heart and switches period and order while scrolled: run
// with MYGO_CHECK_DAMAGE=1, every frame is drawn in part and whole and
// compared (aria.fm-gt8g.1, the stray-count ghost).
func TestStatsDamageWalk(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	defer tt.Close()
	settle(t, tt, s, "Top artists")
	at := ui.Point{X: 800, Y: 600}
	for i := range 12 {
		tt.Wheel(at, 0, float32(97+31*i), true, 0)
		tt.MoveTo(ui.Point{X: float32(200 + 97*i), Y: float32(300 + 41*i)})
		tt.Advance(50 * time.Millisecond)
		if i == 4 {
			if err := tt.Click("Time"); err != nil {
				t.Fatal(err)
			}
			settle(t, tt, s, "")
		}
		if i == 7 {
			if err := tt.Click("6 months"); err != nil {
				t.Fatal(err)
			}
			settle(t, tt, s, "")
		}
	}
	for i := range 12 {
		tt.Wheel(at, 0, -float32(113+17*i), true, 0)
		tt.Advance(30 * time.Millisecond)
	}
	if err := tt.Click("Save to Liked Songs"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	for _, sp := range statsSpans {
		if err := tt.Click(sp.label); err != nil {
			t.Fatal(err)
		}
		settle(t, tt, s, "")
		tt.Wheel(at, 0, 400, true, 0)
		tt.Advance(100 * time.Millisecond)
	}
	tt.Resize(900, 1000)
	settle(t, tt, s, "")
	save(t, tt, "overview-900.png")
	tt.Resize(1600, 1000)
	settle(t, tt, s, "")
	save(t, tt, "overview-after-walk.png")
}

// A resize dragged pixel by pixel makes the page anew only where a
// breakpoint is crossed, not on each step (mygo warned of 545 nodes made
// anew on each step while the calendar's width was in the layout key).
func TestAResizeRemakesOnlyAtBreakpoints(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	settle(t, tt, s, "")
	pages, sections, steps := s.layouts, s.sections, 0
	for w := float32(1600); w >= 900; w -= 3 {
		tt.Resize(w, 1000)
		tt.Frame()
		steps++
	}
	// 1600 to 900 crosses no sm: the page itself is never made anew. Each
	// section is made anew only at its own steps: a few in all.
	if made := s.layouts - pages; made != 0 {
		t.Errorf("the whole page was made anew %d times over %d resize steps", made, steps)
	}
	t.Logf("sections made anew: %d", s.sections-sections)
	if made := s.sections - sections; made > 12 {
		t.Errorf("sections were made anew %d times over %d resize steps", made, steps)
	}
}
