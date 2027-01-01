package window

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// washOnCPU has the wash drawn in tests, where no GPU is.
func washOnCPU(t *testing.T) {
	was := washAccelerated
	washAccelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { washAccelerated = was })
}

// drawWash is w over its own gradient in a box w × h, as the window has it.
func drawWash(t *testing.T, w washStops, width, height int) *image.RGBA {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), w.fill()).Draw(func(p *ui.Painter, r ui.Rect) {
			if washAccelerated(p) {
				paintWash(p, r, w)
			}
		})
	}, float32(width), float32(height))
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt.Image()
}

// washAt is the exact color t of the way through w.
func washAt(w washStops, t float64) [3]float64 {
	lab := func(c style.Color) [3]float64 {
		o := theme.RgbToOklch(themeRGB(c))
		h := o.H * math.Pi / 180
		return [3]float64{o.L, o.C * math.Cos(h), o.C * math.Sin(h)}
	}
	a, b, f := lab(w.from), lab(w.via), t/float64(w.mid)
	if t > float64(w.mid) {
		a, b, f = b, lab(w.to), (t-float64(w.mid))/(1-float64(w.mid))
	}
	var m [3]float64
	for i := range m {
		m[i] = a[i] + (b[i]-a[i])*min(max(f, 0), 1)
	}
	c := theme.Oklch(m[0], math.Hypot(m[1], m[2]), math.Atan2(m[2], m[1])*180/math.Pi)
	return [3]float64{c[0] * 255, c[1] * 255, c[2] * 255}
}

// The wash has no bands (seen live on the dark Library page, where each
// shade was a stripe 20 to 45 pixels tall): every row averages to the color
// between two shades, and no pixel is further than a shade from it.
func TestGroundWashHasNoBands(t *testing.T) {
	washOnCPU(t)
	for name, w := range map[string]washStops{
		"dark":  {from: style.RGB(7, 8, 8), via: style.RGB(7, 8, 8), to: style.RGB(25, 24, 25), mid: coverWashStart},
		"light": {from: style.RGB(244, 236, 231), via: style.RGB(244, 236, 231), to: style.RGB(238, 220, 208), mid: coverWashStart},
	} {
		const width, height = 240, 600
		img := drawWash(t, w, width, height)
		worst, far := 0.0, 0.0
		for y := range height {
			want := washAt(w, (float64(y)+0.5)/height)
			var sum [3]float64
			for x := range width {
				c := img.RGBAAt(x, y)
				for i, v := range [3]uint8{c.R, c.G, c.B} {
					sum[i] += float64(v)
					far = max(far, math.Abs(float64(v)-want[i]))
				}
			}
			for i := range sum {
				worst = max(worst, math.Abs(sum[i]/width-want[i]))
			}
		}
		if worst > 0.2 {
			t.Errorf("%s: a row is %.2f of a shade off the color it stands for: bands", name, worst)
		}
		if far > 1.05 {
			t.Errorf("%s: a pixel is %.2f shades off", name, far)
		}
		// Flat where the pinned headers stand, so they show no seam.
		for y := range int(coverWashStart*height) - 1 {
			for x := range width {
				if c := img.RGBAAt(x, y); c.R != w.from.R || c.G != w.from.G || c.B != w.from.B {
					t.Fatalf("%s: %d,%d is %v on the plain ground %v", name, x, y, c, w.from)
				}
			}
		}
	}
}

// The glow is the one MyGo's gradient draws, but for the bands.
func TestGlowKeepsItsShape(t *testing.T) {
	w := washStops{from: style.RGB(60, 30, 24), via: style.RGB(30, 20, 18), to: style.RGB(8, 8, 8), mid: glowMid, round: true}
	plain := drawWash(t, w, 240, 160)
	washOnCPU(t)
	even := drawWash(t, w, 240, 160)
	for y := range 160 {
		for x := range 240 {
			a, b := plain.RGBAAt(x, y), even.RGBAAt(x, y)
			for _, d := range [3]int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
				if d < -2 || d > 2 {
					t.Fatalf("at %d,%d the glow is %v, and %v as a gradient", x, y, b, a)
				}
			}
		}
	}
}

// The window draws it: on the ground and the page over it while a cover
// tints them, on the lyrics view, and nowhere once the ground is plain.
func TestWindowDrawsItsWashEvenly(t *testing.T) {
	washOnCPU(t)
	was := paintWash
	var drawn []washStops
	paintWash = func(_ *ui.Painter, _ ui.Rect, w washStops) { drawn = append(drawn, w) }
	t.Cleanup(func() { paintWash = was })
	s, tt, _ := coverShell(t, 940, 710)
	if s.k.Wash == s.k.Background {
		t.Fatal("the fixture's cover does not tint the ground")
	}
	again := func(fn func()) (flat, round int) {
		drawn = nil
		edit(s, tt, fn)
		tt.Advance(2 * time.Second)
		settle(tt)
		for _, w := range drawn {
			if w.round {
				round++
			} else {
				flat++
			}
		}
		return flat, round
	}
	if flat, _ := again(func() { s.applyTheme(nativeLightTheme) }); flat < 2 {
		t.Errorf("a new theme drew the ground %d times, want the window's and the page's", flat)
	}
	if len(drawn) > 0 {
		if w := drawn[len(drawn)-1]; w.to != s.k.Wash || w.from != s.k.Background {
			t.Errorf("the ground was last drawn from %v to %v, want %v to %v", w.from, w.to, s.k.Background, s.k.Wash)
		}
	}
	if _, round := again(func() { s.lyricsOpen = true }); round == 0 {
		t.Error("the lyrics view's glow is not drawn")
	}
	again(func() { s.lyricsOpen = false; s.setCoverColor(false) })
	if flat, round := again(func() { s.applyTheme("builtin:catppuccin-mocha") }); flat+round > 0 {
		t.Errorf("a plain ground was drawn over %d times", flat+round)
	}
}
