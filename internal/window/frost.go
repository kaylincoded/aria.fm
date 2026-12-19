package window

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/imgproxy"
	"aria.fm/internal/theme"
)

// FrostPanel.tsx: the translucent panel the track lists sit in over the hero
// backdrop (aria.fm-6al) — a soft fill, a hairline, and a frosted copy of the
// hero showing through the rows.
//
// The frost is the image proxy's pre-blurred hero (aria.fm-zdr6), blurred
// once rather than by a filter on every frame. There is no proxy in process,
// so frostArt runs the proxy's own FrostRendition on the hero's bytes and
// keeps the result beside the cover in the artwork cache.
//
// It sits INSIDE the panel so the panel's clip holds it, and is placed to
// line up with the hero layer behind the page, whose top left corner is the
// page scroller's.
const frostOpacity = 0.12

// frostPanel draws fn inside the panel. heroURL is the same images[0] the
// page registers as its backdrop, so the frost always matches it, and
// stage the box of the page's scroll container, which the hero layer is
// aligned to.
// pad is the panel's own padding (the className's p-2 and the like).
func (s *Shell) frostPanel(key, heroURL string, stage ui.Rect, pad float32, fn func()) {
	c := ui.Current()
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(theme.WithAlpha(k.Border, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Card, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Key("frost-"+key).Style(style.Overflow(style.Clip), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(theme.WithAlpha(k.Border, 0.5)), style.Background(theme.WithAlpha(k.Card, 0.4)))
	// The scroller's box, not the panel's: the frost is the hero layer
	// seen through the panel, so it stays where the scroller is while the
	// panel scrolls across it, as FrostPanel's translate(-left, scrollTop -
	// top) keeps it. The scroller's box doesn't move as its content
	// scrolls, so the last frame's is this frame's; the panel's moves
	// every frame of a scroll, and placing the frost from it drew it a
	// frame behind — the flicker on scroll.
	bmp := s.art.frost(heroURL)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	ww, wh := c.Size()
	// FrostPanel fades its copy in over 300ms once it has loaded. The fade
	// follows the bitmap alone: a frost already in hand, as on a page
	// visited before, starts whole rather than fading in again behind a
	// first frame that has no scroller box to place it by (aria.fm-9qcw).
	fade := imgFade(panel, bmp != nil)
	if bmp != nil {
		// Painted as the panel's background, under its rows, as the
		// TSX's <img> sits under the relative content div: an element
		// for it would paint over the rows and take their clicks and
		// hover, since MyGo stacks absolute children above the flow.
		place := frostPlacer(bmp, stage, ww, wh)
		tint := style.RGBA(255, 255, 255, frostOpacity*fade)
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			at, ok := place(p)
			if !ok {
				return
			}
			p.Clip(r, rounded, func() {
				p.ImageRegion(bmp, ui.Rect{}, at, ui.ImageOptions{Tint: tint})
			})
		})
	}
	panel.Children(func() {
		ui.Column().Key("content").Style(style.Padding(pad)).Children(fn)
	})
}

// frost returns the blurred rendition of the hero at url, or nil while it is
// made or when it can't be: the panel then draws without it, as the 0.8.x
// app's did for an unproxied URL. A load that fails is tried again as that
// app's useImgRetry did (artretry.go).
func (a *artwork) frost(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	key := "frost:" + url
	if bmp, ok := a.m[key]; ok {
		if bmp == nil {
			a.asking(key)
		} else {
			a.used(key)
		}
		return bmp
	}
	a.m[key] = nil
	a.start(key, func() (func(), bool) {
		bmp, none := a.renderFrost(url)
		switch {
		case bmp != nil:
			return func() { a.keep(key, bmp, false) }, true
		case none:
			return func() { a.noFrost[url] = true }, true
		}
		return nil, false
	})
	return nil
}

