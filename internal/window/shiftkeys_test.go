package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// useGlobalShortcuts stands the bare keys down only for meta, ctrl and alt
// (`if (e.metaKey || e.ctrlKey || e.altKey) return;`): Shift passes, which
// is what `case "N"` and `case "P"` are there for (aria.fm-i24e.19.47).
func TestShiftedTransportKeys(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	drain(calls)
	tt.Key(ui.Shift, ui.KeyN)
	settle(tt)
	if got := pbQuiet(calls); !hasCall(got, "next") {
		t.Errorf("Shift+N called %q; TSX: Next", got)
	}
	tt.Key(ui.Shift, ui.KeyP)
	settle(tt)
	if got := pbQuiet(calls); !hasCall(got, "previous") {
		t.Errorf("Shift+P called %q; TSX: Previous", got)
	}
	// The clock plays on between presses (every tester step moves it 16ms
	// in mygo 1.0), so each seek is measured from the clock as it stood at
	// the instant the key's handler ran, which act leaves in s.now
	// (aria.fm-gt8g).
	dur := float64(s.st.track.DurationMs)
	before := s.st.clk
	tt.Key(ui.Shift, ui.KeyRight)
	at := int(before.read(s.now, dur))
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || rec.seeks[0] != at+5000 {
		t.Errorf("Shift+→ from %d sent seeks %v; TSX: 5s on", at, rec.seeks)
	}
	rec.seeks = nil
	before = s.st.clk
	tt.Key(ui.Shift, ui.KeyLeft)
	at = int(before.read(s.now, dur)) - 5000
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || rec.seeks[0] != at {
		t.Errorf("Shift+← sent seeks %v; TSX: 5s back, to %d", rec.seeks, at)
	}
	tt.Key(ui.Shift, ui.KeySpace)
	settle(tt)
	if got := pbQuiet(calls); !hasCall(got, "pause") || s.st.playing {
		t.Errorf("Shift+Space called %q, playing %v; TSX: toggles", got, s.st.playing)
	}
}

// Escape is `e.key === "Escape"` whatever Shift is doing.
func TestShiftEscape(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	s.update(func() { s.lyricsOpen = true })
	settle(tt)
	tt.Key(ui.Shift, ui.KeyEscape)
	settle(tt)
	if s.lyricsOpen || !s.nav.canBack() {
		t.Errorf("Shift+Escape over lyrics: lyrics open %v, page kept %v; want lyrics closed, the page left", s.lyricsOpen, s.nav.canBack())
	}
	tt.Key(ui.Shift, ui.KeyEscape)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("Shift+Escape on a detail page didn't go back")
	}
}

// The other modifiers still stand the bare keys down, and a focused slider
// still owns its arrows, Shift or not.
func TestBareKeysStandDown(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	drain(calls)
	for _, mods := range []ui.Modifiers{ui.Alt, ui.Ctrl | ui.Shift, ui.Alt | ui.Shift} {
		for _, key := range []ui.Key{ui.KeyN, ui.KeyP, ui.KeyRight, ui.KeySpace} {
			if mods&ui.Alt != 0 && key == ui.KeyRight {
				continue
			}
			tt.Key(mods, key)
			settle(tt)
			if got := pbQuiet(calls); len(got) != 0 {
				t.Errorf("modifiers %v with key %v called %q", mods, key, got)
			}
		}
	}
	r, _ := tt.Find("Volume")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	pbQuiet(calls)
	rec.seeks = nil
	tt.Key(ui.Shift, ui.KeyRight)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 0 {
		t.Errorf("Shift+→ on a focused volume slider seeked: %v", rec.seeks)
	}
}
