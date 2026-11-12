package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// The artwork cache has a limit (aria.fm-i24e.19.8). Every cover ever shown
// used to stay decoded for the session: 300 covers of 640×640 held 469 MiB
// of heap, scrolling a 120-album tab left 235 MiB, hovering 60 titles 92.

// coverSource is the image cache as artwork sees it: a square PNG of px a
// side for every URL, counted per URL, or a failure while down is set.
type coverSource struct {
	px   int
	down atomic.Bool
	once sync.Once
	data []byte
	mu   sync.Mutex
	n    map[string]int
}

func (c *coverSource) bytes() []byte {
	c.once.Do(func() {
		img := image.NewRGBA(image.Rect(0, 0, c.px, c.px))
		for i := range img.Pix {
			img.Pix[i] = uint8(i * 7)
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		c.data = buf.Bytes()
	})
	return c.data
}

func (c *coverSource) Image(_ context.Context, raw string) ([]byte, error) {
	c.mu.Lock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[raw]++
	c.mu.Unlock()
	if c.down.Load() {
		return nil, errors.New("image cache: unreachable")
	}
	return c.bytes(), nil
}

func (c *coverSource) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	return c.Image(ctx, raw)
}

// fetches is how often url was asked for.
func (c *coverSource) fetches(url string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n[url]
}

// offline fails the direct load artwork falls back to, at once.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in tests")
}

// serveCovers puts a coverSource behind a's fetches.
func serveCovers(a *artwork, px int) *coverSource {
	src := &coverSource{px: px}
	a.images = src
	a.client = &http.Client{Transport: offline{}}
	return src
}

// coverCost is what the cache counts a px-square cover as.
func coverCost(px int) int64 { return int64(px) * int64(px) * 4 * 4 / 3 }

// decoded counts the bitmaps held whose key starts with prefix.
func decoded(a *artwork, prefix string) int {
	n := 0
	for key, bmp := range a.m {
		if bmp != nil && strings.HasPrefix(key, prefix) {
			n++
		}
	}
	return n
}

func heapMiB() float64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

// A library of 300 covers gone through once: the cache stays under its
// limit, where it held all 300 (469 MiB).
func TestArtCacheStaysUnderItsLimit(t *testing.T) {
	updates := make(chan func(), 1024)
	a := newArtwork(func(fn func()) { updates <- fn })
	serveCovers(a, 640)
	before := heapMiB()
	const n = 300
	for i := range n {
		a.get(fmt.Sprintf("cover://%04d", i))
	}
	deadline := time.After(120 * time.Second)
	for got := 0; got < n; got++ {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatalf("only %d of %d covers decoded", got, n)
		}
	}
	if a.size > a.limit {
		t.Errorf("the cache counts %d MiB, over its limit of %d", a.size>>20, a.limit>>20)
	}
	want := int(artCacheLimit / coverCost(640))
	if got := decoded(a, "cover://"); got != want {
		t.Errorf("%d covers stay decoded, want the %d the limit has room for", got, want)
	}
	if len(a.m) != len(a.held) {
		t.Errorf("%d URLs mapped for %d bitmaps held: dropped covers left their keys behind", len(a.m), len(a.held))
	}
	if grew := heapMiB() - before; grew > 64 {
		t.Errorf("%.0f MiB of heap for %d covers", grew, n)
	}
	// A dropped cover loads again when it is asked for.
	gone := ""
	for i := range n {
		if url := fmt.Sprintf("cover://%04d", i); a.m[url] == nil {
			gone = url
			break
		}
	}
	a.get(gone)
	await(t, updates, func() bool { return a.m[gone] != nil })
}

// Least recently used goes first; a cover put by hand has nowhere to load
// from again, and stays.
func TestArtCacheDropsTheLeastRecentlyUsed(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	serveCovers(a, 64)
	a.limit = 3 * coverCost(64)
	a.put("pinned", ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64))))
	load := func(url string) {
		t.Helper()
		a.get(url)
		await(t, updates, func() bool { return a.m[url] != nil })
	}
	load("a")
	load("b")
	load("c")
	a.get("a") // used again: b is now the oldest
	load("d")
	if _, held := a.m["b"]; held {
		t.Error("the least recently used cover wasn't the one dropped")
	}
	for _, url := range []string{"a", "c", "d", "pinned"} {
		if a.m[url] == nil {
			t.Errorf("%q was dropped", url)
		}
	}
	// The frost and the palette floor are in the same cache.
	a.frost("a")
	await(t, updates, func() bool { return a.m["frost:a"] != nil })
	if a.size > a.limit {
		t.Errorf("the cache counts %d bytes, over its limit of %d", a.size, a.limit)
	}
}

