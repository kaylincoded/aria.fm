package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

// The aria.fm site's demos (aria.fm-0gzu.3), drawn frame by frame from the
// tester over the site fixture (sitefixture_test.go): the tab tour and the
// command palette, as tools/record-demo.ts recorded them from the React app,
// with the same pointer paths and timings, and the three stills
// tools/capture-mkt.ts took.
//
//	ARIA_SITE=<aria.fm-site> ARIA_SITE_DEMOS=<dir> go test -run TestSiteDemos ./cmd/aria.fm
//
// writes, into <dir>, demo-tabs.mkv and demo-palette.mkv (FFV1, lossless,
// 2720x1700 at 60 fps) and shot-library.png, shot-albums.png and
// shot-palette.png (2720x1700), for encoding to the site's sizes and
// formats (aria.fm-0gzu.4). The tester's clock moves one frame at a time
// and every frame waits for the background work it started, so the same
// tree draws the same frames, run after run.

const (
	demoW, demoH = 1360, 850 // DIPs, the site's capture size
	demoScale    = 2
	demoFPS      = 60
	demoFrame    = time.Second / demoFPS
)

// The pointer is Bibata Modern Classic, the cursor of the desktop the app
// runs on (MIT, testdata/sitedemo/LICENSE-bibata-cursor.txt), 26 DIPs with
// its hotspot at the top-left, under a drop shadow (0 1px 2px, 55% black),
// as the site's replays drew it.
//
//go:embed testdata/sitedemo/bibata-modern-classic.png
var demoCursorPNG []byte

const (
	demoCursorDIP = 26
	// A press shows as a disc in the app's accent, 26 DIPs at full size,
	// from 0.35 to 1.45 of it and from half opacity to none over 420ms,
	// eased out, centered 5.2 DIPs below and right of the hotspot (the
	// site's aria-demo-click keyframes).
	demoPulse     = 420 * time.Millisecond
	demoPulseFrom = 0.35
	demoPulseTo   = 1.45
	demoPulseOff  = 5.2
)

var demoAccent = color.NRGBA{0xe8, 0x36, 0x5d, 0xff}

// demoReel drives the tester and writes its frames.
type demoReel struct {
	t  *testing.T
	tt *ui.Tester
	// x, y are the pointer, in DIPs; pressed is the frame of the last press,
	// -1 before one.
	x, y    float32
	pressed int
	n       int // frames written
	enc     *exec.Cmd
	in      io.WriteCloser
	frame   *image.RGBA
	cursor  *image.RGBA
	pad     int // the cursor sprite's margin for its shadow, in pixels
}

func newDemoReel(t *testing.T, tt *ui.Tester, out string) *demoReel {
	t.Helper()
	enc := exec.Command("ffmpeg", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", demoW*demoScale, demoH*demoScale),
		"-r", fmt.Sprint(demoFPS), "-i", "-", "-c:v", "ffv1", "-level", "3", out)
	in, err := enc.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	enc.Stderr = os.Stderr
	if err := enc.Start(); err != nil {
		t.Fatalf("ffmpeg: %v", err)
	}
	cursor, pad := demoCursorSprite(t)
	return &demoReel{
		t: t, tt: tt, pressed: -1, enc: enc, in: in, cursor: cursor, pad: pad,
		frame: image.NewRGBA(image.Rect(0, 0, demoW*demoScale, demoH*demoScale)),
	}
}

// rest puts the pointer at x, y before the first frame, as the recordings
// parked it before they started.
func (r *demoReel) rest(x, y float32) {
	r.x, r.y = x, y
	r.tt.Move(x, y)
	settle(r.tt)
}

// step moves the clock one frame on, lands what that frame started, and
// writes it with the pointer over it.
func (r *demoReel) step() {
	r.tt.Advance(demoFrame)
	settle(r.tt)
	draw.Draw(r.frame, r.frame.Bounds(), r.tt.Image(), image.Point{}, draw.Src)
	if r.pressed >= 0 {
		if age := time.Duration(r.n-r.pressed) * demoFrame; age < demoPulse {
			demoPulseDisc(r.frame, r.x, r.y, float64(age)/float64(demoPulse))
		}
	}
	at := image.Pt(int(math.Round(float64(r.x*demoScale)))-r.pad, int(math.Round(float64(r.y*demoScale)))-r.pad)
	draw.Draw(r.frame, r.cursor.Bounds().Add(at), r.cursor, image.Point{}, draw.Over)
	if _, err := r.in.Write(r.frame.Pix); err != nil {
		r.t.Fatalf("ffmpeg: %v", err)
	}
	r.n++
}

func demoFrames(d time.Duration) int { return int(math.Round(d.Seconds() * demoFPS)) }

