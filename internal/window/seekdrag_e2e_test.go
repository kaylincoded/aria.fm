package window

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"time"
)

// e2e/progress-glide.spec.ts's drags: a drag that leaves the bar vertically
// still owns it and commits on release, and while held the line stays where
// the pointer put it however the clock moves.
func TestSeekDragOwnsTheBar(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r, _ := tt.Find("Seek")
	y := r.Y + r.H/2
	drain(calls)
	tt.MoveTo(ui.Point{X: r.X + r.W*0.75, Y: y})
	tt.Press(ui.Point{X: r.X + r.W*0.75, Y: y}, 0)
	tt.Frame()
	held := s.st.seeking
	tt.Advance(2 * time.Second) // the clock runs on; the drag holds
	tt.Frame()
	if s.st.seeking != held {
		t.Errorf("held at %v, the line moved to %v under the drag", held, s.st.seeking)
	}
	// Up and off the bar, back to 30% across: still the drag's.
	tt.MoveTo(ui.Point{X: r.X + r.W*0.3, Y: y - 220})
	tt.Frame()
	dur := float64(s.st.durationMs())
	if f := s.st.seeking / dur; f > 0.35 || f < 0.25 {
		t.Errorf("off the bar at 30%%, the drag reads %.2f", f)
	}
	tt.Release(ui.Point{X: r.X + r.W*0.3, Y: y - 220})
	got := takeCalls(tt, calls)
	if !hasCall(got, "seek") {
		t.Errorf("a release off the bar sent %q, no seek", got)
	}
}
