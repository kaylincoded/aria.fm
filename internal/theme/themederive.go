package theme

import (
	"fmt"
	"math"
)

// A theme document in, twenty-four values out (lib/theme/derive.ts,
// aria.fm-0lnu).
//
// Re-derive, do not substitute (docs/theming.md): aria.fm's palette is a
// set of contrast relationships to the ground. A theme supplies the ground,
// the text and its hue; the relationships stay aria.fm's.
//
// Every rule must pass self-reproduction: fed aria.fm's own palette, it
// returns aria.fm's own hex values.
//
// Pure: no window, no I/O, no clock.

// BrandPrimary is the brand. Not themeable, not derived (docs/theming.md).
// Here because mark-dot takes its hue.
const BrandPrimary = "#eb4763"

// deriveRatios are measured from aria.fm's own palette against its own
// background, at full precision; two decimals moves card off #0f0f0f.
var deriveRatios = []struct {
	token string
	ratio float64
}{
	{"card", 1.097926},
	{"popover", 1.097926},
	{"muted", 1.170808},
	{"secondary", 1.170808},
	{"secondary-press", 1.216328},
	{"accent", 1.268235},
	{"border", 1.347782},
	{"input", 1.347782},
	{"border-hover", 2.274476},
	{"muted-foreground", 7.370936},
	{"mark", 1.131428},
	{"mark-dot", 1.161105},
}

// markDotChromaOfPrimary is mark-dot's chroma as a fraction of the brand's
// — "a trace of rose".
const markDotChromaOfPrimary = 0.130192

// FixedTokens sit over album art, whose colors aria.fm never controls, so
// they do not move with the theme or its mode (aria.fm-3qjt).
var FixedTokens = map[string]string{
	"scrim":         "#000000",
	"scrim-artwork": "#000000",
	"on-artwork":    "#ffffff",
}

// statusDefaults are semantic, not decorative. A document may override
// them; most will not.
var statusDefaults = map[string]string{
	"destructive":            "#d92626",
	"warning":                "#f6a823",
	"destructive-foreground": "#fafafa",
}

// DeriveWarning is a target the ground could not reach. Empty for every
// catalog palette; the validator and the editor surface these.
type DeriveWarning struct {
	Token       string
	Wanted, Got float64
	Message     string
}

// ratioEpsilon is how far off a fitted ratio may land before it is worth
// saying so.
const ratioEpsilon = 0.02

// Derive turns a document into the palette the app draws with. The error is
// a programming fault — a document that reached here without what its tier
// promised, or a token the vocabulary has and no rule produces — never a
// bad palette, which comes back as warnings.
func Derive(doc ThemeDoc) (map[string]string, []DeriveWarning, error) {
	// Tier A authored every value by hand; there is nothing to derive.
	if doc.Tier == "A" {
		if doc.Tokens == nil {
			return nil, nil, fmt.Errorf("derive: tier A document reached derive without tokens")
		}
		out := make(map[string]string, len(doc.Tokens))
		for k, v := range doc.Tokens {
			out[k] = v
		}
		return out, nil, nil
	}
	if doc.Anchors.Background == "" || doc.Anchors.Foreground == "" {
		return nil, nil, fmt.Errorf("derive: tier %s document reached derive without anchors", doc.Tier)
	}

	ground := ParseHex(doc.Anchors.Background)
	groundLCH := RgbToOklch(ground)
	brand := RgbToOklch(ParseHex(BrandPrimary))

	tokens := map[string]string{}
	var warnings []DeriveWarning

	tokens["background"] = doc.Anchors.Background
	tokens["foreground"] = doc.Anchors.Foreground
	// A surface's own foreground is the page's, as in aria.fm's palette.
	for _, t := range []string{"card-foreground", "popover-foreground", "secondary-foreground", "accent-foreground"} {
		tokens[t] = doc.Anchors.Foreground
	}
	for token, value := range FixedTokens {
		tokens[token] = value
	}
	tokens["destructive"] = OrDefault(doc.Anchors.Destructive, statusDefaults["destructive"])
	tokens["warning"] = OrDefault(doc.Anchors.Warning, statusDefaults["warning"])
	tokens["destructive-foreground"] = statusDefaults["destructive-foreground"]

	for _, r := range deriveRatios {
		// Surfaces carry the ground's hue and chroma, so a tinted theme
		// stays tinted up its ramp. mark-dot takes the brand's hue at a
		// fraction of its chroma instead.
		chroma, hue := groundLCH.C, groundLCH.H
		if r.token == "mark-dot" {
			chroma, hue = brand.C*markDotChromaOfPrimary, brand.H
		}
		fit := FitToContrast(ground, r.ratio, chroma, hue)
		tokens[r.token] = ToHex(fit.c)
		if math.Abs(fit.Ratio-r.ratio) > ratioEpsilon {
			warnings = append(warnings, DeriveWarning{
				Token: r.token, Wanted: r.ratio, Got: fit.Ratio,
				Message: fmt.Sprintf("%s could only reach %.2f:1 against this background, not %.2f:1 — the ground has run out of room", r.token, fit.Ratio, r.ratio),
			})
		}
	}

	// Catches a token added to the vocabulary but never wired up here; a
	// missing one in the palette is otherwise invisible.
	for _, t := range ThemeTokens {
		if tokens[t] == "" {
			return nil, nil, fmt.Errorf("derive: no rule produces %s; add it to themederive.go", t)
		}
	}
	return tokens, warnings, nil
}

func OrDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// TokenContrast is the contrast between two derived tokens, for the
// validator and the editor's inline hints. Here rather than in
// themecolor.go because it speaks in token names.
func TokenContrast(tokens map[string]string, a, b string) float64 {
	return Contrast(ParseHex(tokens[a]), ParseHex(tokens[b]))
}

// DerivedIsLight reports whether a derived palette is a light one.
func DerivedIsLight(tokens map[string]string) bool { return IsLight(ParseHex(tokens["background"])) }
