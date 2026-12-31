package window

import (
	"image"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"aria.fm/internal/theme"
)

// lightGround is whether the theme in use is a light one (aria.fm-4vgw):
// what was drawn for a dark ground alone, a dark halo or shadow, asks it.
// Color from the cover keeps a theme's polarity, so the theme's mode
// answers for the tinted ground too.
func (s *Shell) lightGround() bool { return s.theme().mode == "light" }

// heroScrim is the hero's legibility scrim on a dark ground, top to bottom:
// the artwork scrim, fixed black (aria.fm-3qjt).
func (s *Shell) heroScrim() []ui.GradientStop { return heroScrimStops(&s.k) }

func heroScrimStops(k *theme.Tokens) []ui.GradientStop {
	return []ui.GradientStop{
		{Color: theme.WithAlpha(k.ScrimArtwork, 0.3), At: 0},
		{Color: theme.WithAlpha(k.ScrimArtwork, 0.7), At: 0.55},
		{Color: k.Background, At: 1},
	}
}

// A light ground's scrim is two gradients of the ground's own color
// (aria.fm-4vgw.4). The page's text is dark, so what it needs under it is
// light: heroAcross pales the photo on the side the text is on, only as far
// as this photo needs, and lets go of it toward the far side, where the
// photo is itself; heroDown takes the photo into the page below the header.
// It was one veil over the whole photo, as thick as an all-black cover
// would need, which left a tenth of any other (aria.fm-feha).

// heroVeil is how much of the ground the text's side of a photo wears for
// the theme's text to hold AA over it. shade is the photo's dark there
// (coverShade).
func heroVeil(k *theme.Tokens, shade float32) float32 {
	bg, fg := themeRGB(k.Background), themeRGB(heroForeground(k))
	for a := heroVeilMin; a < 1; a += 0.01 {
		var g theme.RGB
		for i := range g {
			g[i] = bg[i]*a + float64(shade)*(1-a)
		}
		if theme.Contrast(fg, g) >= heroVeilAA {
			return float32(a)
		}
	}
	return 1
}

const (
	// heroVeilMin is what the brightest photo still wears: detail behind
	// text is noise even where the contrast holds.
	heroVeilMin = 0.3
	// heroVeilAA is past AA: the shade is the dark end of the photo, not
	// its darkest, and the header's quieter lines are not whole ink.
	heroVeilAA = 5.6
	// heroInkOn is what the header's ink stands at on the bare ground.
	heroInkOn = 10.0
	// glassAA is a hair over AA, for the 8-bit rounding of what is drawn.
	glassAA = 4.6
	// heroHoldMin is the least of the page's width the veil stays whole
	// over, and heroVeilFar the share of it the far edge keeps.
	heroHoldMin, heroVeilFar = 0.35, 0.15
	// Scrolled heroSettleOver down, the photo wears heroSettled of the
	// ground all over: headings and captions then cross any part of it.
	heroSettled, heroSettleOver = 0.88, 180
)

// heroHold is how far across the veil stays whole for text that reaches
// reach of the way: a little past it. Near the far edge there is no far
// side to let go of.
func heroHold(reach float32) float32 {
	hold := max(reach+0.06, heroHoldMin)
	if hold > 0.8 {
		return 1
	}
	return hold
}

// heroAcross is the veil left to right: whole under the text, then easing
// off to the photo itself.
func heroAcross(k *theme.Tokens, veil, hold float32) []ui.GradientStop {
	at := func(share, x float32) ui.GradientStop {
		return ui.GradientStop{Color: theme.WithAlpha(k.Background, veil*share), At: x}
	}
	if hold >= 1 {
		return []ui.GradientStop{at(1, 0), at(1, 1)}
	}
	// Eased, not straight: a corner in the slope shows as a line down the
	// photo.
	past := func(f float32) float32 { return hold + (1-hold)*f }
	share := func(f float32) float32 { return 1 - (1-heroVeilFar)*f }
	return []ui.GradientStop{at(1, 0), at(1, hold), at(share(0.16), past(0.25)), at(share(0.5), past(0.5)), at(share(0.84), past(0.75)), at(heroVeilFar, 1)}
}

