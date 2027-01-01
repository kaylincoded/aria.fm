package theme

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
)

// Tokens is aria.fm's palette, the Tokens every surface draws with,
// named as the theme engine names them (docs/theming.md). The values below
// are the default palette's :root literals in v0.8.2's globals.css,
// which the engine deliberately does NOT derive: the native palette is the
// hand-tuned reference the contrast floors were measured from. Every other
// theme reaches this struct through paletteFrom, which overwrites the
// themeable fields with derive's output and leaves the brand alone
// (aria.fm-dxxs).
//
// Chrome is the ground of what frames the page, the sidebar and the side
// panels, and Bar the player bar's. On a dark ground both are Card itself.
// On a light one they part (raiseLight, aria.fm-4vgw.5): the frame sits well
// under the page, and the bar between the two, the most colorful of them.
type Tokens struct {
	Background style.Color
	Foreground style.Color
	Card       style.Color
	Chrome     style.Color
	Bar        style.Color
	// ramp is the card derive made, which the validator reads (TokensHex).
	ramp            style.Color
	CardFg          style.Color
	Popover         style.Color
	PopoverFg       style.Color
	Muted           style.Color
	MutedForeground style.Color
	Secondary       style.Color
	SecondaryFg     style.Color
	SecondaryPress  style.Color
	Accent          style.Color
	AccentFg        style.Color
	Border          style.Color
	BorderHover     style.Color
	Input           style.Color
	Primary         style.Color
	PrimaryFg       style.Color
	PrimaryHover    style.Color
	Ring            style.Color
	Warning         style.Color
	Destructive     style.Color
	DestructiveFg   style.Color
	Scrim           style.Color
	ScrimArtwork    style.Color
	// Mark and markDot are the signed-out stage's monogram: ground, not a
	// second object, so the letterform sits a shade off the background and
	// the dot takes a trace of rose rather than the full brand value, which
	// would answer the CTA as the only other warm object (aria.fm-epux.8).
	Mark      style.Color
	MarkDot   style.Color
	OnArtwork style.Color
	// Success is the green the 0.8.x app wrote as a literal (#1db954): a
	// menu's check, the check toast. Survives every theme unchanged
	// (docs/theming.md).
	Success style.Color
	// Positive and Negative are a number's rise and fall: the Stats change
	// line's arrow and its pill's text, the pill filled with the Tint. The
	// fall is a coral, never a pure red, so it cannot be read as the brand
	// rose (aria.fm-wl67.28). Like Success they are not themeable; a light
	// palette takes the darker pair (PaletteFrom).
	Positive, PositiveTint style.Color
	Negative, NegativeTint style.Color
	// StatStrip is the ground of a band of figures laid over artwork: the
	// artist header's stats (aria.fm-0hrx.30), the approved board's
	// near-black at a third, and a derived theme's background at the same.
	StatStrip style.Color
	// PrimaryInk is the brand as text on its own tint, the See in Stats
	// pill's words on Primary at 18% (aria.fm-0hrx.30). Not themeable,
	// like the brand; a light palette takes a deeper rose.
	PrimaryInk style.Color
	// Playing is the playing row's tint. It is the brand rose, unless color from the
	// cover gives it the cover's own color, fitted to AA: it describes the
	// song, where the brand (Primary: the heart, the wordmark, the Play
	// button, the seek line, the playing row's edge and bars) is aria.fm's and never changes (aria.fm-kw5t.4).
	Playing style.Color
	// Wash is the far end of the ground's wash, the window's background
	// blending to it top to bottom. It is Background itself unless color
	// from the cover tints the ground (CoverTokens, aria.fm-kw5t.1).
	Wash style.Color
	// Glow is the lyrics view's ground under a cover: the wash steeped in
	// the cover's own color, as deep as the lyrics' text over it allows (CoverTokens).
	// Background itself otherwise.
	Glow style.Color
}

// The change colors on a dark ground, as the approved mock has them, and on
// a light one, where those pale inks would not read (aria.fm-wl67.28).
var (
	positiveDark, negativeDark   = style.Hex("#5ee39a"), style.Hex("#ff8a7d")
	positiveLight, negativeLight = style.Hex("#15803d"), style.Hex("#c2410c")
)

// The rose as text on its tint, on a dark ground and on a light one
// (aria.fm-0hrx.30).
var primaryInkDark, primaryInkLight = style.Hex("#ff8fa3"), style.Hex("#be123c")

