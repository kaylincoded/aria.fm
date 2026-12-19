package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// volumeCalls is how many times the volume was sent since last asked.
func volumeCalls(calls chan string) int {
	n := 0
	for {
		select {
		case c := <-calls:
			if c == "volume" {
				n++
			}
		default:
			return n
		}
	}
}

// aria.fm-0hrx.3. Ctrl or ⌘ with ↑ and ↓ is the volume: a wheel notch a
// press, clamped to 0..100, sent at once and only when it moved.
func TestVolumeByKeyboard(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.st.volume = 50 })
	tt.Frame()
	drain(calls)
	press := func(mods ui.Modifiers, key ui.Key) int {
		tt.Key(mods, key)
		settle(tt)
		return volumeCalls(calls)
	}
	if n := press(ui.Ctrl, ui.KeyUp); s.st.volume != 55 || n != 1 {
		t.Errorf("Ctrl+↑ from 50: volume %v, sent %d times; want 55, once", s.st.volume, n)
	}
	if n := press(ui.Super, ui.KeyUp); s.st.volume != 60 || n != 1 {
		t.Errorf("⌘+↑ from 55: volume %v, sent %d times; want 60, once", s.st.volume, n)
	}
	press(ui.Ctrl, ui.KeyDown)
	if n := press(ui.Super, ui.KeyDown); s.st.volume != 50 || n != 1 {
		t.Errorf("down twice from 60: volume %v, the second sent %d times; want 50, once", s.st.volume, n)
	}
	// The ends hold, and a press that moves nothing sends nothing.
	edit(s, tt, func() { s.st.volume = 98 })
	if n := press(ui.Ctrl, ui.KeyUp); s.st.volume != 100 || n != 1 {
		t.Errorf("Ctrl+↑ from 98: volume %v, sent %d times; want 100, once", s.st.volume, n)
	}
	if n := press(ui.Ctrl, ui.KeyUp); s.st.volume != 100 || n != 0 {
		t.Errorf("Ctrl+↑ at 100: volume %v, sent %d times; want nothing", s.st.volume, n)
	}
	edit(s, tt, func() { s.st.volume = 3 })
	if n := press(ui.Ctrl, ui.KeyDown); s.st.volume != 0 || n != 1 {
		t.Errorf("Ctrl+↓ from 3: volume %v, sent %d times; want 0, once", s.st.volume, n)
	}
	if n := press(ui.Ctrl, ui.KeyDown); s.st.volume != 0 || n != 0 {
		t.Errorf("Ctrl+↓ at 0: volume %v, sent %d times; want nothing", s.st.volume, n)
	}
	// The arrows alone, and with another modifier, are not the volume.
	edit(s, tt, func() { s.st.volume = 50 })
	for _, mods := range []ui.Modifiers{0, ui.Shift, ui.Alt, ui.Ctrl | ui.Shift} {
		if n := press(mods, ui.KeyUp) + press(mods, ui.KeyDown); s.st.volume != 50 || n != 0 {
			t.Errorf("↑ and ↓ with modifiers %v: volume %v, sent %d times; want nothing", mods, s.st.volume, n)
		}
	}
	// It moves neither the track nor the page.
	track, gen := s.st.track, s.nav.gen
	press(ui.Ctrl, ui.KeyUp)
	if s.st.track != track || s.nav.gen != gen {
		t.Errorf("Ctrl+↑ changed the track or the page")
	}
}

// The volume answers over Preferences and the queue, as the bar's slider
// does, and not while the palette has the keyboard or nobody is signed in.
func TestVolumeByKeyboardAndWhatIsOpen(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.st.volume = 50 })
	press := func() int {
		tt.Key(ui.Ctrl, ui.KeyUp)
		settle(tt)
		return volumeCalls(calls)
	}
	edit(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	drain(calls)
	if n := press(); s.st.volume != 55 || n != 1 || !s.preferencesOpen {
		t.Errorf("over Preferences: volume %v, sent %d times, Preferences open %v; want 55, once, still open", s.st.volume, n, s.preferencesOpen)
	}
	edit(s, tt, func() { s.preferencesOpen = false })
	edit(s, tt, func() { s.queueOpen = true })
	settle(tt)
	if n := press(); s.st.volume != 60 || n != 1 {
		t.Errorf("with the queue open: volume %v, sent %d times; want 60, once", s.st.volume, n)
	}
	edit(s, tt, func() { s.queueOpen = false })
	tt.Key(ui.Ctrl, ui.KeyK)
	settle(tt)
	if !s.paletteOpen {
		t.Fatal("setup: the palette did not open")
	}
	drain(calls)
	if n := press(); s.st.volume != 60 || n != 0 {
		t.Errorf("with the palette open: volume %v, sent %d times; want nothing", s.st.volume, n)
	}
	edit(s, tt, func() { s.paletteOpen = false })
	edit(s, tt, func() { s.acct.signedIn = false })
	settle(tt)
	drain(calls)
	if n := press(); s.st.volume != 60 || n != 0 {
		t.Errorf("signed out: volume %v, sent %d times; want nothing", s.st.volume, n)
	}
}

// A focused slider keeps its own arrows, modifiers and all: the volume
// slider steps a point, not a point and a notch, and the seek line seeks
// and leaves the volume alone (aria.fm-i24e.23).
func TestVolumeByKeyboardLeavesAFocusedSliderItsArrows(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	r := found(t, tt, "Volume")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	if !tt.Focused("Volume") {
		t.Fatal("setup: the volume slider doesn't have the focus")
	}
	drain(calls)
	was := s.st.volume
	tt.Key(ui.Ctrl, ui.KeyUp)
	settle(tt)
	if n := volumeCalls(calls); s.st.volume != was+1 || n != 1 {
		t.Errorf("Ctrl+↑ on the focused volume slider: %v to %v, sent %d times; want one point, once", was, s.st.volume, n)
	}

	s, tt, calls = newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	drain(calls)
	was = s.st.volume
	tt.Key(ui.Ctrl, ui.KeyUp)
	settle(tt)
	if n := volumeCalls(calls); s.st.volume != was || n != 0 || len(rec.seeks) != 1 {
		t.Errorf("Ctrl+↑ on the focused seek line: volume %v to %v, sent %d times, seeks %v; want the line's own step alone", was, s.st.volume, n, rec.seeks)
	}
}
