package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// tokens is aria.fm's palette, the tokens every surface draws with,
// named as the theme engine names them (docs/theming.md). The values below
// are the default palette's :root literals in frontend/src/globals.css,
// which the engine deliberately does NOT derive: the native palette is the
// hand-tuned reference the contrast floors were measured from. Every other
// theme reaches this struct through paletteFrom, which overwrites the
// themeable fields with derive's output and leaves the brand alone
// (aria.fm-dxxs).
type tokens struct {
	background      ui.Color
	foreground      ui.Color
	card            ui.Color
	cardFg          ui.Color
	popover         ui.Color
	popoverFg       ui.Color
	muted           ui.Color
	mutedForeground ui.Color
	secondary       ui.Color
	secondaryFg     ui.Color
	secondaryPress  ui.Color
	accent          ui.Color
	accentFg        ui.Color
	border          ui.Color
	borderHover     ui.Color
	input           ui.Color
	primary         ui.Color
	primaryFg       ui.Color
	primaryHover    ui.Color
	ring            ui.Color
	warning         ui.Color
	destructive     ui.Color
	destructiveFg   ui.Color
	scrim           ui.Color
	scrimArtwork    ui.Color
	// mark and markDot are the signed-out stage's monogram: ground, not a
	// second object, so the letterform sits a shade off the background and
	// the dot takes a trace of rose rather than the full brand value, which
	// would answer the CTA as the only other warm object (aria.fm-epux.8).
	mark      ui.Color
	markDot   ui.Color
	onArtwork ui.Color
	// success is the green the frontend writes as a literal (#1db954): a
	// menu's check, the check toast. Survives every theme unchanged
	// (docs/theming.md).
	success ui.Color
}

var ariaTokens = tokens{
	background:      hsl(0, 0, 0),
	foreground:      hsl(0, 0, 98),
	card:            hsl(0, 0, 6),
	cardFg:          hsl(0, 0, 98),
	popover:         hsl(0, 0, 6),
	popoverFg:       hsl(0, 0, 98),
	muted:           hsl(0, 0, 9),
	mutedForeground: hsl(0, 0, 60),
	secondary:       hsl(0, 0, 9),
	secondaryFg:     hsl(0, 0, 98),
	secondaryPress:  hsl(0, 0, 10.5),
	accent:          hsl(0, 0, 12),
	accentFg:        hsl(0, 0, 98),
	border:          hsl(0, 0, 14),
	borderHover:     hsl(0, 0, 28),
	input:           hsl(0, 0, 14),
	primary:         hsl(350, 80, 60),
	primaryFg:       hsl(0, 0, 100),
	primaryHover:    hsl(350, 80, 56),
	ring:            hsl(350, 80, 60),
	warning:         hsl(38, 92, 55),
	destructive:     hsl(0, 70, 50),
	destructiveFg:   hsl(0, 0, 98),
	scrim:           hsl(0, 0, 0),
	scrimArtwork:    hsl(0, 0, 0),
	mark:            hsl(0, 0, 7.5),
	markDot:         hsl(350, 30, 10),
	onArtwork:       hsl(0, 0, 100),
	success:         ui.Hex("#1db954"),
}

// hsl converts a CSS hsl() triple (degrees, percent, percent) so the tokens
// above read exactly as globals.css writes them.
func hsl(h, s, l float64) ui.Color {
	s, l = s/100, l/100
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	to := func(v float64) uint8 { return uint8(math.Round((v + m) * 255)) }
	return ui.RGB(to(r), to(g), to(b))
}

// withAlpha is a token at an opacity, as Tailwind's text-foreground/80.
func withAlpha(c ui.Color, a float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, a)
}

// tokenFields maps a theme token to the field it writes, so a token added
// to themeTokens that nothing draws with is a build-time name, not a
// silently missing colour. lib/theme/apply.ts writes the same list onto
// :root as --color-* custom properties.
var tokenFields = map[string]func(*tokens) *ui.Color{
	"background":             func(k *tokens) *ui.Color { return &k.background },
	"foreground":             func(k *tokens) *ui.Color { return &k.foreground },
	"card":                   func(k *tokens) *ui.Color { return &k.card },
	"card-foreground":        func(k *tokens) *ui.Color { return &k.cardFg },
	"popover":                func(k *tokens) *ui.Color { return &k.popover },
	"popover-foreground":     func(k *tokens) *ui.Color { return &k.popoverFg },
	"muted":                  func(k *tokens) *ui.Color { return &k.muted },
	"muted-foreground":       func(k *tokens) *ui.Color { return &k.mutedForeground },
	"secondary":              func(k *tokens) *ui.Color { return &k.secondary },
	"secondary-foreground":   func(k *tokens) *ui.Color { return &k.secondaryFg },
	"secondary-press":        func(k *tokens) *ui.Color { return &k.secondaryPress },
	"accent":                 func(k *tokens) *ui.Color { return &k.accent },
	"accent-foreground":      func(k *tokens) *ui.Color { return &k.accentFg },
	"border":                 func(k *tokens) *ui.Color { return &k.border },
	"border-hover":           func(k *tokens) *ui.Color { return &k.borderHover },
	"input":                  func(k *tokens) *ui.Color { return &k.input },
	"warning":                func(k *tokens) *ui.Color { return &k.warning },
	"destructive":            func(k *tokens) *ui.Color { return &k.destructive },
	"destructive-foreground": func(k *tokens) *ui.Color { return &k.destructiveFg },
	"scrim":                  func(k *tokens) *ui.Color { return &k.scrim },
	"scrim-artwork":          func(k *tokens) *ui.Color { return &k.scrimArtwork },
	"on-artwork":             func(k *tokens) *ui.Color { return &k.onArtwork },
	"mark":                   func(k *tokens) *ui.Color { return &k.mark },
	"mark-dot":               func(k *tokens) *ui.Color { return &k.markDot },
}

// paletteFrom is applyTokens: a derived palette over aria.fm's, so the
// brand four and the Spotify green survive it untouched. Every token is
// written every time, so switching is idempotent and selecting "aria.fm" —
// which is ariaTokens itself, not a derive output — is the only way back.
func paletteFrom(derived map[string]string) (tokens, error) {
	k := ariaTokens
	for _, t := range themeTokens {
		value, ok := derived[t]
		if !ok {
			// A missing token would otherwise leave the native palette's
			// value in place and look like a theme that nearly works.
			return tokens{}, fmt.Errorf("paletteFrom: no value for --color-%s", t)
		}
		*tokenFields[t](&k) = ui.Hex(value)
	}
	return k, nil
}
