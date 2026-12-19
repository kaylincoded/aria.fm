package window

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// macOS, with the traffic lights showing: one title band, titleBandH tall,
// across the top in every mode. Expanded, the sidebar's band holds the
// lights and the wordmark beside them, the back bar beside it the same
// height, so their rules meet; collapsed, the band runs across the window
// with Back right of the lights and the rail below. The sign-in stage's band
// is the sidebar's, so the mark doesn't move when sign-in lands. In full
// screen (TitleBar zero) everything is the usual h-10.
func TestDarwinTitleBand(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	darwinShell = true
	lights := ui.TitleBar{Height: 66, Left: 88}

	for _, mode := range []string{"expanded", "rail"} {
		t.Run(mode, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			tt.SetTitleBar(lights)
			s.update(func() {
				s.sidebarMode = mode
				s.navAlbum("al-1")
			})
			settle(tt)
			back, ok := tt.Find("Back")
			if !ok {
				t.Fatal("no Back")
			}
			if mid := back.Y + back.H/2; mid < titleBandH/2-3 || mid > titleBandH/2+3 {
				t.Errorf("Back centered at y=%v, not in the %vpx title band", mid, titleBandH)
			}
			if back.X < lights.Left {
				t.Errorf("Back at x=%v under the lights", back.X)
			}
			shot(t, tt, "darwin-title-band-"+mode)
			if mode == "expanded" {
				mark, ok := tt.Find("aria")
				if !ok {
					t.Fatalf("no %q: %q", "aria", tt.Texts())
				}
				if mark.X < lights.Left || mark.Y+mark.H > titleBandH {
					t.Errorf("the wordmark at %v isn't beside the lights in the band", mark)
				}
			} else {
				expand, ok := tt.Find("Expand sidebar")
				if !ok {
					t.Fatalf("no %q: %q", "Expand sidebar", tt.Texts())
				}
				if expand.Y < titleBandH {
					t.Errorf("the rail's toggle at y=%v is in the title band", expand.Y)
				}
			}
		})
	}

	t.Run("sign-in", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		tt.SetTitleBar(lights)
		settle(tt)
		inShell, ok := tt.Find("aria")
		if !ok {
			t.Fatalf("no %q: %q", "aria", tt.Texts())
		}
		s.update(func() { s.acct.signedIn = false })
		settle(tt)
		onStage, ok := tt.Find("aria")
		if !ok {
			t.Fatalf("no %q: %q", "aria", tt.Texts())
		}
		// Within the half pixel the sidebar's bottom rule takes from its
		// band, which the stage's band doesn't draw.
		if inShell.X != onStage.X || abs32(inShell.Y-onStage.Y) > 1 {
			t.Errorf("the mark moves from %v (stage) to %v (sidebar)", onStage, inShell)
		}
	})

	t.Run("full screen", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		tt.SetTitleBar(ui.TitleBar{})
		settle(tt)
		if mark, ok := tt.Find("aria"); !ok || mark.Y > bandH {
			t.Errorf("with no lights the wordmark at y=%v left the h-10 band", mark.Y)
		}
	})
}

// The narrow title strip on macOS: ☰ and search drawn centered on the
// band, which is where the traffic lights center, as Back's chevron is.
// glyphInLine stood them on a text baseline, about 1.5pt above it
// (aria.fm-3btp). Measured on the drawn glyph, not the button: the button
// box was centered all along.
func TestDarwinTitleStripGlyphsCenterOnTheLights(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	darwinShell = true
	s, tt, _ := newTestShell(t, 480, 800, false)
	tt.SetTitleBar(ui.TitleBar{Height: 66, Left: 88})
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	shot(t, tt, "darwin-title-strip-narrow")
	img := tt.Image()
	if img.Bounds().Dx() != 480 {
		t.Fatalf("the frame is %v wide, not 480: the pixel and layout scales differ", img.Bounds().Dx())
	}
	for _, label := range []string{"Open navigation", "Search"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		if r.Y > titleBandH {
			t.Fatalf("%q at %v is not in the title strip", label, r)
		}
		top, bottom, ok := inkRows(img, r)
		if !ok {
			t.Fatalf("nothing drawn inside %q at %v", label, r)
		}
		if mid := (top + bottom + 1) / 2; abs32(mid-titleBandH/2) > 0.5 {
			t.Errorf("%q's glyph spans y=%v..%v, centered at %v, not on the band's middle %v", label, top, bottom, mid, float32(titleBandH)/2)
		}
	}
}

// inkRows is the first and last row inside r where anything differs from
// the background at r's top-left corner.
func inkRows(img image.Image, r ui.Rect) (top, bottom float32, ok bool) {
	bg := color.GrayModel.Convert(img.At(int(r.X), int(r.Y))).(color.Gray).Y
	first, last := -1, -1
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			g := color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
			if d := int(g) - int(bg); d > 24 || d < -24 {
				if first < 0 {
					first = y
				}
				last = y
				break
			}
		}
	}
	return float32(first), float32(last), first >= 0
}
