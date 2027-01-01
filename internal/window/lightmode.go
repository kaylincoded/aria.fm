package window

import (
	"image"
	"math"
	"runtime"
	"slices"
	"sync"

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

// A light ground has no scrim (aria.fm-4vgw.4). Dark text over a photo needs
// light under it, and enough of the ground laid over a photo to give it that
// leaves a gray trace of one. There the photo is printed high-key instead
// (highKey): its darks lifted until the text reads on them, its colors kept,
// so it can stay under everything the page scrolls over it. Some of the
// photo as it is shows through where nothing is read: past the header's
// text, and until the page is scrolled.

const (
	// keyDark and keyLight are the OKLCH lightness the photo's darks and
	// lights are printed at. keyDark is what the header's faintest ink
	// (heroInk) holds AA over on every light built-in. Every step it is
	// raised takes a step of the photo's depth: at 0.72 a face lit from one
	// side had no dark side.
	keyDark, keyLight = 0.62, 0.985
	// keyMaxC is the most color the photo keeps there, neared and never
	// reached: that light, a color at full strength is neon, and cut off at
	// a line, a lit cheek is one flat patch of orange.
	keyMaxC = 0.12
	// keyRange is the least spread of lightness that is stretched to fill
	// the print: less is a flat photo, and stretched further, noise.
	keyRange = 0.25
	// keyGamma holds the middle tones down, so a face is modeled and not
	// one bright patch.
	keyGamma = 1.15
	// keyDetail is how much of the photo's own shading the print keeps. Its
	// broad lights and darks must fit in what keyDark leaves, a third of
	// the scale; the shading within them need not be pressed along with
	// them, and pressed, it is what made a photo look cut from paper.
	keyDetail = 0.8
	// keyEdge is the variance of lightness that is an edge between broad
	// tones, which keeps its place, and not shading.
	keyEdge = 0.006
	// keySoft is how wide the print's darkest and lightest tones bend, in
	// place of a cut.
	keySoft = 0.015
	// keyWidth is how wide it is printed at most: the photo's own texture
	// is part of its depth.
	keyWidth = 800

	// heroHoldMin is the least of the page's width the print stays whole
	// over at the header, and heroFar the share of it at the far edge:
	// enough that the photo deepens toward it. Let go of nearly all the
	// way, a dark photo showed where its print began as a bank of fog.
	heroHoldMin, heroFar = 0.35, 0.65
	// heroInkOn is what the header's ink stands at on the bare ground.
	heroInkOn = 17.0
	// glassAA is a hair over AA, for the 8-bit rounding of what is drawn.
	glassAA = 4.6
	// heroSettleOver is how far down a page is scrolled when the photo has
	// given way to its print all over.
	heroSettleOver = 180
)

// keyTone is c in the print, where the photo around it is as light as base
// and lo and hi are the photo's own darks and lights. The lights land by how
// light they are in the photo itself, or a dim one's would be blown out to
// white; a color is printed a little under that, where there is room for it,
// and never darker to the eye than the gray of keyDark: at one lightness a
// magenta gives text less to stand on than a green.
func keyTone(c theme.RGB, base, lo, hi float64) theme.RGB {
	o := theme.RgbToOklch(c)
	at := math.Pow(min(max((base-lo)/(hi-lo), 0), 1), keyGamma)
	chroma := keyMaxC * math.Tanh(o.C/keyMaxC)
	top := keyDark + (keyLight-keyDark)*min(1, 0.25+0.8*hi) - 0.3*chroma
	const foot = keyDark + keySoft
	l := foot + (top-foot)*at + (o.L-base)*keyDetail
	l = keyDark + softly(l-keyDark)
	l = keyLight - softly(keyLight-l)
	out := shown(l, chroma, o.H)
	for l < 1 && luminance(out) < keyFloor {
		l += 0.005
		out = shown(l, chroma, o.H)
	}
	return out
}

// shown is the color of lightness l and hue h a screen can show, with as
// much of chroma as it has room for. Left to be cut off, the red of a light
// orange stops at full and takes the shading of a lit cheek with it.
func shown(l, chroma, h float64) theme.RGB {
	// Oklch cuts a channel off at 0 and at 1, so one that stands there was.
	fits := func(c theme.RGB) bool { return min(c[0], c[1], c[2]) > 1e-4 && max(c[0], c[1], c[2]) < 1-1e-4 }
	out := theme.Oklch(l, chroma, h)
	if fits(out) {
		return out
	}
	lo, hi := 0.0, chroma
	for range 7 {
		mid := (lo + hi) / 2
		if fits(theme.Oklch(l, mid, h)) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return theme.Oklch(l, lo, h)
}

// softly is x where it is well over 0, and bends to 0 under it.
func softly(x float64) float64 { return keySoft * math.Log1p(math.Exp(x/keySoft)) }

// broadTones is the w pixels wide lightness ls without its shading: each
// pixel as light as what is around it, but for the edges between broad
// tones, which stay where they are (a guided filter, its own guide). A plain
// blur there would print a halo around every head.
func broadTones(ls []float64, w int) []float64 {
	r := max(1, w/14)
	sq := make([]float64, len(ls))
	for i, l := range ls {
		sq[i] = l * l
	}
	mean, sqMean := boxMean(ls, w, r), boxMean(sq, w, r)
	a, b := sqMean, sq
	for i, m := range mean {
		v := max(sqMean[i]-m*m, 0)
		a[i] = v / (v + keyEdge)
		b[i] = m * (1 - a[i])
	}
	a, b = boxMean(a, w, r), boxMean(b, w, r)
	out := make([]float64, len(ls))
	for i, l := range ls {
		out[i] = a[i]*l + b[i]
	}
	return out
}

// boxMean is each value of the w wide grid v averaged with those within r
// of it, fewer at its edges.
func boxMean(v []float64, w, r int) []float64 {
	h := len(v) / w
	line := func(src, dst []float64, from, step, n int) {
		sum, count := 0.0, 0
		for i := range min(r, n) {
			sum += src[from+i*step]
			count++
		}
		for i := range n {
			if i+r < n {
				sum += src[from+(i+r)*step]
				count++
			}
			if i-r-1 >= 0 {
				sum -= src[from+(i-r-1)*step]
				count--
			}
			dst[from+i*step] = sum / float64(count)
		}
	}
	across, out := make([]float64, len(v)), make([]float64, len(v))
	for y := range h {
		line(v, across, y*w, 1, w)
	}
	for x := range w {
		line(across, out, x, w, h)
	}
	return out
}

// keyFloor is the luminance of the gray of keyDark.
var keyFloor = luminance(theme.Oklch(keyDark, 0, 0))

func luminance(c theme.RGB) float64 {
	return 0.2126*srgbToLinear(min(max(c[0], 0), 1)) + 0.7152*srgbToLinear(min(max(c[1], 0), 1)) + 0.0722*srgbToLinear(min(max(c[2], 0), 1))
}

// highKey is the photo printed high-key.
func highKey(img image.Image) *ui.Bitmap { return ui.NewBitmap(keyPrint(img)) }

func keyPrint(img image.Image) *image.NRGBA {
	b := img.Bounds()
	w := min(keyWidth, max(1, b.Dx()))
	dst := image.NewNRGBA(image.Rect(0, 0, w, max(1, b.Dy()*w/max(1, b.Dx()))))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	at := func(i int) theme.RGB {
		return theme.RGB{float64(dst.Pix[i]) / 255, float64(dst.Pix[i+1]) / 255, float64(dst.Pix[i+2]) / 255}
	}
	ls := make([]float64, len(dst.Pix)/4)
	inBands(len(ls), func(i int) { ls[i] = theme.RgbToOklch(at(i * 4)).L })
	broad := broadTones(ls, w)
	slices.Sort(ls)
	lo, hi := ls[len(ls)/100], ls[len(ls)*99/100]
	hi = max(hi, lo+keyRange)
	inBands(len(broad), func(i int) {
		out := keyTone(at(i*4), broad[i], lo, hi)
		for ch := range 3 {
			dst.Pix[i*4+ch] = uint8(min(max(out[ch], 0), 1)*255 + 0.5)
		}
	})
	return dst
}

// inBands calls each for 0 to n-1, a band of them to each core: the photo
// waits on its print, and on one core a large one took half a second.
func inBands(n int, each func(i int)) {
	bands := min(runtime.GOMAXPROCS(0), 8)
	var wg sync.WaitGroup
	for b := range bands {
		wg.Go(func() {
			for i := n * b / bands; i < n*(b+1)/bands; i++ {
				each(i)
			}
		})
	}
	wg.Wait()
}

// keyPaper is what the print is on: the hue of k's ground at full light, so
// that the grays of a black and white photo are warm on a cream page and
// cool on a blue one.
func keyPaper(k *theme.Tokens) style.Color {
	g := themeRGB(k.Background)
	most := max(g[0], g[1], g[2])
	return style.RGB(uint8(g[0]/most*255+0.5), uint8(g[1]/most*255+0.5), uint8(g[2]/most*255+0.5))
}

// heroHold is how far across the print stays whole for text that reaches
// reach of the way: a little past it. Near the far edge there is no far
// side to let go of.
func heroHold(reach float32) float32 {
	hold := max(reach+0.04, heroHoldMin)
	if hold > 0.8 {
		return 1
	}
	return hold
}

// heroAcross is how much of the print covers the photo x of the way across a
// header: all of it under the text, then easing off toward the photo itself.
func heroAcross(hold, x float32) float32 {
	if hold >= 1 || x <= hold {
		return 1
	}
	return 1 - (1-heroFar)*smooth((x-hold)/(1-hold)/0.8)
}

// heroDown is how much of it covers what is left y of the way down: the
// page's own sections start under the header.
func heroDown(y float32) float32 { return smooth((y - 0.25) / 0.4) }

// smooth eases 0 to 1: a corner in a slope shows as a line in the photo.
func smooth(f float32) float32 {
	f = min(max(f, 0), 1)
	return f * f * (3 - 2*f)
}

// drawHeroPrint paints the print in r, cropped as the photo under it is and
// tinted with paper (keyPaper).
func drawHeroPrint(p *ui.Painter, r ui.Rect, print *ui.Bitmap, paper style.Color) {
	w, h := print.Size()
	p.Clip(r, 0, func() {
		p.ImageRegion(print, ui.Rect{}, coverAnchored(r, w, h, 0.2), ui.ImageOptions{Tint: paper})
	})
}

// heroMasks are what shows of the print's two coats over the photo: hold is
// how far across the header's text runs (heroHold) and settled how far the
// page is scrolled past showing the photo. One coat goes across, the other
// down over what the first left. As masks they run pixel by pixel; laid in
// strips a few pixels wide, a black photo showed them as fine vertical lines
// (aria.fm-4vgw.4, seen live).
func heroMasks(hold, settled float32) (across, down ui.Mask) {
	// The curve's samples lie where it bends, from lo to hi, and it is flat
	// outside them. A gradient holds 32 stops and drops the rest without a
	// word: 48 left the far half of the photo washed out.
	ramp := func(angle, lo, hi float32, a func(float32) float32) ui.Mask {
		const n = heroMaskStops
		stops := make([]ui.GradientStop, n)
		for i := range stops {
			at := lo + (hi-lo)*float32(i)/(n-1)
			stops[i] = ui.GradientStop{Color: style.RGBA(0, 0, 0, a(at)), At: at}
		}
		return ui.Mask{Image: ui.LinearGradient{Angle: angle, Stops: stops}}
	}
	return ramp(90, hold, hold+(1-hold)*0.8, func(x float32) float32 { return heroAcross(hold, x) }),
		ramp(180, 0.25, 0.65, func(y float32) float32 { return 1 - (1-heroDown(y))*(1-settled) })
}

// heroMaskStops is how many samples of its curve a mask takes, under MyGo's
// cap of 32 to a gradient.
const heroMaskStops = 25

// heroForeground is a light theme's text over a photo: its own, deepened
// until it stands at heroInkOn on the bare ground. A theme with soft gray
// text (Solarized Light, Everforest Light) has no contrast to spare for a
// photo (aria.fm-4vgw.4).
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
			return theme.WithAlpha(heroForeground(&s.k), max(1-(1-a)*0.4, heroFaint))
		}
		return theme.WithAlpha(s.k.Foreground, a)
	})
}

// quietInk is a caption that may lie over a hero: the theme's muted text at
// alpha a, and on a light ground the header's faintest ink, as muted gray
// has no contrast to spare for a photo.
func (s *Shell) quietInk(a float32) func() style.Color {
	return s.color(func() style.Color {
		if s.lightGround() {
			return theme.WithAlpha(heroForeground(&s.k), heroFaint)
		}
		return theme.WithAlpha(s.k.MutedForeground, a)
	})
}

// heroFaint is the faintest a light ground's ink over a photo is set.
const heroFaint = 0.97

// tintOver is the brand at share a over a photo: a tint alone on a dark
// ground, and on a light one over the card's near-white, which a rose ink
// needs behind it.
func (s *Shell) tintOver(a float32) style.Color {
	if s.lightGround() {
		return theme.WithAlpha(lerpColor(s.k.Card, s.k.Primary, a), 0.88)
	}
	return theme.WithAlpha(s.k.Primary, a)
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
