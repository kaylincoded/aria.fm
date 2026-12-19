package window

import (
	"testing"
	"time"
)

// The palette's scrim is CommandPalette.tsx:480's backdrop-blur-sm, and
// Tailwind v4's --blur-sm is 8px (4px was v3's): blur(8px), a Gaussian of
// standard deviation 8 (aria.fm-i24e.19.50). Read off the frame: across a
// hard edge behind the scrim, a Gaussian's 10%-to-90% rise is 2.56 of its
// standard deviations, 20.5px at 8 and 10.3px at 4.
func TestPaletteBackdropBlurIsEight(t *testing.T) {
	gpu(t)
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// The Shuffle pill: rose on the page's ground, clear of the palette's
	// panel, its top edge straight where its middle crosses it.
	pill, ok := tt.Find("Shuffle")
	if !ok {
		t.Fatal("no Shuffle button to blur")
	}
	asHandler(s, s.openPalette)
	settle(tt)
	tt.Advance(400 * time.Millisecond)
	settle(tt)
	shot(t, tt, "palette-blur-1280")
	img := tt.Image()
	x := int(pill.X + pill.W/2)
	red := func(y int) float64 { return float64(img.RGBAAt(x, y).R) }
	top := int(pill.Y)
	outside, inside := red(top-40), red(top+int(pill.H/2))
	if inside-outside < 30 {
		t.Fatalf("the pill reads %v against %v outside it: nothing to measure", inside, outside)
	}
	// Where the rise crosses a level, between two rows.
	crossing := func(frac float64) float64 {
		level := outside + (inside-outside)*frac
		for y := top - 40; y < top+int(pill.H/2); y++ {
			if a, b := red(y), red(y+1); a < level && b >= level {
				return float64(y) + (level-a)/(b-a)
			}
		}
		t.Fatalf("the edge never crosses %v%%", frac*100)
		return 0
	}
	rise := crossing(0.9) - crossing(0.1)
	if sigma := rise / 2.563; sigma < 7 || sigma > 9 {
		t.Errorf("behind the palette the pill's edge rises over %.1fpx, a blur of %.1f; backdrop-blur-sm is 8", rise, sigma)
	}
}
