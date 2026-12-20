package window

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A Stats card that opens a page answers the pointer as the Library's
// cards do, with a panel behind it (aria.fm-x8xt's hover, not a zoom).
func TestStatsCardsAnswerThePointer(t *testing.T) {
	// Tall enough that the top albums are in view below the top artists.
	s, tt, _ := newTestShell(t, 1280, 2400, false)
	onShell(s, tt, func() { s.nav.reset("stats") })
	arrive(tt)
	changed := func(r ui.Rect) int {
		tt.MoveTo(ui.Point{X: 5, Y: 400})
		settle(tt)
		a := tt.Image()
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		b := tt.Image()
		return diffIn(a, b, r)
	}
	for _, name := range []string{"Dayseeker", "Dark Sun"} {
		var r ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleButton && a.Name == name && a.Bounds.W > 100 && a.Bounds.H > 100 {
				r = a.Bounds
				break
			}
		}
		if r.W == 0 {
			t.Errorf("no Stats card named %q", name)
			continue
		}
		if n := changed(r); n < int(r.W*r.H)/20 {
			t.Errorf("resting on the Stats card %q changes %d pixels of %d: it does not answer the pointer", name, n, int(r.W*r.H))
		}
	}
}

// diffIn counts the pixels in r that differ between a and b.
func diffIn(a, b *image.RGBA, r ui.Rect) int {
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}
