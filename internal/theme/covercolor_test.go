package theme

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// Color from the cover (aria.fm-kw5t.1): whatever a cover is, the palette
// made from it is held to the bar every theme is held to, and its accent
// reads as text wherever the app sets text in it.

// coverCases are covers chosen to break a naive extraction: one each
// warm, cold, near-gray, neon (very light and saturated) and very dark.
var coverCases = []struct {
	name  string
	cover Cover
	tints bool // whether a palette is expected at all
}{
	{"warm", Cover{Base: RGB{0.25, 0.10, 0.05}, Vibrant: RGB{0.92, 0.45, 0.15}, Light: RGB{0.98, 0.75, 0.55}}, true},
	{"cold", Cover{Base: RGB{0.04, 0.08, 0.20}, Vibrant: RGB{0.20, 0.45, 0.95}, Light: RGB{0.60, 0.75, 0.98}}, true},
	{"gray", Cover{Base: RGB{0.12, 0.12, 0.125}, Vibrant: RGB{0.55, 0.55, 0.56}, Light: RGB{0.80, 0.80, 0.80}}, false},
	{"neon", Cover{Base: RGB{0.10, 0.20, 0.02}, Vibrant: RGB{0.80, 1.00, 0.10}, Light: RGB{0.92, 1.00, 0.60}}, true},
	{"deep", Cover{Base: RGB{0.03, 0.00, 0.06}, Vibrant: RGB{0.30, 0.05, 0.45}, Light: RGB{0.45, 0.20, 0.60}}, true},
	{"rose", Cover{Base: RGB{0.20, 0.03, 0.08}, Vibrant: RGB{0.95, 0.20, 0.40}, Light: RGB{1.00, 0.70, 0.80}}, true},
	// The yellows and olives (aria.fm-4vgw): the fixture's warm cover,
	// which fades from brown to olive, a lemon, a mustard and a true
	// chartreuse.
	{"olive", Cover{Base: ParseHex("#2a1e10"), Vibrant: ParseHex("#b4b43c"), Light: ParseHex("#d8d070")}, true},
	{"lemon", Cover{Base: ParseHex("#3a3410"), Vibrant: ParseHex("#f0e040"), Light: ParseHex("#f8f0a0")}, true},
	{"mustard", Cover{Base: ParseHex("#302408"), Vibrant: ParseHex("#d4a017"), Light: ParseHex("#e8d090")}, true},
	{"chartreuse", Cover{Base: ParseHex("#1e2808"), Vibrant: ParseHex("#a0c030"), Light: ParseHex("#d0e890")}, true},
}

// coverGrounds are the palettes a cover is laid over: aria.fm's own two. No
// other theme wears one (aria.fm-kw5t.7).
func coverGrounds(t *testing.T) map[string]Tokens {
	t.Helper()
	return map[string]Tokens{"aria": AriaTokens, "aria-light": AriaLightTokens}
}

