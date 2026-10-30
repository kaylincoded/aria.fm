package main

import (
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
)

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
	ui.Box(c.Key("hero")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().PassThrough().Children(func() {
		// The window's height, top-anchored, so the crop depends on the
		// window and not the stage, which shrinks when the bar appears.
		media := ui.Box(c.Key("media")).Absolute().Top(0).Left(0).Right(0).Height(wh).Clip()
		h.box = media.LayoutBounds()
		media.Children(func() {
			if url == "" {
				return // no hero registered: the layer is its dark backing
			}
			// Opaque base under the photo, which is 70%.
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(k.background)
			if bmp := s.art.get(url); bmp != nil {
				img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Opacity(photoOpacity)
				if photoBlur > 0 {
					img.Blur(photoBlur)
				}
			}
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
