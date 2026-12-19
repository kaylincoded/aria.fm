package window

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"aria.fm/internal/imgproxy"
	"aria.fm/internal/theme"
)

// fixturePalette is a cover's three stops, as lib/palette.ts extracts them:
// a tinted dark base and two accents.
var fixturePalette = palette{
	a: [3]float32{0.07, 0.035, 0.05},
	b: [3]float32{0.86, 0.22, 0.38},
	c: [3]float32{0.42, 0.30, 0.78},
}

// The field is a shader, so the only way to see it is to draw it: the Tester
// draws on the CPU, where the component itself stands aside, so this draws
// the compiled shader straight into a small rectangle. It proves the GLSL
// ported (MustCompile only checks the source) and gives a frame to compare
// with the 0.8.x app's canvas.
func TestShaderFieldDraws(t *testing.T) {
	RegisterFonts()
	stops := fixturePalette
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Draw(func(p *ui.Painter, r ui.Rect) {
			ambientField.Draw(p, r, shader.Options{Uniforms: map[string]any{
				"Time":    12.0,
				"ColorA":  stops.a[:],
				"ColorB":  stops.b[:],
				"ColorC":  stops.c[:],
				"Opacity": float32(1),
				"Screen":  float32(0),
			}})
		})
	}, 320, 180)
	tt.Frame()
	img := tt.Image()
	// The field is never flat: the pools put the accents somewhere.
	var lo, hi uint8 = 255, 0
	for y := 0; y < 180; y += 4 {
		for x := 0; x < 320; x += 4 {
			r, _, _, _ := img.At(x, y).RGBA()
			v := uint8(r >> 8)
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if hi-lo < 16 {
		t.Errorf("the field is flat: red runs %d..%d", lo, hi)
	}
	shot(t, tt, "shader-field")
}

// Hidden or paused, the backdrop costs nothing: it is never drawn, so it asks
// for no frames, and on the CPU it stands aside as the component does without
// WebGL.
func TestShaderBackdropIsFreeOnTheCPU(t *testing.T) {
	_, tt, _ := newTestShell(t, 800, 600, true)
	registerOverlay("shader-probe", func(s *Shell, _ float32) {
		s.shaderBackdrop("probe", &fixturePalette, true, 0.5)
	})
	defer func() {
		delete(overlays, "shader-probe")
		overlayOrder = overlayOrder[:len(overlayOrder)-1]
	}()
	settle(tt)
	if tt.FramePending() {
		t.Error("the backdrop asked for a frame where it draws nothing")
	}
}

// The colors ease toward a new palette and come to rest, as the component's
// per-frame lerp does, so reduced motion has something to stop at.
func TestShaderFieldSettles(t *testing.T) {
	f := &shaderField{cur: defaultPalette, target: fixturePalette}
	settled, steps := false, 0
	for ; steps < 400 && !settled; steps++ {
		settled = f.lerp(0.04)
	}
	if !settled {
		t.Fatalf("the field never settled: %v", f.cur)
	}
	for i := range 3 {
		if d := f.cur.b[i] - fixturePalette.b[i]; d > 0.002 || d < -0.002 {
			t.Errorf("channel %d came to rest at %v, want %v", i, f.cur.b[i], fixturePalette.b[i])
		}
	}
}

// FrostPanel: the blurred hero shows through the rows, lined up with the page
// behind rather than with the panel.
func TestFrostPanel(t *testing.T) {
	RegisterFonts()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	loadFixture(s, time.Now(), false)
	s.art.put("frost:fixture:hero", frostHero(t))
	var scroller ui.Element
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.k.Background), style.TextColor(s.k.Foreground), style.Font(fontSans)).Children(func() {
			sc := ui.ScrollView().Key("page").Style(style.Grow(1), style.Padding(24))
			scroller = sc
			sc.Children(func() {
				s.frostPanel("demo", "fixture:hero", scroller.Bounds(), 8, func() {
					for i := range 4 {
						s.trackRow("row-"+itoa(i), &fixtureSongs[i], trackRowOpts{}, 900)
					}
				})
			})
		})
	}, 900, 500)
	tt.Frame()
	tt.Frame() // the frost is placed from the frame before's layout
	if !tt.HasText("Sleeptalk") {
		t.Errorf("the panel didn't draw its rows: %q", tt.Texts())
	}
	shot(t, tt, "frost-panel")
}

// frostHero is the rendition the image proxy would serve for a hero
// (imgproxy.FrostRendition), run here on a stand-in cover that never goes
// through the proxy.
func frostHero(t *testing.T) *ui.Bitmap {
	t.Helper()
	const n = 320
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			c := theme.HSL(345+50*float64(y)/n, 60, 14+34*float64(y)/n)
			r, g, b := float64(c.R), float64(c.G), float64(c.B)
			if d := math.Hypot(float64(x-n/2), float64(y)-n*0.4); d < 52 {
				k := 1 - d/52
				r, g, b = r+(255-r)*k, g+(240-g)*k, b+(230-b)*k
			}
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	frosted, err := imgproxy.FrostRendition(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	out, err := ui.DecodeBitmap(frosted)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A page's first frames have no scroller box to place the frost by: the
// box is the frame before's, and the list wasn't there (a page new, or one
// held unbuilt under another and uncovered on Back). The panel still shows
// its frost there, as it does once the box is known: without it the panel
// showed its plain fill, darker, for those frames (aria.fm-6hos).
func TestFrostPanelShowsBeforeTheScrollerBoxIsKnown(t *testing.T) {
	RegisterFonts()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	loadFixture(s, time.Now(), false)
	white := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	s.art.put("frost:fixture:hero", ui.NewBitmap(white))
	var scroller ui.Element
	known := false
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(s.k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.k.Background), style.TextColor(s.k.Foreground), style.Font(fontSans)).Children(func() {
			sc := ui.ScrollView().Key("page").Style(style.Grow(1), style.Padding(24))
			scroller = sc
			stage := ui.Rect{}
			if known {
				stage = scroller.Bounds()
			}
			sc.Children(func() {
				s.frostPanel("demo", "fixture:hero", stage, 8, func() {
					for i := range 4 {
						s.trackRow("row-"+itoa(i), &fixtureSongs[i], trackRowOpts{}, 900)
					}
				})
			})
		})
	}, 900, 500)
	panel := func() color.RGBA {
		r, ok := tt.Find("Sleeptalk")
		if !ok {
			t.Fatalf("no row: %q", tt.Texts())
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 900
		// Between the title and the album, where only the panel paints.
		return img.RGBAAt(int((r.X+250)*sc), int((r.Y+r.H/2)*sc))
	}
	tt.Frame()
	before := panel()
	known = true
	tt.Frame()
	tt.Advance(time.Second) // any fade run out
	tt.Frame()
	after := panel()
	if d := int(after.R) - int(before.R); d > 3 || d < -3 {
		t.Errorf("the panel was %v with no scroller box and %v with one: the frost was missing until the box was known", before, after)
	}
}
