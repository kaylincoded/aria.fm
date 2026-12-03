package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// App.tsx:472-482 takes the zoom chords in every spelling: Ctrl or ⌘
// (`e.metaKey || e.ctrlKey`) on any host, "+" or "=" to zoom in, "-" or "_"
// to zoom out, whatever Shift is doing to the key, and "0" to reset
// (aria.fm-i24e.19.50).
func TestZoomChordSpellings(t *testing.T) {
	for _, mod := range []struct {
		name string
		mods ui.Modifiers
	}{{"Ctrl", ui.Ctrl}, {"⌘", ui.Super}} {
		for _, c := range []struct {
			name  string
			shift ui.Modifiers
			key   ui.Key
			from  float32
			want  float32
		}{
			{"=", 0, ui.KeyEqual, 1, 1.1},
			{"Shift+= (+)", ui.Shift, ui.KeyEqual, 1, 1.1},
			{"-", 0, ui.KeyMinus, 1, 0.9},
			{"Shift+- (_)", ui.Shift, ui.KeyMinus, 1, 0.9},
			{"0", 0, ui.Key0, 1.25, 1},
		} {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			z := s.zoom()
			z.factor = c.from
			settle(tt)
			tt.Key(mod.mods|c.shift, c.key)
			settle(tt)
			if z.factor != c.want {
				t.Errorf("%s+%s left the scale at %v, want %v", mod.name, c.name, z.factor, c.want)
			}
			if !tt.HasText("Scale:") {
				t.Errorf("%s+%s showed no readout", mod.name, c.name)
			}
		}
	}
	// Alt with the chord is not the chord (`|| e.altKey` returns), and
	// neither is the bare key.
	s, tt, _ := newTestShell(t, 1280, 800, false)
	for _, mods := range []ui.Modifiers{0, ui.Ctrl | ui.Alt, ui.Super | ui.Alt, ui.Shift} {
		tt.Key(mods, ui.KeyEqual)
		tt.Key(mods, ui.KeyMinus)
		tt.Key(mods, ui.KeyMinus)
		settle(tt)
		if got := s.zoom().factor; got != 1 {
			t.Errorf("= - - with modifiers %v moved the scale to %v", mods, got)
		}
	}
}
