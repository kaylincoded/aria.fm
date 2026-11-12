package main

import (
	"context"
	"image"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// artCacheLimit is how much decoded artwork the cache keeps: about thirty
// covers of 640×640 with their smaller levels. What the frame in front
// draws is never dropped to meet it, so it bounds what is kept of the
// covers that have left the window, not what a window can show
// (aria.fm-i24e.19.8).
//
// It was 32 MiB, a first guess. Measured at 1600 wide on an account's
// shapes (artroom_test.go), one screen of Library > Albums holds 52 MiB
// decoded, the palette's search results 42 and an artist page 31: every
// call site asks for the size its TSX does, the largest for a card and for
// the palette's 32px thumbnail, and a 640px cover is 2.2 MiB however small
// it is drawn. Under what one screen holds, the limit kept nothing that
// had left the window. 64 holds a screen of each with something over. What
// a real library's scrolling and its hovers want of it is still to be
// measured on one (aria.fm-i24e.24).
const artCacheLimit = 64 << 20

// artwork holds covers by URL, decoded once each. Its map belongs to the main
// thread; downloads run beside it, a few at a time.
//
// It is a cache with a limit: every cover ever shown used to stay decoded
// for the session, about 1.6 MiB of heap for each 640px one, and the grids,
// the palette and a hover all ask for that one, as the frontend's <img>s
// do — where the browser, not the page, owns the decoded pixels and lets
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
	held  map[string]*artHeld
	size  int64
	limit int64
	tick  uint64
	frame uint64
	// hold, while a list builds rows it may not show, makes get hand back
	// what is decoded and start nothing (cardGrid).
	hold bool
	// failed are the loads that didn't come back, each on FadeImg's
	// backoff, and asked the frame each key not yet in hand was last asked
	// for on, which tells whether what draws it is still mounted
	// (artretry.go). after is the timer the backoff waits on.
	failed map[string]*artFail
	asked  map[string]uint64
	after  func(d time.Duration, fn func())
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
		failed:       map[string]*artFail{},
		asked:        map[string]uint64{},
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
		a.tick++
		h.tick, h.frame = a.tick, a.frame
	}
}

// begin opens frame n, the shell's count of the views built: what the frame
// before last used and this one doesn't is no longer on screen, and goes if
// the cache is over its limit.
func (a *artwork) begin(n uint64) {
	a.report()
	a.frame = n
	a.trim()
	a.trimPalettes()
}

// trim drops the bitmaps used longest ago until the cache is back under its
// limit, leaving the ones on screen.
func (a *artwork) trim() {
	if a.size <= a.limit {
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
		if a.size <= a.limit {
			return
		}
		a.size -= a.held[key].cost
		delete(a.held, key)
		delete(a.m, key)
		a.log.drop(key)
	}
}

// get returns the cover at url, or nil while it downloads or when it can't.
func (a *artwork) get(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	if bmp, ok := a.m[url]; ok {
		if bmp == nil {
			a.asking(url)
		} else {
			a.used(url)
		}
		return bmp
	}
	if a.hold {
		return nil
	}
	a.m[url] = nil
	a.start(url, func() (func(), bool) {
		bmp := a.fetch(url)
		if bmp == nil {
			return nil, false
		}
		return func() { a.keep(url, bmp, false) }, true
	})
	return nil
}

// fetch loads and decodes the cover at url.
func (a *artwork) fetch(url string) *ui.Bitmap {
	data := a.bytes(url)
	if data == nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bmp
}

// bytes loads the cover at url through the image cache. Anything the cache
// won't or can't serve loads directly, as the proxy's 302 sends the browser
// to the CDN, so the cache never makes a cover fail that would have loaded.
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
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil
	}
	return data
}
