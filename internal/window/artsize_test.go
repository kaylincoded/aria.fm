package window

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// coverPicture is a cover with what scaling can get wrong, in quarters: a
// hard edge between black and white (a blurred one spreads), stripes one
// pixel wide (a filter that skips pixels turns them into bands), a ramp, and
// a flat color.
func coverPicture(px int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	half := px / 2
	for y := range px {
		for x := range px {
			var c color.RGBA
			switch {
			case y < half && x < half:
				v := uint8(0)
				if x >= half/2 {
					v = 255
				}
				c = color.RGBA{v, v, v, 255}
			case y < half:
				v := uint8(255 * (x % 2))
				c = color.RGBA{v, v, v, 255}
			case x < half:
				v := uint8(255 * x / half)
				c = color.RGBA{v, v, v, 255}
			default:
				c = color.RGBA{200, 60, 30, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func pngOf(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pictureCovers is the image cache serving one picture for every URL,
// counted per URL.
type pictureCovers struct {
	data []byte
	mu   sync.Mutex
	n    map[string]int
}

func (c *pictureCovers) Image(_ context.Context, raw string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[raw]++
	return c.data, nil
}

func (c *pictureCovers) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	return c.Image(ctx, raw)
}

func (c *pictureCovers) fetches(url string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n[url]
}

func servePicture(t testing.TB, a *artwork, px int) *pictureCovers {
	src := &pictureCovers{data: pngOf(t, coverPicture(px))}
	a.images = src
	a.client = &http.Client{Transport: offline{}}
	return src
}

// coverSide is the side of the bitmap kept for url, 0 with none.
func coverSide(a *artwork, url string) int {
	bmp := a.m[url]
	if bmp == nil {
		return 0
	}
	w, h := bmp.Size()
	return min(w, h)
}

// gridCoverBox is where the first album card's cover is drawn, in the
// window's pixels: the card less its p-2.
func gridCoverBox(t *testing.T, tt *ui.Tester, s *Shell) image.Rectangle {
	t.Helper()
	card, ok := tt.Find("Grid grid-000")
	if !ok {
		t.Fatalf("no first card: %q", tt.Texts())
	}
	// Find answers in the window's DIPs, a zoom's worth of the content's.
	z := s.zoom().applied
	sc := s.art.scale / z // the display's own
	x, y := (card.X+8*z)*sc, (card.Y+8*z)*sc
	side := (card.W - 16*z) * sc
	return image.Rect(int(x+0.5), int(y+0.5), int(x+side+0.5), int(y+side+0.5))
}

// drawnAsThePictureIs checks the cover in box of the last frame against what
// scaling gets wrong: the hard edge is still one, and the stripes have
// averaged out.
func drawnAsThePictureIs(t *testing.T, tt *ui.Tester, box image.Rectangle, what string) {
	t.Helper()
	img := tt.Image()
	side := box.Dx()
	gray := func(x, y int) int {
		c := img.RGBAAt(box.Min.X+x, box.Min.Y+y)
		return (int(c.R) + int(c.G) + int(c.B)) / 3
	}
	// The black and white quarter, along its middle row.
	between := 0
	for x := side / 16; x < side/2-side/16; x++ {
		if v := gray(x, side/4); v > 24 && v < 231 {
			between++
		}
	}
	if between > 2 {
		t.Errorf("%s: the edge between black and white is %d pixels of gray wide, want 2 at most: the cover is drawn blurred", what, between)
	}
	// The striped quarter, clear of the corner's rounding and its neighbors.
	lo, hi := 255, 0
	for y := side / 8; y < side/2-side/16; y++ {
		for x := side/2 + side/16; x < side-side/8; x++ {
			v := gray(x, y)
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if lo < 108 || hi > 148 {
		t.Errorf("%s: the one-pixel stripes come out between %d and %d, want an even gray: the cover is drawn aliased", what, lo, hi)
	}
}

// A card's cover is kept at the size it is drawn in the window's pixels, the
// URL asked for still the large rendition's. Every card held the 640px
// picture whole, 2.2 MiB for a square of 171 (aria.fm-i24e.32). At twice the
// pixels a DIP the covers are decoded again for the larger square, and the
// frame looks as the picture does at both.
func TestCoversAreDecodedToTheSizeDrawn(t *testing.T) {
	const n = 12
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) { b.albums = coverAlbums(n) })
	// 820 pixels a side: the 1280 window's covers are 205 wide
	// (aria.fm-0hrx.34), and a picture 4 or 2 times the side drawn is
	// one whose stripes average out to an even gray.
	src := servePicture(t, s.art, 820)
	onShell(s, tt, func() { s.selectTab("albums") })
	coversIn(t, tt, s.art)
	url := func(i int) string { return fmt.Sprintf("cover://640/grid-%03d", i) }

	box := gridCoverBox(t, tt, s)
	if box.Dx() < 100 || box.Dx() >= 320 {
		t.Fatalf("the first cover is drawn %d pixels wide: not a card of this window", box.Dx())
	}
	for i := range n {
		if got := coverSide(s.art, url(i)); got < box.Dx() || got > box.Dx()+1 {
			t.Errorf("%s is kept %d pixels a side for a square of %d", url(i), got, box.Dx())
		}
		if got := src.fetches(url(i)); got != 1 {
			t.Errorf("%s was fetched %d times", url(i), got)
		}
	}
	for asked := range src.n {
		if !strings.HasPrefix(asked, "cover://640/") {
			t.Errorf("a card asked for %s, not the large image", asked)
		}
	}
	shot(t, tt, "artsize-grid-1x")
	drawnAsThePictureIs(t, tt, box, "at 1x")

	// The same window on a display of two pixels a DIP.
	tt.SetScale(2)
	grown := func() bool {
		for i := range n {
			if coverSide(s.art, url(i)) < 2*box.Dx()-1 {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(time.Minute); !grown(); {
		coversIn(t, tt, s.art)
		if time.Now().After(deadline) {
			t.Fatalf("at 2x the first cover is still %d pixels a side for a square of %d", coverSide(s.art, url(0)), 2*box.Dx())
		}
	}
	settle(tt)
	box2 := gridCoverBox(t, tt, s)
	for i := range n {
		if got := coverSide(s.art, url(i)); got < box2.Dx() || got > box2.Dx()*3/2 {
			t.Errorf("at 2x %s is kept %d pixels a side for a square of %d", url(i), got, box2.Dx())
		}
		if got := src.fetches(url(i)); got != 2 {
			t.Errorf("%s was fetched %d times for its two sizes", url(i), got)
		}
	}
	shot(t, tt, "artsize-grid-2x")
	drawnAsThePictureIs(t, tt, box2, "at 2x")
}

// A zoom step draws every cover larger: each is decoded again for its new
// square, drawn from the smaller one until that lands, and a step back out
// keeps what it has and fetches nothing.
func TestZoomStepLeavesNoCoverSmallerThanItIsDrawn(t *testing.T) {
	const n = 12
	s, tt, _ := newFlakyShell(t, 1280, 800, true, func(b *flaky) { b.albums = coverAlbums(n) })
	src := servePicture(t, s.art, 820) // as TestCoversAreDecodedToTheSizeDrawn
	onShell(s, tt, func() { s.selectTab("albums") })
	coversIn(t, tt, s.art)
	url := func(i int) string { return fmt.Sprintf("cover://640/grid-%03d", i) }
	before := gridCoverBox(t, tt, s).Dx()

	onShell(s, tt, func() { s.setZoom(1.5, testNow(tt)) })
	settle(tt)
	if s.art.scale != 1.5 {
		t.Fatalf("at 150%% the cache takes a DIP for %v pixels", s.art.scale)
	}
	box := gridCoverBox(t, tt, s)
	if box.Dx() <= before {
		t.Fatalf("zoomed in, the first cover is drawn %d pixels wide where it was %d", box.Dx(), before)
	}
	// Until the larger one lands the one in hand is still drawn.
	if coverSide(s.art, url(0)) == 0 {
		t.Error("the zoom step left the first cover undrawn while it is decoded again")
	}
	sharp := func() bool {
		first, last := visibleRows(s.tabList("albums"))
		for i := first * s.pageColumns(); i < min(n, (last+1)*s.pageColumns()); i++ {
			if coverSide(s.art, url(i)) < box.Dx() {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(time.Minute); !sharp(); {
		coversIn(t, tt, s.art)
		if time.Now().After(deadline) {
			t.Fatalf("at 150%% the first cover is kept %d pixels a side for a square of %d: it is drawn stretched", coverSide(s.art, url(0)), box.Dx())
		}
	}
	settle(tt)
	shot(t, tt, "artsize-grid-zoomed")
	drawnAsThePictureIs(t, tt, gridCoverBox(t, tt, s), "at 150%")

	fetched := src.fetches(url(0))
	kept := s.art.m[url(0)]
	onShell(s, tt, func() { s.setZoom(1, testNow(tt)) })
	coversIn(t, tt, s.art)
	if s.art.m[url(0)] != kept || src.fetches(url(0)) != fetched {
		t.Errorf("zooming back out decoded the first cover again (%d fetches, were %d)", src.fetches(url(0)), fetched)
	}
}

// The same cover asked for at two sizes is one bitmap, the larger: a hero
// asking for a card's cover whole draws the card's until the whole one has
// decoded, and that one then serves both.
func TestOneCoverAtTwoSizesIsOneBitmapTheLarger(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	src := servePicture(t, a, 640)
	a.scale = 1
	const url = "cover://one"
	a.sized(url, 32)
	await(t, updates, func() bool { return a.m[url] != nil })
	if got := coverSide(a, url); got != artFloor {
		t.Fatalf("a 32px thumbnail keeps %d pixels a side, want %d", got, artFloor)
	}
	small := a.m[url]
	// The hero asks: the thumbnail's is drawn meanwhile.
	if got := a.get(url); got != small {
		t.Fatalf("asked for whole, the cover in hand wasn't drawn meanwhile (%v)", got)
	}
	if got := a.get(url); got != small || src.fetches(url) > 2 {
		t.Fatalf("asked for again while it grows, the cover was fetched %d times", src.fetches(url))
	}
	await(t, updates, func() bool { return coverSide(a, url) == 640 })
	whole := a.m[url]
	if a.sized(url, 32) != whole || a.sized(url, 200) != whole || a.get(url) != whole {
		t.Error("the whole cover doesn't serve the smaller boxes")
	}
	if got := src.fetches(url); got != 2 {
		t.Errorf("the cover was fetched %d times for its two sizes", got)
	}
	if len(a.m) != 1 || len(a.held) != 1 || len(a.growing) != 0 || len(a.asked) != 0 || len(a.failed) != 0 {
		t.Errorf("one cover left %d keys, %d bitmaps, %d growing, %d asked, %d failed", len(a.m), len(a.held), len(a.growing), len(a.asked), len(a.failed))
	}
	if want := coverCost(640); a.size != want {
		t.Errorf("the cache counts %d bytes for one whole cover, want %d", a.size, want)
	}

	// A box that outgrows its cover takes the next step, not the pixel.
	const other = "cover://other"
	a.sized(other, 100)
	await(t, updates, func() bool { return a.m[other] != nil })
	if got := coverSide(a, other); got != 100 {
		t.Fatalf("a square of 100 keeps %d pixels a side", got)
	}
	a.sized(other, 101)
	await(t, updates, func() bool { return coverSide(a, other) != 100 })
	if got := coverSide(a, other); got != 128 {
		t.Errorf("grown past 100, the cover is kept %d pixels a side, want the step of 128", got)
	}
	for _, side := range []float32{102, 110, 128, 90} {
		a.sized(other, side)
	}
	if got := src.fetches(other); got != 2 || len(a.growing) != 0 {
		t.Errorf("sizes the step covers fetched the cover again (%d fetches, %d growing)", got, len(a.growing))
	}
}

func TestArtStep(t *testing.T) {
	for px, want := range map[int]int{1: 64, 64: 64, 65: 96, 96: 96, 97: 128, 171: 192, 192: 192, 193: 256, 342: 384, 513: 768, 1025: 1536} {
		if got := artStep(px); got != want {
			t.Errorf("artStep(%d) = %d, want %d", px, got, want)
		}
	}
}

// A box with no size yet starts no load; with the size its layout gives
// it, the cover loads. And before a frame has been painted nothing is
// known of the window's pixels, so nothing is decoded for a guess.
//
// v0.11 had such a box ask for one more frame, once, to come back with its
// size. In mygo 1.0 the binding that asks reads the box's size and runs
// again when it has one (artsize.go's sized), so no box asks for a frame
// at all: the assertion that two new boxes asked for exactly one is now
// that they ask for none (aria.fm-gt8g). That the size arriving does run
// the binding again is TestCoverWhoseBoxIsSizedLateThenLoads, below.
func TestCoverInABoxNotLaidOutYetWaitsAFrame(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	src := servePicture(t, a, 640)
	const url, other = "cover://new", "cover://newer"
	if a.sized(url, 100) != nil || src.fetches(url) != 0 || len(a.m) != 0 {
		t.Fatal("a cover was loaded before any frame was painted, for a scale nobody has told")
	}
	a.scale = 1
	drain := func() int {
		n := 0
		for {
			select {
			case fn := <-updates:
				fn()
				n++
			default:
				return n
			}
		}
	}
	drain()
	a.sized(url, 0)
	a.sized(other, 0)
	if src.fetches(url) != 0 || len(a.m) != 0 {
		t.Error("a box with no size started a load")
	}
	if got := drain(); got != 0 {
		t.Errorf("two new boxes asked for %d frames, want none: their bindings run again with the size", got)
	}
	// A box that never gets a size asks for nothing, however long it waits.
	for frame := uint64(3); frame < 6; frame++ {
		a.sized(other, 0)
		if got := drain(); got != 0 {
			t.Fatalf("frame %d: a box that never gets a size asked for %d more frames", frame, got)
		}
	}
	a.sized(url, 100)
	await(t, updates, func() bool { return a.m[url] != nil })
	if got := coverSide(a, url); got != 100 {
		t.Errorf("the cover is kept %d pixels a side for a square of 100", got)
	}
}

// The shell's half of the above: a card's cover whose box has no size yet
// starts no load, and when the box gets its size later, with no other
// write to wake it, the cover loads for that size and is drawn. v0.11's
// box asked for one more frame to come back with its size; in 1.0 the
// binding that asks reads the box's size (cardCover), so the size arriving
// is what runs it again (aria.fm-gt8g.21).
func TestCoverWhoseBoxIsSizedLateThenLoads(t *testing.T) {
	RegisterFonts()
	newFlight()
	updates := make(chan func(), 64)
	s := newShell(newFixture(), func(fn func()) { updates <- fn })
	src := servePicture(t, s.art, 640)
	s.art.scale = 1
	const url = "cover://late"
	// The column the card sits in: no width at first, so the cover's
	// square (the column's width, aspect 1) has no size either.
	width := ui.NewSignal[float32](0)
	var post func(func())
	tt := ui.NewTester(func() {
		post = ui.Current().Post
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Background(style.RGB(0, 0, 0)),
			style.Width(func() float32 { return width.Get() })).Children(func() {
			s.cardCover(url, "Late cover", 0, false, nil)
		})
	}, 400, 400)
	t.Cleanup(tt.Close)
	// What the artwork hands to update lands in the window as a handler.
	land := func(until func() bool) bool {
		for deadline := time.Now().Add(5 * time.Second); !until(); {
			select {
			case fn := <-updates:
				post(fn)
				tt.Frame()
			case <-time.After(10 * time.Millisecond):
				tt.Frame()
			}
			if time.Now().After(deadline) {
				return false
			}
		}
		return true
	}
	for range 5 {
		tt.Frame()
	}
	land(func() bool { return len(updates) == 0 })
	if n := src.fetches(url); n != 0 || s.art.m[url] != nil {
		t.Fatalf("a cover whose box has no size was fetched %d times", n)
	}
	// The box gets its size, and nothing else changes.
	post(func() { width.Set(200) })
	if !land(func() bool { return s.art.m[url] != nil }) {
		t.Fatalf("the box has its size and the cover never loaded (%d fetches)", src.fetches(url))
	}
	land(func() bool { _, ok := tt.Find("Late cover"); return ok })
	if got := coverSide(s.art, url); got != 200 {
		t.Errorf("the cover is kept %d pixels a side for a square of 200", got)
	}
	if n := src.fetches(url); n != 1 {
		t.Errorf("the cover was fetched %d times", n)
	}
	r, ok := tt.Find("Late cover")
	if !ok {
		t.Fatalf("the cover loaded and is not drawn: %q", tt.Texts())
	}
	if r.W < 199 || r.W > 201 {
		t.Errorf("the cover is drawn %v wide in a square of 200", r.W)
	}
	shot(t, tt, "artsize-late-box")
}

// What the scaling keeps of a picture: a hard edge, an even gray where the
// stripes were, the ramp in order and the flat color as it was.
func TestScaledCoverKeepsEdgesAndAveragesPatterns(t *testing.T) {
	data := pngOf(t, coverPicture(640))
	for _, px := range []int{64, 171, 256, 342, 480} {
		img := scaledImage(data, px)
		if img == nil || img.Bounds().Dx() != px || img.Bounds().Dy() != px {
			t.Fatalf("scaled to %d: %v", px, img)
		}
		gray := func(x, y int) int { c := img.RGBAAt(x, y); return (int(c.R) + int(c.G) + int(c.B)) / 3 }
		between := 0
		for x := 2; x < px/2-2; x++ {
			if v := gray(x, px/4); v > 24 && v < 231 {
				between++
			}
		}
		if between > 2 {
			t.Errorf("%d: the edge is %d pixels of gray wide", px, between)
		}
		// Stripes a pixel wide are past what three quarters of the size can
		// hold and short of what it can average: they beat, faintly. Any
		// smaller and they are the even gray.
		lo, hi := 112, 144
		if px > 400 {
			lo, hi = 64, 192
		}
		for y := 2; y < px/2-2; y++ {
			for x := px/2 + 2; x < px-2; x++ {
				if v := gray(x, y); v < lo || v > hi {
					t.Fatalf("%d: a stripe pixel at %d,%d is %d, want the stripes' average", px, x, y, v)
				}
			}
		}
		for x := 3; x < px/2-2; x++ {
			if gray(x, px*3/4) < gray(x-1, px*3/4)-1 {
				t.Fatalf("%d: the ramp steps back at %d", px, x)
			}
		}
		if c := img.RGBAAt(px*3/4, px*3/4); c != (color.RGBA{200, 60, 30, 255}) {
			t.Errorf("%d: the flat quarter is %v", px, c)
		}
	}
	// No larger than the box: left to ui.DecodeBitmap.
	if scaledImage(data, 640) != nil || scaledImage(data, 800) != nil {
		t.Error("a picture no larger than its box was scaled")
	}
	// A wide picture covers its box by its short side.
	wide := image.NewRGBA(image.Rect(0, 0, 600, 400))
	if img := scaledImage(pngOf(t, wide), 100); img == nil || img.Bounds().Dx() != 150 || img.Bounds().Dy() != 100 {
		t.Errorf("a 600×400 picture for a square of 100: %v", img)
	}
}

// turnedJPEG is a w×h JPEG whose EXIF says to show it turned (orientation
// 6), as a phone's photo is.
func turnedJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08" + // the TIFF header, its IFD at 8
		"\x00\x01" + "\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00" + // one entry: Orientation, SHORT, 6
		"\x00\x00\x00\x00")
	out := append([]byte{}, plain[:2]...)
	out = append(out, 0xff, 0xe1, byte((len(exif)+2)>>8), byte(len(exif)+2))
	out = append(out, exif...)
	return append(out, plain[2:]...)
}

// A photo to be turned as its camera held it is decoded whole, by MyGo, which
// turns it: scaled here it would show on its side.
func TestTurnedPhotoIsDecodedWholeAndUpright(t *testing.T) {
	data := turnedJPEG(t, 200, 100)
	upright, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := upright.Size(); w != 100 || h != 200 {
		t.Fatalf("MyGo shows the photo %d×%d: the fixture isn't a turned one", w, h)
	}
	if !jpegTurned(data) || scaledImage(data, 64) != nil {
		t.Error("a turned photo was scaled as it lies")
	}
	updates := make(chan func(), 8)
	a := newArtwork(func(fn func()) { updates <- fn })
	a.images, a.client, a.scale = &pictureCovers{data: data}, &http.Client{Transport: offline{}}, 1
	a.sized("photo", 64)
	await(t, updates, func() bool { return a.m["photo"] != nil })
	if w, h := a.m["photo"].Size(); w != 100 || h != 200 {
		t.Errorf("the photo is kept %d×%d, want it upright and whole", w, h)
	}
	// The same photo with nothing to turn is scaled.
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 200, 100)), nil); err != nil {
		t.Fatal(err)
	}
	if img := scaledImage(plain.Bytes(), 64); img == nil || img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 {
		t.Errorf("an upright JPEG for a square of 64: %v", img)
	}
}

// The palette is taken from the cover's own bytes, whole, whatever size the
// cover is kept at: the hero's colors are the same for a cover first drawn as
// a 32px thumbnail.
func TestPaletteIsTheWholeCoversWhateverSizeIsKept(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	servePicture(t, a, 640)
	a.scale = 1
	want, ok := albumPalette(coverPicture(640))
	if !ok {
		t.Fatal("the picture yields no palette")
	}
	const url = "cover://palette"
	a.sized(url, 32)
	await(t, updates, func() bool { return a.m[url] != nil })
	a.palette(url)
	await(t, updates, func() bool { return a.palettes[url].p != nil })
	if got := *a.palettes[url].p; got != want {
		t.Errorf("the palette of a cover kept at %d pixels is %v, want the whole picture's %v", coverSide(a, url), got, want)
	}
}