// heroForeground is a light theme's text over a photo: its own, deepened
// until it stands at heroInkOn on the bare ground. A theme with soft gray
// text (Solarized Light, Everforest Light) has no contrast to spare for a
// photo, and its veil hid nearly all of one (aria.fm-4vgw.4).
func heroForeground(k *theme.Tokens) style.Color {
	bg, fg := themeRGB(k.Background), themeRGB(k.Foreground)
	o := theme.RgbToOklch(fg)
	for l := o.L; l > 0 && theme.Contrast(fg, bg) < heroInkOn; l -= 0.01 {
		fg = theme.Oklch(l, o.C, o.H)
	}
	return style.RGB(uint8(fg[0]*255+0.5), uint8(fg[1]*255+0.5), uint8(fg[2]*255+0.5))
}

// heroInk is the header's text over the photo: the foreground at alpha a on
// a dark ground. Dark ink thins faster than light ink does, so a light
// ground's is deeper (heroForeground) and set nearer whole.
func (s *Shell) heroInk(a float32) func() style.Color {
	return s.color(func() style.Color {
		if s.lightGround() {
			return theme.WithAlpha(heroForeground(&s.k), 1-(1-a)*0.4)
		}
		return theme.WithAlpha(s.k.Foreground, a)
	})
}

// tintOver is the brand at share a over a photo: a tint alone on a dark
// ground, and on a light one over the card's near-white, which a rose ink
// needs behind it.
func (s *Shell) tintOver(a float32) style.Color {
	if s.lightGround() {
		return theme.WithAlpha(lerpColor(s.k.Card, s.k.Primary, a), 0.88)
	}
	return theme.WithAlpha(s.k.Primary, a)
}

// heroDown takes the photo into the page: clear over the header, then the
// ground, whole by the bottom, so there is no seam.
func heroDown(k *theme.Tokens) []ui.GradientStop {
	return []ui.GradientStop{
		{Color: theme.WithAlpha(k.Background, 0), At: 0},
		{Color: theme.WithAlpha(k.Background, 0.08), At: 0.3},
		{Color: theme.WithAlpha(k.Background, 0.55), At: 0.6},
		{Color: k.Background, At: 0.95},
	}
}

// shadeCells is how many columns, and rows, a cover's shades are read in.
const shadeCells = 16

// coverShades is how dark img is where a hero's text lies, as sRGB grays:
// the entry at x for text that covers the cover's columns up to x. Each is
// averaged into cells about the size of a few letters, down to where the
// header ends, and is the dark end of those, not the darkest: one black
// corner does not set the veil for the whole photo.
func coverShades(img image.Image) (out [shadeCells]float32) {
	const down = shadeCells * 11 / 16
	dst := image.NewNRGBA(image.Rect(0, 0, shadeCells, shadeCells))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	var cells []float64
	for x := range shadeCells {
		for y := range down {
			c := dst.NRGBAAt(x, y)
			cells = append(cells, 0.2126*srgbToLinear(float64(c.R)/255)+0.7152*srgbToLinear(float64(c.G)/255)+0.0722*srgbToLinear(float64(c.B)/255))
		}
		sorted := slices.Sorted(slices.Values(cells))
		out[x] = float32(linearToSrgb(sorted[len(sorted)*15/100]))
	}
	return out
}

