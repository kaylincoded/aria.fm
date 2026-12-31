package window

import (
	"testing"

	"aria.fm/internal/theme"
	"github.com/egoist/mygo/style"
)

// The album and artist header sits on the hero. On every light built-in its
// title holds AA over the darkest photo there can be, an all-black cover at
// the photo's opacity over the ground, from the top of the window down past
// the header's meta lines (aria.fm-feha).
func TestLightHeroHoldsItsTitle(t *testing.T) {
	over := func(c, g style.Color) style.Color {
		a := float64(c.A) / 255
		mix := func(f, b uint8) uint8 { return uint8(float64(f)*a + float64(b)*(1-a) + 0.5) }
		return style.Color{R: mix(c.R, g.R), G: mix(c.G, g.G), B: mix(c.B, g.B), A: 255}
	}
	at := func(stops []scrimStop, f float32) style.Color {
		for i := 1; i < len(stops); i++ {
			a, b := stops[i-1], stops[i]
			if f <= b.at {
				u := (f - a.at) / (b.at - a.at)
				l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*u + 0.5) }
				return style.Color{R: l(a.c.R, b.c.R), G: l(a.c.G, b.c.G), B: l(a.c.B, b.c.B), A: l(a.c.A, b.c.A)}
			}
		}
		return stops[len(stops)-1].c
	}
	lights := 0
	for _, e := range theme.Catalog {
		if e.Doc.Mode != "light" {
			continue
		}
		lights++
		derived, _, err := theme.Derive(e.Doc)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		k, err := theme.PaletteFrom(derived)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		var stops []scrimStop
		for _, s := range heroScrimStops(&k, true) {
			stops = append(stops, scrimStop{s.Color, s.At})
		}
		// The photo at its opacity over the ground, black at its worst.
		photo := over(theme.WithAlpha(style.Color{A: 255}, photoOpacity), k.Background)
		for f := float32(0); f <= 0.3; f += 0.025 {
			g := over(at(stops, f), photo)
			if c := theme.Contrast(ringGround(k.Foreground), ringGround(g)); c < 4.5 {
				t.Errorf("%s: the hero title is %.2f:1 over a black cover %.0f%% down, want 4.5:1", e.Doc.Slug, c, f*100)
				break
			}
		}
	}
	if lights == 0 {
		t.Fatal("no light built-ins to check")
	}
}

type scrimStop struct {
	c  style.Color
	at float32
}
