package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// An artist link the keyboard is on is ringed whole: its line clips
// what runs past it, which cut the ring down to a sliver at the name's
// right edge (aria.fm-sqdo). The bar's link is the one Tab reaches: a
// track list's rows are no stops of Tab since aria.fm-q8sq, their links
// the pointer's, so the test that was a Library row's is the bar's, which
// draws the same line (artistLinks).
func TestAFocusedArtistLinkIsRingedWhole(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabTo(t, tt, "Dayseeker")
	link, ok := tt.AccessNamed("Dayseeker")
	if !ok || link.Role != ui.RoleButton || !link.Focused {
		t.Fatalf("Tab reaches no artist link: %+v", link)
	}
	shot(t, tt, "link-ring-artist")
	ring := focusColor(&s.k)
	img := tt.Image()
	n := 0
	b := link.Bounds
	for y := int(b.Y) - 8; y < int(b.Y+b.H)+8; y++ {
		for x := int(b.X) - 8; x < int(b.X+b.W)+8; x++ {
			if c := img.RGBAAt(x, y); near8(c.R, ring.R) && near8(c.G, ring.G) && near8(c.B, ring.B) {
				n++
			}
		}
	}
	// Around a name some 56 wide and 16 tall a 2 DIP ring is ~300 pixels;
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
