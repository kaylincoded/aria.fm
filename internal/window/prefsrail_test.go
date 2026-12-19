package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Below sm the tab rail is a strip across the top of the dialog. At 360
// wide and 150% (240 logical) Account, Cache and About were off the
// dialog's edge with no way to reach them, in the TSX (PreferencesModal's
// `overflow-hidden` dialog) and here. The strip scrolls now, as the pane
// does, and every tab can be brought into view and chosen (aria.fm-i24e.33,
// PARITY.md, decided native).
func TestEveryPreferencesTabCanBeReachedBelowSm(t *testing.T) {
	for _, c := range []struct {
		w    int
		zoom float32
	}{{360, 1.5}, {360, 2}, {480, 1}} {
		s, tt, _ := openPrefs(t, c.w, 800)
		tt.SetZoom(c.zoom)
		settle(tt)
		p := s.prefs()
		dialog := found(t, tt, "Preferences")
		inside := func(label string) (float32, float32, bool) {
			// The tab's accessible name; below sm only the active one
			// draws its label as text as well. What shows of it, cut by
			// the strip's scroller as paint cuts it, as v0.11's Find gave
			// it: 1.0's Find is the whole box, out past the scroller's
			// edge (aria.fm-gt8g).
			a, ok := tt.AccessNamed(label)
			r := a.Bounds
			if !ok || r.W < 4 || r.X < dialog.X || r.X+r.W > dialog.X+dialog.W {
				return 0, 0, false
			}
			return r.X + r.W/2, r.Y + r.H/2, true
		}
		for _, tab := range prefsTabs {
			x, y, ok := inside(tab.label)
			// Scroll the strip toward the end until the tab shows.
			for i := 0; !ok && i < 20; i++ {
				strip, _ := tt.Find("General")
				tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: strip.Y + strip.H/2}, 60, 0)
				settle(tt)
				x, y, ok = inside(tab.label)
			}
			for i := 0; !ok && i < 20; i++ {
				strip, _ := tt.Find("General")
				tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: strip.Y + strip.H/2}, -60, 0)
				settle(tt)
				x, y, ok = inside(tab.label)
			}
			if !ok {
				r, _ := tt.Find(tab.label)
				t.Errorf("%d wide at %v: the %s tab can't be brought inside the dialog (%.0f..%.0f): it is at %.0f..%.0f",
					c.w, c.zoom, tab.label, dialog.X, dialog.X+dialog.W, r.X, r.X+r.W)
				continue
			}
			tt.ClickAt(ui.Point{X: x, Y: y})
			settle(tt)
			if p.tab != tab.id {
				t.Errorf("%d wide at %v: a click on the %s tab chose %q", c.w, c.zoom, tab.label, p.tab)
			}
		}
		if !s.preferencesOpen {
			t.Errorf("%d wide at %v: Preferences closed", c.w, c.zoom)
		}
		shot(t, tt, "prefs-rail-"+itoa(c.w))
	}
}
