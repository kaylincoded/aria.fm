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
// A cover that fails to load is tried again (artretry.go).
func (a *artwork) palette(url string) *palette {
	if url == "" {
		return nil
	}
	if p, ok := a.palettes[url]; ok {
		if p == nil {
			a.asking("palette:" + url)
		}
		return p
	}
	a.palettes[url] = nil
	if img, ok := a.sources[url]; ok {
		if p, ok := albumPalette(img); ok {
			a.palettes[url] = &p
		}
		return a.palettes[url]
	}
	// A cover that can't be loaded is asked for again, as lib/palette.ts
	// caches no failed extraction; one that loads and yields no palette is
	// an answer, and is not.
	a.start("palette:"+url, func() (func(), bool) {
		data := a.bytes(url)
		if data == nil {
			return nil, false
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, false
		}
		p, ok := albumPalette(img)
		if !ok {
			return nil, true
		}
		return func() { a.palettes[url] = &p }, true
	})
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
