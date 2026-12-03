package window

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// AlbumPage wraps its rows in <FrostPanel heroUrl={artistHero}>
// (AlbumPage.tsx:301), as the artist page's Popular list is: the frosted
// hero shows through the panel (aria.fm-i24e.19.48).
func TestAlbumTrackPanelHasTheFrostedHero(t *testing.T) {
	// The color of the panel between a row's title and its heart, with and
	// without a frost rendition of the hero in the artwork cache: an
	// all-white one, so the 12% it is drawn at shows.
	sample := func(kind, id, row string, withFrost bool) [3]uint8 {
		t.Helper()
		s, tt, _ := newTestShell(t, 1100, 800, false)
		if withFrost {
			white := image.NewRGBA(image.Rect(0, 0, 64, 64))
			for i := range white.Pix {
				white.Pix[i] = 255
			}
			s.art.put("frost:"+fixtureHeroURL, ui.NewBitmap(white))
		}
		s.navigate(route{kind: kind, id: id})
		for range 2 {
			settle(tt)
			tt.Advance(1500 * time.Millisecond)
			settle(tt)
			tt.Frame()
		}
		r, ok := tt.Find(row)
		if !ok {
			t.Fatalf("%s: no row %q", kind, row)
		}
		if withFrost {
			shot(t, tt, kind+"-panel-frost")
		}
		// The album's panel is drawn a slice a row (albumPanel): under an
		// even frost the slices must read as one card, with no seam and no
		// doubled band where two meet.
		if end, ok := tt.Find("Deep Cut 5"); ok && withFrost && kind == "album" {
			// The backdrop behind the panel shades off gently down the
			// page; a seam or a doubled band is a step from one pixel row
			// to the next.
			img := tt.Image()
			for y := int(r.Y) + 1; y < int(end.Y+end.H); y++ {
				a, b := img.RGBAAt(800, y-1), img.RGBAAt(800, y)
				if d := int(a.R) - int(b.R); d > 6 || d < -6 {
					t.Errorf("the album panel's slices don't tile: a step from %v to %v at y=%d", a, b, y)
					break
				}
			}
		}
		c := tt.Image().RGBAAt(800, int(r.Y+r.H/2))
		return [3]uint8{c.R, c.G, c.B}
	}
	a0, a1 := sample("artist", "ar-dayseeker", "Without Me", false), sample("artist", "ar-dayseeker", "Without Me", true)
	t.Logf("artist Popular panel: without frost %v, with %v", a0, a1)
	if a0 == a1 {
		t.Fatal("the artist panel shows no frost either: the probe is wrong")
	}
	b0, b1 := sample("album", "al-1", "Midnight Lucidity", false), sample("album", "al-1", "Midnight Lucidity", true)
	t.Logf("album panel: without frost %v, with %v", b0, b1)
	if b0 == b1 {
		t.Errorf("the album page's track panel draws no frosted hero (same pixel %v with and without a frost rendition)", b0)
	}
}
