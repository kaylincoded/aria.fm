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

// brandBand sizes a top band: h-10 with px of padding across, or on darwin
// h-auto pt-10 pb-2, so its contents clear the traffic lights (aria.fm-air).
// On darwin the band is also where the window is dragged from: the
// preload's 50px drag strip, which MyGo can't layer under the band's
// controls, so the band itself is the handle and its buttons, painted over
// it, keep their clicks.
func brandBand(e ui.Element, px float32) ui.Element {
	if !darwinShell {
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
