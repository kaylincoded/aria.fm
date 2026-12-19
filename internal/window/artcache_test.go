package window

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
	// On screen is what a mounted element holds a reference to (take),
	// where v0.11 went by the frame a bitmap was last used on (aria.fm-gt8g).
	for key, h := range a.held {
		if !h.pinned && a.refs[key] > 0 {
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
// (artUrl(album.artwork, "large")), so the card does too: the URL is the
// TSX's, and what is kept of it is the 171 pixels a card draws at this width
// (aria.fm-i24e.32), so the limit that is a row's worth is four of those.
func TestArtCacheKeepsWhatIsOnScreenAndDropsTheRest(t *testing.T) {
	const n = 120
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) { b.albums = coverAlbums(n) })
	src := serveCovers(s.art, 640)
	s.art.limit = 4 * coverCost(171) // a row's worth: less than the window shows
	before := heapMiB()
	onShell(s, tt, func() { s.selectTab("albums") })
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
		tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 600)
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
	s.tabList("albums").ScrollTo(0, 0)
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
	// The 512 KB a hover below is 60 hovers held to 32 MiB, the limit this
	// was written under; the default has since been measured and raised
	// (aria.fm-i24e.24).
	s.art.limit = 32 << 20
	before := heapMiB()
	const n = 60
	for i := range n {
		id := fmt.Sprintf("hover-%d", i)
		onShell(s, tt, func() { s.warmAlbum(id) }) // the hovered frame
		settle(tt)
		onShell(s, tt, func() { s.warmAlbum(id) }) // the frame after the album landed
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
func gridCovers(t *testing.T, s *Shell, src *coverSource, n int) (fetched, shown, built int) {
	t.Helper()
	first, last := visibleRows(s.tabList("albums"))
	if last < first {
		t.Fatal("the grid shows no row")
	}
	cols := s.pageColumns()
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
	onShell(s, tt, func() { s.selectTab("albums") })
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
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 300)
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
	onShell(s, tt, func() { s.selectTab("albums") })
	settle(tt)
	if all, loaded := s.savedAlbums(); loaded || len(all) > 0 {
		t.Fatal("the albums loaded with their call down")
	}
	b.fail(false, "GetSavedAlbumsAll")
	onShell(s, tt, func() { s.selectTab("songs") })
	settle(tt)
	onShell(s, tt, func() { s.selectTab("albums") }) // a new mount asks again
	coversIn(t, tt, s.art)
	fetched, shown, built := gridCovers(t, s, src, n)
	if fetched < shown || fetched > built {
		t.Errorf("the albums landing fetched %d covers: the grid shows %d and builds %d with the overscan", fetched, shown, built)
	}
}

// The palettes have a limit too (aria.fm-i24e.24): every cover a hero showed
// or a pointer crossed kept its three colors, its URL and its place in the
// retry books for the session. They are bounded as the bitmaps are: the ones
// used longest ago go, never one the frame in front draws, and one that went
// is extracted again when it is asked for.
func TestPalettesStayUnderTheirLimit(t *testing.T) {
	updates := make(chan func(), 4096)
	a := newArtwork(func(fn func()) { updates <- fn })
	src := serveCovers(a, 16)
	const n = 2000
	url := func(i int) string { return fmt.Sprintf("cover://%04d", i) }
	for i := range n {
		a.palette(url(i))
	}
	deadline := time.After(120 * time.Second)
	for got := 0; got < n; got++ {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatalf("only %d of %d palettes resolved", got, n)
		}
	}
	if got := len(a.palettes); got != paletteLimit {
		t.Errorf("%d palettes kept of %d covers walked, want the limit's %d", got, n, paletteLimit)
	}
	if len(a.asked) > paletteLimit || len(a.failed) > paletteLimit {
		t.Errorf("the retry books hold %d asked and %d failed keys for %d palettes", len(a.asked), len(a.failed), len(a.palettes))
	}
	// The ones kept have their colors.
	kept := ""
	for u, h := range a.palettes {
		if h.p == nil {
			t.Fatalf("%s is kept with no palette", u)
		}
		kept = u
	}
	// One kept is read, not fetched again; one dropped is extracted again.
	was := src.fetches(kept)
	if a.palette(kept) == nil || src.fetches(kept) != was {
		t.Errorf("a kept palette was fetched again (%d → %d fetches)", was, src.fetches(kept))
	}
	gone := ""
	for i := range n {
		if _, held := a.palettes[url(i)]; !held {
			gone = url(i)
			break
		}
	}
	if a.palette(gone) != nil {
		t.Fatalf("%s was dropped and still has a palette", gone)
	}
	await(t, updates, func() bool { return a.palettes[gone].p != nil })
	if got := len(a.palettes); got > paletteLimit {
		t.Errorf("%d palettes kept after one came back, over the limit of %d", got, paletteLimit)
	}
}

