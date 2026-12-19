package window

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"time"
)

// e2e/progress-glide.spec.ts: a wheel seek lands at once and reaches the
// backend. NowPlayingBar's wheelSeek: 5s a notch from the clock, wheel up
// forward, the line moving at once and the seek sent 250ms after the last
// notch, so a spin of the wheel is one seek.
func TestWheelSeek(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Seek")
	if !ok {
		t.Fatal("no seek line")
	}
	drain(calls)
	at := s.st.positionMs(ttNow(tt))
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, -100) // up: forward
	tt.Frame()
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, -100)
	tt.Frame()
	if pos := s.st.positionMs(ttNow(tt)); pos < at+10_000 || pos > at+10_500 {
		t.Errorf("two notches up moved %d → %d, want +10s at once", at, pos)
	}
	if len(calls) != 0 {
		t.Fatalf("a seek went out before the notches settled: %q", <-calls)
	}
	tt.Advance(300 * time.Millisecond)
	settle(tt)
	n := 0
	for len(calls) > 0 {
		if <-calls == "seek" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d seeks after two notches, want one", n)
	}
}
