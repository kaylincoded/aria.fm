package window

import (
	"fmt"
	"testing"
)

// A tiling compositor gives the window less than its minimum: a quarter of
// a 1536×960 screen came to 717×452, and with a minimum of 480 the player
// bar was cut off (aria.fm-qklm).
func TestASmallTileKeepsTheBarAndThePanels(t *testing.T) {
	leastW, leastH := leastWindow("linux")
	if leastW > 717 || leastH > 452 {
		t.Errorf("the least window is %d×%d, more than the tile", leastW, leastH)
	}
	s, tt, _ := newTestShell(t, 717, 452, false)
	fits := func(label string, w, h float32) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
			t.Errorf("%v×%v: %q is at %+v (found %v)", w, h, label, r, ok)
		}
	}
	for _, at := range [][2]float32{{717, 452}, {360, 300}, {float32(leastW), float32(leastH)}} {
		tt.Resize(at[0], at[1])
		for _, open := range []*bool{&s.queueOpen, &s.nowPlayingOpen} {
			heading, name := "Queue", "queue"
			if open == &s.nowPlayingOpen {
				heading, name = "Now playing", "now"
			}
			edit(s, tt, func() { *open = true })
			settle(tt)
			shot(t, tt, fmt.Sprintf("small-%s-%v", name, at[0]))
			fits(heading, at[0], at[1])
			fits("Next", at[0], at[1])
			edit(s, tt, func() { *open = false })
			settle(tt)
		}
	}
}
