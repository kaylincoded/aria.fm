package window

import (
	"image"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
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
	// fade is the cross-fade between heroes and their photos' fade-ins
	// (herofade.go).
	fade heroFade
}

func (s *Shell) hero() *heroState {
	return featureState(s, "hero", func() *heroState { return &heroState{urls: map[string]string{}} })
}

// registerHero is useRegisterHeroBackdrop: a page's route key and the hero
// URL it resolved, which is "" until its data lands.
func (s *Shell) registerHero(key, url string) { s.hero().urls[key] = url }

// heroRouteKind is PageStack's heroRoute: a route that always registers a
// hero once its data lands, so the layer holds the previous one until then
// rather than flashing its dark backing.
func heroRouteKind(kind string) bool { return kind == "artist" || kind == "album" }

// heroBackdrop is HeroBackdropLayer, drawn behind the page stack. A primary
// route collapses it, as PageStack's visible does with no detail card in
// front.
func (s *Shell) heroBackdrop(r route) {
	c := ui.Current()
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, wh := c.Size()
	now, reduced := c.Now(), reduceMotion()
	h.fade.want(url, now)
	fromFade, toFade, again := h.fade.poses(now, reduced)
	// From the same cover the photo uses (useAlbumPalette); the shader lerps
	// toward new colors itself, so it needs no cross-fade.
	pal := s.art.palette(url)
	ui.Box().Key("hero").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip)).PassThrough(true).Children(func() {
		// The window's height, top-anchored, so the crop depends on the
		// window and not the stage, which shrinks when the bar appears.
		// TODO(mygo 1.0): .Height(wh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		media := ui.Box().Key("media").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(wh), style.Overflow(style.Clip))
		h.box = media.LayoutBounds()
		media.Children(func() {
			// The outgoing hero, full under the incoming one so only the
			// top layer animates; with none incoming it fades out to the
			// dark backing. Each is keyed by its URL, as the component's.
			if h.fade.from != "" {
				s.heroMedia(h.fade.from, fromFade, reduced)
			}
			if h.fade.to != "" {
				s.heroMedia(h.fade.to, toFade, reduced)
			}
		})
		// Living color: the drifting album-palette field, screened over the
		// cover so only the bright accent pools add colored light. It
		// holds its colors while a new cover's palette resolves.
		// TODO(mygo 1.0): .Height(wh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("living").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(wh)).Children(func() {
			s.shaderBackdrop("hero", pal, shaderScreen, shaderOpacity)
		})
		// Scrim for text legibility (aria.fm-6al): full mood behind the
		// header, deepening to the page background. The upper stops are the
		// artwork scrim, fixed black, not the page ground (aria.fm-3qjt) —
		// over uncontrolled photography a non-black ground washes instead of
		// darkening. The last stop is the background, so the hero dissolves
		// into whatever color the page is with no seam.
		// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: theme.WithAlpha(k.ScrimArtwork, 0.3), At: 0}, {Color: theme.WithAlpha(k.ScrimArtwork, 0.7), At: 0.55}, {Color: k.Background, At: 1}}}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("scrim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), ui.GradientFill(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: theme.WithAlpha(k.ScrimArtwork, 0.3), At: 0},
				{Color: theme.WithAlpha(k.ScrimArtwork, 0.7), At: 0.55},
				{Color: k.Background, At: 1},
			},
		}))
	})
	if again > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(again)
	}
}

// heroMedia is HeroMedia: one hero's opaque base, its instant palette floor
// and its photo fading up over them as its bytes arrive, the whole posed at
// fade (0 opaque, 1 gone) for the cross-fade.
func (s *Shell) heroMedia(src string, fade float32, reduced bool) {
	k := &s.k
	layer := ui.Box().Key("hero-media:"+src).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	if reduced {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		layer.Style(ui.LiveOpacity(1 - fade))
	} else {
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade fade was left out)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		layer.AnimatePose(style.Transform{}, heroCrossfadeAnim)
	}
	layer.Children(func() {
		// Opaque base: the palette floor and photo are 70%, so without it
		// the outgoing hero would show through mid-fade (aria.fm-wmj1).
		// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(k.Background))
		// The instant palette floor, never faded, so the photo's fade-in
		// has no luminance dip (aria.fm-d7z): the accent glow up top
		// settling to the dark base.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if floor := s.art.floor(src, s.art.palette(src)); floor != nil {
			ui.Image(floor).Fit(ui.FillBox).Key("floor").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(photoOpacity))
		}
		// The photo's slot stands in before its bytes do, so a photo that
		// arrives fades up; one already decoded when the slot is first
		// built shows at once (the component's shownSrcs).
		bmp := s.art.get(src)
		slot := ui.Box().Key("photo").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
		photoFade := at(bmp != nil, 0, 1)
		if reduced {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			slot.Style(ui.LiveOpacity(1 - photoFade))
		} else {
			// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade photoFade was left out)
			slot.AnimatePose(style.Transform{}, heroPhotoAnim)
		}
		if bmp != nil {
			// object-cover at object-position center 20%, which ui.Cover
			// (centered) can't say: painted, anchored as the frost is.
			iw, ih := bmp.Size()
			tint := style.RGBA(255, 255, 255, photoOpacity)
			slot.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Clip(r, 0, func() {
					p.ImageRegion(bmp, ui.Rect{}, coverAnchored(r, iw, ih, 0.2), ui.ImageOptions{Tint: tint})
				})
			})
			if photoBlur > 0 {
				slot.Blur(photoBlur)
			}
		}
	})
}

// coverAnchored is where an iw × ih image goes to cover box as CSS's
// object-fit: cover with object-position: center ay does: scaled to cover,
// centered across, and its vertical overflow split ay above and the rest
// below. HeroMedia's photo uses center 20%, and the frost panel crops its
// copy the same way.
func coverAnchored(box ui.Rect, iw, ih int, ay float32) ui.Rect {
	scale := max(box.W/float32(iw), box.H/float32(ih))
	dw, dh := float32(iw)*scale, float32(ih)*scale
	return ui.Rect{X: box.X + (box.W-dw)/2, Y: box.Y + (box.H-dh)*ay, W: dw, H: dh}
}