// wait holds for d.
func (r *demoReel) wait(d time.Duration) {
	for range demoFrames(d) {
		r.step()
	}
}

// glide moves the pointer to x, y over d on a cubic ease-in-out, as a hand
// moves a mouse (record-demo.ts's glide).
func (r *demoReel) glide(x, y float32, d time.Duration) {
	fx, fy := r.x, r.y
	n := max(1, demoFrames(d))
	for i := 1; i <= n; i++ {
		e := float32(demoEaseInOut(float64(i) / float64(n)))
		r.x, r.y = fx+(x-fx)*e, fy+(y-fy)*e
		r.tt.Move(r.x, r.y)
		r.step()
	}
}

func demoEaseInOut(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

// click presses where the pointer is, holds for hold, and lets go.
func (r *demoReel) click(hold time.Duration) {
	r.tt.Press(r.x, r.y)
	r.pressed = r.n
	r.wait(hold)
	r.tt.Release(r.x, r.y)
}

// typeText types s a key at a time, each followed by gap.
func (r *demoReel) typeText(s string, gap time.Duration) {
	for _, ch := range s {
		r.tt.Type(string(ch))
		r.wait(gap)
	}
}

// center is the middle of what shows label, failing where nothing does.
func (r *demoReel) center(label string) (float32, float32) {
	r.t.Helper()
	b, ok := r.tt.Find(label)
	if !ok {
		r.t.Fatalf("demo: nothing shows %q", label)
	}
	return b.X + b.W/2, b.Y + b.H/2
}

func (r *demoReel) close() {
	r.t.Helper()
	if err := r.in.Close(); err != nil {
		r.t.Fatal(err)
	}
	if err := r.enc.Wait(); err != nil {
		r.t.Fatalf("ffmpeg: %v", err)
	}
}

// demoCursorSprite is the pointer at the demo's scale over its shadow, and
// the margin around the glyph the shadow takes.
func demoCursorSprite(t *testing.T) (*image.RGBA, int) {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(demoCursorPNG))
	if err != nil {
		t.Fatal(err)
	}
	size := demoCursorDIP * demoScale
	glyph := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(glyph, glyph.Bounds(), src, src.Bounds(), xdraw.Src, nil)

	// drop-shadow(0 1px 2px): offset one DIP down, a blur whose standard
	// deviation is one DIP (half the radius CSS gives), 55% black.
	pad := 4 * demoScale
	sprite := image.NewRGBA(image.Rect(0, 0, size+2*pad, size+2*pad))
	w := sprite.Bounds().Dx()
	alpha := make([]float64, w*w)
	for y := range size {
		for x := range size {
			alpha[(y+pad+demoScale)*w+x+pad] = float64(glyph.RGBAAt(x, y).A) / 255
		}
	}
	alpha = demoGaussian(alpha, w, float64(demoScale))
	for i, a := range alpha {
		sprite.Pix[i*4+3] = uint8(math.Round(a * 0.55 * 255))
	}
	draw.Draw(sprite, glyph.Bounds().Add(image.Pt(pad, pad)), glyph, image.Point{}, draw.Over)
	return sprite, pad
}

// demoGaussian blurs a w-wide square of coverage by sigma pixels.
func demoGaussian(src []float64, w int, sigma float64) []float64 {
	r := int(math.Ceil(3 * sigma))
	k := make([]float64, 2*r+1)
	var sum float64
	for i := range k {
		d := float64(i - r)
		k[i] = math.Exp(-d * d / (2 * sigma * sigma))
		sum += k[i]
	}
	for i := range k {
		k[i] /= sum
	}
	pass := func(in []float64, dx, dy int) []float64 {
		out := make([]float64, len(in))
		for y := range w {
			for x := range w {
				var v float64
				for i, kv := range k {
					sx, sy := x+(i-r)*dx, y+(i-r)*dy
					if sx >= 0 && sy >= 0 && sx < w && sy < w {
						v += in[sy*w+sx] * kv
					}
				}
				out[y*w+x] = v
			}
		}
		return out
	}
	return pass(pass(src, 1, 0), 0, 1)
}

