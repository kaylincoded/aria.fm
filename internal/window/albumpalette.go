package window

import (
	"bytes"
	"image"
	"sort"

	"github.com/egoist/mygo/ui"
)

// paletteLimit is how many covers' palettes are kept. A hero draws one, two
// while it cross-fades, and the rest are what the pointer warmed on its way
// (warmHero): every one used to stay for the session, with its URL and its
// place in the retry books. A palette is three colors, so the limit is a
// count and a generous one; what it costs to lose one is the cover fetched
// from the image cache and sampled again (aria.fm-i24e.24).
const paletteLimit = 256

// paletteHeld is one cover's palette in the cache: p is nil while it
// resolves or when the cover yields none, and tick is when it was last
// asked for, as a bitmap's is (artHeld).
type paletteHeld struct {
	p    *palette
	tick uint64
	// shades is how dark the cover is where a hero's text lies
	// (coverShades), all black until the cover has been read.
	shades [shadeCells]float32
}

// palette returns the backdrop palette of the cover at url (lib/palette.ts's
// useAlbumPalette), or nil while it is extracted or when the cover yields
// none: the backdrop then holds its current colors rather than flashing.
// Each cover is sampled once while its palette is kept; calling it again
// only reads. A cover that fails to load is tried again (artretry.go).
func (a *artwork) palette(url string) *palette {
	if url == "" {
		return nil
	}
	if h, ok := a.palettes[url]; ok {
		if h.p == nil {
			a.asking("palette:" + url)
		}
		a.tick++
		h.tick = a.tick
		a.palettes[url] = h
		return h.p
	}
	a.holdPalette(url, nil)
	if img, ok := a.sources[url]; ok {
		defer a.holdShades(url, coverShades(img))
		p, ok := albumPalette(img)
		if ok {
			a.holdPalette(url, &p)
			return &p
		}
		return nil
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
		shades := coverShades(img)
		return func() {
			if ok {
				a.holdPalette(url, &p)
			}
			a.holdShades(url, shades)
		}, true
	})
	return nil
}

// holdPalette keeps p as url's palette, used now, and drops what the limit
// no longer has room for.
func (a *artwork) holdPalette(url string, p *palette) {
	a.tick++
	a.palettes[url] = paletteHeld{p: p, tick: a.tick}
	a.trimPalettes()
}

// holdShades keeps how dark the cover at url is beside its palette, or
// beside its having none.
func (a *artwork) holdShades(url string, shades [shadeCells]float32) {
	if h, ok := a.palettes[url]; ok {
		h.shades = shades
		a.palettes[url] = h
	}
}

// shade is how dark the cover at url is under text that runs hold of the way
// across it, 0 black to 1 white, and black until the cover has been read. It
// only reads: asking for the palette is what loads it.
func (a *artwork) shade(url string, hold float32) float32 {
	at := int(hold*shadeCells+0.5) - 1
	return a.palettes[url].shades[min(max(at, 0), shadeCells-1)]
}

// trimPalettes drops the palettes asked for longest ago until no more than
// the limit are kept, leaving the ones of covers on screen, as trim leaves
// their bitmaps: a cover a mounted element draws (take), the hero's among
// them, keeps its palette. v0.11 told those by the frame they were last
// asked on, which MyGo 1.0 no longer counts (aria.fm-gt8g). A dropped one
// takes its place in the retry books with it, and is extracted again when
// it is next asked for.
func (a *artwork) trimPalettes() {
	if len(a.palettes) <= a.paletteLimit {
		return
	}
	var old []string
	for url := range a.palettes {
		if a.refs[url] > 0 {
			continue
		}
		old = append(old, url)
	}
	sort.Slice(old, func(i, j int) bool { return a.palettes[old[i]].tick < a.palettes[old[j]].tick })
	for _, url := range old {
		if len(a.palettes) <= a.paletteLimit {
			return
		}
		delete(a.palettes, url)
		delete(a.asked, "palette:"+url)
		delete(a.failed, "palette:"+url)
	}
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
