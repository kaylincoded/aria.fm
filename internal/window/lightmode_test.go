package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"github.com/egoist/mygo/style"
)

// lightPalettes is every light built-in's palette by its slug.
func lightPalettes(t *testing.T) map[string]theme.Tokens {
	t.Helper()
	out := map[string]theme.Tokens{}
	for _, e := range theme.Catalog {
		if e.Doc.Mode != "light" {
			continue
		}
		derived, _, err := theme.Derive(e.Doc)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		k, err := theme.PaletteFrom(derived)
		if err != nil {
			t.Fatalf("%s: %v", e.Doc.Slug, err)
		}
		out[e.Doc.Slug] = k
	}
	if len(out) == 0 {
		t.Fatal("no light built-ins to check")
	}
	return out
}

// The album and artist header sits on the hero. On every light built-in its
// title holds AA over a photo of any darkness, an all-black one included,
// across the side its text is on (aria.fm-feha), and the veil that does it
// is only as thick as the photo needs: a bright one keeps most of itself,
// and any photo keeps most of its far side (aria.fm-4vgw.4).
func TestLightHeroHoldsItsTitle(t *testing.T) {
	for slug, k := range lightPalettes(t) {
		for shade := float32(0); shade <= 1; shade += 0.05 {
			veil := heroVeil(&k, shade)
			for _, st := range heroAcross(&k, veil, 0.4)[:2] {
				a, bg := float64(st.Color.A)/255, themeRGB(k.Background)
				var g theme.RGB
				for i := range g {
					g[i] = bg[i]*a + float64(shade)*(1-a)
				}
				if c := theme.Contrast(themeRGB(heroForeground(&k)), g); c < 4.5 {
					t.Errorf("%s: the hero title is %.2f:1 over a photo of shade %.2f, want 4.5:1", slug, c, shade)
				}
			}
		}
		if v := heroVeil(&k, 0.9); v > 0.5 {
			t.Errorf("%s: a bright photo wears a veil of %.2f, want half of it showing at least", slug, v)
		}
		far := heroAcross(&k, heroVeil(&k, 0), 0.4)
		if a := float64(far[len(far)-1].Color.A) / 255; a > 0.3 {
			t.Errorf("%s: the far side of a black photo wears %.2f of the ground, want most of the photo there", slug, a)
		}
	}
}

// On a light theme a card stands over its page and the frame sits under it
// (aria.fm-4vgw.4), and the secondary text on a track panel reads over the
// darkest photo frosted through it.
func TestLightSurfacesHaveDepth(t *testing.T) {
	light := func(c style.Color) float64 { return theme.RgbToOklch(themeRGB(c)).L }
	for slug, k := range lightPalettes(t) {
		if !(light(k.Card) > light(k.Background) && light(k.Background) > light(k.Chrome)) {
			t.Errorf("%s: card %v, page %v, frame %v: want each lighter than the next", slug, k.Card, k.Background, k.Chrome)
		}
		if k.Popover != k.Card {
			t.Errorf("%s: a menu is %v and a card %v, want them one", slug, k.Popover, k.Card)
		}
		a, card := float64(frostLight(&k)), themeRGB(k.Card)
		dark := glassColor(theme.RGB{})
		var g theme.RGB
		for i := range g {
			g[i] = card[i]*(1-a) + dark[i]*a
		}
		if c := theme.Contrast(themeRGB(k.MutedForeground), g); c < 4.5 {
			t.Errorf("%s: secondary text on a panel over a black photo is %.2f:1, want 4.5:1", slug, c)
		}
	}
	for _, e := range theme.Catalog {
		if e.Doc.Mode == "light" {
			continue
		}
		derived, _, err := theme.Derive(e.Doc)
		if err != nil {
			t.Fatal(err)
		}
		k, err := theme.PaletteFrom(derived)
		if err != nil {
			t.Fatal(err)
		}
		if k.Chrome != k.Card || k.Card != style.Hex(derived["card"]) {
			t.Errorf("%s: a dark theme's card is %v and its frame %v, want both the derived %s", e.Doc.Slug, k.Card, k.Chrome, derived["card"])
		}
	}
}

// A dialog on a light theme dims the page behind it; it does not put the
// lights out. The scrim was black at 75% on every ground, which over a
// light page is near-charcoal and reads as dirt around the dialog
// (aria.fm-4vgw). On a light ground it takes about half the black; a dark
// ground keeps its scrim exactly.
func TestLightModalScrimDims(t *testing.T) {
	px := func(tt *ui.Tester, x, y int) theme.RGB {
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return theme.RGB{float64(r>>8) / 255, float64(g>>8) / 255, float64(b>>8) / 255}
	}
	s, tt, _ := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.applyTheme("builtin:solarized-light") })
	settle(tt)
	page := px(tt, 1100, 400)
	edit(s, tt, func() { s.preferencesOpen = true })
	tt.Advance(time.Second)
	settle(tt)
	shot(t, tt, "light-modal-scrim")
	behind := px(tt, 1100, 400)
	if l := theme.RgbToOklch(behind).L; l < 0.6 {
		t.Errorf("behind a dialog the light page %s goes to %s (OKLCH L %.2f): near-charcoal, want it dimmed, L >= 0.6", theme.ToHex(page), theme.ToHex(behind), l)
	}
	if theme.Contrast(page, behind) < 1.6 {
		t.Errorf("behind a dialog the light page barely dims: %s to %s", theme.ToHex(page), theme.ToHex(behind))
	}

	d, dt, _ := newTestShell(t, 1280, 800, false)
	edit(d, dt, func() { d.preferencesOpen = true })
	dt.Advance(time.Second)
	settle(dt)
	if got, want := d.modalScrim(0.75)(), theme.WithAlpha(d.k.Scrim, 0.75); got != want {
		t.Errorf("the dark ground's scrim is %v, want it as it was, %v", got, want)
	}
}
