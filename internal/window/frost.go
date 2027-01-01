package window

import (
	"bytes"
	"context"
	"errors"
	"image"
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
// stage gives the box of the page's scroll container, which the hero layer
// is aligned to; it is read as the panel paints (aria.fm-gt8g).
// pad is the panel's own padding (the className's p-2 and the like).
func (s *Shell) frostPanel(key, heroURL string, stage func() ui.Rect, pad float32, fn func()) {
	c := ui.Current()
	k := &s.k
	panel := ui.Column().Key("frost-"+key).Style(style.Overflow(style.Clip), style.Radius(rounded), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return theme.WithAlpha(k.Border, 0.5) })),
		style.Background(s.color(s.panelFill)), s.lightShadow(panelShadow))
	// The scroller's box, not the panel's: the frost is the hero layer
	// seen through the panel, so it stays where the scroller is while the
	// panel scrolls across it, as FrostPanel's translate(-left, scrollTop -
	// top) keeps it. The scroller's box doesn't move as its content
	// scrolls; the panel's moves on every frame of a scroll, and placing
	// the frost from it drew it a frame behind — the flicker on scroll.
	s.art.onScreen("frost:" + heroURL)
	bmp := bind(s, func() *ui.Bitmap { return s.frostOf(heroURL) })
	size := c.Size()
	// FrostPanel fades its copy in over 300ms once it has loaded. The fade
	// follows the bitmap alone: a frost already in hand, as on a page
	// visited before, starts whole rather than fading in again behind a
	// first paint that has no scroller box to place it by (aria.fm-9qcw).
	fade := imgFade(func() bool { return bmp() != nil })
	ui.Effect(func() {
		bmp()
		fade.Get()
		size.Get()
		panel.Repaint()
	})
	// A drawing is replayed where a pose moves it, so while the panel is
	// posed (from its mount, as its section enters) it is painted again
	// on each frame, until it rests where its layout put it (aria.fm-gt8g).
	frames := 0
	ui.OnFrame(func(ui.Frame) bool {
		frames++
		laid := panel.LayoutBounds()
		panel.Repaint()
		return frames < 120 && (laid.W == 0 || panel.Bounds() != laid)
	})
	// Painted as the panel's background, under its rows, as the TSX's
	// <img> sits under the relative content div: an element for it would
	// paint over the rows and take their clicks and hover, since MyGo
	// stacks absolute children above the flow.
	panel.Draw(func(p *ui.Painter, r ui.Rect) {
		b := ui.Untrack(bmp)
		if b == nil {
			return
		}
		sz := size.Peek()
		at, ok := frostIn(p, b, stage(), sz.Width, sz.Height, r, panel)
		if !ok {
			return
		}
		tint := style.RGBA(255, 255, 255, s.frostShare()*fade.Peek())
		p.Clip(r, rounded, func() {
			p.ImageRegion(b, ui.Rect{}, at, ui.ImageOptions{Tint: tint})
		})
	})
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
		bmp, glass, none := a.renderFrost(url)
		switch {
		case bmp != nil:
			return func() {
				a.glass[key] = glass
				a.keep(key, bmp, false)
			}, true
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

// renderFrost loads the blurred rendition of the hero at url. none says
// there isn't one to be had, which is an answer; a nil bitmap without it
// is a load that failed and is worth asking for again.
func (a *artwork) renderFrost(url string) (bmp, glass *ui.Bitmap, none bool) {
	if a.images != nil {
		// The proxy's ?frost=1, cached beside the cover. An unproxied URL
		// has no rendition, as the 0.8.x proxy's 404: the panel goes
		// without.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		frosted, err := a.images.FrostImage(ctx, url)
		if err != nil {
			return nil, nil, errors.Is(err, imgproxy.ErrNotProxied)
		}
		bmp, glass = decodeFrost(frosted)
		return bmp, glass, false
	}
	resp, err := a.client.Get(url)
	if err != nil {
		return nil, nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, nil, false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, nil, false
	}
	frosted, err := imgproxy.FrostRendition(data)
	if err != nil {
		return nil, nil, false
	}
	bmp, glass = decodeFrost(frosted)
	return bmp, glass, false
}

// decodeFrost is a frost rendition's bitmap and its glass, or neither.
func decodeFrost(data []byte) (bmp, glass *ui.Bitmap) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil
	}
	return ui.NewBitmap(img), frostGlass(img)
}

// frostIn is where the frost of bmp goes in the panel's paint, r being
// the panel's box as the painter has it: placed by the scroller's box in
// the window and carried into the painter's DIPs by the panel's own box,
// so it holds under whatever the painter's DIPs are — a layer of an
// ancestor's fade (where the window's DIPs are not the painter's, and the
// frost was drawn off the panel until the fade ended) or a pose sliding
// the panel in, against which it stays still (aria.fm-gt8g). Reading the
// visible part has the panel painted anew as it moves, not replayed.
func frostIn(p *ui.Painter, bmp *ui.Bitmap, stage ui.Rect, ww, wh float32, r ui.Rect, panel ui.Element) (ui.Rect, bool) {
	if v := p.Visible(); v.W <= 0 || v.H <= 0 {
		return ui.Rect{}, false
	}
	if stage.W <= 0 || stage.H <= 0 {
		return frostPlacer(bmp, stage, ww, wh)(p)
	}
	iw, ih := bmp.Size()
	at := coverAnchored(ui.Rect{X: stage.X, Y: stage.Y, W: stage.W, H: wh}, iw, ih, 0.2)
	laid, shown := panel.LayoutBounds(), panel.Bounds()
	at.X += r.X - laid.X - (shown.X - laid.X)
	at.Y += r.Y - laid.Y - (shown.Y - laid.Y)
	return at, true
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
// paints of a panel on its way out, as a page leaving on Back, where v0.11
// ended the app for a read of its Element (aria.fm-3jw4).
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
