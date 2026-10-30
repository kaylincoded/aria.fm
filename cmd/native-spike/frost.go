package main

import (
	"io"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/imgproxy"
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
// scroller the page's scroll container, which the hero layer is aligned to.
// pad is the panel's own padding (the className's p-2 and the like).
func (s *shell) frostPanel(c *ui.Context, key, heroURL string, scroller ui.Element, pad float32, fn func()) {
	k := &s.k
	panel := ui.Column(c.Key("frost-" + key)).Clip().Radius(rounded).
		BorderWidth(1).BorderColor(withAlpha(k.border, 0.5)).Background(withAlpha(k.card, 0.4))
	box := panel.Bounds()
	stage := scroller.Bounds()
	bmp := s.art.frost(heroURL)
	_, wh := c.Size()
	panel.Children(func() {
		if bmp != nil && stage.W > 0 {
			// The hero layer's media box: as wide as the scroller, 100vh
			// tall, top-anchored, cropped the same way (object-position
			// center 20%), placed at the scroller's corner in the panel's
			// own coordinates.
			ui.Box(c.Key("frost")).Absolute().Left(stage.X-box.X).Top(stage.Y-box.Y).
				Size(stage.W, wh).Clip().Opacity(frostOpacity).Children(func() {
				iw, ih := bmp.Size()
				scale := max(stage.W/float32(iw), wh/float32(ih))
				dw, dh := float32(iw)*scale, float32(ih)*scale
				ui.Image(c, bmp).Absolute().Left((stage.W-dw)/2).Top((wh-dh)*0.2).Size(dw, dh)
			})
		}
		ui.Column(c.Key("content")).Padding(pad).Children(fn)
	})
}

// frost returns the blurred rendition of the hero at url, or nil while it is
// made or when it can't be: the panel then draws without it, as the web one
// does for an unproxied URL.
func (a *artwork) frost(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	key := "frost:" + url
	if bmp, ok := a.m[key]; ok {
		return bmp
	}
	a.m[key] = nil
	go func() {
		a.slots <- struct{}{}
		bmp := a.fetchFrost(url)
		<-a.slots
		if bmp != nil {
			a.update(func() { a.m[key] = bmp })
		}
	}()
	return nil
}

func (a *artwork) fetchFrost(url string) *ui.Bitmap {
	resp, err := a.client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil
	}
	frosted, err := imgproxy.FrostRendition(data)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(frosted)
	if err != nil {
		return nil
	}
	return bmp
}