func rgbOf(c style.Color) RGB {
	return RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

func contrastOf(a, b style.Color) float64 { return Contrast(rgbOf(a), rgbOf(b)) }

// brandSlack is how much contrast the brand may lose to the cover's tint
// where it is under AA on the theme's own ground already: a step no eye
// tells apart.
const brandSlack = 0.15

func TestCoverAccentClearsAAOnEveryGround(t *testing.T) {
	for ground, base := range coverGrounds(t) {
		for _, c := range coverCases {
			t.Run(fmt.Sprintf("%s/%s", ground, c.name), func(t *testing.T) {
				k, ok := CoverTokens(base, c.cover)
				if ok != c.tints {
					t.Fatalf("tinted = %v, want %v", ok, c.tints)
				}
				if !ok {
					if k != base {
						t.Error("a cover that yields no palette changed the theme's")
					}
					return
				}
				// The brand is the theme's own under every cover (aria.fm-kw5t.3):
				// the rose, its label, its hover, the ring and the rose ink.
				if k.Primary != base.Primary || k.PrimaryFg != base.PrimaryFg || k.PrimaryHover != base.PrimaryHover ||
					k.Ring != base.Ring || k.PrimaryInk != base.PrimaryInk {
					t.Errorf("the cover changed the brand's colors")
				}
				// What plays now takes the cover's accent, held to AA on
				// every surface it is set on (aria.fm-kw5t.4).
				for _, on := range []struct {
					name string
					c    style.Color
				}{{"background", k.Background}, {"wash", k.Wash}, {"card", k.Card}, {"secondary", k.Secondary}} {
					if r := contrastOf(k.Playing, on.c); r < AAText {
						t.Errorf("the playing color %v on %s is %.2f:1", k.Playing, on.name, r)
					}
				}
				// And it reads on the tinted room as well as on the theme's
				// own: at AA, or no worse than the theme already sets it.
				for _, on := range []struct {
					name     string
					c, theme style.Color
				}{{"background", k.Background, base.Background}, {"card", k.Card, base.Card}, {"secondary", k.Secondary, base.Secondary}, {"wash", k.Wash, base.Background}} {
					for _, ink := range []struct {
						name string
						c    style.Color
					}{{"accent", k.Primary}, {"accent ink", k.PrimaryInk}} {
						r, was := contrastOf(ink.c, on.c), contrastOf(ink.c, on.theme)
						// On the light page the rose is under AA before any
						// cover. There it is held to the 3:1 a mark or a
						// control needs, and its ink, the rose as text, to AA
						// (aria.fm-kw5t.7).
						if ground == "aria-light" {
							floor := 3.0
							if ink.name == "accent ink" && on.name != "wash" {
								floor = AAText
							}
							if r < floor {
								t.Errorf("%s on %s is %.2f:1, want %.1f", ink.name, on.name, r, floor)
							}
							continue
						}
						if r < AAText && r < was-brandSlack {
							t.Errorf("%s on %s is %.2f:1, on the theme's own %.2f:1", ink.name, on.name, r, was)
						}
					}
				}
				// The page's own text over the wash's far end.
				if r := contrastOf(k.Foreground, k.Wash); r < AAText {
					t.Errorf("body text on the wash is %.2f:1", r)
				}
				if r := contrastOf(k.MutedForeground, k.Wash); r < AAText {
					t.Errorf("secondary text on the wash is %.2f:1", r)
				}
				// The lyrics over the lyrics view's glow.
				if r := contrastOf(k.Foreground, k.Glow); r < AAText {
					t.Errorf("body text on the glow is %.2f:1", r)
				}
				if r := contrastOf(k.MutedForeground, k.Glow); r < AAText {
					t.Errorf("secondary text on the glow is %.2f:1", r)
				}
				if k.Glow == k.Wash {
					t.Error("the glow took none of the accent")
				}
				// And the tinted palette passes the gate every theme
				// passes.
				if v := ValidateTokens(TokensHex(k), nil); len(v) > 0 {
					t.Errorf("the tinted palette fails validation: %v", v)
				}
			})
		}
	}
}

// The tint follows the cover: a warm cover warms the ground, a cold one
// cools it, and the lyrics' glow takes the cover's hue. The accent stays the
// brand's (aria.fm-kw5t.3).
func TestCoverTintFollowsTheCoversHue(t *testing.T) {
	warm, _ := CoverTokens(AriaTokens, coverCases[0].cover)
	cold, _ := CoverTokens(AriaTokens, coverCases[1].cover)
	if warm.Background.R <= warm.Background.B {
		t.Errorf("a warm cover's ground %v is not warm", warm.Background)
	}
	if cold.Background.B <= cold.Background.R {
		t.Errorf("a cold cover's ground %v is not cold", cold.Background)
	}
	if warm.Playing.R <= warm.Playing.B || cold.Playing.B <= cold.Playing.R {
		t.Errorf("what plays does not take the covers' hues: warm %v, cold %v", warm.Playing, cold.Playing)
	}
	if warm.Glow.R <= warm.Glow.B || cold.Glow.B <= cold.Glow.R {
		t.Errorf("the glows do not take the covers' hues: warm %v, cold %v", warm.Glow, cold.Glow)
	}
}

// The tint is a wash, not a repaint: the ground stays dark on a dark theme
// and light on a light one, and the surfaces keep aria.fm's ramp.
func TestCoverTintKeepsThePolarity(t *testing.T) {
	for name, base := range coverGrounds(t) {
		for _, c := range coverCases {
			k, ok := CoverTokens(base, c.cover)
			if !ok {
				continue
			}
			if IsLight(rgbOf(k.Background)) != IsLight(rgbOf(base.Background)) {
				t.Errorf("%s/%s: the ground changed polarity", name, c.name)
			}
			if IsLight(rgbOf(k.Wash)) != IsLight(rgbOf(base.Background)) {
				t.Errorf("%s/%s: the wash changed polarity", name, c.name)
			}
		}
	}
}

// A yellow or olive cover's glow reads as gold, not as olive drab: a dark
// or muted yellow is olive to the eye (aria.fm-4vgw), so its hue is turned
// toward gold and amber (a very light one, cream, reads as yellow and may
// stay), while a true chartreuse keeps its green. Since the
// accent stays the brand's, the glow is where the cover's color shows
// (aria.fm-kw5t.3).
func TestCoverYellowsReadAsGold(t *testing.T) {
	cases := map[string]Cover{}
	for _, c := range coverCases {
		cases[c.name] = c.cover
	}
	for ground, base := range coverGrounds(t) {
		for _, name := range []string{"olive", "lemon", "mustard"} {
			k, ok := CoverTokens(base, cases[name])
			if !ok {
				t.Errorf("%s/%s: no palette", ground, name)
				continue
			}
			if g := RgbToOklch(rgbOf(k.Glow)); g.C > 0.02 && g.H > 95 && g.H < 118 && g.L < 0.84 {
				t.Errorf("%s/%s: glow %s (L%.2f C%.3f H%.0f) is olive", ground, name, hexOfColor(k.Glow), g.L, g.C, g.H)
			}
		}
		k, _ := CoverTokens(base, cases["chartreuse"])
		if g := RgbToOklch(rgbOf(k.Glow)); g.H < 118 {
			t.Errorf("%s/chartreuse: glow %s (H%.0f) lost the cover's green", ground, hexOfColor(k.Glow), g.H)
		}
	}
}

// A soft cover gives a soft room. The tint used one fixed chroma for every
// cover, its hue from the cover's most colorful swatch, so a pale, dusty
// cover (Copacetic's sage) came out as deep and saturated a green as a vivid
// one, and darker grounds made it read richer still (aria.fm-kw5t.5). The
// room now follows what most of the cover looks like (its mean): no more
// colorful, for its lightness, than the cover itself.
func TestASoftCoverGivesASoftRoom(t *testing.T) {
	green, darkGreen := ParseHex("#3c8c46"), ParseHex("#12301a")
	pale := Cover{Base: darkGreen, Vibrant: green, Light: ParseHex("#a8d8a0"), Mean: ParseHex("#a9c9a4")}
	vivid := Cover{Base: darkGreen, Vibrant: green, Light: ParseHex("#a8d8a0"), Mean: ParseHex("#2f9a40")}
	chroma := func(c style.Color) float64 { return RgbToOklch(rgbOf(c)).C }
	for ground, base := range coverGrounds(t) {
		p, okP := CoverTokens(base, pale)
		v, okV := CoverTokens(base, vivid)
		if !okP || !okV {
			t.Errorf("%s: no palette (pale %v, vivid %v)", ground, okP, okV)
			continue
		}
		for _, c := range []struct {
			name           string
			soft, vivid, b style.Color
		}{{"wash", p.Wash, v.Wash, base.Background}, {"glow", p.Glow, v.Glow, base.Background}} {
			if chroma(c.vivid) <= chroma(c.b)+0.005 {
				continue // the vivid cover itself is held back here: nothing to compare
			}
			if chroma(c.soft) > 0.6*chroma(c.vivid) {
				t.Errorf("%s: the pale cover's %s %s (C%.3f) is nearly as colorful as the vivid one's %s (C%.3f)",
					ground, c.name, hexOfColor(c.soft), chroma(c.soft), hexOfColor(c.vivid), chroma(c.vivid))
			}
		}
		// For its lightness, the room is no more colorful than the cover.
		m := RgbToOklch(pale.Mean)
		for name, c := range map[string]style.Color{"ground": p.Background, "wash": p.Wash, "glow": p.Glow} {
			o := RgbToOklch(rgbOf(c))
			if o.C > 0.012 && o.C/max(o.L, 0.25) > 1.3*m.C/max(m.L, 0.25) {
				t.Errorf("%s: the pale cover's %s %s (L%.2f C%.3f) is more saturated than the cover (L%.2f C%.3f)",
					ground, name, hexOfColor(c), o.L, o.C, m.L, m.C)
			}
		}
	}
}

// aria.fm (light) is a light palette like any other: it passes the gate, its
// rose is the brand's hue and holds 3:1 as a mark with a white label at 3:1
// or better on it, and cards stand off the page (aria.fm-kw5t.7).
func TestAriaLightStandsAsATheme(t *testing.T) {
	k := AriaLightTokens
	if v := ValidateTokens(TokensHex(k), nil); len(v) > 0 {
		t.Errorf("fails validation: %v", v)
	}
	brand, rose := RgbToOklch(ParseHex(BrandPrimary)), RgbToOklch(rgbOf(k.Primary))
	if d := rose.H - brand.H; d > 3 || d < -3 {
		t.Errorf("the rose's hue is %.0f, the brand's %.0f", rose.H, brand.H)
	}
	for name, on := range map[string]style.Color{"page": k.Background, "card": k.Card, "frame": k.Chrome, "chip": k.Secondary, "label": k.PrimaryFg} {
		if r := contrastOf(k.Primary, on); r < 3 {
			t.Errorf("the rose against the %s is %.2f:1", name, r)
		}
	}
	if !IsLight(rgbOf(k.Background)) || RgbToOklch(rgbOf(k.Card)).L <= RgbToOklch(rgbOf(k.Background)).L {
		t.Errorf("page %v, card %v: want a light page with the card over it", k.Background, k.Card)
	}
}

// A cover has to show on the light page. It did not: the tint was held back
// until the rose read within a hair of what it does on the untinted page,
// which left a wash of a few 8-bit steps, and a listener with the setting on
// saw no change but the playing row (aria.fm-kw5t.7). The distance is
// Euclidean in OKLab, where about 0.02 is a step the eye finds between two
// fields side by side.
func TestACoverShowsOnTheLightPage(t *testing.T) {
	lab := func(c style.Color) [3]float64 {
		o := RgbToOklch(rgbOf(c))
		return [3]float64{o.L, o.C * math.Cos(o.H*math.Pi/180), o.C * math.Sin(o.H*math.Pi/180)}
	}
	apart := func(a, b style.Color) float64 {
		x, y := lab(a), lab(b)
		return math.Sqrt((x[0]-y[0])*(x[0]-y[0]) + (x[1]-y[1])*(x[1]-y[1]) + (x[2]-y[2])*(x[2]-y[2]))
	}
	for _, c := range coverCases {
		if !c.tints {
			continue
		}
		// As the window hands covers over: with their mean, here the vivid
		// swatch's own color and a dusty one's.
		v := RgbToOklch(c.cover.Vibrant)
		for what, m := range map[string]oklch{"vivid": v, "dusty": {L: 0.6, C: min(v.C, 0.05), H: v.H}} {
			cover := c.cover
			cover.Mean = OklchToRgb(m)
			k, ok := CoverTokens(AriaLightTokens, cover)
			if !ok {
				t.Errorf("%s/%s: no palette", c.name, what)
				continue
			}
			// The page moves little, as the dark one does
			// (TestTheLightPageIsTintedAndNotPainted); the wash is where
			// the cover shows.
			page, wash := 0.008, 0.04
			if what == "dusty" {
				page, wash = 0.005, 0.022
			}
			if d := apart(k.Background, AriaLightTokens.Background); d < page {
				t.Errorf("%s/%s: the page %s is %.3f from the untinted one", c.name, what, hexOfColor(k.Background), d)
			}
			if d := apart(k.Wash, AriaLightTokens.Background); d < wash {
				t.Errorf("%s/%s: the wash %s is %.3f from the untinted page", c.name, what, hexOfColor(k.Wash), d)
			}
		}
	}
}

// Near white sRGB holds little chroma, and a tint past it clips to another
// hue: a blue cover's lyrics glowed cyan (aria.fm-kw5t.7). Every tint of the
// light page keeps the hue it was given, so page, wash and glow agree.
func TestTheLightTintsKeepTheirHue(t *testing.T) {
	for _, h := range []float64{0, 30, 60, 90, 130, 160, 200, 230, 260, 290, 330} {
		c := OklchToRgb(oklch{L: 0.65, C: 0.11, H: h})
		mean := RgbToOklch(c).H
		k, ok := CoverTokens(AriaLightTokens, Cover{Base: c, Vibrant: c, Light: c, Mean: c})
		if !ok {
			t.Errorf("hue %.0f: no palette", h)
			continue
		}
		want := goldNotOlive(RgbToOklch(c), true).H
		for name, got := range map[string]style.Color{"wash": k.Wash, "glow": k.Glow} {
			o := RgbToOklch(rgbOf(got))
			d := math.Abs(math.Mod(o.H-want+540, 360) - 180)
			if d > 8 {
				t.Errorf("cover hue %.0f: the %s %s is hue %.0f, want %.0f", mean, name, hexOfColor(got), o.H, want)
			}
		}
	}
}

// labOf is a color in CIELAB, whose distances are close to what the eye
// makes of a difference near black and near white alike, where OKLab's
// overstate the dark end.
func labOf(c style.Color) [3]float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	f := func(v float64) float64 {
		if v > 0.008856 {
			return math.Cbrt(v)
		}
		return 7.787*v + 16.0/116
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	x, y, z := f((0.4124*r+0.3576*g+0.1805*b)/0.9505), f(0.2126*r+0.7152*g+0.0722*b), f((0.0193*r+0.1192*g+0.9505*b)/1.089)
	return [3]float64{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

func deltaE(a, b style.Color) float64 {
	x, y := labOf(a), labOf(b)
	return math.Sqrt((x[0]-y[0])*(x[0]-y[0]) + (x[1]-y[1])*(x[1]-y[1]) + (x[2]-y[2])*(x[2]-y[2]))
}

// The light page is tinted between two that were tried and seen live
// (aria.fm-kw5t.7). The first moved the page and the sidebar five times as
// far from neutral as the dark theme's under the same cover, and the window
// read as painted. The second moved them as far as the dark theme's and no
// further, and read as gray: near white the same step is harder to see. So
// it goes a little past the dark one, and never under a step that shows.
func TestTheLightPageIsTintedAndNotPainted(t *testing.T) {
	for _, m := range []struct {
		name, mean, vibrant, light string
		least                      float64
	}{
		{"red", "#7d0103", "#d01010", "#e06060", 6}, {"orange", "#fe5e12", "#fe5e12", "#ffb080", 6},
		{"green", "#afdaa3", "#3cc060", "#a0e0a0", 6}, {"blue", "#89b3f5", "#89b3f5", "#c0d8ff", 6},
		{"purple", "#c9a1f0", "#c060f0", "#e0c0ff", 6}, {"dark", "#30201a", "#a04020", "#d0a080", 3},
		{"deep green", "#3f6b52", "#30b070", "#a0d8b0", 4},
	} {
		c := Cover{Base: ParseHex("#101512"), Mean: ParseHex(m.mean), Vibrant: ParseHex(m.vibrant), Light: ParseHex(m.light)}
		d, okD := CoverTokens(AriaTokens, c)
		l, okL := CoverTokens(AriaLightTokens, c)
		if !okD || !okL {
			t.Fatalf("%s: no palette", m.name)
		}
		// The frame is the most a dark theme's flat surfaces move; its page
		// is near black, where hardly any color shows.
		most := deltaE(d.Chrome, AriaTokens.Chrome) + 5
		for name, got := range map[string]float64{
			"page": deltaE(l.Background, AriaLightTokens.Background), "frame": deltaE(l.Chrome, AriaLightTokens.Chrome),
		} {
			// The frame is the deepest plane of a light window and carries
			// the most of the cover (aria.fm-4vgw.5).
			if name == "frame" {
				most += 2
			}
			if got > most {
				t.Errorf("%s: the light %s moves %.1f, the dark frame %.1f: painted", m.name, name, got, deltaE(d.Chrome, AriaTokens.Chrome))
			}
			if got < m.least {
				t.Errorf("%s: the light %s moves %.1f, want at least %.1f to be seen", m.name, name, got, m.least)
			}
		}
		if got, dark := deltaE(l.Wash, AriaLightTokens.Wash), deltaE(d.Wash, AriaTokens.Wash); got > dark+3 {
			t.Errorf("%s: the light wash moves %.1f, the dark one %.1f", m.name, got, dark)
		}
		if testing.Verbose() {
			t.Logf("%-10s dark page %4.1f frame %4.1f wash %4.1f glow %4.1f | light page %4.1f frame %4.1f wash %4.1f glow %4.1f  %s %s %s", m.name,
				deltaE(d.Background, AriaTokens.Background), deltaE(d.Chrome, AriaTokens.Chrome), deltaE(d.Wash, AriaTokens.Wash), deltaE(d.Glow, AriaTokens.Glow),
				deltaE(l.Background, AriaLightTokens.Background), deltaE(l.Chrome, AriaLightTokens.Chrome), deltaE(l.Wash, AriaLightTokens.Wash), deltaE(l.Glow, AriaLightTokens.Glow),
				hexOfColor(l.Background), hexOfColor(l.Chrome), hexOfColor(l.Wash))
		}
	}
}
