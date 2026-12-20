package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// NowPlayingBar's wheelVolume (aria.fm-cb0f.23): a wheel event on the volume
// slider is 5 points, up louder, clamped to 0..100, and goes out at once —
// the path is local, so it isn't debounced as the seek is.
func TestWheelVolume(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("no volume slider")
	}
	edit(s, tt, func() { s.st.volume = 50 })
	tt.Frame()
	drain(calls)
	scroll := func(dy float32) {
		tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, dy)
		tt.Frame()
	}
	scroll(-100) // up: louder
	if s.st.volume != 55 {
		t.Errorf("one notch up: volume %v, want 55", s.st.volume)
	}
	scroll(100)
	scroll(100)
	if s.st.volume != 45 {
		t.Errorf("two notches down: volume %v, want 45", s.st.volume)
	}
	// Each notch's call goes to the backend on its own goroutine, so they
	// are waited for, not counted as they stand (aria.fm-5ipr).
	for range 3 {
		awaitCall(t, calls, "volume")
	}
	settle(tt)
	for len(calls) > 0 {
		if <-calls == "volume" {
			t.Error("more than three volume calls for three notches")
		}
	}
	edit(s, tt, func() { s.st.volume = 98 })
	scroll(-100)
	if s.st.volume != 100 {
		t.Errorf("a notch up from 98: volume %v, want 100 (clamped)", s.st.volume)
	}
	edit(s, tt, func() { s.st.volume = 3 })
	scroll(100)
	if s.st.volume != 0 {
		t.Errorf("a notch down from 3: volume %v, want 0 (clamped)", s.st.volume)
	}
}