// coverAlbums are n albums whose images are theirs alone, at the three
// sizes the catalog sends.
func coverAlbums(n int) []types.Album {
	out := make([]types.Album, n)
	for i := range out {
		id := fmt.Sprintf("grid-%03d", i)
		out[i] = types.Album{ID: id, URI: "uri:" + id, Name: "Grid " + id, Images: []types.Image{
			{URL: "cover://640/" + id, Width: 640, Height: 640},
			{URL: "cover://300/" + id, Width: 300, Height: 300},
			{URL: "cover://64/" + id, Width: 64, Height: 64},
		}}
	}
	return out
}

// onScreen is what the cache counts for the bitmaps the last frames used.
func onScreen(a *artwork) (cost int64, n int) {
	for _, h := range a.held {
		if !h.pinned && h.frame+1 >= a.frame {
			cost += h.cost
			n++
		}
	}
	return cost, n
}

// coversIn settles the window until no cover is still on its way. settle alone
// calls the window quiet once 60ms pass with nothing landing, and a 640px
// cover takes longer than that to decode under the race detector
// (aria.fm-i24e.26).
func coversIn(t *testing.T, tt *ui.Tester, a *artwork) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; {
		settle(tt)
		loading := 0
		for _, bmp := range a.m {
			if bmp == nil {
				loading++
			}
		}
		if loading == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d covers were still loading after a minute", loading)
		}
	}
}

// A grid that shows more than the limit holds: every cover on screen stays
// decoded and is fetched once, however long the window is left, and what
// scrolls away is dropped. EntityCards.tsx asks for the large image
// (artUrl(album.artwork, "large")), so the card does too: the fix is the
// limit, not a smaller picture.
func TestArtCacheKeepsWhatIsOnScreenAndDropsTheRest(t *testing.T) {
	const n = 120
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) { b.albums = coverAlbums(n) })
	src := serveCovers(s.art, 640)
	s.art.limit = 4 * coverCost(640) // a row's worth: less than the window shows
	before := heapMiB()
	s.selectTab("albums")
	coversIn(t, tt, s.art)
	shown, cards := onScreen(s.art)
	if cards < 8 || shown <= s.art.limit {
		t.Fatalf("the grid shows %d covers (%d MiB): not more than the limit, so nothing is tested", cards, shown>>20)
	}
	alive(tt, time.Second)
	frames(tt, 20)
	src.mu.Lock()
	for url, fetched := range src.n {
		if fetched != 1 {
			t.Errorf("%s was fetched %d times with the grid left alone", url, fetched)
		}
		if !strings.HasPrefix(url, "cover://640/") {
			t.Errorf("a card asked for %s, not the large image", url)
		}
	}
	src.mu.Unlock()
	if got := decoded(s.art, "cover://640/"); got != cards {
		t.Errorf("%d covers decoded with %d on screen: the limit took covers the window shows", got, cards)
	}

	// To the end of the grid: all of it fetched, little of it kept.
	for range 60 {
		tt.Scroll(640, 500, 0, 600)
		alive(tt, 30*time.Millisecond)
	}
	coversIn(t, tt, s.art)
	if got := len(src.n); got != n {
		t.Fatalf("scrolling to the end fetched %d of %d covers", got, n)
	}
	shot(t, tt, "artcache-grid-at-the-end")
	shown, cards = onScreen(s.art)
	if s.art.size > max(s.art.limit, shown) {
		t.Errorf("after the scroll the cache counts %d MiB: %d on screen, limit %d", s.art.size>>20, shown>>20, s.art.limit>>20)
	}
	if got := decoded(s.art, "cover://640/"); got != cards {
		t.Errorf("%d covers still decoded after the scroll, with %d on screen", got, cards)
	}
	if grew := heapMiB() - before; grew > 64 {
		t.Errorf("scrolling %d saved albums left %.0f MiB on the heap", n, grew)
	}
	// Back at the top the first covers load again and show.
	first := "cover://640/grid-000"
	if s.art.m[first] != nil {
		t.Fatal("the first cover is still decoded at the end of the grid")
	}
	s.tabList("albums").ScrollTo(0, ui.Start)
	coversIn(t, tt, s.art)
	shot(t, tt, "artcache-grid-back-at-the-top")
	if s.art.m[first] == nil || src.fetches(first) != 2 {
		t.Errorf("back at the top the first cover is decoded=%v after %d fetches, want it shown after 2", s.art.m[first] != nil, src.fetches(first))
	}
}

