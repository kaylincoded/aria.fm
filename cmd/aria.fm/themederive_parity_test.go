package main

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Parity with lib/theme/derive.test.ts (aria.fm-0lnu, aria.fm-cb0f.8): each
// vitest case against the Go port, same inputs, same expectations. The
// helpers here are shared by the other theme *_parity_test.go files.

// themeParityDoc is derive.test.ts's doc(): aria.fm's own ground as a tier-B
// custom document.
func themeParityDoc() themeDoc {
	return themeDoc{
		schema: 1, slug: "t", name: "T", mode: "dark", tier: "B", source: "custom",
		anchors: themeAnchors{background: "#000000", foreground: "#fafafa"},
	}
}

// themeParityDocOn is doc() on another ground.
func themeParityDocOn(background, foreground string) themeDoc {
	d := themeParityDoc()
	d.anchors = themeAnchors{background: background, foreground: foreground}
	return d
}

// themeParityCatalog is the ten palettes derive.test.ts and validate.test.ts
// list, backgrounds and text as their upstreams ship them. Not the shipped
// catalog: Matte Black, Osaka Jade, Ristretto and Rosé Pine Dawn are here.
var themeParityCatalog = []struct{ name, bg, fg, mode string }{
	{"Catppuccin Mocha", "#1e1e2e", "#cdd6f4", "dark"},
	{"Tokyo Night", "#1a1b26", "#a9b1d6", "dark"},
	{"Nord", "#2e3440", "#d8dee9", "dark"},
	{"Gruvbox", "#282828", "#d4be98", "dark"},
	{"Everforest", "#2d353b", "#d3c6aa", "dark"},
	{"Kanagawa", "#1f1f28", "#dcd7ba", "dark"},
	{"Matte Black", "#121212", "#bebebe", "dark"},
	{"Osaka Jade", "#111c18", "#c1c497", "dark"},
	{"Ristretto", "#2c2525", "#e6d9db", "dark"},
	{"Rosé Pine Dawn", "#faf4ed", "#575279", "light"},
}

// themeParityDerive derives or fails the test; derive's error is a programming
// fault, never a bad palette.
func themeParityDerive(t *testing.T, doc themeDoc) (map[string]string, []deriveWarning) {
	t.Helper()
	tokens, warnings, err := derive(doc)
	if err != nil {
		t.Fatal(err)
	}
	return tokens, warnings
}

// themeParityKeys is Object.keys(x).sort().
func themeParityKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// themeParitySortedTokens is [...THEME_TOKENS].sort().
func themeParitySortedTokens() []string { return slices.Sorted(slices.Values(themeTokens)) }

// closeTo is vitest's toBeCloseTo(want, digits).
func themeCloseTo(got, want float64, digits int) bool {
	return math.Abs(got-want) < math.Pow(10, -float64(digits))/2
}

// derive, against aria.fm's own palette

// it("returns the hand-authored surface ramp exactly")
func TestDeriveReturnsTheHandAuthoredSurfaceRampExactly(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	for token, want := range map[string]string{
		"card":             "#0f0f0f",
		"popover":          "#0f0f0f",
		"muted":            "#171717",
		"secondary":        "#171717",
		"secondary-press":  "#1b1b1b",
		"accent":           "#1f1f1f",
		"border":           "#242424",
		"input":            "#242424",
		"border-hover":     "#474747",
		"muted-foreground": "#999999",
	} {
		if tokens[token] != want {
			t.Errorf("%s is %s, want %s", token, tokens[token], want)
		}
	}
}

// it("returns the hand-authored monogram values")
func TestDeriveReturnsTheHandAuthoredMonogramValues(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	if tokens["mark"] != "#131313" {
		t.Errorf("mark is %s, want #131313", tokens["mark"])
	}
	// #211214 authored; one unit of blue away is quantization.
	if !regexp.MustCompile(`^#21121[34]$`).MatchString(tokens["mark-dot"]) {
		t.Errorf("mark-dot is %s, want #211213 or #211214", tokens["mark-dot"])
	}
}

