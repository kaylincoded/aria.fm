package window

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// darwinShell is v0.8.2's lib/platform isDarwinShell: on macOS the window's
// title bar is hidden and its traffic lights inset over the content, as the
// Electron shell's titleBarStyle "hiddenInset" did (electron/main.js). A
// variable so a test can draw the darwin layout anywhere.
var darwinShell = runtime.GOOS == "darwin"

// titleBandH is the one title band's height while the traffic lights show:
// the 50px drag strip the 0.8.x app's preload laid down, which the lights
// center in.
const titleBandH = 52

// titleBarStyle is the window's: hidden and inset on macOS, the platform's
// own frame elsewhere.
func titleBarStyle() mygo.TitleBarStyle {
	if darwinShell {
		return mygo.TitleBarHiddenInset
	}
	return mygo.TitleBarDefault
}

// readLights takes this frame's traffic lights: on macOS while they show
// (TitleBar is zero in full screen, where they hide), the top of the window
// is one title band, titleBandH tall in every mode, the same line across
// the sidebar's band and the back bar, and whatever starts at the window's
// left edge starts right of the lights (decided over the TSX's pt-10, which
// left the sidebar's band and the back bar different heights).
func (s *Shell) readLights() {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	s.lightsOn = darwinShell && bar.Height > 0
	s.lightsLeft = bar.Left
}

// brandBand sizes a band of brand chrome: h-10 with px of padding across,
// or, at the window's top while the lights show, the title band with the
// wordmark beside them, and a handle that drags the window — the 0.8.x
// preload's drag strip, which MyGo can't layer under the band's controls,
// so the band itself is the handle and its buttons, painted over it, keep
// their clicks.
func (s *Shell) brandBand(e ui.Element, px float32, atTop bool) ui.Element {
	if !atTop || !s.lightsOn {
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		return e.Height(bandH).PaddingX(px)
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	return e.Height(titleBandH).Padding(0, px, 0, s.lightsLeft+px).DragWindow()
}

// titleStrip reports whether the back bar runs across the whole window as
// the title band: with the sidebar a rail (or off-canvas), which is
// narrower than the lights, so the rail starts below the band.
func (s *Shell) titleStrip(w float32) bool {
	return s.lightsOn && w >= bpXS && s.sidebarCollapsed(w)
}
