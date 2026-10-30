package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// emph is lib/libraryFilter's Emph: text with the first match of q set
// apart — semibold, or for muted text medium in the foreground color. q is
// already normalized, as normQuery leaves it.
func emph(c *ui.Context, text, q string, ink ui.Color, muted bool) ui.Element {
	i := -1
	if q != "" {
		i = strings.Index(normQuery(text), q)
	}
	if i < 0 {
		return ui.Text(c, text).TextColor(ink)
	}
	hi := ui.Span{Text: text[i : i+len(q)], Color: ink, Weight: 600}
	if muted {
		hi.Color, hi.Weight = ariaTokens.foreground, 500
	}
	return ui.RichText(c,
		ui.Span{Text: text[:i], Color: ink},
		hi,
		ui.Span{Text: text[i+len(q):], Color: ink},
	)
}

// normQuery is lib/libraryFilter's: case folded, so a match ignores case.
func normQuery(s string) string { return strings.ToLower(s) }

// sinTurn is sin of a fraction of a turn.
func sinTurn(t float64) float64 { return math.Sin(2 * math.Pi * t) }