// it("passes the anchors straight through")
func TestDerivePassesTheAnchorsStraightThrough(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	for token, want := range map[string]string{
		"background": "#000000", "foreground": "#fafafa", "card-foreground": "#fafafa",
	} {
		if tokens[token] != want {
			t.Errorf("%s is %s, want %s", token, tokens[token], want)
		}
	}
}

// it("reaches every target on a ground with all the room in the world")
func TestDeriveReachesEveryTargetOnAGroundWithAllTheRoom(t *testing.T) {
	if _, warnings := themeParityDerive(t, themeParityDoc()); len(warnings) != 0 {
		t.Errorf("warnings on aria.fm's own ground: %+v", warnings)
	}
}

// it("produces every token in the vocabulary")
func TestDeriveProducesEveryTokenInTheVocabulary(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	if got, want := themeParityKeys(tokens), themeParitySortedTokens(); !slices.Equal(got, want) {
		t.Errorf("derived %v, want %v", got, want)
	}
}

// the brand and the artwork family

// it("emits no brand token — those are CSS constants, not derived")
func TestDeriveEmitsNoBrandToken(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	for _, brand := range []string{"primary", "primary-hover", "primary-foreground", "ring"} {
		if _, ok := tokens[brand]; ok {
			t.Errorf("derive emitted %s", brand)
		}
	}
}

// it("holds the artwork family across every palette, light included")
func TestDeriveHoldsTheArtworkFamilyAcrossEveryPalette(t *testing.T) {
	for _, p := range themeParityCatalog {
		tokens, _ := themeParityDerive(t, themeParityDocOn(p.bg, p.fg))
		for token, want := range map[string]string{
			"scrim": "#000000", "scrim-artwork": "#000000", "on-artwork": "#ffffff",
		} {
			if tokens[token] != want {
				t.Errorf("%s: %s is %s, want %s", p.name, token, tokens[token], want)
			}
		}
	}
}

// it("gives the monogram dot the brand's hue, not the ground's")
func TestDeriveGivesTheMonogramDotTheBrandsHue(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDocOn("#1e1e2e", "#cdd6f4"))
	dotHue := rgbToOklch(parseHex(tokens["mark-dot"])).h
	brandHue := rgbToOklch(parseHex(brandPrimary)).h
	groundHue := rgbToOklch(parseHex("#1e1e2e")).h
	if d := math.Abs(dotHue - brandHue); d >= 12 {
		t.Errorf("the dot's hue is %.1f° off the brand's, want under 12", d)
	}
	if d := math.Abs(dotHue - groundHue); d <= 60 {
		t.Errorf("the dot's hue is only %.1f° off the ground's, want over 60", d)
	}
}

// derive, across the catalog

// themeAssertNearestRepresentable checks the chosen value is the closest one
// sRGB has: near the ground one 8-bit step can exceed a tight tolerance.
func themeAssertNearestRepresentable(t *testing.T, tokens map[string]string, token string, target float64, label string) {
	t.Helper()
	ground := parseHex(tokens["background"])
	chosen := parseHex(tokens[token])
	err := math.Abs(contrast(chosen, ground) - target)
	for _, d := range []float64{-1, 1} {
		var near rgb
		for i, v := range chosen {
			near[i] = max(0, min(255, math.Round(v*255)+d)) / 255
		}
		if got := math.Abs(contrast(near, ground) - target); got < err {
			t.Errorf("%s: %s is closer to %v than the chosen %s", label, toHex(near), target, tokens[token])
		}
	}
}

// it("holds aria.fm's contrast relationships on every ground")
func TestDeriveHoldsTheContrastRelationshipsOnEveryGround(t *testing.T) {
	for _, p := range themeParityCatalog {
		tokens, _ := themeParityDerive(t, themeParityDocOn(p.bg, p.fg))
		themeAssertNearestRepresentable(t, tokens, "card", 1.097926, p.name+" card")
		themeAssertNearestRepresentable(t, tokens, "border", 1.347782, p.name+" border")
		themeAssertNearestRepresentable(t, tokens, "muted-foreground", 7.370936, p.name+" muted-foreground")
		if got := tokenContrast(tokens, "card", "background"); !themeCloseTo(got, 1.098, 1) {
			t.Errorf("%s card sits %.3f:1, want ~1.098", p.name, got)
		}
		if got := tokenContrast(tokens, "border", "background"); !themeCloseTo(got, 1.348, 1) {
			t.Errorf("%s border sits %.3f:1, want ~1.348", p.name, got)
		}
	}
}

