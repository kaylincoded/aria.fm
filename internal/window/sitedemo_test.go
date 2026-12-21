package window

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

	"aria.fm/app"
	"aria.fm/pkg/types"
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

// The palette demo pushes in on the palette once it shows, as the site's
// replay did (index.html's watchZoom): the dialog filling 86% of the
// frame, centered, over 720ms on cubic-bezier(0.4, 0, 0.2, 1); and as
// results land and the dialog grows, back out to keep all of it in, never
// further in. A zoomed frame is drawn, not enlarged: the tester draws the
// app at the zoom times the demo's scale and the frame is cut from that,
// so text, covers and edges have every pixel a frame that size can hold.
const (
	demoZoomFill = 0.86
	demoZoomTime = 720 * time.Millisecond
)

// A camera move (focus) pushes in on part of the app at most this far, so
// what it shows keeps some of what is around it: two and a half times is
// the app's 13px text drawn at 32.
const demoFocusMax = 2.5

// demoClockJump is how far the app's clock may run past a frame's time
// before the reel takes it as a jump (step) rather than catching up.
const demoClockJump = 120 * time.Millisecond

// demoScrollX is the left gutter of a page, in DIPs: right of the sidebar
// rail (55), left of the panels and cards (80), on the artist and album
// pages alike.
const demoScrollX = 66

// demoView places the app in the frame: a point a of the app, in DIPs, is
// at a*s + t in the frame's DIPs.
type demoView struct{ s, tx, ty float64 }

var demoUnzoomed = demoView{s: 1}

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
	// cursors are the pointer sprites by the pixels a DIP takes, which the
	// zoom changes, and the margin each keeps for its shadow.
	cursors map[int]demoSprite
	// zoomOn is the label of what the frame pushes in on, "" for nothing;
	// zoomZ the zoom it was last fitted at, 0 before it showed; the view
	// eases from zoomFrom to zoomTo from frame zoomAt. scale is the
	// tester's, to set only when it changes.
	zoomOn           string
	zoomBox          ui.Rect // what it pushes in on, in the app's DIPs, as last found
	zoomZ            float64
	zoomFrom, zoomTo demoView
	zoomAt           int
	zoomStarted      int // the frame the zoom first moved on
	scale            float64
	// blur is where the frames blur, in the app's DIPs, asked each frame:
	// the lyric lines, which in the site fixture are not the playing
	// song's words (aria.fm-i1wl.1).
	blur func() []ui.Rect
	// camera is set once focus has moved the view: a push-in on part of
	// the app that keeps to the app's edges, so there is nothing to
	// vignette.
	camera bool
	// ctx reads the window's clock, and t0 is when the reel's first frame
	// began on it: frame n is drawn as the app is at t0 + n frames.
	ctx *ui.Context
	t0  time.Time
}

type demoSprite struct {
	img *image.RGBA
	pad int
}

func newDemoReel(t *testing.T, tt *ui.Tester, out string) *demoReel {
	t.Helper()
	r := &demoReel{
		t: t, tt: tt, pressed: -1, cursors: map[int]demoSprite{}, scale: demoScale,
		frame: image.NewRGBA(image.Rect(0, 0, demoW*demoScale, demoH*demoScale)),
	}
	// The window's clock, through a context taken in one of its handlers.
	if testShell == nil {
		t.Fatal("demo: no shell to read the window's clock through")
	}
	testShell.post(func() { r.ctx = ui.Current() })
	settle(tt)
	r.t0 = r.ctx.Now()
	r.open(out)
	return r
}

// open starts writing the frames to out, lossless.
func (r *demoReel) open(out string) {
	r.t.Helper()
	enc := exec.Command("ffmpeg", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", demoW*demoScale, demoH*demoScale),
		"-r", fmt.Sprint(demoFPS), "-i", "-", "-c:v", "ffv1", "-level", "3", out)
	in, err := enc.StdinPipe()
	if err != nil {
		r.t.Fatal(err)
	}
	enc.Stderr = os.Stderr
	if err := enc.Start(); err != nil {
		r.t.Fatalf("ffmpeg: %v", err)
	}
	r.enc, r.in = enc, in
}

// view is where the zoom has the app at frame n.
func (r *demoReel) view(n int) demoView {
	if r.zoomZ == 0 {
		return demoUnzoomed
	}
	p := min(1, float64(time.Duration(n-r.zoomAt)*demoFrame)/float64(demoZoomTime))
	e := demoBezier(0.4, 0, 0.2, 1, p)
	f, to := r.zoomFrom, r.zoomTo
	return demoView{f.s + (to.s-f.s)*e, f.tx + (to.tx-f.tx)*e, f.ty + (to.ty-f.ty)*e}
}

