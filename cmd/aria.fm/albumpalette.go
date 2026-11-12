package main

import (
	"bytes"
	"image"

	"github.com/egoist/mygo/ui"
)

// palette returns the backdrop palette of the cover at url (lib/palette.ts's
// useAlbumPalette), or nil while it is extracted or when the cover yields
// none: the backdrop then holds its current colors rather than flashing.
// Each cover is sampled once per session; calling it again only reads.
func (a *artwork) palette(url string) *palette {
	if url == "" {
		return nil
	}
	if p, ok := a.palettes[url]; ok {
		return p
	}
	a.palettes[url] = nil
	if img, ok := a.sources[url]; ok {
		if p, ok := albumPalette(img); ok {
			a.palettes[url] = &p
		}
		return a.palettes[url]
	}
	go func() {
		a.slots <- struct{}{}
		var pal *palette
		if data := a.bytes(url); data != nil {
			if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
				if p, ok := albumPalette(img); ok {
					pal = &p
				}
			}
		}
		<-a.slots
		if pal != nil {
			a.update(func() { a.palettes[url] = pal })
		}
	}()
	return nil
}

// putImage holds a cover the fixture drew, as put does, and the image its
// palette is taken from.
func (a *artwork) putImage(url string, img image.Image) {
	a.put(url, ui.NewBitmap(img))
	a.sources[url] = img
}

// floor is the hero's palette floor for url (paletteGradient), made once
// per cover and again if the cache let it go; nil without a palette.
func (a *artwork) floor(url string, p *palette) *ui.Bitmap {
	if p == nil {
		return nil
	}
	key := "floor:" + url
	if bmp, ok := a.m[key]; ok {
		a.used(key)
		return bmp
	}
	bmp := paletteGradient(*p)
	a.keep(key, bmp, false)
	return bmp
}
