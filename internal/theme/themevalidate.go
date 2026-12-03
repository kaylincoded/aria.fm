package theme

import (
	"fmt"
	"math"
)

// Does this palette hold up (lib/theme/validate.ts, aria.fm-l0cr).
//
// Runs over the OUTPUT of derive, so a hand-authored tier-A theme is held
// to the same bar as a pasted one.
//
// aria.fm's measured values are two kinds of number (docs/theming.md):
//
//	TARGETS are relationships derive reproduces on every ground (card sits
//	1.0979 from any background), so they are asserted tightly.
//
//	FLOORS are accessibility minima for pairs a theme CHOOSES, above all
//	its foreground. aria.fm's own 20.12 is near-white on pure black, not a
//	bar other palettes can meet; the floor is WCAG AA.

// AAText is WCAG 2.1 AA, normal text: the bar for anything that has to be
// read.
const AAText = 4.5

// textPairs are pairs a theme's own choices can break.
var textPairs = []struct{ a, b, what string }{
	{"foreground", "background", "body text on the page"},
	{"foreground", "card", "body text on a card"},
	{"muted-foreground", "background", "secondary text on the page"},
	{"muted-foreground", "card", "secondary text on a card"},
	{"destructive-foreground", "destructive", "text on a destructive control"},
	{"on-artwork", "scrim-artwork", "a glyph over album art"},
}

// structuralRatios are relationships derive reproduces on every ground, to
// four decimals.
var structuralRatios = []struct {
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
}

// StructuralEpsilon: 8-bit sRGB cannot always land on a target; near the
// ground one channel step is worth ~0.02 of ratio.
const StructuralEpsilon = 0.05

// rampOrder is the surface ramp, in the order it must move away from the
// ground.
var rampOrder = []string{"card", "secondary", "secondary-press", "accent", "border"}

// Violation is one way a palette fails. field is the dotted path the editor
// keys inline errors off, matching themeError.
type Violation struct {
	Kind    string // "missing" | "unparseable" | "brand" | "contrast" | "structure" | "unreachable"
	Field   string
	Message string
}

// ValidateTokens validates a derived palette. warnings are derive's own (a
// ground that could not reach a target); they become violations rather than
// being dropped.
func ValidateTokens(tokens map[string]string, warnings []DeriveWarning) []Violation {
	var v []Violation

	for _, t := range ThemeTokens {
		value, ok := tokens[t]
		switch {
		case !ok:
			v = append(v, Violation{"missing", "tokens." + t, t + " was never produced"})
		case !HexPattern.MatchString(value):
			v = append(v, Violation{"unparseable", "tokens." + t, fmt.Sprintf("%s is %q, which is not a hex colour", t, value)})
		}
	}
	for _, b := range BrandTokens {
		if _, ok := tokens[b]; ok {
			v = append(v, Violation{"brand", "tokens." + b, b + " is a brand constant and must not appear in a derived palette"})
		}
	}
	// Everything below reads colors; bail rather than panic on a broken set.
	if len(v) > 0 {
		return v
	}

	for _, p := range textPairs {
		if ratio := TokenContrast(tokens, p.a, p.b); ratio < AAText {
			v = append(v, Violation{"contrast", "tokens." + p.a,
				fmt.Sprintf("%s is %.2f:1 against %s, below the %.1f:1 needed to read it", p.what, ratio, p.b, AAText)})
		}
	}

	ground := ParseHex(tokens["background"])
	for _, s := range structuralRatios {
		got := Contrast(ParseHex(tokens[s.token]), ground)
		if math.Abs(got-s.ratio) > StructuralEpsilon {
			v = append(v, Violation{"structure", "tokens." + s.token,
				fmt.Sprintf("%s sits %.3f:1 from the background; aria.fm's ramp puts it at %.3f:1", s.token, got, s.ratio)})
		}
	}

	previous := 1.0
	for _, token := range rampOrder {
		got := Contrast(ParseHex(tokens[token]), ground)
		if got <= previous {
			v = append(v, Violation{"structure", "tokens." + token,
				fmt.Sprintf("the surface ramp stops rising at %s (%.3f:1, after %.3f:1) — surfaces would stack in the wrong order", token, got, previous)})
		}
		previous = got
	}

	for _, w := range warnings {
		v = append(v, Violation{"unreachable", "tokens." + w.Token, w.Message})
	}
	return v
}

// ValidateTheme derives a document and validates the result in one step.
func ValidateTheme(doc ThemeDoc) ([]Violation, error) {
	tokens, warnings, err := Derive(doc)
	if err != nil {
		return nil, err
	}
	return ValidateTokens(tokens, warnings), nil
}