// track fits the zoom to what it pushes in on, as that shows and grows:
// from wherever the view is now, toward the new fit.
func (r *demoReel) track() {
	if r.zoomOn == "" {
		return
	}
	b, ok := r.tt.Find(r.zoomOn)
	if !ok || b.W <= 0 || b.H <= 0 {
		return
	}
	r.zoomBox = b
	z := min(demoW*demoZoomFill/float64(b.W), demoH*demoZoomFill/float64(b.H))
	if r.zoomZ != 0 && z >= r.zoomZ {
		return
	}
	cx, cy := float64(b.X+b.W/2), float64(b.Y+b.H/2)
	r.zoomFrom = r.view(r.n)
	r.zoomTo = demoView{s: z, tx: demoW/2 - cx*z, ty: demoH/2 - cy*z}
	if r.zoomZ == 0 {
		r.zoomStarted = r.n
	}
	r.zoomZ, r.zoomAt = z, r.n
}

// A pushed-in frame cuts the app behind its target at the frame's edges:
// half a row, a word, half an icon. The vignette fades to the stage's black
// as the zoom comes in, by whichever is darker: nearness to the frame's
// edge (black within demoVignetteEdge DIPs, clear past demoVignette) or
// distance from the target (black by demoVignetteHalo DIPs out, enough to
// soften the edge and no more: anything a wider halo let through beside the
// target was cut by the target's own edge). The target itself is never
// touched (demoVignetteClear DIPs around it), so it floats on the stage's
// black; its own shadow didn't show on black anyway.
const (
	demoVignetteEdge  = 40.0
	demoVignette      = 150.0
	demoVignetteHalo  = 3.0
	demoVignetteClear = 0.5
)

