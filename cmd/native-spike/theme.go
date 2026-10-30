package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// tokens is aria.fm's palette, the tokens every surface draws with,
// named as the theme engine names them (docs/theming.md). The values are the
// default palette's :root literals in frontend/src/globals.css; a real port
// would feed derive()'s output here instead (aria.fm-bw5s).
type tokens struct {
	background      ui.Color
	foreground      ui.Color
	card            ui.Color
	popover         ui.Color
	muted           ui.Color
	mutedForeground ui.Color
	secondary       ui.Color
	secondaryPress  ui.Color
	accent          ui.Color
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
	// menu's check, the check toast.
	success ui.Color
}

var ariaTokens = tokens{
	background:      hsl(0, 0, 0),
	foreground:      hsl(0, 0, 98),
	card:            hsl(0, 0, 6),
	popover:         hsl(0, 0, 6),
	muted:           hsl(0, 0, 9),
	mutedForeground: hsl(0, 0, 60),
	secondary:       hsl(0, 0, 9),
	secondaryPress:  hsl(0, 0, 10.5),
	accent:          hsl(0, 0, 12),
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