// statStripAlpha is how much of its ground the stat strip lets through.
const statStripAlpha = 0.32

// statStripAlphaLight is the strip's on a light ground, where it is a pane
// of the card's near-white: dark figures need more of it over a dark photo
// than light ones need of black (aria.fm-4vgw.4).
const statStripAlphaLight = 0.72

var AriaTokens = Tokens{
	Background:      HSL(0, 0, 0),
	Foreground:      HSL(0, 0, 98),
	Card:            HSL(0, 0, 6),
	Chrome:          HSL(0, 0, 6),
	Bar:             HSL(0, 0, 6),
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
	Success:         style.Hex("#1db954"),
	Positive:        positiveDark,
	PositiveTint:    style.RGBA(74, 222, 128, 0.12),
	Negative:        negativeDark,
	NegativeTint:    style.RGBA(255, 122, 107, 0.12),
	StatStrip:       style.RGBA(10, 10, 12, statStripAlpha),
	PrimaryInk:      primaryInkDark,
	Playing:         HSL(350, 80, 60),
	Wash:            HSL(0, 0, 0),
	Glow:            HSL(0, 0, 0),
}

// AriaLightTokens is "aria.fm (light)", our own palette in daylight
// (aria.fm-kw5t.7): a neutral page a shade under white, so cards stand off it
// and a cover's color has something to tint, with aria.fm's ramp around it.
// Derived rather than hand-set, as the light rules (raiseLight, the inks) are
// the ones every light theme follows.
//
// Its rose is the brand's own hue one notch deeper, AriaTokens' hover, as
// the brand's exact value is under 3:1 on a tinted light surface.
var AriaLightTokens = ariaLight()

func ariaLight() Tokens {
	derived, warnings, err := Derive(ThemeDoc{Tier: "B", Anchors: ThemeAnchors{Background: "#f3f3f4", Foreground: "#17171a"}})
	if err != nil || len(warnings) > 0 {
		panic(fmt.Sprintf("theme: aria.fm (light) does not derive: %v %v", err, warnings))
	}
	k, err := PaletteFrom(derived)
	if err != nil {
		panic(err)
	}
	k.Primary, k.PrimaryHover = AriaTokens.PrimaryHover, HSL(350, 80, 50)
	k.Playing = k.Primary
	return k
}

// HSL converts a CSS HSL() triple (degrees, percent, percent) so the tokens
// above read exactly as globals.css writes them.
func HSL(h, s, l float64) style.Color {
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
	return style.RGB(to(r), to(g), to(b))
}

// WithAlpha is a token at an opacity, as Tailwind's text-foreground/80.
func WithAlpha(c style.Color, a float32) style.Color {
	return style.RGBA(c.R, c.G, c.B, a)
}

