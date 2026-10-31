package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// CSS's backdrop-filter: blur(), which the palette's scrim (backdrop-blur-sm,
// 4px) and the zoom HUD (backdrop-blur-md, 12px) wear: what shows through
// the element is blurred, then its own translucent background lies over it.
// ui.Blur blurs an element, not what is behind it; a shader reading its
// backdrop is given it blurred (Options.BackdropBlur, a standard deviation
// in DIPs, as CSS's blur length is).
var backdropBlurField = shader.MustCompile(`package main

var Tint vec4 // the element's background: rgb, and its alpha

func Fragment(dst vec4, pos vec2) vec4 {
	back := backdropSample(pos).rgb
	return vec4(mix(back, Tint.rgb, Tint.a), 1.0)
}
`)

// backdropBlur gives e CSS's backdrop blur of sigma DIPs under bg, its
// background, which it also keeps as Background: where the frame draws on
// the CPU the shader draws nothing (it would run per pixel over the whole
// box), and the plain translucent background shows, as before. radius < 0
// rounds the box to a pill.
func backdropBlur(e ui.Element, sigma float32, bg ui.Color, radius float32) ui.Element {
	tint := []float32{float32(bg.R) / 255, float32(bg.G) / 255, float32(bg.B) / 255, float32(bg.A) / 255}
	return e.Background(bg).Draw(func(p *ui.Painter, r ui.Rect) {
		if !p.Accelerated() {
			return
		}
		rad := radius
		if rad < 0 {
			rad = min(r.W, r.H) / 2
		}
		backdropBlurField.Draw(p, r, shader.Options{
			Uniforms:     map[string]any{"Tint": tint},
			Radius:       rad,
			BackdropBlur: sigma,
		})
	})
}
