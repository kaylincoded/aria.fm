package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// NowPlayingBar's seek input commits a keyboard change on key-up
// (`onKeyUp`: ArrowLeft or ArrowRight → commitSeek), as it commits a drag on
// pointer-up: one Seek for a held arrow, not one per repeat
// (aria.fm-i24e.19.47).
func TestHeldArrowOnTheFocusedSeekLineSeeksOnce(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	pbQuiet(calls)
	at := s.st.positionMs(ttNow(tt))
	// The key held: five presses and no release, as a keyboard repeats.
	for range 5 {
		tt.KeyPress(0, ui.KeyRight)
		tt.Frame()
	}
	pbQuiet(calls)
	if len(rec.seeks) != 0 {
		t.Errorf("with the arrow still held, %d seeks have gone out: %v", len(rec.seeks), rec.seeks)
	}
	tt.KeyRelease(0, ui.KeyRight)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 {
		t.Fatalf("an arrow held for five steps on the focused seek line sent seeks %v; want one, on key-up", rec.seeks)
	}
	// The slider's own step, five times, from where it stood.
	if got := rec.seeks[0]; got < at+5000 || got >= at+6000 {
		t.Errorf("the seek went to %d, want five 1s steps from %d", got, at)
	}
	if s.st.dragging {
		t.Errorf("after key-up the line is still held")
	}
	if pos := s.st.positionMs(ttNow(tt)); pos < at+5000 || pos >= at+6000 {
		t.Errorf("the clock is at %d after the seek", pos)
	}
}

// A key-up that never comes (the focus moved on with the arrow still down)
// doesn't leave the line held: the change commits as the focus leaves.
func TestArrowHeldOnTheSeekLineThenTabbedAway(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	pbQuiet(calls)
	tt.KeyPress(0, ui.KeyRight)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyTab)
	settle(tt)
	pbQuiet(calls)
	if tt.Focused("Seek") {
		t.Fatal("setup: the seek line still has the focus")
	}
	if len(rec.seeks) != 1 || s.st.dragging {
		t.Errorf("after the focus left with an arrow down: seeks %v, line held %v; want one seek and the line let go", rec.seeks, s.st.dragging)
	}
}

// A tap quick enough that the key is up before the frame that sees the
// change is built: it commits in that frame, and doesn't wait for a key-up
// that has already been.
func TestArrowTappedBetweenFrames(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	pbQuiet(calls)
	// The key down and up in one step, before any frame between them:
	// 1.0 hands both to the line's handler at once (aria.fm-gt8g).
	tt.Key(0, ui.KeyRight)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || s.st.dragging {
		t.Errorf("a tap between frames: seeks %v, line held %v; want one seek and the line let go", rec.seeks, s.st.dragging)
	}
}
