package window

import (
	"testing"

	"aria.fm/internal/theme"
	"github.com/egoist/mygo/style"
)

// ringOver is c laid over ground, as a ring is painted, in theme's 0-1 RGB.
func ringOver(c, ground style.Color) theme.RGB {
	a := float64(c.A) / 255
	mix := func(f, g uint8) float64 { return (float64(f)*a + float64(g)*(1-a)) / 255 }
	return theme.RGB{mix(c.R, ground.R), mix(c.G, ground.G), mix(c.B, ground.B)}
}

func ringGround(c style.Color) theme.RGB {
	return theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

// The keyboard focus ring is at least 3:1 against the ground and the
// cards it is drawn on, in the default theme and every catalog theme
// (aria.fm-sqdo, WCAG 1.4.11).
func TestTheFocusRingStandsOut(t *testing.T) {
	check := func(name string, k *theme.Tokens) {
		ring := focusColor(k)
		for _, g := range []struct {
			what string
			c    style.Color
		}{{"background", k.Background}, {"card", k.Card}} {
			if c := theme.Contrast(ringOver(ring, g.c), ringGround(g.c)); c < 3 {
				t.Errorf("%s: the focus ring is %.2f:1 on the %s, want 3:1", name, c, g.what)
			}
		}
	}
	s, _, _ := newTestShell(t, 800, 600, false)
	check("default", &s.k)
	for _, e := range theme.Catalog {
		derived, _, err := theme.Derive(e.Doc)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		k, err := theme.PaletteFrom(derived)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		check(e.Doc.Slug, &k)
	}
}