// frostComing reports whether the frost of the hero at url is being made:
// asked for (frost), not in hand, not failed and not known to be none.
func (a *artwork) frostComing(url string) bool {
	if url == "" || a.noFrost[url] {
		return false
	}
	key := "frost:" + url
	bmp, asked := a.m[key]
	return asked && bmp == nil && a.failed[key] == nil
}

func (a *artwork) fetchFrost(url string) *ui.Bitmap {
	bmp, _ := a.renderFrost(url)
	return bmp
}

// renderFrost loads the blurred rendition of the hero at url. none says
// there isn't one to be had, which is an answer; a nil bitmap without it
// is a load that failed and is worth asking for again.
func (a *artwork) renderFrost(url string) (bmp *ui.Bitmap, none bool) {
	if a.images != nil {
		// The proxy's ?frost=1, cached beside the cover. An unproxied URL
		// has no rendition, as the 0.8.x proxy's 404: the panel goes
		// without.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		frosted, err := a.images.FrostImage(ctx, url)
		if err != nil {
			return nil, errors.Is(err, imgproxy.ErrNotProxied)
		}
		bmp, err := ui.DecodeBitmap(frosted)
		if err != nil {
			return nil, false
		}
		return bmp, false
	}
	resp, err := a.client.Get(url)
	if err != nil {
		return nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, false
	}
	frosted, err := imgproxy.FrostRendition(data)
	if err != nil {
		return nil, false
	}
	bmp, err = ui.DecodeBitmap(frosted)
	if err != nil {
		return nil, false
	}
	return bmp, false
}

// frostPlacer returns where the frost of bmp goes as a painter draws it: the
// hero layer's media box, as wide as the scroller, the window's height tall,
// top-anchored at the scroller's corner and cropped as the hero is (object-
// position center 20%). stage is the scroller's box in the window's DIPs, the
// last one known.
//
// The painter draws in the window's DIPs when the panel paints flat, but an
// ancestor fading (the section's entrance, the page's cross-fade) paints it
// into a layer of its own, whose painter has moved everything to the layer's
// corner: the frost drew a sidebar's width off and jumped home when the fade
// ended (aria.fm-9qcw). The painter's clip is the scroller's box wherever it
// has moved it, so the clip less that box as the window shows it is how far
// the painter has moved, and the frost moves with it. With no box known yet,
// as on a page's first frames, the clip is the scroller's box itself: the
// frost skipped those frames, and the panel showed its plain fill, darker, a
// moment before the frost (aria.fm-6hos).
//
// Only the painter is read when placing: the Draw callback also runs in
// frames that paint the panel without building it, as a page leaving on
// Back, where its Element is a past pass's and MyGo ends the app for a read
// of it (aria.fm-3jw4).
func frostPlacer(bmp *ui.Bitmap, stage ui.Rect, ww, wh float32) func(p *ui.Painter) (ui.Rect, bool) {
	iw, ih := bmp.Size()
	if stage.W <= 0 || stage.H <= 0 {
		return func(p *ui.Painter) (ui.Rect, bool) {
			v := p.Visible()
			if v.W <= 0 || v.H <= 0 {
				return ui.Rect{}, false
			}
			return coverAnchored(ui.Rect{X: v.X, Y: v.Y, W: v.W, H: wh}, iw, ih, 0.2), true
		}
	}
	dst := coverAnchored(ui.Rect{X: stage.X, Y: stage.Y, W: stage.W, H: wh}, iw, ih, 0.2)
	// The scroller's box as the window shows it: the clip the panel paints
	// in, when nothing else clips the page.
	shown := intersectRect(stage, ui.Rect{W: ww, H: wh})
	return func(p *ui.Painter) (ui.Rect, bool) {
		at := dst
		if v := p.Visible(); v.W > 0 && v.H > 0 && shown.W > 0 && shown.H > 0 {
			at.X += v.X - shown.X
			at.Y += v.Y - shown.Y
		}
		return at, true
	}
}

// intersectRect returns the part of a inside b, empty when they don't meet.
func intersectRect(a, b ui.Rect) ui.Rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return ui.Rect{}
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
