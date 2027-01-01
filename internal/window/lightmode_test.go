package window

import (
	"image"
	"math"
	"strings"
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

// The detail pages' text lies on the hero, scrolled or not. On every light
// built-in the faintest of it holds AA over the print of any color a photo
// can hold, black included (aria.fm-feha, aria.fm-4vgw.4).
func TestLightHeroHoldsItsText(t *testing.T) {
	for slug, k := range lightPalettes(t) {
		ink, paper := themeRGB(heroForeground(&k)), themeRGB(keyPaper(&k))
		worst, of := 99.0, theme.RGB{}
		for i := range 9 * 9 * 9 {
			c := theme.RGB{float64(i%9) / 8, float64(i/9%9) / 8, float64(i/81) / 8}
			// Every color as the photo's darkest, the least light it gets.
			l := theme.RgbToOklch(c).L
			g := keyTone(c, l, l, l+1)
			var fg theme.RGB
			for ch := range fg {
				g[ch] = min(max(g[ch], 0), 1) * paper[ch]
				fg[ch] = ink[ch]*heroFaint + g[ch]*(1-heroFaint)
			}
			if at := theme.Contrast(fg, g); at < worst {
				worst, of = at, c
			}
		}
		if worst < 4.5 {
			t.Errorf("%s: a caption over the print of %s is %.2f:1, want 4.5:1", slug, theme.ToHex(of), worst)
		}
	}
}

// A dim portrait is not overexposed (aria.fm-4vgw.4, seen live): its lights
// stay short of white and its face keeps its modeling. Printed from 0.805
// with its lights at white, a near-black one came out baby blue with a blank
// face.
func TestLightHeroIsNotOverexposed(t *testing.T) {
	const lo, hi = 0.15, 0.6
	at := func(l float64) float64 { return theme.RgbToOklch(keyTone(theme.Oklch(l, 0.02, 60), l, lo, hi)).L }
	if l := at(hi); l > 0.94 {
		t.Errorf("the lights of a dim photo are printed at %.3f, near white", l)
	}
	if d := at(hi) - at(0.35); d < 0.1 {
		t.Errorf("a face's lights and shadows are %.3f apart, want at least 0.1", d)
	}
	if l := at(0.25); l > 0.78 {
		t.Errorf("a near-black backdrop is printed at %.3f", l)
	}
	// A bright photo is still bright.
	if l := theme.RgbToOklch(keyTone(theme.RGB{1, 1, 1}, 1, 0.2, 1)).L; l < 0.97 {
		t.Errorf("white in a bright photo is printed at %.3f", l)
	}
}

// The print keeps the photo's depth (aria.fm-4vgw.4, seen live): pressed into
// the light tones whole, with its colors cut off at a line, a face was flat
// patches of orange. The photo here is a dark wall beside a lit cheek, both
// with the same fine shading.
func TestLightHeroKeepsItsDepth(t *testing.T) {
	const w, h, shade = 320, 320, 0.03
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			l, c := 0.25, 0.02
			if x >= w/2 {
				l, c = 0.65, 0.13
			}
			if x/8%2 == 0 {
				l += shade
			} else {
				l -= shade
			}
			px := theme.Oklch(l, c, 50)
			for ch := range 3 {
				img.Pix[img.PixOffset(x, y)+ch] = uint8(min(max(px[ch], 0), 1)*255 + 0.5)
			}
			img.Pix[img.PixOffset(x, y)+3] = 255
		}
	}
	out := keyPrint(img)
	light := func(x int) float64 {
		c := out.NRGBAAt(x, h/2)
		return theme.RgbToOklch(theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}).L
	}
	for _, side := range []struct {
		what string
		x    int
	}{{"dark wall", 84}, {"lit cheek", 244}} {
		if d := light(side.x) - light(side.x+8); math.Abs(d) < 2*shade*0.6 {
			t.Errorf("the shading of the %s is %.3f in the print of %.3f in the photo", side.what, math.Abs(d), 2*shade)
		}
	}
	if d := light(244) - light(84); d < 0.18 {
		t.Errorf("the cheek is %.3f over the wall, want 0.18", d)
	}
	// Two strong colors are still two.
	chroma := func(c float64) float64 {
		return theme.RgbToOklch(keyTone(theme.Oklch(0.65, c, 50), 0.65, 0.1, 0.9)).C
	}
	if a, b := chroma(0.12), chroma(0.17); b-a < 0.008 {
		t.Errorf("colors of 0.12 and 0.17 are printed at %.3f and %.3f", a, b)
	}
}

func BenchmarkKeyPrint(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 1000, 1000))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	for b.Loop() {
		keyPrint(img)
	}
}

