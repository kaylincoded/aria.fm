package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ZoomHud.tsx: the readout slides back up out of the window when its hold
// ends, rather than vanishing, and once it has shown, every later readout
// slides down into place. With less motion asked for it comes and goes at
// once.
func TestZoomReadoutSlides(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		if reduced {
			tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
		}
		at := func() (float32, bool) {
			r, ok := tt.Find("Scale:")
			return r.Y, ok
		}
		tt.Key(ui.Cmd, ui.KeyEqual)
		settle(tt)
		rest, ok := at()
		if !ok {
			t.Fatalf("reduced=%v: no readout after a step", reduced)
		}
		tt.Advance(zoomHold + 100*time.Millisecond)
		tt.Frame()
		y, ok := at()
		switch {
		case reduced && ok:
			t.Error("reduced motion: the readout is still up 100ms after its hold")
		case !reduced && !ok:
			t.Error("100ms after its hold the readout is gone: it vanished instead of sliding out")
		case !reduced && y >= rest:
			t.Errorf("100ms after its hold the readout is at %v, its resting %v: it has not started out", y, rest)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if _, ok := at(); ok {
			t.Errorf("reduced=%v: the readout is still there a second after it left", reduced)
		}

		tt.Key(ui.Cmd, ui.KeyMinus)
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		y, ok = at()
		tt.Advance(time.Second)
		tt.Frame()
		rest, _ = at()
		switch {
		case !ok:
			t.Errorf("reduced=%v: no readout 60ms after the second step", reduced)
		case reduced && y != rest:
			t.Errorf("reduced motion: 60ms in the readout is at %v, want its resting %v at once", y, rest)
		case !reduced && y >= rest:
			t.Errorf("60ms after the second step the readout is at %v, its resting %v: it jumped in", y, rest)
		}
	}
}