// Least recently used goes first, and what the frame in front uses stays
// whatever the limit.
func TestPalettesDropTheLeastRecentlyUsed(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	serveCovers(a, 16)
	a.paletteLimit = 3
	load := func(url string) {
		t.Helper()
		a.palette(url)
		await(t, updates, func() bool { return a.palettes[url].p != nil })
	}
	load("a")
	load("b")
	load("c")
	a.palette("a") // used again: b is now the oldest
	load("d")
	if _, held := a.palettes["b"]; held {
		t.Error("the least recently used palette wasn't the one dropped")
	}
	for _, url := range []string{"a", "c", "d"} {
		if a.palettes[url].p == nil {
			t.Errorf("%q was dropped", url)
		}
	}

	// A window: every frame draws a hero with a's palette, and a cover is
	// warmed under it in each. albumpalette.go still tells the frame in
	// front by v0.11's frame count, which nothing in MyGo 1.0 advances (the
	// shell's begin is gone, aria.fm-gt8g), so the test sets it as begin
	// did: what it holds is that guard, not the shell driving it.
	a.frame = 6
	a.palette("a")
	for i, url := range []string{"e", "f", "g", "h", "i"} {
		a.frame = uint64(7 + i)
		a.palette("a")
		load(url)
	}
	if a.palettes["a"].p == nil {
		t.Error("the palette the frame in front draws was dropped")
	}
	if got := len(a.palettes); got != 3 {
		t.Errorf("%d palettes kept with a limit of 3", got)
	}
	// Two frames on, nothing draws it: it goes in its turn.
	a.frame = 13
	load("j")
	load("k")
	if _, held := a.palettes["a"]; held {
		t.Error("a palette no frame draws any more outlived newer ones")
	}
}

// The hero's palette stays while a pointer warms hundreds of covers under
// it, and the walk leaves no more than the limit behind.
func TestHeroPaletteStaysWhileOthersAreWalked(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	serveCovers(s.art, 16)
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	hero := s.hero().shown
	if hero == "" || s.art.palettes[hero].p == nil {
		t.Fatalf("no hero palette to keep (hero %q)", hero)
	}
	const n = 600
	for i := range n {
		s.art.palette(fmt.Sprintf("cover://walk/%04d", i))
		if i%50 == 49 {
			settle(tt) // frames go by, the hero drawn in each
		}
	}
	for deadline := time.Now().Add(time.Minute); ; {
		settle(tt)
		if _, held := s.art.palettes[fmt.Sprintf("cover://walk/%04d", n-1)]; held && s.art.palettes[fmt.Sprintf("cover://walk/%04d", n-1)].p != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the last palette walked never resolved")
		}
	}
	if s.art.palettes[hero].p == nil {
		t.Error("the hero's palette was dropped while it was on screen")
	}
	if got := len(s.art.palettes); got > paletteLimit {
		t.Errorf("%d palettes kept after walking %d covers, over the limit of %d", got, n, paletteLimit)
	}
}

