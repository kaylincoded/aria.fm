package window

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

// A cover is decoded to the size it is drawn at (aria.fm-i24e.32).
//
// Every call site asks for the URL its TSX does, the largest rendition for a
// card and for the palette's 32px thumbnail, and the cache held what that URL
// decodes to: a 640px cover is 2.2 MiB however small it is drawn, where a
// browser keeps the pixels it rasterizes. One screen of Library > Albums was
// 52 MiB. The URL asked for stays the TSX's, since the image cache on disk is
// keyed by it; what is kept in memory is the picture scaled to the box that
// draws it, in the window's pixels: a pixel of it for each of the screen's,
// so it is drawn as sharp as the whole picture was.
//
// One URL is one bitmap, and the larger size wins: a cover a card holds at
// 234 and a hero then asks for whole is decoded again whole, drawn small
// meanwhile, and the whole one serves the card from then on. Two entries
// would hold the small one twice over for as long as both showed, and every
// book the cache keeps (the retries, the palettes, the log) is by URL. A
// bitmap larger than its box is what MyGo's halved levels are for, as before
// this change. It is not scaled down again while it is kept: once the limit
// has taken it, it comes back at the size then drawn.
//
// A box that grows (the window widened, a zoom step, a display of another
// scale) decodes its cover again, to the next of artStep's sizes and not to
// the pixel, so a window being dragged wider decodes each cover once a step
// and not once a frame. Until that lands the smaller one is drawn, stretched:
// soft for the few milliseconds the decode takes, never missing. A box that
// shrinks keeps what it has.

// artFloor is the smallest side a cover is scaled to: the catalog's smallest
// rendition is that size and a few kilobytes, so nothing under it is worth a
// decode of its own.
const artFloor = 64

// artStep is the size a cover is decoded to when its box has outgrown the
// one in hand: the first of 64, 96, 128, 192, 256, 384… that covers px, so
// never more than half as large again as it is drawn.
func artStep(px int) int {
	for s := artFloor; ; s *= 2 {
		switch {
		case px <= s:
			return s
		case px <= s*3/2:
			return s * 3 / 2
		}
	}
}

// enough reports whether a bitmap scaled to have serves a box of want; 0 is
// the whole picture, either way.
func enough(have, want int) bool { return have == 0 || want != 0 && have >= want }

// sized returns the cover at url for a square box side DIPs a side, or nil
// while it loads or when it can't, as get does. side is the box's size in
// this frame's DIPs, 0 for a box not laid out yet: it is new this frame, has
// the size the next one, and its cover is asked for then.
func (a *artwork) sized(url string, side float32) *ui.Bitmap {
	if url == "" {
		return nil
	}
	if side > 0 && a.scale > 0 {
		// A hundredth of a pixel is the layout's arithmetic, not a pixel.
		return a.ask(url, max(artFloor, int(math.Ceil(float64(side*a.scale)-0.01))))
	}
	bmp, ok := a.m[url]
	switch {
	case bmp != nil:
		a.used(url)
	case ok:
		a.asking(url)
	case !a.hold:
		a.wait(url)
	}
	return bmp
}

// ask is get and sized: the cover at url scaled to px, 0 for whole. One in
// hand that is too small is drawn while a larger one is decoded.
func (a *artwork) ask(url string, px int) *ui.Bitmap {
	if bmp, ok := a.m[url]; ok {
		if bmp == nil {
			a.asking(url)
			return nil
		}
		a.used(url)
		if h := a.held[url]; h != nil && !h.pinned && !enough(h.px, px) && !a.hold {
			a.grow(url, px)
		}
		return bmp
	}
	if a.hold {
		return nil
	}
	a.m[url] = nil
	a.start(url, func() (func(), bool) {
		bmp, got := a.fetch(url, px)
		if bmp == nil {
			return nil, false
		}
		return func() { a.land(url, bmp, got) }, true
	})
	return nil
}

// land keeps a cover decoded to px.
func (a *artwork) land(url string, bmp *ui.Bitmap, px int) {
	a.keep(url, bmp, false)
	if h := a.held[url]; h != nil {
		h.px = px
	}
}