// Hover warming fetches the largest cover of every link the pointer
// crosses, as prefetchAlbumCovers does: 60 of them are held to the limit.
func TestArtCacheHoldsHoverWarmsToTheLimit(t *testing.T) {
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.album = func(id string) (*types.Album, error) {
			return &types.Album{ID: id, URI: "uri:" + id, Name: id, Images: []types.Image{
				{URL: "cover://640/" + id, Width: 640, Height: 640}, {URL: "cover://64/" + id, Width: 64, Height: 64},
			}}, nil
		}
	})
	serveCovers(s.art, 640)
	before := heapMiB()
	const n = 60
	for i := range n {
		id := fmt.Sprintf("hover-%d", i)
		s.warmAlbum(id) // the hovered frame
		settle(tt)
		s.warmAlbum(id) // the frame after the album landed
		settle(tt)
	}
	if got := len(s.cache); got < n {
		t.Fatalf("%d albums warmed", got)
	}
	if s.art.size > s.art.limit {
		t.Errorf("the cache counts %d MiB after %d hovers, over its limit of %d", s.art.size>>20, n, s.art.limit>>20)
	}
	if per := (heapMiB() - before) * 1024 / n; per > 512 {
		t.Errorf("each hovered album leaves %.0f KB on the heap", per)
	}
}

// gridOverscan is MyGo's listOverscan: the rows a List builds beyond each
// edge of its view.
const gridOverscan = 2

// gridCovers is how many covers were fetched, how many the rows up to the last
// one the albums grid shows hold, and how many with the overscan after it.
func gridCovers(t *testing.T, s *shell, src *coverSource, n int) (fetched, shown, built int) {
	t.Helper()
	first, last := s.tabList("albums").Visible()
	if last < first {
		t.Fatal("the grid shows no row")
	}
	cols := gridColumns(1280)
	src.mu.Lock()
	defer src.mu.Unlock()
	return len(src.n), min(n, (last+1)*cols), min(n, (last+1+gridOverscan)*cols)
}

// A Library grid asks for the covers of the rows it shows and of the list's
// overscan. It asked for those of every row the list built on its first
// frame, when no row had been measured and the list took each for 32 high:
// 100 covers of a 120-album library at 1280×800, where three rows show
// (aria.fm-i24e.24).
func TestGridAsksOnlyForTheCoversOfTheRowsItShows(t *testing.T) {
	const n = 120
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) { b.albums = coverAlbums(n) })
	src := serveCovers(s.art, 64)
	s.selectTab("albums")
	coversIn(t, tt, s.art)
	fetched, shown, built := gridCovers(t, s, src, n)
	if fetched < shown || fetched > built {
		t.Errorf("opening the tab fetched %d covers: it shows %d and builds %d with the overscan", fetched, shown, built)
	}
	for i := range shown {
		if url := fmt.Sprintf("cover://640/grid-%03d", i); s.art.m[url] == nil {
			t.Fatalf("%s is on screen and not decoded", url)
		}
	}

	// A notch of the wheel: the rows that came into the overscan, no more.
	tt.Scroll(640, 500, 0, 300)
	coversIn(t, tt, s.art)
	before := built
	fetched, shown, built = gridCovers(t, s, src, n)
	if built <= before {
		t.Fatalf("the scroll brought no row in (%d covers built before, %d after)", before, built)
	}
	if fetched < shown || fetched > built {
		t.Errorf("after a scroll %d covers were fetched: the rows so far hold %d, %d with the overscan", fetched, shown, built)
	}
}

// The same for a tab opened before its albums landed: the list has been laid
// out, with no rows, and has still measured none when they arrive.
func TestGridOpenedBeforeItsAlbumsLandAsksOnlyForItsRows(t *testing.T) {
	const n = 120
	s, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.albums = coverAlbums(n)
		b.down["GetSavedAlbumsAll"] = true
	})
	src := serveCovers(s.art, 64)
	s.selectTab("albums")
	settle(tt)
	if all, loaded := s.savedAlbums(); loaded || len(all) > 0 {
		t.Fatal("the albums loaded with their call down")
	}
	b.fail(false, "GetSavedAlbumsAll")
	s.selectTab("songs")
	settle(tt)
	s.selectTab("albums") // a new mount asks again
	coversIn(t, tt, s.art)
	fetched, shown, built := gridCovers(t, s, src, n)
	if fetched < shown || fetched > built {
		t.Errorf("the albums landing fetched %d covers: the grid shows %d and builds %d with the overscan", fetched, shown, built)
	}
}