// The photo stays on the page however far it is scrolled: it was washed out
// to a tenth of itself (aria.fm-4vgw.4). The hero is half black and half
// red here, and scrolled those halves must still be told apart at a glance,
// and from the page.
func TestLightHeroStaysWhenScrolled(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 640, 640))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+3] = 255
		if i/4%640 >= 320 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 230, 60, 50
		}
	}
	s, tt, _ := newTestShell(t, 940, 710, false)
	edit(s, tt, func() { s.applyTheme("builtin:catppuccin-latte") })
	settle(tt)
	poke(s, func() { s.art.putImage(fixtureHeroURL, img) })
	at := route{kind: "artist", id: fixtureArtistID}
	edit(s, tt, func() { s.navigate(at) })
	tt.Advance(2 * time.Second)
	settle(tt)
	px := func(x, y int) theme.RGB {
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return theme.RGB{float64(r>>8) / 255, float64(g>>8) / 255, float64(b>>8) / 255}
	}
	// The page's bare left and right margins, clear of its cards.
	left, right := int(s.sidebarWidth())+4, 940-22
	if c := theme.RgbToOklch(px(right, 80)); c.C < 0.12 {
		t.Errorf("unscrolled, the far side of the photo is %s, want its own red", theme.ToHex(px(right, 80)))
	}
	poke(s, func() { pageState(s, at, func() *artistState { return nil }).scroll.ScrollTo(0, 420) })
	tt.Advance(time.Second)
	settle(tt)
	shot(t, tt, "light-hero-scrolled")
	page := theme.RgbToOklch(themeRGB(s.k.Background))
	for _, y := range []int{120, 400, 600} {
		dark, red := theme.RgbToOklch(px(left, y)), theme.RgbToOklch(px(right, y))
		if page.L-dark.L < 0.12 || red.C < 0.04 {
			t.Errorf("scrolled, at %d down the black half is %s and the red %s on a page of %s: the photo is gone", y, theme.ToHex(px(left, y)), theme.ToHex(px(right, y)), theme.ToHex(themeRGB(s.k.Background)))
		}
	}
}

// On a light theme the frame, the page and what stands in front of it are
// three planes told apart at a glance (aria.fm-4vgw.4, aria.fm-4vgw.5): in
// order is not enough, as 3.5 of CIELAB's 100 between them, on every theme,
// read as one shade. And the secondary text on a track panel reads over the
// darkest photo frosted through it.
func TestLightSurfacesHaveDepth(t *testing.T) {
	light := func(c style.Color) float64 {
		return 116*math.Cbrt(luminance(themeRGB(c))) - 16
	}
	palettes := lightPalettes(t)
	palettes["aria-light"] = theme.AriaLightTokens
	for name, hex := range map[string][2]string{
		"pale": {"#e8d8c8", "#c08850"}, "blue": {"#89b3f5", "#89b3f5"}, "green": {"#afdaa3", "#3cc060"},
		"orange": {"#fe5e12", "#fe5e12"}, "dark": {"#30201a", "#a04020"}, "purple": {"#5b4a86", "#7050c0"},
	} {
		mean, c := theme.ParseHex(hex[0]), theme.ParseHex(hex[1])
		k, ok := theme.CoverTokens(theme.AriaLightTokens, theme.Cover{Base: theme.ParseHex("#101512"), Vibrant: c, Light: c, Mean: mean})
		if !ok {
			t.Fatalf("%s gives no palette", name)
		}
		palettes["aria-light under "+name] = k
	}
	for slug, k := range palettes {
		page := light(k.Background)
		if d := page - light(k.Chrome); d < 5.5 {
			t.Errorf("%s: the page is %.1f lighter than the frame, want 5.5", slug, d)
		}
		// The bar is its own plane between them. As the card's near-white it
		// glared, and showed nothing of the cover (seen live).
		if d := page - light(k.Bar); d < 4 {
			t.Errorf("%s: the page is %.1f lighter than the bar, want 4", slug, d)
		}
		if d := light(k.Bar) - light(k.Chrome); d < 2 {
			t.Errorf("%s: the bar is %.1f lighter than the frame, want 2", slug, d)
		}
		bar, ground, frame := theme.RgbToOklch(themeRGB(k.Bar)), theme.RgbToOklch(themeRGB(k.Background)), theme.RgbToOklch(themeRGB(k.Chrome))
		if strings.Contains(slug, "under") && (bar.C < 1.5*ground.C || bar.C < 1.3*frame.C || bar.C < 0.018) {
			t.Errorf("%s: the bar holds %.3f of color, the page %.3f and the frame %.3f: want the most of the cover in the bar", slug, bar.C, ground.C, frame.C)
		}
		// The foot of a page under a cover is its wash.
		if d := light(k.Wash) - light(k.Chrome); d < 1.5 {
			t.Errorf("%s: the page's foot is %.1f lighter than the frame, want 1.5", slug, d)
		}
		if c := theme.Contrast(themeRGB(k.MutedForeground), themeRGB(k.Chrome)); c < 4.5 {
			t.Errorf("%s: secondary text on the frame is %.2f:1, want 4.5:1", slug, c)
		}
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
		if k.Chrome != k.Card || k.Bar != k.Card || k.Card != style.Hex(derived["card"]) {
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

// The line under a side panel's header is a trace on every light theme, seen
// when looked for (aria.fm-4vgw.5, seen live: the theme's border drew the eye
// there), and the theme's border on a dark one.
func TestFrameRuleIsQuietOnLight(t *testing.T) {
	s, tt, _ := newTestShell(t, 940, 710, false)
	rule := func(k theme.Tokens) style.Color {
		var c style.Color
		onShell(s, tt, func() {
			was := s.k
			s.k = k
			c = s.frameRule()
			s.k = was
		})
		return c
	}
	edit(s, tt, func() { s.applyTheme("builtin:catppuccin-mocha") })
	if got := rule(s.k); got != s.k.Border {
		t.Errorf("a dark theme's rule is %v, want its border %v", got, s.k.Border)
	}
	edit(s, tt, func() { s.applyTheme(nativeLightTheme) })
	for slug, k := range lightPalettes(t) {
		c, on := rule(k), themeRGB(k.Chrome)
		ink, a := themeRGB(c), float64(c.A)/255
		var drawn theme.RGB
		for i := range drawn {
			drawn[i] = ink[i]*a + on[i]*(1-a)
		}
		if d := theme.RgbToOklch(on).L - theme.RgbToOklch(drawn).L; d < 0.006 || d > 0.018 {
			t.Errorf("%s: the rule is %.3f under its panel, want a trace of 0.006 to 0.018", slug, d)
		}
	}
}
