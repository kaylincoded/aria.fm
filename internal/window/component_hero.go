package window

import (
	"image"
	"math"

	"github.com/egoist/mygo/style"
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
	// seats is how each route's page sits on its hero (seatHero).
	seats map[string]heroSeat
	// shown is the hero up now, held while a hero-bearing route resolves its
	// artwork so the change isn't a hard cut.
	shown string
	// fade is the cross-fade between heroes (herofade.go): to is the hero
	// up, from the one it replaces.
	fade heroFade
}

func (s *Shell) hero() *heroState {
	return featureState(s, "hero", func() *heroState { return &heroState{urls: map[string]string{}, seats: map[string]heroSeat{}} })
}

// registerHero is useRegisterHeroBackdrop: a page's route key and the hero
// URL it resolved, which is "" until its data lands.
func (s *Shell) registerHero(key, url string) { s.hero().urls[key] = url }

// heroSeat is how a page sits on its hero, which a light ground's photo
// follows (aria.fm-4vgw.4): how far down it is scrolled, and how far from
// the page's left its header's bare text runs, nil for all the way across.
type heroSeat struct{ scrolled, reach func() float32 }

// seatHero gives the hero layer the page's seat, by its route's key.
func (s *Shell) seatHero(key string, scroll func() *ui.ScrollState, reach func() float32) {
	s.hero().seats[key] = heroSeat{scrolled: func() float32 {
		if st := scroll(); st != nil {
			return st.Y()
		}
		return 0
	}, reach: reach}
}

// heroRouteKind is PageStack's heroRoute: a route that always registers a
// hero once its data lands, so the layer holds the previous one until then
// rather than flashing its dark backing.
func heroRouteKind(kind string) bool {
	switch kind {
	case "artist", "album", "show", "episode":
		return true
	}
	return false
}

// heroBackdrop is HeroBackdropLayer, drawn behind the page stack for the
// route r gives. A primary route collapses it, as PageStack's visible does
// with no detail card in front. The shell calls it once: the hero follows
// the route and the registry, a new one cross-fading up over the one it
// replaces, which is dropped once the fade is over (aria.fm-gt8g).
func (s *Shell) heroBackdrop(r func() route) {
	c := ui.Current()
	h := s.hero()
	size := c.Size()
	url := bind(s, func() string {
		rt := r()
		if rt.primary() {
			return ""
		}
		u := h.urls[rt.key()]
		if u == "" && heroRouteKind(rt.kind) {
			u = h.shown
		} else {
			h.shown = u
		}
		return u
	})
	// A new hero starts a fade from the one up; the outgoing one is dropped
	// once the fade and its 80ms of slack are over. Reduced motion has no
	// transition.
	f := &h.fade
	// step asks the fade's schedule (herofade.go) and asks again when it
	// says to, until the outgoing hero is dropped; a newer change makes the
	// waits of the one before it moot.
	var step func()
	step = func() {
		_, _, again := f.poses(c.Now(), reduceMotion())
		if again <= 0 {
			return
		}
		at := f.at
		c.After(again, s.act(func() {
			if f.at.Equal(at) {
				step()
			}
		}))
	}
	ui.Watch(url, func(u, _ string) {
		if u == f.to {
			return
		}
		f.want(u, c.Now())
		step()
		s.touch()
	})
	layers := bind(s, func() []string {
		var out []string
		if f := h.fade; f.from != "" {
			out = append(out, f.from)
		}
		if f := h.fade; f.to != "" && f.to != f.from {
			out = append(out, f.to)
		}
		return out
	})
	type heroPalette struct {
		p  palette
		ok bool
	}
	// From the same cover the photo uses (useAlbumPalette); the shader
	// lerps toward new colors itself, so it needs no cross-fade.
	pal := bind(s, func() heroPalette {
		if p := s.art.palette(url()); p != nil {
			return heroPalette{*p, true}
		}
		return heroPalette{}
	})
	windowH := func() float32 { return size.Get().Height }
	ui.Show(s.when(func() bool { return !r().primary() }), func() {
		ui.Box().Key("hero").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip)).PassThrough(true).Children(func() {
			// The window's height, top-anchored, so the crop depends on the
			// window and not the stage, which shrinks when the bar appears.
			ui.Box().Key("media").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(windowH), style.Overflow(style.Clip)).Children(func() {
				// The outgoing hero, full under the incoming one so only the
				// top layer animates; with none incoming it fades out to the
				// dark backing. Each is keyed by its URL, as the
				// component's.
				ui.For(layers, func(src string) string { return src }, func(src string) {
					s.heroMedia(src, func() string { return r().key() })
				})
			})
			// Living color: the drifting album-palette field, screened over
			// the cover so only the bright accent pools add colored light.
			// It holds its colors while a new cover's palette resolves. Not
			// on a light ground: light screened over a photo there only
			// bleaches it (aria.fm-4vgw.4).
			ui.Show(s.when(func() bool { return !s.lightGround() }), func() {
				ui.Box().Key("living").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(windowH)).Children(func() {
					// One field follows the palette, so a new cover's colors
					// glide in rather than the field starting over.
					s.shaderBackdrop("hero", func() *palette {
						if hp := pal(); hp.ok {
							return &hp.p
						}
						return nil
					}, shaderScreen, shaderOpacity)
				})
			})
			// Scrim for text legibility (aria.fm-6al): full mood behind the
			// header, deepening to the page background. The upper stops are
			// the artwork scrim, fixed black, not the page ground
			// (aria.fm-3qjt) — over uncontrolled photography a non-black
			// ground washes instead of darkening. The last stop is the
			// background, so the hero dissolves into whatever color the page
			// is with no seam.
			// Not on a light ground, whose photo carries its own (drawHero).
			fill := style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
			ui.Show(s.when(func() bool { return !s.lightGround() }), func() {
				ui.Box().Key("scrim").Style(fill, s.themed(func() style.Attr {
					return ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: s.heroScrim()})
				}))
			})
		})
	})
}

