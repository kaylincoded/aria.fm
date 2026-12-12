package theme

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// Tokens is aria.fm's palette, the Tokens every surface draws with,
// named as the theme engine names them (docs/theming.md). The values below
// are the default palette's :root literals in v0.8.2's globals.css,
// which the engine deliberately does NOT derive: the native palette is the
// hand-tuned reference the contrast floors were measured from. Every other
// theme reaches this struct through paletteFrom, which overwrites the
// themeable fields with derive's output and leaves the brand alone
// (aria.fm-dxxs).
type Tokens struct {
	Background      ui.Color
	Foreground      ui.Color
	Card            ui.Color
	CardFg          ui.Color
	Popover         ui.Color
	PopoverFg       ui.Color
	Muted           ui.Color
	MutedForeground ui.Color
	Secondary       ui.Color
	SecondaryFg     ui.Color
	SecondaryPress  ui.Color
	Accent          ui.Color
	AccentFg        ui.Color
	Border          ui.Color
	BorderHover     ui.Color
	Input           ui.Color
	Primary         ui.Color
	PrimaryFg       ui.Color
	PrimaryHover    ui.Color
	Ring            ui.Color
	Warning         ui.Color
	Destructive     ui.Color
	DestructiveFg   ui.Color
	Scrim           ui.Color
	ScrimArtwork    ui.Color
	// Mark and markDot are the signed-out stage's monogram: ground, not a
	// second object, so the letterform sits a shade off the background and
	// the dot takes a trace of rose rather than the full brand value, which
	// would answer the CTA as the only other warm object (aria.fm-epux.8).
	Mark      ui.Color
	MarkDot   ui.Color
	OnArtwork ui.Color
	// Success is the green the 0.8.x app wrote as a literal (#1db954): a
	// menu's check, the check toast. Survives every theme unchanged
	// (docs/theming.md).
	Success ui.Color
	// Positive and Negative are a number's rise and fall: the Stats change
	// line's arrow and its pill's text, the pill filled with the Tint. The
	// fall is a coral, never a pure red, so it cannot be read as the brand
	// rose (aria.fm-wl67.28). Like Success they are not themeable; a light
	// palette takes the darker pair (PaletteFrom).
	Positive, PositiveTint ui.Color
	Negative, NegativeTint ui.Color
	// StatStrip is the ground of a band of figures laid over artwork: the
	// artist header's stats (aria.fm-0hrx.30), the approved board's
	// near-black at a third, and a derived theme's background at the same.
	StatStrip ui.Color
	// PrimaryInk is the brand as text on its own tint, the See in Stats
	// pill's words on Primary at 18% (aria.fm-0hrx.30). Not themeable,
	// like the brand; a light palette takes a deeper rose.
	PrimaryInk ui.Color
}

// The change colors on a dark ground, as the approved mock has them, and on
// a light one, where those pale inks would not read (aria.fm-wl67.28).
var (
	positiveDark, negativeDark   = ui.Hex("#5ee39a"), ui.Hex("#ff8a7d")
	positiveLight, negativeLight = ui.Hex("#15803d"), ui.Hex("#c2410c")
)

// The rose as text on its tint, on a dark ground and on a light one
// (aria.fm-0hrx.30).
var primaryInkDark, primaryInkLight = ui.Hex("#ff8fa3"), ui.Hex("#be123c")

// statStripAlpha is how much of its ground the stat strip lets through.
const statStripAlpha = 0.32

var AriaTokens = Tokens{
	Background:      HSL(0, 0, 0),
	Foreground:      HSL(0, 0, 98),
	Card:            HSL(0, 0, 6),
	CardFg:          HSL(0, 0, 98),
	Popover:         HSL(0, 0, 6),
	PopoverFg:       HSL(0, 0, 98),
	Muted:           HSL(0, 0, 9),
	MutedForeground: HSL(0, 0, 60),
	Secondary:       HSL(0, 0, 9),
	SecondaryFg:     HSL(0, 0, 98),
	SecondaryPress:  HSL(0, 0, 10.5),
	Accent:          HSL(0, 0, 12),
	AccentFg:        HSL(0, 0, 98),
	Border:          HSL(0, 0, 14),
	BorderHover:     HSL(0, 0, 28),
	Input:           HSL(0, 0, 14),
	Primary:         HSL(350, 80, 60),
	PrimaryFg:       HSL(0, 0, 100),
	PrimaryHover:    HSL(350, 80, 56),
	Ring:            HSL(350, 80, 60),
	Warning:         HSL(38, 92, 55),
	Destructive:     HSL(0, 70, 50),
	DestructiveFg:   HSL(0, 0, 98),
	Scrim:           HSL(0, 0, 0),
	ScrimArtwork:    HSL(0, 0, 0),
	Mark:            HSL(0, 0, 7.5),
	MarkDot:         HSL(350, 30, 10),
	OnArtwork:       HSL(0, 0, 100),
	Success:         ui.Hex("#1db954"),
	Positive:        positiveDark,
	PositiveTint:    ui.RGBA(74, 222, 128, 0.12),
	Negative:        negativeDark,
	NegativeTint:    ui.RGBA(255, 122, 107, 0.12),
	StatStrip:       ui.RGBA(10, 10, 12, statStripAlpha),
	PrimaryInk:      primaryInkDark,
}