func demoSmooth(e0, e1, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

// vignette darkens dst, a frame drawn with the view v, by how far the zoom
// has come in.
func (r *demoReel) vignette(dst *image.RGBA, v demoView) {
	if r.camera || r.zoomZ <= 1 || v.s <= 1 {
		return
	}
	p := math.Min(1, (v.s-1)/(r.zoomZ-1))
	b := r.zoomBox
	// The target in the frame's DIPs.
	x0, y0 := float64(b.X)*v.s+v.tx, float64(b.Y)*v.s+v.ty
	x1, y1 := x0+float64(b.W)*v.s, y0+float64(b.H)*v.s
	w, h := float64(demoW), float64(demoH)
	for py := 0; py < dst.Bounds().Dy(); py++ {
		y := (float64(py) + 0.5) / demoScale
		for px := 0; px < dst.Bounds().Dx(); px++ {
			x := (float64(px) + 0.5) / demoScale
			// Distance outside the target; inside it is 0, and clear.
			dx := math.Max(math.Max(x0-x, x-x1), 0)
			dy := math.Max(math.Max(y0-y, y-y1), 0)
			out := math.Hypot(dx, dy)
			if out == 0 {
				continue
			}
			edge := math.Min(math.Min(x, w-x), math.Min(y, h-y))
			a := math.Max(1-demoSmooth(demoVignetteEdge, demoVignette, edge), demoSmooth(demoVignetteClear, demoVignetteHalo, out))
			a *= demoSmooth(0, demoVignetteClear, out) * p
			if a == 0 {
				continue
			}
			i := dst.PixOffset(px, py)
			k := 1 - a
			dst.Pix[i] = uint8(float64(dst.Pix[i]) * k)
			dst.Pix[i+1] = uint8(float64(dst.Pix[i+1]) * k)
			dst.Pix[i+2] = uint8(float64(dst.Pix[i+2]) * k)
		}
	}
}

// cursor is the pointer sprite for k pixels a DIP.
func (r *demoReel) cursor(k float64) demoSprite {
	key := int(math.Round(k * 1000))
	if sp, ok := r.cursors[key]; ok {
		return sp
	}
	img, pad := demoCursorSprite(r.t, k)
	sp := demoSprite{img, pad}
	r.cursors[key] = sp
	return sp
}

// rest puts the pointer at x, y before the first frame, as the recordings
// parked it before they started.
func (r *demoReel) rest(x, y float32) {
	r.x, r.y = x, y
	r.tt.MoveTo(ui.Point{X: x, Y: y})
	settle(r.tt)
}

// step moves the clock one frame on, lands what that frame started, and
// writes it with the pointer over it.
func (r *demoReel) step() {
	// The app is drawn as it is at this frame's time, on its own clock.
	// Every frame the tester makes moves that clock 16ms (Frame), input
	// included, so a frame runs only as many as bring it up to the
	// frame's time: Advance(demoFrame) and a settle moved it 50ms or more
	// a frame, and the app ran three times and more the video's speed
	// (the caret blinked every 8 frames, not 32).
	r.track()
	v := r.view(r.n)
	// A push-in draws the app at the scale of its larger end for the whole
	// move, and each frame is that drawing resampled down to the view's.
	// SetScale runs a frame of the app's clock and the settle after it
	// more, so a new scale every frame ran the app three and four times the
	// video's speed through every push-in (the palette's empty field
	// blinked every 8 frames, not 32). Now the scale changes twice a move,
	// and before the frame's time is made up, so what it ran counts.
	if k := r.drawScale(); k != r.scale {
		r.scale = k
		r.tt.SetScale(float32(k)) // the covers it decodes again land below
	}
	due := r.t0.Add(time.Duration(r.n+1) * demoFrame)
	for r.ctx.Now().Add(demoFrame / 2).Before(due) {
		settle(r.tt)
	}
	// Work in flight lands now, though the frame's time is made up: a
	// frame an input already ran (a scroll's, a glide's) has no settle to
	// wait on it, and the covers a scroll brings in stood gray for 76
	// frames, until some later frame happened to land them. The app shows
	// a cached cover as it decodes, and so does the demo. One frame lands
	// what has answered; what that asks for lands on the next, so a chain
	// of fetches doesn't run the app on past its animations in one frame
	// (a settle took the Stats page 838ms at once).
	if demoWorkPending() {
		demoLand(r.tt)
	}
	// What ran past it stays run: the covers a new scale reloads land a
	// frame each. Held back to the frame's time instead, the app would
	// stand still, frozen, until the frames caught up (two seconds of
	// "Searching…" in the palette's). A settle's own few frames past it
	// are made up for by the next frames' running none; only a jump is
	// taken as is.
	if ahead := r.ctx.Now().Sub(due); ahead > demoClockJump {
		r.t0 = r.t0.Add(ahead)
	}
	// The frame is the drawing moved by the view's offset; what the zoom
	// takes past the app's edge is the stage's black.
	draw.Draw(r.frame, r.frame.Bounds(), image.Black, image.Point{}, draw.Src)
	img := r.tt.Image()
	off := image.Pt(int(math.Round(v.tx*demoScale)), int(math.Round(v.ty*demoScale)))
	if f := demoScale * v.s / r.scale; math.Abs(f-1) < 1e-6 {
		draw.Draw(r.frame, img.Bounds().Add(off), img, img.Bounds().Min, draw.Src)
	} else {
		b := img.Bounds()
		dr := image.Rect(0, 0, int(math.Round(float64(b.Dx())*f)), int(math.Round(float64(b.Dy())*f))).Add(off)
		xdraw.BiLinear.Scale(r.frame, dr, img, b, xdraw.Src, nil)
	}
	r.vignette(r.frame, v)
	r.blurTexts(r.frame, v)

	// The pointer and its press are in the app, so they zoom with it.
	k := demoScale * v.s
	hx, hy := (float64(r.x)*v.s+v.tx)*demoScale, (float64(r.y)*v.s+v.ty)*demoScale
	if r.pressed >= 0 {
		if age := time.Duration(r.n-r.pressed) * demoFrame; age < demoPulse {
			demoPulseDisc(r.frame, hx, hy, k, float64(age)/float64(demoPulse))
		}
	}
	sp := r.cursor(k)
	at := image.Pt(int(math.Round(hx))-sp.pad, int(math.Round(hy))-sp.pad)
	draw.Draw(r.frame, sp.img.Bounds().Add(at), sp.img, image.Point{}, draw.Over)
	if _, err := r.in.Write(r.frame.Pix); err != nil {
		r.t.Fatalf("ffmpeg: %v", err)
	}
	r.n++
}

// drawScale is the scale the app is drawn at for this frame: the view's
// when the camera rests, the larger end's while it moves.
func (r *demoReel) drawScale() float64 {
	if r.zoomZ == 0 {
		return demoScale
	}
	if time.Duration(r.n-r.zoomAt)*demoFrame < demoZoomTime {
		return demoScale * math.Max(r.zoomFrom.s, r.zoomTo.s)
	}
	return demoScale * r.zoomTo.s
}

// demoWorkPending reports background work in flight, or answered and not
// yet landed.
func demoWorkPending() bool { return curFlight.Load().n.Load() > 0 || len(testUpdates) > 0 }

// demoLand waits for the background work in flight, as long as
// demoLandLimit, lands what has answered, and runs one frame to show it.
func demoLand(tt *ui.Tester) {
	f := curFlight.Load()
	limit := time.After(demoLandLimit)
wait:
	for f.n.Load() > 0 {
		select {
		case <-ended:
		case <-limit:
			break wait
		}
	}
	for {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			continue
		default:
		}
		break
	}
	tt.Frame()
}

// demoLandLimit is how long a frame waits on work in flight: a decode or a
// fixture read is milliseconds, and work that waits on the window itself
// lands on a later frame instead.
const demoLandLimit = 2 * time.Second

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
		r.tt.MoveTo(ui.Point{X: r.x, Y: r.y})
		r.step()
	}
}