// demoPulseDisc draws the press's disc at its age, 0 to 1 of demoPulse,
// for a pointer at x, y.
func demoPulseDisc(dst *image.RGBA, x, y float32, age float64) {
	e := demoEaseOut(age)
	radius := demoCursorDIP / 2 * (demoPulseFrom + (demoPulseTo-demoPulseFrom)*e) * demoScale
	opacity := 0.5 * (1 - e)
	cx := (float64(x) + demoPulseOff) * demoScale
	cy := (float64(y) + demoPulseOff) * demoScale
	b := image.Rect(int(cx-radius)-1, int(cy-radius)-1, int(cx+radius)+2, int(cy+radius)+2).Intersect(dst.Bounds())
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			d := math.Hypot(float64(px)+0.5-cx, float64(py)+0.5-cy)
			cover := math.Max(0, math.Min(1, radius-d+0.5))
			if cover == 0 {
				continue
			}
			a := opacity * cover
			i := dst.PixOffset(px, py)
			p := dst.Pix[i : i+4 : i+4]
			p[0] = uint8(float64(demoAccent.R)*a + float64(p[0])*(1-a))
			p[1] = uint8(float64(demoAccent.G)*a + float64(p[1])*(1-a))
			p[2] = uint8(float64(demoAccent.B)*a + float64(p[2])*(1-a))
			p[3] = uint8(255*a + float64(p[3])*(1-a))
		}
	}
}

// demoEaseOut is CSS's ease-out, cubic-bezier(0, 0, 0.58, 1), solved for
// the progress at time t.
func demoEaseOut(t float64) float64 {
	const x1, x2 = 0, 0.58
	bez := func(s, p1, p2 float64) float64 {
		u := 1 - s
		return 3*u*u*s*p1 + 3*u*s*s*p2 + s*s*s
	}
	lo, hi := 0.0, 1.0
	for range 40 {
		mid := (lo + hi) / 2
		if bez(mid, x1, x2) < t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return bez((lo+hi)/2, 0, 1)
}

// demoStill writes the tester's last frame, without the pointer.
func demoStill(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSiteDemos(t *testing.T) {
	out := os.Getenv("ARIA_SITE_DEMOS")
	if out == "" {
		t.Skip("ARIA_SITE_DEMOS is not set: the directory the demos are written to")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Fatal("the demos are encoded with ffmpeg, which isn't on PATH")
	}
	data := siteSnapshotFile(t)
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	art := newSiteArt(siteArtRoot(t), os.Getenv("ARIA_SITE_FETCH_ART") == "1")
	open := func(t *testing.T) (*shell, *ui.Tester) {
		snap, listener, err := parseSiteSnapshot(data)
		if err != nil {
			t.Fatal(err)
		}
		s, tt, _ := newSiteShell(t, demoW, demoH, snap, listener, art)
		// The sidebar as a rail: the page gets the frame, which is what a
		// demo is showing. Set on the shell, not through uiprefs, so no
		// ui.json is written.
		s.sidebarMode = "rail"
		tt.SetScale(demoScale)
		settle(tt)
		tt.Advance(time.Second) // the covers' fade-in, before the first frame
		settle(tt)
		return s, tt
	}

	// The tab tour: one pass over the library's four views, starting and
	// ending on Songs with the pointer resting on its tab, so the loop
	// closes on itself.
	t.Run("tabs", func(t *testing.T) {
		_, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-tabs.mkv"))
		r.rest(r.center("SONGS"))
		demoStill(t, tt, filepath.Join(out, "shot-library.png"))
		r.wait(220 * time.Millisecond)
		for _, tab := range []string{"ALBUMS", "ARTISTS", "PLAYLISTS", "SONGS"} {
			x, y := r.center(tab)
			r.glide(x, y, 460*time.Millisecond)
			r.wait(150 * time.Millisecond)
			r.click(80 * time.Millisecond)
			r.wait(1080 * time.Millisecond)
			if tab == "ALBUMS" {
				demoStill(t, tt, filepath.Join(out, "shot-albums.png"))
			}
		}
		r.close()
		t.Logf("demo-tabs.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	// The palette: Search in the sidebar opens it, "lone" is typed, and the
	// listener's own records rank above the catalog's.
	t.Run("palette", func(t *testing.T) {
		s, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-palette.mkv"))
		r.rest(430, 330)
		r.wait(200 * time.Millisecond)
		x, y := r.center("Search")
		r.glide(x, y, 380*time.Millisecond)
		r.wait(140 * time.Millisecond)
		r.click(90 * time.Millisecond)
		if !s.paletteOpen {
			t.Fatal("demo: Search in the sidebar didn't open the palette")
		}
		r.wait(780 * time.Millisecond)
		r.typeText("lone", 140*time.Millisecond)
		r.wait(2400 * time.Millisecond)
		for _, want := range []string{"IN YOUR LIBRARY", "Lonely Day"} {
			if !tt.HasText(want) {
				t.Errorf("demo: the palette doesn't show %q for \"lone\"", want)
			}
		}
		demoStill(t, tt, filepath.Join(out, "shot-palette.png"))
		r.close()
		t.Logf("demo-palette.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	if m := art.Misses(); len(m) > 0 {
		t.Errorf("%d covers not in %s; run once with ARIA_SITE_FETCH_ART=1:\n  %s", len(m), siteArtRoot(t), strings.Join(m, "\n  "))
	}
}