// A cover kept in the cache that no mounted element draws is not on
// screen in ARIA_ART_LOG's line. v0.11 told on screen by the frame it was
// last used on; MyGo 1.0 counts no frames, so that read every cached cover
// as on screen (aria.fm-gt8g).
func TestArtLogDoesNotCountACachedCoverOffScreen(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	serveCovers(a, 512)
	var lines []string
	a.log.on, a.log.now, a.log.say = true, func() time.Time { return time.Unix(1000, 0) }, func(s string) { lines = append(lines, s) }
	release := a.take("shown")
	defer release()
	for _, url := range []string{"shown", "kept"} {
		a.get(url)
		await(t, updates, func() bool { return a.m[url] != nil })
	}
	a.report()
	want := "native: art: 1 on screen (1.3 MiB, peak 1.3), 2 kept"
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Fatalf("with one of two cached covers drawn the log said %q, want it to start %q", lines, want)
	}
}

// ARIA_ART_LOG's line: what mounted elements draw, what is kept, what the
// limit took and what had to be loaded a second time. The shell reports
// after each presented frame (ui.AfterFrame); on screen is what is
// referenced (take), since MyGo 1.0 counts no frames (aria.fm-gt8g).
func TestArtLogCountsWhatTheLimitCosts(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	if a.log.on {
		t.Fatalf("the log is on without %s", artLogEnv)
	}
	serveCovers(a, 512)
	a.limit = 2 * coverCost(512)
	var lines []string
	clock := time.Unix(1000, 0)
	a.log.on, a.log.now, a.log.say = true, func() time.Time { return clock }, func(s string) { lines = append(lines, s) }
	load := func(url string) {
		t.Helper()
		a.get(url)
		await(t, updates, func() bool { return a.m[url] != nil })
	}
	said := func(want ...string) {
		t.Helper()
		if fmt.Sprint(lines) != fmt.Sprint(want) {
			t.Fatalf("the log said\n%q, want\n%q", lines, want)
		}
	}
	a.report() // nothing held: nothing to say
	// a and b on screen: elements draw them.
	relA, relB := a.take("a"), a.take("b")
	load("a")
	load("b")
	clock = clock.Add(2 * time.Second)
	a.report()
	first := "native: art: 2 on screen (2.7 MiB, peak 2.7), 2 kept (2.7 of 2 MiB), 0 dropped, 0 loaded again"
	said(first)
	relA() // a and b have left the window
	relB()
	relC := a.take("c")
	load("c") // takes a
	relA = a.take("a")
	load("a") // takes b, and is a load again
	clock = clock.Add(2 * time.Second)
	a.report()
	second := "native: art: 2 on screen (2.7 MiB, peak 2.7), 2 kept (2.7 of 2 MiB), 2 dropped, 1 loaded again"
	said(first, second)
	// Nothing new: nothing said.
	clock = clock.Add(2 * time.Second)
	a.report()
	said(first, second)
	// c and a leave; d comes on screen and takes c.
	relC()
	relA()
	relD := a.take("d")
	load("d")
	a.report()
	third := "native: art: 1 on screen (1.3 MiB, peak 2.7), 2 kept (2.7 of 2 MiB), 3 dropped, 1 loaded again"
	said(first, second, third)
	// Something new within the second: not yet.
	relD()
	load("e")
	clock = clock.Add(100 * time.Millisecond)
	a.report()
	said(first, second, third)
	clock = clock.Add(time.Second)
	a.report()
	if len(lines) != 4 {
		t.Fatalf("a second on, the log didn't say what changed: %q", lines)
	}

	// Off, as it is unless the variable is set, it counts nothing.
	off := newArtwork(func(fn func()) { updates <- fn })
	serveCovers(off, 64)
	off.limit = coverCost(64)
	for _, url := range []string{"a", "b", "a"} {
		off.get(url)
		await(t, updates, func() bool { return off.m[url] != nil })
	}
	if off.log.dropped != 0 || off.log.again != 0 || len(off.log.gone) != 0 {
		t.Errorf("off, the log counted %d dropped, %d again and kept %d keys", off.log.dropped, off.log.again, len(off.log.gone))
	}
}
