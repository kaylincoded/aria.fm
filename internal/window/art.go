package window

import (
	"context"
	"image"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// artCacheLimit is the most decoded artwork the cache keeps, whatever the
// window shows: about thirty covers of 640×640 with their smaller levels.
// What the frame in front draws is never dropped to meet it, so it bounds
// what is kept of the covers that have left the window, not what a window
// can show (aria.fm-i24e.19.8).
//
// It was 32 MiB, a first guess, and then 64, measured when every cover was
// kept whole: one screen of Library > Albums at 1600 wide held 52 MiB, the
// palette's search results 42 and an artist page 31, and under what one
// screen holds the limit kept nothing that had left the window
// (aria.fm-i24e.24).
//
// A cover is now kept at the size it is drawn (artsize.go), so what a screen
// holds follows the window's pixels: the same three surfaces at 1600 wide
// are 7.0, 0.4 and 19.5 MiB on a display of one pixel a DIP, 28.1, 0.4 and
// 30.8 on one of two, and a window wide enough or a display dense enough
// that every cover is drawn at its full size is back at the 52. No one
// number is a screen and some room for all of those: 64 would keep nine
// screens of the first, and anything under 54 none of the last. So the room
// follows what the window has drawn: twice the most a frame has held, a
// screen and as much again for what has left it, no less than artCacheFloor
// and no more than this, which still holds a screen of whole covers with
// something over (room, aria.fm-i24e.32).
const artCacheLimit = 64 << 20

// artCacheFloor is the least the cache keeps room for: a window whose frames
// hold little, a bar's cover and a page of rows, still warms a hero for every
// link the pointer crosses, 2.2 MiB each, and seven of those stay.
const artCacheFloor = 16 << 20

// artwork holds covers by URL, decoded once each. Its map belongs to the main
// thread; downloads run beside it, a few at a time.
//
// It is a cache with a limit: every cover ever shown used to stay decoded
// for the session, about 1.6 MiB of heap for each 640px one, and the grids,
// the palette and a hover all ask for that one, as the 0.8.x app's <img>s
// did — where the browser, not the page, owned the decoded pixels and let
// them go. Past limit, the bitmaps used longest ago are dropped, and asked
// for again they load again, from the image cache on disk.
type artwork struct {
	update func(func())
	client *http.Client
	slots  chan struct{}
	m      map[string]*ui.Bitmap // nil while loading or after a failure
	// held is what each bitmap in m costs and when it was last used; size
	// is their sum and limit what it is kept under. tick orders the uses.
	// frame is the view being built, which the shell sets: a bitmap used
	// in this frame or the last one is on screen and stays, whatever the
	// limit, or a window showing more than the limit would drop and load
	// its covers in turn for ever. Zero, with no window, nothing is.
	// shown is what the bitmaps this frame has used cost so far, and peak
	// the most a frame of this window has used, which room goes by.
	held  map[string]*artHeld
	size  int64
	limit int64
	tick  uint64
	frame uint64
	shown int64
	peak  int64
	// hold, while a list builds rows it may not show, makes get hand back
	// what is decoded and start nothing (cardGrid).
	hold bool
	// scale is how many of the window's pixels a DIP is, which the painter
	// tells (watch); 0 before the first frame is painted. growing are the
	// covers being decoded again for a larger box than the one in hand
	// serves, each with the size asked; waited the covers asked for by a box
	// with no size yet, in this frame and the last, and nudged the frame that
	// asked for another on their account (artsize.go).
	scale   float32
	growing map[string]int
	waited  [2]map[string]bool
	nudged  uint64
	// failed are the loads that didn't come back, each on FadeImg's
	// backoff, and asked the frame each key not yet in hand was last asked
	// for on, which tells whether what draws it is still mounted
	// (artretry.go); a failure nothing asks for is forgotten (forget).
	// after is the timer the backoff waits on.
	failed map[string]*artFail
	asked  map[string]uint64
	// noFrost are the heroes that have no frost to be had, as an unproxied
	// URL: told apart from one being made, which the artist page waits for
	// (frostComing).
	noFrost map[string]bool
	after   func(d time.Duration, fn func())
	// images is imgproxy's disk cache, lib/imageCache's /img route; nil
	// (the fixture) loads every URL directly.
	images imageSource
	// palettes are the covers' backdrop palettes by URL (albumpalette.go),
	// kept under paletteLimit as the bitmaps are under limit; sources are
	// the fixture's covers as images, which it has no bytes for.
	palettes     map[string]paletteHeld
	paletteLimit int
	sources      map[string]image.Image
	// log counts what the limit costs, for ARIA_ART_LOG (artlog.go).
	log artLog
}

// imageSource is *imgproxy.Service.
type imageSource interface {
	Image(ctx context.Context, raw string) ([]byte, error)
	FrostImage(ctx context.Context, raw string) ([]byte, error)
}

func newArtwork(update func(func())) *artwork {
	return &artwork{
		update:       update,
		client:       &http.Client{Timeout: 15 * time.Second},
		slots:        make(chan struct{}, 6),
		m:            map[string]*ui.Bitmap{},
		held:         map[string]*artHeld{},
		limit:        artCacheLimit,
		growing:      map[string]int{},
		waited:       [2]map[string]bool{{}, {}},
		failed:       map[string]*artFail{},
		asked:        map[string]uint64{},
		noFrost:      map[string]bool{},
		after:        artAfter,
		palettes:     map[string]paletteHeld{},
		paletteLimit: paletteLimit,
		sources:      map[string]image.Image{},
		log:          newArtLog(),
	}
}

// artHeld is one decoded bitmap's place in the cache.
type artHeld struct {
	cost        int64
	tick, frame uint64
	// pinned bitmaps were put, not fetched: there is nowhere to load them
	// from again, so they stay.
	pinned bool
	// px is the short side a cover was scaled to for the box that asked,
	// 0 for a picture kept as it decodes (artsize.go).
	px int
}

// put holds a bitmap under url, as the fixture's covers are.
func (a *artwork) put(url string, bmp *ui.Bitmap) { a.keep(url, bmp, true) }

// keep holds a decoded bitmap under key and drops what the limit no longer
// has room for.
func (a *artwork) keep(key string, bmp *ui.Bitmap, pinned bool) {
	if old := a.held[key]; old != nil {
		a.size -= old.cost
	}
	w, h := bmp.Size()
	// Four bytes a pixel, and a third again for the halved levels MyGo
	// makes of a bitmap it draws smaller than it is.
	cost := int64(w) * int64(h) * 4 * 4 / 3
	if pinned {
		cost = 0 // outside the limit, as it is outside its reach
	}
	a.tick++
	a.m[key], a.held[key] = bmp, &artHeld{cost: cost, tick: a.tick, frame: a.frame, pinned: pinned}
	a.size += cost
	a.trim()
}

// used notes that key's bitmap was asked for, which is what keeps it.
func (a *artwork) used(key string) {
	if h := a.held[key]; h != nil {
		if h.frame != a.frame {
			a.shown += h.cost
		}
		a.tick++
		h.tick, h.frame = a.tick, a.frame
	}
}

// room is what the cache is kept under: twice the most a frame of this
// window has drawn, within artCacheFloor and limit. With no window there is
// no frame to go by, and it is limit.
func (a *artwork) room() int64 {
	if a.frame == 0 {
		return a.limit
	}
	return min(a.limit, max(artCacheFloor, 2*a.peak))
}

// begin opens frame n, the shell's count of the views built: what the frame
// before last used and this one doesn't is no longer on screen, and goes if
// the cache is over its limit.
func (a *artwork) begin(n uint64) {
	a.report()
	a.frame = n
	a.peak, a.shown = max(a.peak, a.shown), 0
	a.trim()
	a.trimPalettes()
	a.forget()
	if len(a.waited[0])+len(a.waited[1]) > 0 {
		a.waited[0], a.waited[1] = a.waited[1], a.waited[0]
		clear(a.waited[0])
	}
}

// trim drops the bitmaps used longest ago until the cache is back under its
// limit, leaving the ones on screen.
func (a *artwork) trim() {
	room := a.room()
	if a.size <= room {
		return
	}
	var old []string
	for key, h := range a.held {
		if h.pinned || a.frame > 0 && h.frame+1 >= a.frame {
			continue
		}
		old = append(old, key)
	}
	sort.Slice(old, func(i, j int) bool { return a.held[old[i]].tick < a.held[old[j]].tick })
	for _, key := range old {
		if a.size <= room {
			return
		}
		a.size -= a.held[key].cost
		delete(a.held, key)
		delete(a.m, key)
		if _, ok := a.growing[key]; ok {
			delete(a.growing, key)
			delete(a.asked, "grow:"+key)
			delete(a.failed, "grow:"+key)
		}
		a.log.drop(key)
	}
}

// get returns the cover at url as large as it is, or nil while it downloads
// or when it can't: the hero's photo, and what a hover warms for one. A box
// smaller than the picture asks with sized (artsize.go).
func (a *artwork) get(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	return a.ask(url, 0)
}

// fetch loads the cover at url and decodes it scaled to px, 0 or a picture
// no larger for whole, and reports which it came to.
func (a *artwork) fetch(url string, px int) (*ui.Bitmap, int) {
	data := a.bytes(url)
	if data == nil {
		return nil, 0
	}
	if px > 0 {
		if bmp, ok := scaled(data, px); ok {
			return bmp, px
		}
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, 0
	}
	return bmp, 0
}

// bytes loads the cover at url through the image cache. Anything the cache
// won't or can't serve loads directly, as the 0.8.x app's image proxy
// answered it with a 302 to the CDN, so the cache never makes a cover fail
// that would have loaded.
func (a *artwork) bytes(url string) []byte {
	if a.images != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		data, err := a.images.Image(ctx, url)
		cancel()
		if err == nil {
			return data
		}
	}
	resp, err := a.client.Get(url)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil
	}
	return data
}