// heroPose is how a light ground's hero stands behind the page of route key:
// how far across its print is whole, and how far the page's scroll has
// settled the photo into it (heroMasks).
func (s *Shell) heroPose(key string) (hold, settled float32) {
	seat := s.hero().seats[key]
	hold = 1
	if seat.reach != nil && s.winW >= bpMD {
		hold = heroHold(seat.reach() / max(s.pageWidth(), 1))
	}
	if seat.scrolled != nil {
		settled = smooth(seat.scrolled() / heroSettleOver)
	}
	return hold, settled
}

// heroMedia is HeroMedia: one hero's opaque base, its instant palette floor
// and its photo fading up over them as its bytes arrive, the whole faded
// for the cross-fade: an incoming hero rises from nothing over the one it
// replaces, and an outgoing one with nothing incoming fades out.
func (s *Shell) heroMedia(src string, routeKey func() string) {
	k := &s.k
	f := &s.hero().fade
	reduced := reduceMotion()
	// 1 shown, 0 gone.
	target := func() float32 {
		s.follow()
		return at(f.to != "", 1, 0)
	}
	start := ui.Untrack(target)
	if src == f.to && f.from != "" && !reduced {
		start = 0
	}
	shown := ui.NewAnimated(start, heroCrossfadeAnim)
	ui.Watch(target, func(v, _ float32) {
		if reduced {
			shown.Jump(v)
			return
		}
		shown.Animate(v, heroCrossfadeAnim)
	})
	s.art.onScreen(src)
	s.art.onScreen("floor:" + src)
	s.art.onScreen("print:" + src)
	layer := ui.Box().Key("hero-media:"+src).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), ui.LiveOpacity(shown))
	layer.Children(func() {
		// Opaque base: the palette floor and photo are 70%, so without it
		// the outgoing hero would show through mid-fade (aria.fm-wmj1).
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(s.color(func() style.Color { return k.Background })))
		// The instant palette floor, never faded, so the photo's fade-in
		// has no luminance dip (aria.fm-d7z): the accent glow up top
		// settling to the dark base.
		floor := bind(s, func() *ui.Bitmap { return s.art.floor(src, s.art.palette(src)) })
		ui.Show(func() bool { return floor() != nil }, func() {
			ui.Image(func() ui.ImageSource {
				if b := floor(); b != nil {
					return b
				}
				return nil
			}).Fit(ui.FillBox).Key("floor").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(photoOpacity))
		})
		// The photo's slot stands in before its bytes do, so a photo that
		// arrives fades up; one already decoded when the slot is first
		// made shows at once (the component's shownSrcs).
		bmp := bind(s, func() *ui.Bitmap { return s.art.get(src) })
		// On a light ground the photo waits for its print, without which
		// nothing over it reads.
		print := bind(s, func() *ui.Bitmap {
			if s.lightGround() {
				return s.art.print(src)
			}
			return nil
		})
		photo := animateBy(func() float32 { return at(bmp() != nil && (print() != nil || !s.lightGround()), 1, 0) }, func(float32) ui.Animation { return heroPhotoAnim })
		slot := ui.Box().Key("photo").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), ui.LiveOpacity(photo))
		type pose struct{ hold, settled float32 }
		stands := bind(s, func() pose {
			if !s.lightGround() {
				return pose{}
			}
			hold, settled := s.heroPose(routeKey())
			return pose{hold, settled}
		})
		ui.Effect(func() {
			bmp()
			print()
			slot.Repaint()
		})
		// object-cover at object-position center 20%, which ui.Cover
		// (centered) can't say: painted, anchored as the frost is.
		ui.Watch(bind(s, func() style.Color { return k.Background }), func(style.Color, style.Color) { slot.Repaint() })
		slot.Draw(func(p *ui.Painter, r ui.Rect) {
			b := ui.Untrack(bmp)
			if b == nil {
				return
			}
			opts := ui.ImageOptions{Tint: style.RGBA(255, 255, 255, photoOpacity)}
			if s.lightGround() {
				if ui.Untrack(print) == nil {
					return
				}
				opts = ui.ImageOptions{}
			}
			iw, ih := b.Size()
			p.Clip(r, 0, func() {
				p.ImageRegion(b, ui.Rect{}, coverAnchored(r, iw, ih, 0.2), opts)
			})
		})
		// On a light ground the print goes over the photo in two coats, each
		// masked to where it covers (heroMasks).
		slot.Children(func() {
			coat := func(key string) ui.Element {
				c := ui.Box().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
				ui.Effect(func() { print(); c.Repaint() })
				ui.Watch(bind(s, func() style.Color { return k.Background }), func(style.Color, style.Color) { c.Repaint() })
				c.Draw(func(p *ui.Painter, r ui.Rect) {
					if pr := ui.Untrack(print); pr != nil && ui.Untrack(bmp) != nil {
						drawHeroPrint(p, r, pr, keyPaper(k))
					}
				})
				return c
			}
			across, down := coat("across"), coat("down")
			ui.Effect(func() {
				at := stands()
				a, d := heroMasks(at.hold, at.settled)
				across.Mask(a)
				down.Mask(d)
			})
		})
		if photoBlur > 0 {
			slot.Blur(float32(photoBlur))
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