// it("keeps the ramp monotonic away from the ground")
func TestDeriveKeepsTheRampMonotonicAwayFromTheGround(t *testing.T) {
	ramp := []string{"card", "secondary", "secondary-press", "accent", "border"}
	for _, p := range themeParityCatalog {
		tokens, _ := themeParityDerive(t, themeParityDocOn(p.bg, p.fg))
		for i := 1; i < len(ramp); i++ {
			prev := tokenContrast(tokens, ramp[i-1], "background")
			got := tokenContrast(tokens, ramp[i], "background")
			if got <= prev {
				t.Errorf("%s %s (%.4f) vs %s (%.4f)", p.name, ramp[i], got, ramp[i-1], prev)
			}
		}
	}
}

// it("carries the ground's hue up its own ramp")
func TestDeriveCarriesTheGroundsHueUpItsOwnRamp(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDocOn("#1e1e2e", "#cdd6f4"))
	groundH := rgbToOklch(parseHex("#1e1e2e")).h
	// 3 degrees, not 1: at chroma 0.030 hue is ill-conditioned.
	for _, token := range []string{"card", "secondary", "border"} {
		if d := math.Abs(rgbToOklch(parseHex(tokens[token])).h - groundH); d >= 3 {
			t.Errorf("%s's hue is %.2f° off the ground's", token, d)
		}
	}
}

// it("reaches every target on all ten without warning")
func TestDeriveReachesEveryTargetOnAllTenWithoutWarning(t *testing.T) {
	for _, p := range themeParityCatalog {
		if _, warnings := themeParityDerive(t, themeParityDocOn(p.bg, p.fg)); len(warnings) != 0 {
			var msgs []string
			for _, w := range warnings {
				msgs = append(msgs, w.message)
			}
			t.Errorf("%s: %s", p.name, strings.Join(msgs, "; "))
		}
	}
}

// polarity

// it("walks surfaces DOWN from a light ground, with no sign flip in the caller")
func TestDeriveWalksSurfacesDownFromALightGround(t *testing.T) {
	d := themeParityDocOn("#faf4ed", "#575279")
	d.mode = "light"
	tokens, _ := themeParityDerive(t, d)
	groundL := rgbToOklch(parseHex("#faf4ed")).L
	for _, token := range []string{"card", "secondary", "border", "muted-foreground"} {
		if l := rgbToOklch(parseHex(tokens[token])).L; l >= groundL {
			t.Errorf("%s L %.4f is not below the ground's %.4f", token, l, groundL)
		}
	}
	if !derivedIsLight(tokens) {
		t.Error("derivedIsLight is false for #faf4ed")
	}
}

// it("walks them UP from a dark ground")
func TestDeriveWalksThemUpFromADarkGround(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDoc())
	groundL := rgbToOklch(parseHex("#000000")).L
	for _, token := range []string{"card", "secondary", "border"} {
		if l := rgbToOklch(parseHex(tokens[token])).L; l <= groundL {
			t.Errorf("%s L %.4f is not above the ground's %.4f", token, l, groundL)
		}
	}
	if derivedIsLight(tokens) {
		t.Error("derivedIsLight is true for #000000")
	}
}

// it("uses the same reference ratios in both directions")
func TestDeriveUsesTheSameReferenceRatiosInBothDirections(t *testing.T) {
	dark, _ := themeParityDerive(t, themeParityDoc())
	l := themeParityDocOn("#ffffff", "#111111")
	l.mode = "light"
	light, _ := themeParityDerive(t, l)
	d, w := tokenContrast(dark, "card", "background"), tokenContrast(light, "card", "background")
	if !themeCloseTo(d, w, 2) {
		t.Errorf("card is %.4f:1 on dark and %.4f:1 on light", d, w)
	}
}

