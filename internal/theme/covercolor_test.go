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
				// The accent is text in places (the lyrics' current
				// line, a link, the brand-on-tint pill), so it is held
				// to AA against every ground it is set on.
				for _, on := range []struct {
					name string
					c    style.Color
				}{{"background", k.Background}, {"wash", k.Wash}, {"card", k.Card}, {"secondary", k.Secondary}} {
					if r := contrastOf(k.Primary, on.c); r < AAText {
						t.Errorf("accent %v on %s %v is %.2f:1", k.Primary, on.name, on.c, r)
					}
					if r := contrastOf(k.PrimaryInk, on.c); r < AAText {
						t.Errorf("accent ink on %s is %.2f:1", on.name, r)
					}
				}
				// A label on the accent, and on its hover.
				if r := contrastOf(k.PrimaryFg, k.Primary); r < AAText {
					t.Errorf("text on the accent is %.2f:1", r)
				}
				if r := contrastOf(k.PrimaryFg, k.PrimaryHover); r < AAText {
					t.Errorf("text on the hovered accent is %.2f:1", r)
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
// cools it, and the accent takes the cover's hue.
func TestCoverTintFollowsTheCoversHue(t *testing.T) {
	warm, _ := CoverTokens(AriaTokens, coverCases[0].cover)
	cold, _ := CoverTokens(AriaTokens, coverCases[1].cover)
	if !(warm.Background.R > warm.Background.B) {
		t.Errorf("a warm cover's ground %v is not warm", warm.Background)
	}
	if !(cold.Background.B > cold.Background.R) {
		t.Errorf("a cold cover's ground %v is not cold", cold.Background)
	}
	if !(warm.Primary.R > warm.Primary.B) || !(cold.Primary.B > cold.Primary.R) {
		t.Errorf("the accents do not take the covers' hues: warm %v, cold %v", warm.Primary, cold.Primary)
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
