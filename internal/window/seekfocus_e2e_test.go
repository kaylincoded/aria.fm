package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// e2e/seek-focus.spec.ts (aria.fm-yvdb): the seek line never keeps the
// keyboard after a pointer seek, a focused one doesn't swallow Space, and
// an arrow on it steps once — its own step, not the window's 5s as well.

// takeCalls drains what has been asked of the backend so far.
func takeCalls(tt *ui.Tester, calls chan string) []string {
	settle(tt)
	var out []string
	for len(calls) > 0 {
		out = append(out, <-calls)
	}
	return out
}

func hasCall(calls []string, want string) bool {
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}

// space still pauses after a drag on the seek bar
func TestSpacePausesAfterASeekDrag(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Seek")
	if !ok {
		t.Fatal("no seek line")
	}
	y := r.Y + r.H/2
	tt.MoveTo(ui.Point{X: r.X + r.W*0.3, Y: y})
	tt.Press(ui.Point{X: r.X + r.W*0.3, Y: y}, 0)
	tt.MoveTo(ui.Point{X: r.X + r.W*0.6, Y: y})
	tt.Release(ui.Point{X: r.X + r.W*0.6, Y: y})
	if got := takeCalls(tt, calls); !hasCall(got, "seek") {
		t.Fatalf("the drag sent %q, no seek", got)
	}
	if tt.Focused("Seek") {
		t.Error("a drag left the seek line holding the focus")
	}
	tt.Key(0, ui.KeySpace)
	if got := takeCalls(tt, calls); !hasCall(got, "pause") || s.st.playing {
		t.Errorf("Space after a drag sent %q", got)
	}
}

// focusSeek tabs until the seek line holds the keyboard focus: backward,
// as the bar is the last thing in the window and the library's rows hold
// dozens of stops before it.
func focusSeek(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for range 60 {
		tt.Key(ui.Shift, ui.KeyTab)
		tt.Frame()
		if tt.Focused("Seek") {
			return
		}
	}
	t.Fatal("Tab never reached the seek line")
}

// space pauses while the seek bar holds keyboard focus; the seek bar is
// still reachable by keyboard
func TestSpacePausesWithTheSeekLineFocused(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	focusSeek(t, tt)
	takeCalls(tt, calls)
	tt.Key(0, ui.KeySpace)
	if got := takeCalls(tt, calls); !hasCall(got, "pause") || s.st.playing {
		t.Errorf("Space on the focused seek line sent %q", got)
	}
}

// an arrow on the focused seek bar steps once, not twice
func TestArrowOnTheFocusedSeekLineStepsOnce(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	focusSeek(t, tt)
	takeCalls(tt, calls)
	at := s.st.positionMs(ttNow(tt))
	tt.Key(0, ui.KeyRight)
	got := takeCalls(tt, calls)
	n := 0
	for _, c := range got {
		if c == "seek" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("Right on the focused seek line sent %q: want one seek", got)
	}
	// The slider's own step (1000) from where it stood, not the window's +5s.
	if pos := s.st.positionMs(ttNow(tt)); pos < at+1000 || pos >= at+2000 {
		t.Errorf("stepped from %d to %d, want one 1s step", at, pos)
	}
}
