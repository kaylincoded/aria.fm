package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A page scrolled down and resized in width only keeps what was at the
// top of its view where it was (aria.fm-gt8g.2). What was at the top is
// the registered part (a row, a card, a heading, a detail row) nearest
// the view's top before the resize, found again by its key after.
func TestAWidthOnlyResizeKeepsTheTopOfTheView(t *testing.T) {
	pages := []struct {
		name string
		open func(s *Shell, tt *ui.Tester)
	}{
		{"stats", func(s *Shell, tt *ui.Tester) {
			s.b.(*fixture).stats.plays = fixturePlays
			poke(s, func() { s.nav.reset("stats") })
		}},
		{"artist", func(s *Shell, tt *ui.Tester) {
			onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-dayseeker"}) })
		}},
		{"stats-artist", func(s *Shell, tt *ui.Tester) {
			poke(s, func() { s.nav.reset("stats") })
			arrive(tt)
			first := statsTopArtist(t, s, s.b.(*fixture))
			poke(s, func() { s.navStatsArtist(first.Ref) })
			arrive(tt)
		}},
	}
	for _, p := range pages {
		for _, w := range []float32{1600, 1100, 900, 700} {
			s, tt, _ := newTestShell(t, 1280, 640, false)
			p.open(s, tt)
			settleMotion(tt)
			tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 700)
			settleMotion(tt)
			s.anchors.heldOpen = false
			tt.Resize(w, 640)
			settleMotion(tt)
			if !s.anchors.heldOpen {
				t.Fatalf("%s 1280→%v: the resize held nothing", p.name, w)
			}
			id, key, top := s.anchors.heldID, s.anchors.held.key, s.anchors.heldWas
			r, ok := s.anchorNow(id, key, top, s.anchors.held.depth)
			if !ok {
				t.Errorf("%s 1280→%v: %s is gone", p.name, w, key)
				continue
			}
			if d := r.Y - top; d < -1 || d > 1 {
				t.Errorf("%s 1280→%v: %s moved from y=%.0f to y=%.0f", p.name, w, key, top, r.Y)
			}
		}
	}
}
