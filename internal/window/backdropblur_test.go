package window

import (
	"testing"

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
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(100).Height(100).Background(ui.RGB(0, 0, 0))
			ui.Box(c).Width(100).Height(100).Background(ui.RGB(255, 255, 255))
		})
		backdropBlur(ui.Box(c).Absolute().Top(0).Left(0).Width(200).Height(100), 4, ui.RGBA(255, 0, 0, 0.25), 0)
	}, 200, 100)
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
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(200).Height(100).Background(ui.RGB(255, 255, 255))
		backdropBlur(ui.Box(c).Absolute().Top(0).Left(0).Width(200).Height(100), 4, ui.RGBA(0, 0, 0, 0.7), 0)
	}, 200, 100)
	tt.Frame()
	px := tt.Image().RGBAAt(100, 50)
	t.Logf("center %v", px)
	if px.R < 67 || px.R > 87 {
		t.Errorf("white under black/70 came out %v, want ~77 (one 70%% tint)", px)
	}
}
