package window

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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

// readLights follows the traffic lights: on macOS while they show
// (TitleBar is zero in full screen, where they hide), the top of the window
// is one title band, titleBandH tall in every mode, the same line across
// the sidebar's band and the back bar, and whatever starts at the window's
// left edge starts right of the lights (decided over the TSX's pt-10, which
// left the sidebar's band and the back bar different heights). The root
// calls it once; the lights are read as it is made and written again, with
// a revision, as they change (aria.fm-gt8g).
func (s *Shell) readLights() {
	bar := ui.Current().TitleBar()
	made := false
	ui.Watch(bar.Get, func(b, _ ui.TitleBar) {
		s.lightsOn = darwinShell && b.Height > 0
		s.lightsLeft = b.Left
		if made {
			s.touch()
		}
		made = true
	})
	// stripOn keeps titleStrip for what reads it outside a binding, the
	// tests among them; the views read titleStrip itself.
	ui.Watch(s.when(s.titleStrip), func(on, _ bool) { s.stripOn = on })
}

// brandBand sizes a band of brand chrome: h-10 with px of padding across,
// or, at the window's top while the lights show, the title band with the
// wordmark beside them, and a handle that drags the window — the 0.8.x
// preload's drag strip, which MyGo can't layer under the band's controls,
// so the band itself is the handle and its buttons, painted over it, keep
// their clicks. Which of the two it is follows the lights and atTop. The
// handle is given wherever the band can be at the top on macOS: in full
// screen, where the lights hide, there is no window to drag.
func (s *Shell) brandBand(e ui.Element, px float32, atTop func() bool) ui.Element {
	band, title := style.Of(style.Height(bandH), style.Padding(0, px, 0, px)), style.Height(titleBandH)
	e.Style(style.Dynamic(bind(s, func() style.Attr {
		if !atTop() || !s.lightsOn {
			return band
		}
		return style.Of(title, style.Padding(0, px, 0, s.lightsLeft+px))
	})))
	if darwinShell {
		e.DragWindow()
	}
	return e
}

// titleStrip reports whether the back bar runs across the whole window as
// the title band: with the sidebar a rail (or off-canvas), which is
// narrower than the lights, so the rail starts below the band. It reads
// Shell state, so it is read in a binding.
func (s *Shell) titleStrip() bool {
	return s.lightsOn && s.winW >= bpXS && s.sidebarCollapsed()
}
