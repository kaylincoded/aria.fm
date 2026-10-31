package main

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// HeroBackdrop.tsx: the hero photo behind the detail pages. It is NOT drawn
// per page, or two pages sharing artwork would slide the backdrop along with
// the page stack's card transition; one layer, drawn by pageStack, paints
// the URL the front page registered through registerHero.

// The backdrop's composition knobs, by their names in HeroBackdrop.tsx.
const (
	// photoOpacity is the cover's prominence over the palette floor.
	photoOpacity = 0.7
	// photoBlur is 0: the backdrop photo stays sharp (aria.fm-6al), blurring
	// it read as bloom.
	photoBlur = 0
	// shaderScreen and shaderOpacity are SHADER_BLEND "screen" (additive
	// light-leaks over the photo) and SHADER_OPACITY.
	shaderScreen  = true
	shaderOpacity = 0.5
)

// paletteGradient is HeroBackdrop.tsx's floor, radial-gradient(120% 100%
// at 50% 12%, b 0%, c 42%, a 100%), drawn into a small bitmap the media box
// stretches: the ellipse is in the box's own fractions (120% of its width
// across, 100% of its height down), so stretching it is exactly the CSS
// shape at any size. ui has no radial gradient in MyGo v0.7.3. The colors
// mix in sRGB, as CSS's do.
func paletteGradient(p palette) *ui.Bitmap {
	const n = 128
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	stops := [3][3]float32{p.b, p.c, p.a}
	at := [3]float32{0, 0.42, 1}
	for y := range n {
		for x := range n {
			u, v := (float32(x)+0.5)/n, (float32(y)+0.5)/n
			du, dv := (u-0.5)/1.2, v-0.12
			d := min(float32(math.Sqrt(float64(du*du+dv*dv))), 1)
			i := 0
			if d > at[1] {
				i = 1
			}
			t := (d - at[i]) / (at[i+1] - at[i])
			o := img.PixOffset(x, y)
			for ch := range 3 {
				c := stops[i][ch] + (stops[i+1][ch]-stops[i][ch])*t
				img.Pix[o+ch] = uint8(c*255 + 0.5)
			}
			img.Pix[o+3] = 255
		}
	}
	return ui.NewBitmap(img)
}

// heroState is HeroBackdrop.tsx's registry and the layer's bookkeeping. It
// belongs to no route, so it is feature state.
type heroState struct {
	// urls is the registry: a route key to the hero it resolved, "" before
	// its data lands.
	urls map[string]string
	// shown is the hero up now, held while a hero-bearing route resolves its
	// artwork so the change isn't a hard cut.
	shown string
	// box is the media box in window DIPs, which frostPanel lines its own
	// copy of the hero up with.
	box ui.Rect
}

func (s *shell) hero() *heroState {
	return featureState(s, "hero", func() *heroState { return &heroState{urls: map[string]string{}} })
}

// registerHero is useRegisterHeroBackdrop: a page's route key and the hero
// URL it resolved, which is "" until its data lands.
func (s *shell) registerHero(key, url string) { s.hero().urls[key] = url }

// heroRouteKind is PageStack's heroRoute: a route that always registers a
// hero once its data lands, so the layer holds the previous one until then
// rather than flashing its dark backing.
func heroRouteKind(kind string) bool { return kind == "artist" || kind == "album" }

// heroBackdrop is HeroBackdropLayer, drawn behind the page stack. A primary
// route collapses it, as PageStack's visible does with no detail card in
// front.
func (s *shell) heroBackdrop(c *ui.Context, r route) {
	k := &s.k
	if r.primary() {
		return
	}
	h := s.hero()
	url := h.urls[r.key()]
	if url == "" && heroRouteKind(r.kind) {
		url = h.shown
	} else {
		h.shown = url
	}
	_, wh := c.Size()
	// From the same cover the photo uses (useAlbumPalette); the shader lerps
	// toward new colors itself, so it needs no cross-fade.
	pal := s.art.palette(url)
	ui.Box(c.Key("hero")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().PassThrough().Children(func() {
		// The window's height, top-anchored, so the crop depends on the
		// window and not the stage, which shrinks when the bar appears.
		media := ui.Box(c.Key("media")).Absolute().Top(0).Left(0).Right(0).Height(wh).Clip()
		h.box = media.LayoutBounds()
		media.Children(func() {
			if url == "" {
				return // no hero registered: the layer is its dark backing
			}
			// Opaque base: the palette floor and photo are 70%, so without
			// it the backdrop would show through (aria.fm-wmj1).
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(k.background)
			// The instant palette floor, never faded, so the photo's fade-in
			// has no luminance dip (aria.fm-d7z): the accent glow up top
			// settling to the dark base.
			if floor := s.art.floor(url, pal); floor != nil {
				ui.Image(c.Key("floor"), floor).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.FillBox).Opacity(photoOpacity)
			}
			if bmp := s.art.get(url); bmp != nil {
				img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Opacity(photoOpacity)
				if photoBlur > 0 {
					img.Blur(photoBlur)
				}
			}
		})
		// Living color: the drifting album-palette field, screened over the
		// cover so only the bright accent pools add colored light. It
		// holds its colors while a new cover's palette resolves.
		ui.Box(c.Key("living")).Absolute().Top(0).Left(0).Right(0).Height(wh).Children(func() {
			s.shaderBackdrop(c, "hero", pal, shaderScreen, shaderOpacity)
		})
		// Scrim for text legibility (aria.fm-6al): full mood behind the
		// header, deepening to the page background. The upper stops are the
		// artwork scrim, fixed black, not the page ground (aria.fm-3qjt) —
		// over uncontrolled photography a non-black ground washes instead of
		// darkening. The last stop is the background, so the hero dissolves
		// into whatever color the page is with no seam.
		ui.Box(c.Key("scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: withAlpha(k.scrimArtwork, 0.3), At: 0},
				{Color: withAlpha(k.scrimArtwork, 0.7), At: 0.55},
				{Color: k.background, At: 1},
			},
		})
	})
}