func themeRGB(c style.Color) theme.RGB {
	return theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

// The panel a track list sits in over a hero. On a dark ground it is a thin
// fill with a trace of the frosted photo over it. On a light one those two
// made it the darkest thing on the page; there it is a pane of the card's
// near-white, the photo's colors coming through as light through frosted
// glass, as strong as the secondary text over it allows (aria.fm-4vgw.4).
func (s *Shell) panelFill() style.Color {
	if s.lightGround() {
		return s.k.Card
	}
	return theme.WithAlpha(s.k.Card, 0.4)
}

// frostShare is how much of the frosted hero shows in that panel.
func (s *Shell) frostShare() float32 {
	if s.lightGround() {
		return frostLight(&s.k)
	}
	return frostOpacity
}

// frostLight is how much of the glass (frostGlass) k's card carries: the
// most the secondary text over it reads on at AA where the glass is at its
// darkest.
func frostLight(k *theme.Tokens) float32 {
	card, muted := themeRGB(k.Card), themeRGB(k.MutedForeground)
	dark := glassColor(theme.RGB{})
	for a := frostLightMax; a > 0; a -= 0.02 {
		var g theme.RGB
		for i := range g {
			g[i] = card[i]*(1-a) + dark[i]*a
		}
		if theme.Contrast(muted, g) >= glassAA {
			return float32(a)
		}
	}
	return 0
}

const (
	frostLightMax = 0.9
	// glassL is the lightness black comes to in the glass, white staying
	// white; glassChroma is the share of its color the photo keeps there and
	// glassMaxC the most: that light, a color at full strength is neon.
	glassL, glassChroma, glassMaxC = 0.9, 0.5, 0.035
)

// glassColor is c as it shows through the glass.
func glassColor(c theme.RGB) theme.RGB {
	o := theme.RgbToOklch(c)
	return theme.Oklch(glassL+(1-glassL)*o.L, min(o.C*glassChroma, glassMaxC), o.H)
}

// frostGlass is the frosted hero as light through white glass: its colors
// kept, its darkness not. Laid over a near-white card as it is, a dark
// photo only made the card gray (aria.fm-4vgw.4). Small, as what it holds
// is a blur.
func frostGlass(img image.Image) *ui.Bitmap {
	const w = 64
	b := img.Bounds()
	h := max(1, b.Dy()*w/max(1, b.Dx()))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	for i := 0; i+3 < len(dst.Pix); i += 4 {
		out := glassColor(theme.RGB{float64(dst.Pix[i]) / 255, float64(dst.Pix[i+1]) / 255, float64(dst.Pix[i+2]) / 255})
		for ch := range 3 {
			dst.Pix[i+ch] = uint8(min(max(out[ch], 0), 1)*255 + 0.5)
		}
	}
	return ui.NewBitmap(dst)
}

// frostOf is the picture a panel over the hero at url shows through it on
// the ground in use, nil until it is made.
func (s *Shell) frostOf(url string) *ui.Bitmap {
	bmp := s.art.frost(url)
	if bmp != nil && s.lightGround() {
		return s.art.glass["frost:"+url]
	}
	return bmp
}

// Shadows a light ground casts and a dark one, where a shadow is black on
// black, does not (aria.fm-4vgw.4): a tight one that draws the edge and a
// wide one that lifts it.
var (
	panelShadow = []style.BoxShadow{
		{Y: 1, Blur: 2, Color: style.RGBA(20, 24, 40, 0.08)},
		{Y: 10, Blur: 28, Spread: -6, Color: style.RGBA(20, 24, 40, 0.14)},
	}
	tileShadow = []style.BoxShadow{
		{Y: 1, Blur: 2, Color: style.RGBA(20, 24, 40, 0.07)},
		{Y: 4, Blur: 12, Spread: -2, Color: style.RGBA(20, 24, 40, 0.08)},
	}
	// The player bar's falls up, onto the page it stands in front of.
	barShadow = []style.BoxShadow{{Y: -4, Blur: 16, Spread: -2, Color: style.RGBA(20, 24, 40, 0.1)}}
)

// raised is a card that is an outline alone on a dark ground: on a light
// one it is the card's near-white over a soft shadow.
func (s *Shell) raised() style.Attr {
	return style.Of(style.Background(s.color(func() style.Color {
		if s.lightGround() {
			return s.k.Card
		}
		return style.Transparent
	})), s.lightShadow(tileShadow))
}

// lightShadow is shadow on a light ground and none on a dark one.
func (s *Shell) lightShadow(shadow []style.BoxShadow) style.Attr {
	return style.Shadow(bind(s, func() []style.BoxShadow {
		if s.lightGround() {
			return shadow
		}
		return nil
	}))
}

// modalScrim is the tint behind a dialog, at alpha a of the theme's scrim:
// the TSX's bg-black/75 and its kin on a dark ground. On a light one that
// much black turns the page near-charcoal and reads as dirt around the
// dialog, so it takes lightScrimShare of it, which still dims the page
// well past the dialog's own ground (aria.fm-4vgw). A binding, so a theme
// picked while Preferences is open re-tints it.
func (s *Shell) modalScrim(a float32) func() style.Color {
	k := &s.k
	return s.color(func() style.Color {
		if s.lightGround() {
			return theme.WithAlpha(k.Scrim, a*lightScrimShare)
		}
		return theme.WithAlpha(k.Scrim, a)
	})
}

// lightScrimShare is how much of a dialog's scrim a light ground wears:
// black/75 becomes black/40, the dim light-mode dialogs commonly use.
const lightScrimShare = 0.533