func demoEaseInOut(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

// click presses where the pointer is, holds for hold, and lets go.
func (r *demoReel) click(hold time.Duration) {
	r.tt.Press(ui.Point{X: r.x, Y: r.y}, 0)
	r.pressed = r.n
	r.wait(hold)
	r.tt.Release(ui.Point{X: r.x, Y: r.y})
}

// handOff is the hand off the mouse: whatever comes under the pointer while
// it rests (a page arriving, a list scrolling) doesn't light up until the
// next glide moves it on purpose. The app is told the pointer is in the
// page's left gutter (demoScrollX), where nothing lights, and the frame
// still draws it where it was. (The app itself lights what comes under a
// resting pointer; this is the demo's choice, not the app's.)
func (r *demoReel) handOff() { r.tt.MoveTo(ui.Point{X: demoScrollX, Y: r.y}) }

// scroll moves the page dy DIPs where the pointer is, in one motion over d:
// a precise scroll, as a touchpad's, that eases in, builds, and coasts to a
// stop with a long tail (cubic-bezier(0.45, 0, 0.2, 1)), each frame taking
// its share.
//
// The scroll is sent from the gutter too, as a scroll's position is where
// the app looks for hover (handOff).
func (r *demoReel) scroll(dy float32, d time.Duration) {
	r.handOff()
	n := max(1, demoFrames(d))
	ease := func(t float64) float64 { return demoBezier(0.45, 0, 0.2, 1, t) }
	for i := 1; i <= n; i++ {
		step := float64(dy) * (ease(float64(i)/float64(n)) - ease(float64(i-1)/float64(n)))
		r.tt.Scroll(ui.Point{X: demoScrollX, Y: r.y}, 0, float32(step))
		r.step()
	}
}

// scrollAt scrolls dy DIPs at x, y, as scroll does, with the drawn pointer
// left where it is: for a list the frame shows while the pointer is out of
// it (the Now playing panel, pushed in on).
func (r *demoReel) scrollAt(x, y, dy float32, d time.Duration) {
	n := max(1, demoFrames(d))
	ease := func(t float64) float64 { return demoBezier(0.45, 0, 0.2, 1, t) }
	for i := 1; i <= n; i++ {
		step := float64(dy) * (ease(float64(i)/float64(n)) - ease(float64(i-1)/float64(n)))
		r.tt.Scroll(ui.Point{X: x, Y: y}, 0, float32(step))
		r.step()
	}
}

// waitFor holds until something labeled or showing s shows, for at most
// limit, and then for after more: for what the app loads, which on the
// window's clock takes as long as it does in the app.
func (r *demoReel) waitFor(s string, limit, after time.Duration) {
	r.t.Helper()
	for end := r.n + demoFrames(limit); ; r.step() {
		if _, ok := r.tt.Find(s); ok {
			break
		}
		if r.n >= end {
			r.t.Fatalf("demo: nothing shows %q after %v", s, limit)
		}
	}
	r.wait(after)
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

// demoCursorSprite is the pointer at k pixels a DIP over its shadow, and the
// margin around the glyph the shadow takes. The glyph is 88 pixels, so it
// is drawn down, or at a zoom past 1.7 a little up.
func demoCursorSprite(t *testing.T, k float64) (*image.RGBA, int) {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(demoCursorPNG))
	if err != nil {
		t.Fatal(err)
	}
	size := int(math.Round(demoCursorDIP * k))
	glyph := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(glyph, glyph.Bounds(), src, src.Bounds(), xdraw.Src, nil)

	// drop-shadow(0 1px 2px): offset one DIP down, a blur whose standard
	// deviation is one DIP (half the radius CSS gives), 55% black.
	pad := int(math.Ceil(4 * k))
	drop := int(math.Round(k))
	sprite := image.NewRGBA(image.Rect(0, 0, size+2*pad, size+2*pad))
	w := sprite.Bounds().Dx()
	alpha := make([]float64, w*w)
	for y := range size {
		for x := range size {
			alpha[(y+pad+drop)*w+x+pad] = float64(glyph.RGBAAt(x, y).A) / 255
		}
	}
	alpha = demoGaussian(alpha, w, k)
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

// demoPulseDisc draws the press's disc at its age, 0 to 1 of demoPulse, for
// a pointer whose hotspot is at pixel hx, hy, k pixels a DIP.
func demoPulseDisc(dst *image.RGBA, hx, hy, k, age float64) {
	e := demoBezier(0, 0, 0.58, 1, age) // ease-out
	radius := demoCursorDIP / 2 * (demoPulseFrom + (demoPulseTo-demoPulseFrom)*e) * k
	opacity := 0.5 * (1 - e)
	cx, cy := hx+demoPulseOff*k, hy+demoPulseOff*k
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

// demoBezier is CSS's cubic-bezier(x1, y1, x2, y2), solved for the progress
// at time t.
func demoBezier(x1, y1, x2, y2, t float64) float64 {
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
	return bez((lo+hi)/2, y1, y2)
}

// still writes the last frame as the view has it, without the pointer.
func (r *demoReel) still(path string) {
	r.t.Helper()
	v := r.view(r.n - 1)
	img := image.NewRGBA(r.frame.Bounds())
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	app := r.tt.Image()
	off := image.Pt(int(math.Round(v.tx*demoScale)), int(math.Round(v.ty*demoScale)))
	draw.Draw(img, app.Bounds().Add(off), app, app.Bounds().Min, draw.Src)
	r.vignette(img, v)
	r.blurTexts(img, v)
	f, err := os.Create(path)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		r.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		r.t.Fatal(err)
	}
}

// blurTexts blurs, in dst drawn with the view v, what r.blur names, past
// reading: what the page shows is that there are lyrics, and where, not
// what they say.
func (r *demoReel) blurTexts(dst *image.RGBA, v demoView) {
	if r.blur == nil {
		return
	}
	k := demoScale * v.s
	for _, b := range r.blur() {
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		const pad = 6.0 // DIPs: the glyphs' ink past their box
		x0 := (float64(b.X)-pad)*k + v.tx*demoScale
		y0 := (float64(b.Y)-pad)*k + v.ty*demoScale
		x1 := (float64(b.X+b.W)+pad)*k + v.tx*demoScale
		y1 := (float64(b.Y+b.H)+pad)*k + v.ty*demoScale
		rect := image.Rect(int(x0), int(y0), int(math.Ceil(x1)), int(math.Ceil(y1))).Intersect(dst.Bounds())
		demoBoxBlur(dst, rect, int(math.Round(6*k)), 3)
	}
}

// demoBoxBlur blurs rect of dst in place: passes of a box blur of the given
// radius, across then down, which together are close to a gaussian.
func demoBoxBlur(dst *image.RGBA, rect image.Rectangle, radius, passes int) {
	if rect.Empty() || radius < 1 {
		return
	}
	w, h := rect.Dx(), rect.Dy()
	buf := make([]float64, w*h*4)
	for y := range h {
		for x := range w {
			o := dst.PixOffset(rect.Min.X+x, rect.Min.Y+y)
			for c := range 4 {
				buf[(y*w+x)*4+c] = float64(dst.Pix[o+c])
			}
		}
	}
	tmp := make([]float64, max(w, h)*4)
	line := func(get func(i int) int, n int) {
		// A running sum over the window, which slides one place a step.
		var sum [4]float64
		for j := 0; j <= min(n-1, radius); j++ {
			o := get(j)
			for c := range 4 {
				sum[c] += buf[o+c]
			}
		}
		for i := range n {
			lo, hi := max(0, i-radius), min(n-1, i+radius)
			cnt := float64(hi - lo + 1)
			for c := range 4 {
				tmp[i*4+c] = sum[c] / cnt
			}
			if out := i - radius; out >= 0 {
				o := get(out)
				for c := range 4 {
					sum[c] -= buf[o+c]
				}
			}
			if in := i + radius + 1; in < n {
				o := get(in)
				for c := range 4 {
					sum[c] += buf[o+c]
				}
			}
		}
		for i := range n {
			copy(buf[get(i):get(i)+4], tmp[i*4:i*4+4])
		}
	}
	for range passes {
		for y := range h {
			line(func(i int) int { return (y*w + i) * 4 }, w)
		}
		for x := range w {
			line(func(i int) int { return (i*w + x) * 4 }, h)
		}
	}
	for y := range h {
		for x := range w {
			o := dst.PixOffset(rect.Min.X+x, rect.Min.Y+y)
			for c := range 4 {
				dst.Pix[o+c] = uint8(math.Round(buf[(y*w+x)*4+c]))
			}
		}
	}
}

// focus moves the view, over demoZoomTime, onto b (the app's DIPs) with
// pad around it: as far in as fits it, up to demoFocusMax, centered on it,
// and kept inside the app's edges, so the frame is all app. The spotlight
// demos run at a site column's width, where the whole window's text is too
// small to read (aria.fm-i1wl.1); this is how they show the part that
// matters.
func (r *demoReel) focus(b ui.Rect, pad float32) {
	x0, y0 := max(0, float64(b.X-pad)), max(0, float64(b.Y-pad))
	x1, y1 := min(demoW, float64(b.X+b.W+pad)), min(demoH, float64(b.Y+b.H+pad))
	z := min(demoW/(x1-x0), demoH/(y1-y0), demoFocusMax)
	z = max(z, 1)
	tx := demoW/2 - (x0+x1)/2*z
	ty := demoH/2 - (y0+y1)/2*z
	tx = min(0, max(tx, demoW-demoW*z))
	ty = min(0, max(ty, demoH-demoH*z))
	r.zoomOn, r.camera = "", true
	r.zoomFrom = r.view(r.n)
	r.zoomTo = demoView{s: z, tx: tx, ty: ty}
	r.zoomZ, r.zoomAt = z, r.n
}

// wide moves the view back out to the whole window.
func (r *demoReel) wide() { r.focus(ui.Rect{W: demoW, H: demoH}, 0) }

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
	art := newSiteArt(siteArtRoot(t), os.Getenv("ARIA_SITE_FETCH_ART") == "1", siteImageHosts(data))
	open := func(t *testing.T) (*Shell, *ui.Tester) {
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

	// The palette: Search in the sidebar opens it and "bohemian" is typed,
	// a query whose answer everyone knows, Queen's at the top of it. The
	// catalog's results are the site snapshot's search["bohemian"].
	const demoQuery = "bohemian"
	t.Run("palette", func(t *testing.T) {
		s, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-palette.mkv"))
		r.zoomOn = "Command palette" // the dialog, labeled as its input is; Find has the dialog first
		r.rest(430, 330)
		r.wait(200 * time.Millisecond)
		x, y := r.center("Search")
		r.glide(x, y, 380*time.Millisecond)
		r.wait(140 * time.Millisecond)
		r.click(90 * time.Millisecond)
		if !s.paletteOpen {
			t.Fatal("demo: Search in the sidebar didn't open the palette")
		}
		// A list shows its scrollbar while the pointer is over it, and the
		// palette's list leaves the bar its room: without it the rows look
		// further from the right edge than they are. So the hand is over
		// the palette from the moment it opens, as if it had moved there,
		// and the bar comes with the results the moment they overflow. It
		// rests in the list's own padding, 5 DIPs in from the edge, which
		// no row reaches, overflowing or not (they stop 8 in, 18 once the
		// bar takes its room); the drawn pointer stays where it rests, out
		// of the pushed-in frame.
		settle(tt)
		dialog, ok := tt.Find("Command palette")
		if !ok {
			t.Fatal("demo: the palette isn't showing")
		}
		tt.MoveTo(ui.Point{X: dialog.X + dialog.W - 5, Y: dialog.Y + dialog.H*0.6})
		r.wait(780 * time.Millisecond)
		r.typeText(demoQuery, 140*time.Millisecond)
		r.wait(2400 * time.Millisecond)
		for _, want := range []string{"Bohemian Rhapsody", "Queen"} {
			if !tt.HasText(want) {
				t.Errorf("demo: the palette doesn't show %q for %q", want, demoQuery)
			}
		}
		if r.zoomZ == 0 {
			t.Fatal("demo: the palette never showed to push in on")
		}
		t.Logf("palette zoom settled at %.3f, offset %.1f,%.1f DIPs; it starts at %.3fs", r.zoomZ, r.zoomTo.tx, r.zoomTo.ty, float64(r.zoomStarted)/demoFPS)
		// The reduced-motion stand-in for this demo is where it ends: pushed in.
		r.still(filepath.Join(out, "shot-palette.png"))
		// The page blinks the caret on from here in CSS (the site's a659653),
		// in phase with this last frame.
		t.Logf("demo-palette.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	// The artist page into an album: Noah Kahan's page, its hero and
	// shader, down to the Albums row, into The Great Divide: The Last Of
	// The Bugs, down its tracks to Porch Light, and its play button.
	t.Run("artist", func(t *testing.T) {
		const (
			artistID = "2RQXRUsr4IW1f3mKyKsy4B"
			track    = "Porch Light"
			trackNo  = "13"
			albumID  = "0TSynllAnze7KMhv6J7W18"
		)
		s, tt := open(t)
		s.navigate(route{kind: "artist", id: artistID})
		settle(tt)
		tt.Advance(2 * time.Second) // the page's fetches, the hero's fade-in
		settle(tt)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-artist.mkv"))
		r.rest(1010, 210) // over the hero, clear of the lists
		r.still(filepath.Join(out, "shot-artist.png"))
		r.wait(700 * time.Millisecond)

		// Down to the Albums row. The album is its first card; its title is
		// also a link in the Popular list above, so the card is found from
		// the row's heading: the cover sits under it, at the row's start.
		r.scroll(360, 1400*time.Millisecond)
		r.wait(250 * time.Millisecond)
		h, ok := tt.Find("Albums")
		if !ok {
			t.Fatal("demo: the artist page shows no Albums row")
		}
		r.glide(h.X+118, h.Y+162, 520*time.Millisecond)
		r.wait(160 * time.Millisecond)
		r.click(80 * time.Millisecond)
		r.handOff() // the album arrives under a resting pointer
		r.wait(1100 * time.Millisecond)
		if !tt.HasText("End of August") { // the album's first track, on no artist-page list
			t.Fatal("demo: the cover didn't open the album")
		}

		// Down the tracks to Porch Light, then onto its number, which turns
		// into the play button under the pointer.
		// Playing a row centers it (the app follows the playing row), so
		// the wheel brings Porch Light to the middle first and nothing moves
		// under the pointer when it plays. Rows are measured, not assumed:
		// track 13 is eleven row pitches below track 2. Not from track 1:
		// the list's first row is taller than the rest (63 DIPs to 54),
		// and a pitch taken across it overshot by a row and a half.
		_, ok1 := tt.Find("End of August")
		second, ok2 := tt.Find("Doors")
		no2, ok3 := tt.Find("2")
		no3, ok4 := tt.Find("3")
		if !ok1 || !ok2 || !ok3 || !ok4 {
			t.Fatal("demo: the album's first rows aren't showing")
		}
		pitch := no3.Y - no2.Y
		// The middle of the list's own box, which the app centers in.
		st := pageState(s, route{kind: "album", id: albumID}, func() *albumState { return nil })
		if st == nil || st.frostView.H == 0 {
			t.Fatal("demo: the album page's list has no box yet")
		}
		mid := st.frostView.Y + st.frostView.H/2
		down := second.Y + 11*pitch + second.H/2 - mid
		r.scroll(down, 1500*time.Millisecond)
		r.wait(300 * time.Millisecond)
		// The row's number, which the play button takes the place of on
		// hover. The title is the row's label, so Find(track) is the row.
		if row, ok := tt.Find(track); !ok || row.Y+row.H > demoH-90 {
			t.Fatalf("demo: %s isn't in view above the bar (%v)", track, row)
		}
		x, y := r.center(trackNo)
		r.glide(x, y, 560*time.Millisecond)
		r.wait(320 * time.Millisecond)
		r.click(80 * time.Millisecond)
		before, _ := tt.Find(track)
		r.wait(2200 * time.Millisecond)
		if after, _ := tt.Find(track); math.Abs(float64(after.Y-before.Y)) > 2 {
			t.Errorf("demo: %s moved %.0f DIPs under the pointer when it played", track, after.Y-before.Y)
		}
		if s.st.track == nil || s.st.track.Name != track {
			t.Fatalf("demo: the bar isn't playing %s", track)
		}
		r.close()
		t.Logf("demo-artist.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	// The spotlights' demos run at a site column's width, so each pushes
	// in on what it is showing (focus). The regions are the app's DIPs at
	// the demo's 1360x850, read off its frames; what each demo must show is
	// checked as it goes. Each ends on the frame its still is, which is the
	// page's poster for it, so the page can loop it by fading back to the
	// poster (aria.fm-i1wl.1).
	var (
		// The panels are 320 wide in a 16:10 frame, so each is shown in
		// parts short enough to push in to demoFocusMax: what's beside
		// the panel then takes the least of the frame.
		barRight    = ui.Rect{X: 900, Y: 772, W: 460, H: 78}
		panelCover  = ui.Rect{X: 1041, Y: 0, W: 319, H: 345}
		panelLyrics = ui.Rect{X: 1041, Y: 345, W: 319, H: 235}
		panelEnd    = ui.Rect{X: 1041, Y: 425, W: 319, H: 345} // scrolled to its end: the artist and the credits
		panelList   = ui.Rect{X: 1041, Y: 0, W: 319, H: 340}
	)

	// Stats: the rail's Stats opens the page over the listener's made-up
	// history of the snapshot's songs (siteStats): in on the totals, then
	// on the ranges as six months is chosen, then down to the top tracks.
	t.Run("stats", func(t *testing.T) {
		s, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-stats.mkv"))
		r.rest(700, 420)
		r.wait(300 * time.Millisecond)
		x, y := r.center("Stats")
		r.glide(x, y, 520*time.Millisecond)
		r.wait(140 * time.Millisecond)
		r.click(80 * time.Millisecond)
		if s.nav.current().kind != "stats" {
			t.Fatal("demo: Stats in the rail didn't open the page")
		}
		r.glide(560, 95, 500*time.Millisecond) // beside the title, over nothing that shows a tooltip
		r.wait(200 * time.Millisecond)
		r.focus(ui.Rect{X: 80, Y: 60, W: 830, H: 275}, 12) // the title, the tabs, minutes, plays and tracks
		r.wait(2000 * time.Millisecond)
		x, y = r.center("6 months")
		r.focus(ui.Rect{X: 690, Y: 115, W: 640, H: 220}, 8) // the ranges over the cards they change
		r.glide(x, y, 700*time.Millisecond)
		r.wait(200 * time.Millisecond)
		r.click(80 * time.Millisecond)
		r.wait(1800 * time.Millisecond)
		r.wide()
		r.glide(700, 520, 600*time.Millisecond)
		r.scroll(640, 1500*time.Millisecond)
		if !tt.HasText("Top albums") {
			t.Error("demo: the scroll didn't reach the top albums")
		}
		r.glide(700, 440, 300*time.Millisecond)            // into the gap above the albums
		r.focus(ui.Rect{X: 80, Y: 160, W: 620, H: 250}, 8) // the top tracks' first column
		r.wait(2600 * time.Millisecond)
		r.still(filepath.Join(out, "shot-stats.png"))
		r.close()
		t.Logf("demo-stats.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	// Now playing: in on the bar, whose button opens the panel; then up its
	// cover and down to the lyrics (blurred, r.blur), the artist and the
	// credits.
	t.Run("nowplaying", func(t *testing.T) {
		_, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-nowplaying.mkv"))
		// The lyrics card's lines: everything between its heading's row
		// (Show lyrics) and the artist card (Open artist), across the
		// panel's cards. Not line by line: a line found by its words
		// was missed where the same words show twice.
		r.blur = func() []ui.Rect {
			show, ok1 := tt.Find("Show lyrics")
			open, ok2 := tt.Find("Open artist")
			if !ok1 || !ok2 {
				return nil
			}
			// The blur reaches 6 DIPs past this, so it starts 10 below
			// Show lyrics, clear of its descenders.
			top, bottom := show.Y+show.H+10, open.Y-26
			return []ui.Rect{{X: panelCover.X + 22, Y: top, W: show.X + show.W - panelCover.X - 22, H: bottom - top}}
		}
		r.rest(1192, 690) // straight above the button, crossing no other on the way
		r.wait(400 * time.Millisecond)
		r.focus(barRight, 0)
		x, y := r.center("Toggle now playing")
		r.glide(x, y, 900*time.Millisecond)
		r.wait(200 * time.Millisecond)
		r.click(80 * time.Millisecond)
		r.wait(250 * time.Millisecond)
		if _, ok := tt.Find("Now playing"); !ok {
			t.Fatal("demo: the panel isn't showing")
		}
		r.focus(panelCover, 0)
		// Off the button and out of the frame, to the rail's empty middle:
		// beside everything the panel's push-ins show, and over nothing
		// that lights (a list row would, under it).
		r.glide(28, 520, 800*time.Millisecond)
		r.wait(1600 * time.Millisecond)
		r.focus(panelLyrics, 0)
		r.wait(3200 * time.Millisecond)
		// Down the panel to its end, the credits card whole; scrolled at
		// the panel's scrollbar, where nothing lights.
		r.focus(panelEnd, 0)
		r.scrollAt(1354, 500, 400, 1300*time.Millisecond)
		r.wait(2600 * time.Millisecond)
		if !tt.HasText("About the artist") && !tt.HasText("ABOUT THE ARTIST") {
			t.Error("demo: the panel's artist card isn't showing")
		}
		if !tt.HasText("John Shanks") {
			t.Error("demo: the credits card doesn't show the song's producer")
		}
		r.still(filepath.Join(out, "shot-nowplaying.png"))
		r.close()
		t.Logf("demo-nowplaying.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	// Remote control: in on the bar, whose devices button lists the
	// account's devices; up to the list, where the song moves to the
	// kitchen speaker; back down to the bar, which says where it plays.
	t.Run("remote", func(t *testing.T) {
		const speaker = "Kitchen speaker"
		s, tt := open(t)
		r := newDemoReel(t, tt, filepath.Join(out, "demo-remote.mkv"))
		r.rest(1000, 600)
		r.wait(400 * time.Millisecond)
		r.focus(barRight, 0)
		x, y := r.center("Toggle devices")
		r.glide(x, y, 900*time.Millisecond)
		r.wait(200 * time.Millisecond)
		r.click(80 * time.Millisecond)
		r.wait(250 * time.Millisecond)
		r.focus(panelList, 0)
		r.waitFor("Play on "+speaker, 3*time.Second, 500*time.Millisecond)
		x, y = r.center("Play on " + speaker)
		r.glide(x, y, 650*time.Millisecond)
		r.wait(300 * time.Millisecond)
		r.click(80 * time.Millisecond)
		// The backend's word that the sound moved, as the real one sends
		// it once the speaker takes over; the canned fixture only records
		// the move.
		r.wait(300 * time.Millisecond)
		pbEmitter(s).Emit(app.WireEvent("playback:elsewhere", &types.Device{ID: "fixture-device-kitchen", Name: speaker, Type: "Speaker", IsActive: true}))
		r.wait(1500 * time.Millisecond)
		r.focus(barRight, 0)
		r.glide(1300, 700, 700*time.Millisecond) // out of the way of the bar
		r.wait(2200 * time.Millisecond)
		if _, ok := tt.Find("Toggle devices, playing on " + speaker); !ok {
			t.Fatalf("demo: the bar doesn't say it plays on %s", speaker)
		}
		r.still(filepath.Join(out, "shot-remote.png"))
		r.close()
		t.Logf("demo-remote.mkv: %d frames, %.2fs", r.n, float64(r.n)/demoFPS)
	})

	if m := art.Misses(); len(m) > 0 {
		t.Errorf("%d covers not in %s; run once with ARIA_SITE_FETCH_ART=1:\n  %s", len(m), siteArtRoot(t), strings.Join(m, "\n  "))
	}
}
