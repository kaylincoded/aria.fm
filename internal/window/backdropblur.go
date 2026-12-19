package window

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// CSS's backdrop-filter: blur(), which the palette's scrim (backdrop-blur-sm,
// 8px) and the zoom HUD (backdrop-blur-md, 12px) wear: what shows through
// the element is blurred, then its own translucent background lies over it.
// ui.Blur blurs an element, not what is behind it; a shader reading its
// backdrop is given it blurred (Options.BackdropBlur, a standard deviation
// in DIPs, as CSS's blur length is).
//
// The backdrop MyGo captures already holds the element's own Background,
// the tint, so the shader lays nothing more over it: tinting again left the
// palette's black/70 at ~91% black (aria.fm-i24e.17). Blurring a backdrop
// under a flat tint equals tinting the blurred backdrop, so this is CSS's
// order of operations.
var backdropBlurField = shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(backdropSample(pos).rgb, 1.0)
}
`)

// accelerated is p.Accelerated, a variable so a test can run the GPU path:
// MyGo's Tester never reports acceleration.
var accelerated = func(p *ui.Painter) bool { return p.Accelerated() }

// backdropBlur gives e CSS's backdrop blur of sigma DIPs under bg, its
// background, which it also keeps as Background: where the frame draws on
// the CPU the shader draws nothing (it would run per pixel over the whole
// box), and the plain translucent background shows, as before. radius < 0
// rounds the box to a pill.
func backdropBlur(e ui.Element, sigma float32, bg s.Color, radius float32) ui.Element {
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Background(bg).Draw(func(p *ui.Painter, r ui.Rect) {
		if !accelerated(p) {
			return
		}
		rad := radius
		if rad < 0 {
			rad = min(r.W, r.H) / 2
		}
		backdropBlurField.Draw(p, r, shader.Options{
			Radius:       rad,
			BackdropBlur: sigma,
		})
	})
}