// HSL converts a CSS HSL() triple (degrees, percent, percent) so the tokens
// above read exactly as globals.css writes them.
func HSL(h, s, l float64) ui.Color {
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

// WithAlpha is a token at an opacity, as Tailwind's text-foreground/80.
func WithAlpha(c ui.Color, a float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, a)
}

// TokenFields maps a theme token to the field it writes, so a token added
// to themeTokens that nothing draws with is a build-time name, not a
// silently missing colour. lib/theme/apply.ts writes the same list onto
// :root as --color-* custom properties.
var TokenFields = map[string]func(*Tokens) *ui.Color{
	"background":             func(k *Tokens) *ui.Color { return &k.Background },
	"foreground":             func(k *Tokens) *ui.Color { return &k.Foreground },
	"card":                   func(k *Tokens) *ui.Color { return &k.Card },
	"card-foreground":        func(k *Tokens) *ui.Color { return &k.CardFg },
	"popover":                func(k *Tokens) *ui.Color { return &k.Popover },
	"popover-foreground":     func(k *Tokens) *ui.Color { return &k.PopoverFg },
	"muted":                  func(k *Tokens) *ui.Color { return &k.Muted },
	"muted-foreground":       func(k *Tokens) *ui.Color { return &k.MutedForeground },
	"secondary":              func(k *Tokens) *ui.Color { return &k.Secondary },
	"secondary-foreground":   func(k *Tokens) *ui.Color { return &k.SecondaryFg },
	"secondary-press":        func(k *Tokens) *ui.Color { return &k.SecondaryPress },
	"accent":                 func(k *Tokens) *ui.Color { return &k.Accent },
	"accent-foreground":      func(k *Tokens) *ui.Color { return &k.AccentFg },
	"border":                 func(k *Tokens) *ui.Color { return &k.Border },
	"border-hover":           func(k *Tokens) *ui.Color { return &k.BorderHover },
	"input":                  func(k *Tokens) *ui.Color { return &k.Input },
	"warning":                func(k *Tokens) *ui.Color { return &k.Warning },
	"destructive":            func(k *Tokens) *ui.Color { return &k.Destructive },
	"destructive-foreground": func(k *Tokens) *ui.Color { return &k.DestructiveFg },
	"scrim":                  func(k *Tokens) *ui.Color { return &k.Scrim },
	"scrim-artwork":          func(k *Tokens) *ui.Color { return &k.ScrimArtwork },
	"on-artwork":             func(k *Tokens) *ui.Color { return &k.OnArtwork },
	"mark":                   func(k *Tokens) *ui.Color { return &k.Mark },
	"mark-dot":               func(k *Tokens) *ui.Color { return &k.MarkDot },
}

// PaletteFrom is applyTokens: a derived palette over aria.fm's, so the
// brand four and the Spotify green survive it untouched. Every token is
// written every time, so switching is idempotent and selecting "aria.fm" —
// which is ariaTokens itself, not a derive output — is the only way back.
func PaletteFrom(derived map[string]string) (Tokens, error) {
	k := AriaTokens
	for _, t := range ThemeTokens {
		value, ok := derived[t]
		if !ok {
			// A missing token would otherwise leave the native palette's
			// value in place and look like a theme that nearly works.
			return Tokens{}, fmt.Errorf("paletteFrom: no value for --color-%s", t)
		}
		*TokenFields[t](&k) = ui.Hex(value)
	}
	k.StatStrip = WithAlpha(k.Background, statStripAlpha)
	if DerivedIsLight(derived) {
		k.PrimaryInk = primaryInkLight
		k.Positive, k.PositiveTint = positiveLight, WithAlpha(positiveLight, 0.12)
		k.Negative, k.NegativeTint = negativeLight, WithAlpha(negativeLight, 0.12)
	}
	return k, nil
}
