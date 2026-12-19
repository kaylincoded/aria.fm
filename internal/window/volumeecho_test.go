package window

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"time"

	"aria.fm/app"
)

// NowPlayingBar.tsx:183-211 (aria.fm-i24e.19.47): volume:local carries
// MPRIS and media-key changes, and the slider's own echo, since
// app.SetVolume emits what it was given. The bar ignores the event for a
// second after the listener last touched the slider (volumeInteractRef),
// and for nothing else.

// A media-key change while the SEEK line is held is not the volume
// slider's business: the port dropped it on the seek line's drag flag.
func TestVolumeEventDuringASeekDrag(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	r, _ := tt.Find("Seek")
	y := r.Y + r.H/2
	tt.MoveTo(ui.Point{X: r.X + r.W*0.5, Y: y})
	tt.Press(ui.Point{X: r.X + r.W*0.5, Y: y}, 0)
	tt.Frame()
	if !s.st.dragging {
		t.Fatal("setup: the seek line isn't held")
	}
	pbEmitter(s).Emit(app.WireEvent("volume:local", 30))
	settle(tt)
	tt.Release(ui.Point{X: r.X + r.W*0.5, Y: y})
	settle(tt)
	if s.st.volume != 30 {
		t.Errorf("a media-key volume change during a seek drag was dropped: slider at %v, player at 30", s.st.volume)
	}
}

// The slider's own echo: one that lands after a later notch must not step
// the slider back, or the next notch counts from the stale value. The
// echoes go through the real emitter, in order; only the first is late.
func TestVolumeEchoAfterALaterNotch(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	r, _ := tt.Find("Volume")
	edit(s, tt, func() { s.st.volume = 50 })
	tt.Frame()
	drain(calls)
	notch := func() {
		tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, -100)
		tt.Frame()
	}
	notch() // 55; the backend echoes 55
	notch() // 60; the backend echoes 60
	e.Emit(app.WireEvent("volume:local", 55))
	landUpdate(<-testUpdates) // the first echo lands here, after the second notch
	tt.Frame()
	if s.st.volume != 60 {
		t.Errorf("a late echo of 55 stepped the slider back from 60 to %v", s.st.volume)
	}
	notch() // the third notch
	e.Emit(app.WireEvent("volume:local", 60))
	landUpdate(<-testUpdates)
	tt.Frame()
	if s.st.volume != 65 {
		t.Errorf("three notches up from 50 end at %v, want 65 (TSX ignores its own echo for 1s)", s.st.volume)
	}
}

// A second after the last touch the event is the player's word again, and
// a drag of the slider is a touch as a notch is.
func TestVolumeEventAfterTheWindow(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	r, _ := tt.Find("Volume")
	drain(calls)
	tt.ClickAt(ui.Point{X: r.X + r.W*0.25, Y: r.Y + r.H/2})
	settle(tt)
	set := s.st.volume
	if set > 40 {
		t.Fatalf("setup: a click a quarter along the slider left it at %v", set)
	}
	e.Emit(app.WireEvent("volume:local", 90))
	settle(tt)
	if s.st.volume != set {
		t.Errorf("an event inside the second after a click moved the slider %v → %v", set, s.st.volume)
	}
	// The second passes.
	edit(s, tt, func() { s.st.volumeTouched = s.st.volumeTouched.Add(-volumeEchoWindow) })
	e.Emit(app.WireEvent("volume:local", 90))
	settle(tt)
	if s.st.volume != 90 {
		t.Errorf("an event more than a second after the last touch was ignored: slider at %v", s.st.volume)
	}
	if time.Since(s.st.volumeTouched) < volumeEchoWindow {
		t.Errorf("an event counted as a touch")
	}
}