// derive, when the ground runs out of room

// it("says so rather than returning a colour that misses quietly")
func TestDeriveSaysSoWhenTheGroundRunsOutOfRoom(t *testing.T) {
	_, warnings := themeParityDerive(t, themeParityDocOn("#7f7f7f", "#ffffff"))
	i := slices.IndexFunc(warnings, func(w deriveWarning) bool { return w.token == "muted-foreground" })
	if i < 0 {
		t.Fatalf("no muted-foreground warning among %+v", warnings)
	}
	mf := warnings[i]
	if !strings.Contains(mf.message, "run out of room") {
		t.Errorf("message %q", mf.message)
	}
	if mf.got >= mf.wanted {
		t.Errorf("got %.3f, wanted %.3f", mf.got, mf.wanted)
	}
}

// it("still returns a full set of tokens when it warns")
func TestDeriveStillReturnsAFullSetOfTokensWhenItWarns(t *testing.T) {
	tokens, _ := themeParityDerive(t, themeParityDocOn("#7f7f7f", "#ffffff"))
	if got, want := themeParityKeys(tokens), themeParitySortedTokens(); !slices.Equal(got, want) {
		t.Errorf("derived %v, want %v", got, want)
	}
}

// tier A

// it("is passed through untouched")
func TestDeriveTierAIsPassedThroughUntouched(t *testing.T) {
	authored := map[string]string{}
	for _, token := range themeTokens {
		authored[token] = "#123456"
	}
	d := themeParityDoc()
	d.tier, d.anchors, d.tokens = "A", themeAnchors{}, authored
	tokens, warnings := themeParityDerive(t, d)
	if len(tokens) != len(authored) {
		t.Errorf("%d tokens, want %d", len(tokens), len(authored))
	}
	for k, v := range authored {
		if tokens[k] != v {
			t.Errorf("%s is %s, want %s", k, tokens[k], v)
		}
	}
	if len(warnings) != 0 {
		t.Errorf("warnings %+v", warnings)
	}
}

// the colour primitives

// it("round-trips sRGB through OKLCH")
func TestColorRoundTripsSRGBThroughOKLCH(t *testing.T) {
	for _, hex := range []string{"#000000", "#ffffff", "#eb4763", "#1e1e2e", "#7daea3"} {
		if got := toHex(oklchToRgb(rgbToOklch(parseHex(hex)))); got != hex {
			t.Errorf("%s came back %s", hex, got)
		}
	}
}

// it("agrees with the WCAG figures aria.fm's floors were measured at")
func TestColorAgreesWithTheWCAGFigures(t *testing.T) {
	black := parseHex("#000000")
	for _, c := range []struct {
		got, want float64
		digits    int
		what      string
	}{
		{contrast(parseHex("#fafafa"), black), 20.1, 1, "#fafafa on black"},
		{contrast(parseHex("#999999"), black), 7.37, 2, "#999999 on black"},
		{contrast(parseHex("#ffffff"), parseHex("#eb4763")), 3.74, 2, "white on the brand"},
	} {
		if !themeCloseTo(c.got, c.want, c.digits) {
			t.Errorf("%s is %.4f, want %v", c.what, c.got, c.want)
		}
	}
}

// it("finds a ratio from either side of the ground")
func TestColorFindsARatioFromEitherSideOfTheGround(t *testing.T) {
	if r := fitToContrast(parseHex("#000000"), 4.5, 0, 0).ratio; !themeCloseTo(r, 4.5, 2) {
		t.Errorf("on dark reached %.4f", r)
	}
	if r := fitToContrast(parseHex("#ffffff"), 4.5, 0, 0).ratio; !themeCloseTo(r, 4.5, 2) {
		t.Errorf("on light reached %.4f", r)
	}
	if !isLight(parseHex("#ffffff")) {
		t.Error("#ffffff is not light")
	}
	if isLight(parseHex("#000000")) {
		t.Error("#000000 is light")
	}
}