// TokenFields maps a theme token to the field it writes, so a token added
// to themeTokens that nothing draws with is a build-time name, not a
// silently missing colour. lib/theme/apply.ts writes the same list onto
// :root as --color-* custom properties.
var TokenFields = map[string]func(*Tokens) *style.Color{
	"background":             func(k *Tokens) *style.Color { return &k.Background },
	"foreground":             func(k *Tokens) *style.Color { return &k.Foreground },
	"card":                   func(k *Tokens) *style.Color { return &k.Card },
	"card-foreground":        func(k *Tokens) *style.Color { return &k.CardFg },
	"popover":                func(k *Tokens) *style.Color { return &k.Popover },
	"popover-foreground":     func(k *Tokens) *style.Color { return &k.PopoverFg },
	"muted":                  func(k *Tokens) *style.Color { return &k.Muted },
	"muted-foreground":       func(k *Tokens) *style.Color { return &k.MutedForeground },
	"secondary":              func(k *Tokens) *style.Color { return &k.Secondary },
	"secondary-foreground":   func(k *Tokens) *style.Color { return &k.SecondaryFg },
	"secondary-press":        func(k *Tokens) *style.Color { return &k.SecondaryPress },
	"accent":                 func(k *Tokens) *style.Color { return &k.Accent },
	"accent-foreground":      func(k *Tokens) *style.Color { return &k.AccentFg },
	"border":                 func(k *Tokens) *style.Color { return &k.Border },
	"border-hover":           func(k *Tokens) *style.Color { return &k.BorderHover },
	"input":                  func(k *Tokens) *style.Color { return &k.Input },
	"warning":                func(k *Tokens) *style.Color { return &k.Warning },
	"destructive":            func(k *Tokens) *style.Color { return &k.Destructive },
	"destructive-foreground": func(k *Tokens) *style.Color { return &k.DestructiveFg },
	"scrim":                  func(k *Tokens) *style.Color { return &k.Scrim },
	"scrim-artwork":          func(k *Tokens) *style.Color { return &k.ScrimArtwork },
	"on-artwork":             func(k *Tokens) *style.Color { return &k.OnArtwork },
	"mark":                   func(k *Tokens) *style.Color { return &k.Mark },
	"mark-dot":               func(k *Tokens) *style.Color { return &k.MarkDot },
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
		*TokenFields[t](&k) = style.Hex(value)
	}
	k.StatStrip = WithAlpha(k.Background, statStripAlpha)
	k.Wash, k.Glow = k.Background, k.Background
	k.Playing = k.Primary
	k.Chrome, k.Bar, k.ramp = k.Card, k.Card, k.Card
	if DerivedIsLight(derived) {
		k.PrimaryInk = primaryInkLight
		raiseLight(&k)
		k.StatStrip = WithAlpha(k.Card, statStripAlphaLight)
		// The brand rose is 2.8:1 on a light card; the ring needs 3:1
		// (WCAG 1.4.11, aria.fm-sqdo), so it takes the rose's light ink
		// (aria.fm-4vgw).
		k.Ring = primaryInkLight
		k.Positive, k.PositiveTint = positiveLight, WithAlpha(positiveLight, 0.12)
		k.Negative, k.NegativeTint = negativeLight, WithAlpha(negativeLight, 0.12)
	}
	return k, nil
}

// lightRaise is how far from a light ground to white a raised surface goes,
// and lightRaiseChroma how much of the ground's tint it keeps there: a card
// on a cream page is ivory, not blue-white.
const lightRaise, lightRaiseChroma = 0.8, 0.45

// raiseLight gives a light palette its depth (aria.fm-4vgw.4). derive walks
// every surface away from the ground, which on a dark one lifts a card
// toward the light and on a light one sinks it: cards, dialogs and menus
// all came out grayer than the page they lay on, as the sidebar did, and
// nothing stood in front of anything. So on a light ground the derived card
// goes under as the frame's and the card itself rises toward white. A
// document that authored a card lighter than its page keeps it.
func raiseLight(k *Tokens) {
	g := RgbToOklch(rgbOfColor(k.Background))
	if RgbToOklch(rgbOfColor(k.Card)).L <= g.L {
		k.Card = colorOfRGB(OklchToRgb(oklch{L: g.L + (1-g.L)*lightRaise, C: g.C * lightRaiseChroma, H: g.H}))
		k.Popover = k.Card
	}
	// derive's own step down is one a dark ground shows and a light one
	// hides: 3.5 of CIELAB's 100, on every theme, and the sidebar, the page
	// and the bar read as one shade (aria.fm-4vgw.5). The secondary text
	// deepens to read on the frame.
	k.Chrome = colorOfRGB(OklchToRgb(inGamut(oklch{L: g.L - lightFrameDrop, C: min(g.C*lightFrameChroma, lightFrameMaxC), H: g.H})))
	// The bar was the card's near-white once: it glared, and that near white
	// there is no color to follow a cover with.
	k.Bar = colorOfRGB(OklchToRgb(inGamut(oklch{L: g.L - lightBarDrop, C: min(g.C*lightBarChroma, lightBarMaxC), H: g.H})))
	m := RgbToOklch(rgbOfColor(k.MutedForeground))
	for ; m.L > 0 && contrastColors(k.MutedForeground, k.Chrome) < coverAA; m.L -= 0.005 {
		k.MutedForeground = colorOfRGB(OklchToRgb(m))
	}
}

// lightFrameDrop is how far under a light page its frame sits, in OKLCH
// lightness; the frame holds lightFrameChroma times the page's color, up to
// lightFrameMaxC, so that it is a deeper shade of the page and not a grayer
// one.
const lightFrameDrop, lightFrameChroma, lightFrameMaxC = 0.07, 1.25, 0.045

// The same of the player bar, which holds more of the color than the frame.
const lightBarDrop, lightBarChroma, lightBarMaxC = 0.045, 2.6, 0.07
