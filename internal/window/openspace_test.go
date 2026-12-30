package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A window takes the keyboard as it opens, so a space being typed in
// another app lands in it: for its first second it is not a play
// (aria.fm-se5c).
func TestSpaceAsTheWindowOpensPlaysNothing(t *testing.T) {
	_, _, _ = newTestShell(t, 1280, 800, true) // the harness's fixture and fonts
	calls := make(chan string, 64)
	f := newFixture()
	f.calls = calls
	s := newShell(f, func(fn func()) { testUpdates <- fn })
	testShell = s
	s.windowOpening = true // as newMainWindow leaves it
	tt, start := newTesterNow(t, s.view, 1280, 800)
	fixtureOn(s, start, true)
	tt.Frame()
	drain(calls)
	opened := s.spaceFrom.Add(-spaceOpenGrace)
	if s.windowOpening || opened.Before(start) {
		t.Fatalf("setup: the first frame did not start the grace (from %v)", s.spaceFrom)
	}

	// Two of them, the second one the latch would hold back until after
	// the grace.
	advanceTo(tt, opened.Add(500*time.Millisecond))
	tt.Key(0, ui.KeySpace)
	advanceTo(tt, opened.Add(930*time.Millisecond))
	tt.Key(0, ui.KeySpace)
	advanceTo(tt, opened.Add(1500*time.Millisecond))
	settle(tt)
	if got := pbQuiet(calls); len(got) != 0 {
		t.Errorf("Space in the window's first second called %q, want nothing", got)
	}

	tt.Key(0, ui.KeySpace)
	advance(tt, 200*time.Millisecond)
	settle(tt)
	if got := pbQuiet(calls); len(got) != 1 || got[0] != "play" {
		t.Errorf("Space after it called %q, want one play", got)
	}
}
