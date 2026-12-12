package main

import (
	"fmt"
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

// A resize dragged pixel by pixel makes nothing anew: every step of the
// layout past sm is a binding (mygo warned of 545 nodes made anew on each
// step while the calendar's width was in the layout key, and later of the
// tracks' pairing and the charts' form, made anew at their breakpoints).
func TestAResizeRemakesOnlyAtBreakpoints(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	settle(t, tt, s, "Top artists")
	pages, before, steps := s.layouts, len(tt.Remakes()), 0
	for w := float32(1600); w >= 900; w -= 3 {
		tt.Resize(w, 1000)
		tt.Frame()
		steps++
	}
	// 1600 to 900 crosses no sm: the page itself is never made anew, and
	// no section is either.
	if made := s.layouts - pages; made != 0 {
		t.Errorf("the whole page was made anew %d times over %d resize steps", made, steps)
	}
	for _, rm := range tt.Remakes()[before:] {
		if rm.Remade() {
			t.Errorf("%s made %d nodes anew in a resize", rm.At, rm.Made)
		}
	}
}

// churn is mygo's own warning, asked of a Tester: a place whose Dynamic or
// DynamicOn made over 100 nodes anew three times in a row, each within
// 250ms of the one before, at 144 frames a second. mygo only logs it in a
// window; here it fails the test, so the port's tests catch what a
// dragged resize would show (aria.fm-gt8g.1).
func churn(tt *ui.Tester) []string {
	const budget, streak, window = 100, 3, 36 // window: frames in 250ms at 144 a second
	type site struct{ run, last int }
	sites := map[string]*site{}
	var out []string
	for _, rm := range tt.Remakes() {
		if !rm.Remade() || rm.Inside != "" || rm.Made <= budget {
			continue
		}
		st := sites[rm.At]
		if st == nil {
			st = &site{last: -window - 1}
			sites[rm.At] = st
		}
		if rm.Frame-st.last <= window {
			st.run++
		} else {
			st.run = 1
		}
		st.last = rm.Frame
		if st.run == streak {
			out = append(out, fmt.Sprintf("%s made %d nodes anew, %d times in a row", rm.At, rm.Made, streak))
		}
	}
	return out
}

// A resize at any speed, scrolled to the calendar as the owner was, trips
// none of mygo's churn warnings. A window draws a frame as the pointer
// moves, so a quick drag crosses tens of pixels a frame: 700px in half a
// second is 24px a frame at 60 a second.
func TestAQuickResizeChurnsNothing(t *testing.T) {
	for _, step := range []float32{4, 24, 60} {
		t.Run(fmt.Sprintf("%vpx a frame", step), func(t *testing.T) {
			s := spikeShell(t)
			tt := ui.NewTester(s.root, 1600, 1000)
			settle(t, tt, s, "")
			tt.Wheel(ui.Point{X: 800, Y: 600}, 0, 2000, true, 0)
			tt.Frame()
			for range 2 {
				for w := float32(1600); w >= 700; w -= step {
					tt.Resize(w, 1000)
					tt.Frame()
				}
				for w := float32(700); w <= 1600; w += step {
					tt.Resize(w, 1000)
					tt.Frame()
				}
			}
			for _, c := range churn(tt) {
				t.Error(c)
			}
		})
	}
}

// The artists' and albums' cards are as many to a row as fit at least
// cardMin wide each, two at the least, and keep their column's width at
// the left when the period has fewer than fit. ']' and '[' change the
// least width by 10, which the header reads out (aria.fm-gt8g.1).
func TestStatsCardsSizeByAMinimumWidth(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 2410, 1000)
	defer tt.Close()
	settle(t, tt, s, "Top artists")
	first, ok := tt.Find("Dayseeker")
	second, ok2 := tt.Find("Holding Absence")
	if !ok || !ok2 {
		t.Fatalf("no artist cards; texts %q", tt.Texts())
	}
	if first.W < 210 || first.W > 240 {
		t.Errorf("at 2410 a card is %.1f wide, want 210 to 240", first.W)
	}
	if gap := second.X - first.X - first.W; gap < 19.5 || gap > 20.5 {
		t.Errorf("cards %.1f apart, want 20", gap)
	}
	if left := first.X; left != libraryPadX(2410) {
		t.Errorf("the first card is at %.1f, want the page's padding %v", left, libraryPadX(2410))
	}
	if !tt.HasText("card ≥ 210 px") {
		t.Errorf("no readout of the cards' least width; texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyBracketRight)
	tt.Key(0, ui.KeyBracketRight)
	if v := s.cardMin.Peek(); v != 230 || !tt.HasText("card ≥ 230 px") {
		t.Errorf("']' twice: least %v, want 230", v)
	}
	if w, _ := tt.Find("Dayseeker"); w.W < 230 {
		t.Errorf("at least 230, a card is %.1f wide", w.W)
	}
	for range 30 {
		tt.Key(0, ui.KeyBracketLeft)
	}
	if v := s.cardMin.Peek(); v != statsCardLeast {
		t.Errorf("'[' 30 times: least %v, want %v", v, float32(statsCardLeast))
	}
	save(t, tt, "cards-2410.png")

	for _, c := range []struct {
		w    float32
		cols int
	}{{420, 2}, {2410, 10}, {3840, 16}} {
		if n := statsColumns(c.w, statsCardMin); n != c.cols {
			t.Errorf("at %v, %d columns, want %d", c.w, n, c.cols)
		}
	}
	tt.Resize(420, 1000)
	s.cardMin.Set(statsCardMin)
	settle(t, tt, s, "Top artists")
	a, _ := tt.Find("Dayseeker")
	b, _ := tt.Find("Holding Absence")
	if b.X <= a.X {
		t.Errorf("at 420: cards at %v and %v", a, b)
	}
	if per := (statsInner(420) - 20) / 2; a.W < per-1 || a.W > per+1 {
		t.Errorf("at 420 a card is %.1f wide, want two to a row, %.1f", a.W, per)
	}
	save(t, tt, "cards-420.png")
}
