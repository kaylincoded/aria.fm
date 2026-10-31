package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The shader itself, run by MyGo's interpreter as on the CPU: over a hard
// black/white edge, its pixels near the edge come out between the two (the
// backdrop is blurred), and the tint lies over them at its alpha.
func TestBackdropBlurField(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(100).Height(100).Background(ui.RGB(0, 0, 0))
			ui.Box(c).Width(100).Height(100).Background(ui.RGB(255, 255, 255))
		})
		ui.Box(c).Absolute().Top(0).Left(0).Width(200).Height(100).Draw(func(p *ui.Painter, r ui.Rect) {
			backdropBlurField.Draw(p, r, shader.Options{
				Uniforms:     map[string]any{"Tint": []float32{1, 0, 0, 0.25}},
				BackdropBlur: 4,
			})
		})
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
