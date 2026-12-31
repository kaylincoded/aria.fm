package theme

import (
	"fmt"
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

// coverGrounds are the palettes a cover is laid over: aria.fm's own and
// every built-in.
func coverGrounds(t *testing.T) map[string]Tokens {
	t.Helper()
	out := map[string]Tokens{"aria": AriaTokens}
	for _, e := range Catalog {
		derived, _, err := Derive(e.Doc)
		if err != nil {
			t.Fatal(err)
		}
		k, err := PaletteFrom(derived)
		if err != nil {
			t.Fatal(err)
		}
		out[e.Doc.Slug] = k
	}
	return out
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
	light := AriaTokens
	light.Background, light.Foreground = style.Hex("#faf4ed"), style.Hex("#575279")
	derived, _, err := Derive(ThemeDoc{Tier: "B", Anchors: ThemeAnchors{Background: "#faf4ed", Foreground: "#575279"}})
	if err != nil {
		t.Fatal(err)
	}
	if light, err = PaletteFrom(derived); err != nil {
		t.Fatal(err)
	}
	for name, base := range map[string]Tokens{"dark": AriaTokens, "light": light} {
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
