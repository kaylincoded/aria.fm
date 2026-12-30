package window

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gpu runs backdropBlur's accelerated path for one test: MyGo's Tester
// never reports acceleration, and its interpreter runs the shader as on
// the CPU.
func gpu(t *testing.T) {
	accelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { accelerated = func(p *ui.Painter) bool { return p.Accelerated() } })
}

// Over a hard black/white edge, pixels near the edge come out between the
// two (the backdrop is blurred), and the tint lies over them at its alpha.
func TestBackdropBlurField(t *testing.T) {
	gpu(t)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(100), s.Height(100), s.Background(s.RGB(0, 0, 0)))
			ui.Box().Style(s.Width(100), s.Height(100), s.Background(s.RGB(255, 255, 255)))
		})
		backdropBlur(ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(200), s.Height(100)), 4, s.RGBA(255, 0, 0, 0.25), 0)
	}, 200, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	img := tt.Image()
	edge := img.RGBAAt(98, 50) // black side, 2px from the edge
	far := img.RGBAAt(20, 50)  // black side, far from it
	t.Logf("near edge %v, far %v", edge, far)
	if edge.G <= far.G+10 {
		t.Errorf("no blur across the edge: near %v, far %v", edge, far)
	}
	if far.R < 50 || far.R > 80 || far.G > 10 {
		t.Errorf("far from the edge %v, want black under a quarter of red (~64,0,0)", far)
	}
}

// Over flat white, black at 70% must leave 30% of the white (~77), as CSS's
// bg-black/70 over backdrop-blur does. Not 9% (~23): the tint laid twice,
// once as the element's Background, which the captured backdrop already
// holds, and again by the shader (aria.fm-i24e.17).
func TestBackdropBlurTintOnce(t *testing.T) {
	gpu(t)
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(200), s.Height(100), s.Background(s.RGB(255, 255, 255)))
		backdropBlur(ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(200), s.Height(100)), 4, s.RGBA(0, 0, 0, 0.7), 0)
	}, 200, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	px := tt.Image().RGBAAt(100, 50)
	t.Logf("center %v", px)
	if px.R < 67 || px.R > 87 {
		t.Errorf("white under black/70 came out %v, want ~77 (one 70%% tint)", px)
	}
}
