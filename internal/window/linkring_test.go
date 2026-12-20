package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// An artist link the keyboard is on is ringed whole: its line clips
// what runs past it, which cut the ring down to a sliver at the name's
// right edge (aria.fm-sqdo).
func TestAFocusedArtistLinkIsRingedWhole(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabTo(t, tt, "Neon Grave")
	row := place(t, tt, "Neon Grave")
	for range 4 {
		if tt.Focused("Dayseeker") {
			break
		}
		tt.Key(0, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("Dayseeker") {
		t.Fatal("Tab from the row never reaches its artist link")
	}
	shot(t, tt, "link-ring-artist")
	ring := focusColor(&s.k)
	img := tt.Image()
	n := 0
	for y := int(row.Y); y < int(row.Y+row.H); y++ {
		for x := int(row.X); x < int(row.X)+500; x++ {
			if c := img.RGBAAt(x, y); near8(c.R, ring.R) && near8(c.G, ring.G) && near8(c.B, ring.B) {
				n++
			}
		}
	}
	// Around a name some 60 wide and 16 tall a 2 DIP ring is ~300 pixels;
	// the sliver it was is ~30.
	if n < 200 {
		t.Errorf("the focused artist link's ring shows %d pixels, want a whole ring (200 or more)", n)
	}
}

func near8(a, b uint8) bool {
	if a > b {
		return a-b <= 24
	}
	return b-a <= 24
}
