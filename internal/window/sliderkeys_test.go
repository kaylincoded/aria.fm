package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Chromium steps a range input one step on an arrow whatever modifiers are
// held: Shift, Ctrl, Alt, Meta and their combinations, on the bar's sliders
// and on Preferences' cache limit and EQ faders alike (read in headless
// Chromium 153 on the inputs as the TSX writes them). useGlobalShortcuts
// leaves a focused range its arrows before anything else, Alt+← included
// (useGlobalShortcuts.ts:127, ahead of :138). Here only Shift stepped, and
// only on the bar's two (aria.fm-i24e.33).
var sliderModCases = []struct {
	name string
	mods ui.Modifiers
}{
	{"Shift", ui.Shift}, {"Ctrl", ui.Ctrl}, {"Alt", ui.Alt}, {"Super", ui.Super},
	{"Ctrl+Shift", ui.Ctrl | ui.Shift}, {"Alt+Shift", ui.Alt | ui.Shift},
}

var sliderArrows = []struct {
	name string
	key  ui.Key
	by   float64
}{{"→", ui.KeyRight, 1}, {"←", ui.KeyLeft, -1}, {"↑", ui.KeyUp, 1}, {"↓", ui.KeyDown, -1}}

func TestEveryModifiedArrowStepsTheVolume(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	// A page to go back to, so that Alt+← has something it could do.
	edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settleMotion(tt)
	r := found(t, tt, "Volume")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	pbQuiet(calls)
	if !tt.Focused("Volume") || !s.nav.canBack() {
		t.Fatal("setup: the volume slider doesn't have the focus, or there is no page to go back to")
	}
	for _, m := range sliderModCases {
		for _, a := range sliderArrows {
			was := s.st.volume
			tt.Key(m.mods, a.key)
			settle(tt)
			if got := pbQuiet(calls); s.st.volume != was+a.by || !hasCall(got, "volume") {
				t.Errorf("%s+%s on the focused volume slider: volume %v to %v, calls %q; a browser steps it by %v and the 0.8.x app sends it",
					m.name, a.name, was, s.st.volume, got, a.by)
			}
		}
	}
	if s.nav.current().kind != "album" {
		t.Errorf("Alt+← on the focused volume slider went back to %q; the 0.8.x app leaves a focused range its arrows", s.nav.current().kind)
	}
}

func TestEveryModifiedArrowStepsTheSeekLine(t *testing.T) {
	for _, m := range sliderModCases {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		rec := &pbSeeks{Backend: s.b}
		s.b = rec
		focusSeek(t, tt)
		pbQuiet(calls)
		at := s.st.positionMs(ttNow(tt))
		tt.Key(m.mods, ui.KeyRight)
		settle(tt)
		pbQuiet(calls)
		if len(rec.seeks) != 1 || rec.seeks[0] < at+1000 || rec.seeks[0] >= at+2000 {
			t.Errorf("%s+→ on the focused seek line from %d sent seeks %v; a browser steps it one second, committed on key-up", m.name, at, rec.seeks)
		}
	}
}

// focusAt clicks the middle of r and checks the slider named name has
// the focus after it.
func focusAt(t *testing.T, tt *ui.Tester, r ui.Rect, name string) {
	t.Helper()
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	if !tt.Focused(name) {
		t.Fatalf("setup: %q doesn't have the focus", name)
	}
}

func TestEveryModifiedArrowStepsTheCacheLimit(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	edit(s, tt, func() { s.prefs().tab = "cache" })
	settle(tt)
	focusAt(t, tt, cacheSliderBox(t, tt), "Audio cache limit")
	p := s.prefs()
	for _, m := range sliderModCases {
		for _, a := range sliderArrows {
			was := p.draftGiB
			tt.Key(m.mods, a.key)
			settle(tt)
			if p.draftGiB != was+a.by {
				t.Errorf("%s+%s on the focused cache limit: %v GiB to %v; a browser steps it by %v", m.name, a.name, was, p.draftGiB, a.by)
			}
		}
	}
}

func TestEveryModifiedArrowStepsAnEQFader(t *testing.T) {
	s, tt, calls := eqOnPlayback(t)
	p := s.prefs()
	const band = 3
	name := bandLabel(bandAt(s.b.GetEQBands(), band)) + " Hz gain"
	r := found(t, tt, name)
	focusAt(t, tt, r, name)
	tt.Advance(time.Second) // the click's own save
	settle(tt)
	eqCalls(calls)
	for _, m := range sliderModCases {
		for _, a := range sliderArrows {
			was := p.gains[band]
			tt.Key(m.mods, a.key)
			settle(tt)
			tt.Advance(time.Second) // the save's debounce
			settle(tt)
			if got := eqCalls(calls); p.gains[band] != was+a.by*0.5 || len(got) != 1 || got[0] != "set-eq:custom" {
				t.Errorf("%s+%s on the focused %s fader: %v dB to %v, SetEQ calls %q; a browser steps it by %v and the 0.8.x app saves it",
					m.name, a.name, name, was, p.gains[band], got, a.by*0.5)
			}
		}
	}
}

// NowPlayingBar's seek input commits on ArrowLeft or ArrowRight going up
// (`onKeyUp`). Here any key going up committed, so with Shift+→ held and
// Shift let go of first the step was sent while → was still down and
// stepping (aria.fm-i24e.33).
func TestSeekLineCommitsOnTheArrowGoingUp(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	pbQuiet(calls)
	at := s.st.positionMs(ttNow(tt))
	tt.KeyPress(0, ui.KeyRight)
	settle(tt)
	// Another key goes up while the arrow is held.
	tt.KeyPress(0, ui.KeyA)
	tt.KeyRelease(0, ui.KeyA)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 0 {
		t.Fatalf("a key other than the arrow going up committed seeks %v while → was held", rec.seeks)
	}
	if !s.st.dragging {
		t.Fatal("the held step is no longer held")
	}
	tt.KeyRelease(0, ui.KeyRight)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || rec.seeks[0] < at+1000 || rec.seeks[0] >= at+2000 {
		t.Errorf("→ going up sent seeks %v; want one, a second on from %d", rec.seeks, at)
	}
}
