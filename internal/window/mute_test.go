package window

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// The speaker beside the volume is a button: it takes the volume to
// nothing, and brings it back to where it was (aria.fm-0hrx.13).
func TestTheSpeakerMutesAndUnmutes(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	edit(s, tt, func() { s.st.volume = 70 })
	settle(tt)
	pbQuiet(calls)
	if _, ok := tt.Find("Unmute"); ok {
		t.Fatal("the speaker offers to unmute a volume of 70")
	}
	speaker, slider := buttonBox(t, tt, "Mute"), found(t, tt, "Volume")

	tap(t, tt, "Mute")
	if got := pbQuiet(calls); s.st.volume != 0 || !hasCall(got, "volume") || f.lastVolume.Load() != 0 {
		t.Fatalf("muted: the slider is at %v, the player was sent %d, calls %q", s.st.volume, f.lastVolume.Load(), got)
	}
	if _, ok := tt.Find("Mute"); ok {
		t.Error("muted, the speaker still offers to mute")
	}
	// Nothing moves under the pointer: the button and the slider stand
	// where they stood.
	if now := buttonBox(t, tt, "Unmute"); now != speaker || found(t, tt, "Volume") != slider {
		t.Errorf("muting moved the speaker from %+v to %+v, the slider from %+v to %+v", speaker, now, slider, found(t, tt, "Volume"))
	}

	tap(t, tt, "Unmute")
	if got := pbQuiet(calls); s.st.volume != 70 || !hasCall(got, "volume") || f.lastVolume.Load() != 70 {
		t.Errorf("unmuted: the slider is at %v, the player was sent %d, calls %q; want the 70 there was", s.st.volume, f.lastVolume.Load(), got)
	}
	found(t, tt, "Mute")
}

// The player echoes each volume it is given. The echo of the volume
// before, landing after the mute, does not undo it.
func TestAMuteOutlivesTheEchoOfTheVolumeBefore(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	edit(s, tt, func() { s.st.volume = 70 })
	settle(tt)
	tap(t, tt, "Mute")
	pbQuiet(calls)
	e.Emit(app.WireEvent("volume:local", 70))
	landUpdate(<-testUpdates)
	tt.Frame()
	if s.st.volume != 0 {
		t.Fatalf("an echo of 70 unmuted: the slider is at %v", s.st.volume)
	}
	e.Emit(app.WireEvent("volume:local", 0))
	landUpdate(<-testUpdates)
	tt.Frame()
	tap(t, tt, "Unmute")
	if s.st.volume != 70 {
		t.Errorf("unmuted to %v after the echoes, want 70", s.st.volume)
	}
}

// Muted is the volume at nothing, however it got there: the keys that
// raise the volume unmute, and the speaker then mutes from where they
// left it.
func TestRaisingTheVolumeUnmutes(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.st.volume = 70 })
	settle(tt)
	tap(t, tt, "Mute")
	tt.Key(ui.Ctrl, ui.KeyUp)
	settle(tt)
	pbQuiet(calls)
	if s.st.volume != volumeWheelStep {
		t.Fatalf("Ctrl+Up from nothing left the volume at %v", s.st.volume)
	}
	found(t, tt, "Mute")
	tap(t, tt, "Mute")
	tap(t, tt, "Unmute")
	if s.st.volume != volumeWheelStep {
		t.Errorf("unmuted to %v, want the volume the keys raised it to", s.st.volume)
	}
}

// A drag of the slider down to nothing leaves the volume it began from to
// come back to; a window that opened at nothing comes back to the middle.
func TestUnmutingAVolumeDraggedToNothing(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.st.volume = 60 })
	settle(tt)
	r := found(t, tt, "Volume")
	y := r.Y + r.H/2
	tt.MoveTo(ui.Point{X: r.X + r.W*0.6, Y: y})
	tt.Press(ui.Point{X: r.X + r.W*0.6, Y: y}, 0)
	tt.Frame()
	for _, at := range []float32{0.4, 0.2, 0.05, -0.2} {
		tt.MoveTo(ui.Point{X: r.X + r.W*at, Y: y})
		tt.Frame()
	}
	tt.Release(ui.Point{X: r.X - r.W*0.2, Y: y})
	settle(tt)
	pbQuiet(calls)
	if s.st.volume != 0 {
		t.Fatalf("setup: dragged to %v, not to nothing", s.st.volume)
	}
	tap(t, tt, "Unmute")
	if s.st.volume < 55 || s.st.volume > 65 {
		t.Errorf("unmuted to %v, want about the 60 the drag began from", s.st.volume)
	}

	edit(s, tt, func() { s.st.volume, s.st.audible = 0, 0 })
	settle(tt)
	tap(t, tt, "Unmute")
	if s.st.volume != unmuteDefault {
		t.Errorf("unmuted from a window that opened at nothing to %v, want %v", s.st.volume, unmuteDefault)
	}
}

// Below md the speaker and its slider are in the More sheet, and the
// button works there as it does in the bar.
func TestTheSpeakerInTheMoreSheet(t *testing.T) {
	s, tt, calls := newTestShell(t, 600, 800, false)
	edit(s, tt, func() { s.st.volume = 40 })
	edit(s, tt, func() { s.moreOpen = true })
	settle(tt)
	pbQuiet(calls)
	tap(t, tt, "Mute")
	if s.st.volume != 0 || !s.moreOpen {
		t.Fatalf("muted in the sheet: volume %v, sheet open %v", s.st.volume, s.moreOpen)
	}
	tap(t, tt, "Unmute")
	if s.st.volume != 40 {
		t.Errorf("unmuted in the sheet to %v, want 40", s.st.volume)
	}
}

// The bar as it stands, for the eye.
func TestBarShots(t *testing.T) {
	for _, w := range []int{1280, 800} {
		s, tt, _ := newTestShell(t, w, 400, false)
		edit(s, tt, func() { s.st.volume = 66 })
		settle(tt)
		shot(t, tt, "bar-"+itoa(w))
		tap(t, tt, "Mute")
		shot(t, tt, "bar-muted-"+itoa(w))
	}
}

// buttonBox is where the button named name shows: the speaker's, not its
// tooltip, which in 1.0 shows over the button the pointer rests on after
// the tap and which Find looks at first (aria.fm-gt8g).
func buttonBox(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no button named %q among %q", name, tt.Texts())
	}
	return a.Bounds
}