// grow decodes the cover at url again for a box of px, larger than the one in
// hand serves, to the step that covers it. It fails and is tried again as a
// first load is (artretry.go), under a key of its own, since the cover's own
// says it is in hand.
func (a *artwork) grow(url string, px int) {
	key := "grow:" + url
	if px > 0 {
		px = artStep(px)
	}
	if in, ok := a.growing[url]; ok && enough(in, px) {
		a.asking(key)
		return
	}
	a.growing[url] = px
	a.start(key, func() (func(), bool) {
		bmp, got := a.fetch(url, px)
		if bmp == nil {
			return nil, false
		}
		return func() {
			if a.growing[url] == px {
				delete(a.growing, url)
			}
			// Still the smaller one, or gone to the limit meanwhile: one a
			// later, larger load already replaced stays.
			if h := a.held[url]; h == nil || !enough(h.px, got) {
				a.land(url, bmp, got)
			}
		}, true
	})
}

// wait notes a cover whose box has no size yet, and asks for the frame that
// gives it one. Once: a box that never gets a size draws nothing, and must
// not keep the window building.
func (a *artwork) wait(url string) {
	if !a.waited[0][url] && !a.waited[1][url] && a.nudged != a.frame {
		a.nudged = a.frame
		a.update(func() {})
	}
	a.waited[0][url] = true
}

// watch has root's painter say how many of the window's pixels a DIP is, the
// display's scale times the zoom, which only a painter knows. A frame built
// for another scale (the first, a zoom step, a window moved to another
// display) is built again.
func (a *artwork) watch(root ui.Element) {
	root.Draw(func(p *ui.Painter, _ ui.Rect) {
		if sc := p.Scale(); sc != a.scale {
			a.scale = sc
			a.update(func() {})
		}
	})
}

// scaled decodes data to a bitmap whose short side is px, or reports false
// for a picture that is no larger, can't be read, or is a photo to be turned
// as its camera held it: those are decoded whole, by ui.DecodeBitmap.
func scaled(data []byte, px int) (*ui.Bitmap, bool) {
	img := scaledImage(data, px)
	if img == nil {
		return nil, false
	}
	return ui.NewBitmap(img), true
}

// scaledImage is scaled's picture, nil where it reports false.
//
// Catmull-Rom over every source pixel under each one made: a cover a third
// its size keeps its edges, and its fine patterns average out instead of
// beating against the new grid.
func scaledImage(data []byte, px int) *image.RGBA {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || min(cfg.Width, cfg.Height) <= px || jpegTurned(data) {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	short := float64(min(b.Dx(), b.Dy()))
	w := int(math.Round(float64(b.Dx()) * float64(px) / short))
	h := int(math.Round(float64(b.Dy()) * float64(px) / short))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// jpegTurned reports whether data is a JPEG whose EXIF orientation is other
// than upright, which ui.DecodeBitmap turns and image.Decode does not.
func jpegTurned(jpg []byte) bool {
	if len(jpg) < 4 || jpg[0] != 0xff || jpg[1] != 0xd8 {
		return false
	}
	for i := 2; i+4 <= len(jpg); {
		if jpg[i] != 0xff {
			return false
		}
		marker, size := jpg[i+1], int(binary.BigEndian.Uint16(jpg[i+2:]))
		if marker == 0xda || size < 2 || i+2+size > len(jpg) { // the image data starts
			return false
		}
		if seg := jpg[i+4 : i+2+size]; marker == 0xe1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffTurned(seg[6:])
		}
		i += 2 + size
	}
	return false
}

// tiffTurned reads the Orientation tag of the first IFD of TIFF data.
func tiffTurned(t []byte) bool {
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return false
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return false
	}
	n := int(bo.Uint16(t[ifd:]))
	for e := ifd + 2; e+12 <= len(t) && n > 0; e, n = e+12, n-1 {
		if bo.Uint16(t[e:]) == 0x0112 && bo.Uint16(t[e+2:]) == 3 { // Orientation, a SHORT
			o := bo.Uint16(t[e+8:])
			return o > 1 && o <= 8
		}
	}
	return false
}
