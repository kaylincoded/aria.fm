package main

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// darwinShell is lib/platform's isDarwinShell: on macOS the window's title
// bar is hidden and its traffic lights inset over the content, as the
// Electron shell's titleBarStyle "hiddenInset" did (main.go). A variable so
// a test can draw the darwin layout anywhere.
var darwinShell = runtime.GOOS == "darwin"

// titleBandH is the one title band's height while the traffic lights show:
// the preload's 50px drag strip, which the lights center in.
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
func (s *shell) readLights(c *ui.Context) {
	bar := c.TitleBar()
	s.lightsOn = darwinShell && bar.Height > 0
	s.lightsLeft = bar.Left
}

// brandBand sizes a band of brand chrome: h-10 with px of padding across,
// or, at the window's top while the lights show, the title band with the
// wordmark beside them, and a handle that drags the window — the preload's
// drag strip, which MyGo can't layer under the band's controls, so the band
// itself is the handle and its buttons, painted over it, keep their clicks.
func (s *shell) brandBand(e ui.Element, px float32, atTop bool) ui.Element {
	if !atTop || !s.lightsOn {
		return e.Height(bandH).PaddingX(px)
	}
	return e.Height(titleBandH).Padding(0, px, 0, s.lightsLeft+px).DragWindow()
}

// titleStrip reports whether the back bar runs across the whole window as
// the title band: with the sidebar a rail (or off-canvas), which is
// narrower than the lights, so the rail starts below the band.
func (s *shell) titleStrip(w float32) bool {
	return s.lightsOn && w >= bpXS && s.sidebarCollapsed(w)
}

// sideTooltip is Tooltip, MyGo's look and all, but to the element's right:
// for a control just under the title band, whose tip would otherwise go up
// into the band, under the traffic lights.
func (s *shell) sideTooltip(c *ui.Context, e ui.Element, text string) ui.Element {
	k := &s.k
	e.Description(text)
	ui.TooltipBase(c, e, func(tip ui.Element) {
		tip.MaxWidth(320).Padding(5, 8).Radius(5).Background(k.foreground).TextColor(k.background).
			FontSize(textXS+1).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.2))
		tip.Children(func() { ui.Text(c, text) })
		tip.AttachTo(e, ui.AnchorRight, ui.AnchorLeft).MarginStart(6)
	})
	return e
}
