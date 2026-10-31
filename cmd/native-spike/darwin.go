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

// brandBand sizes a top band: h-10 with px of padding across, or with inset
// (darwin, the band at the window's top) h-auto pt-10 pb-2, so its contents
// clear the traffic lights (aria.fm-air).
// Inset, the band is also where the window is dragged from: the
// preload's 50px drag strip, which MyGo can't layer under the band's
// controls, so the band itself is the handle and its buttons, painted over
// it, keep their clicks.
func brandBand(e ui.Element, px float32, inset bool) ui.Element {
	if !inset {
		return e.Height(bandH).PaddingX(px)
	}
	return e.Padding(40, px, 8, px).DragWindow()
}

// titleBarStyle is the window's: hidden and inset on macOS, the platform's
// own frame elsewhere.
func titleBarStyle() mygo.TitleBarStyle {
	if darwinShell {
		return mygo.TitleBarHiddenInset
	}
	return mygo.TitleBarDefault
}

// titleStrip reports whether the back bar runs as one title strip across
// the whole window, and the window controls' room it clears: on macOS with
// the sidebar a rail, the traffic lights are wider than the rail and would
// sit across its divider and the back bar's corner. Only while the lights
// show — in full screen TitleBar is zero and the layout is the usual one.
func (s *shell) titleStrip(c *ui.Context, w float32) (ui.TitleBar, bool) {
	bar := c.TitleBar()
	return bar, darwinShell && bar.Height > 0 && w >= bpXS && s.sidebarCollapsed(w)
}
