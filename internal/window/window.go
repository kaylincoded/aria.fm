package window

import (
	"aria.fm/internal/profile"
	"fmt"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The app's one window, and what happens when it closes.
//
// Everywhere but macOS closing it ends the app, as Electron's
// window-all-closed did (MyGo quits when the last window closes and nobody
// listens). On macOS the Electron shell kept running with no window, the
// music with it, and its activate handler made a new window when the Dock
// icon was clicked (electron/main.js; aria.fm-i24e.19.44). The native app
// does the same: the shell and the player outlive the window, and a new
// window draws the same shell.

// appWindow is what the app does with its window; *mygo.Window, or a fake
// in the tests.
type appWindow interface {
	// Update runs fn on the main thread and redraws. MyGo runs fn for a
	// window that has been closed too, which is what keeps the shell's
	// state current while macOS has no window open.
	Update(fn func())
	IsDestroyed() bool
	IsMinimized() bool
	Restore()
	Focus()
}

// Front is the window updates go to: the first one, until macOS
// closes it and the Dock opens another. Backend goroutines read it while
// the main thread replaces it, hence the atomic.
type Front struct {
	cur atomic.Pointer[windowBox]
	// open makes a window on the shell. Main thread only.
	open func() appWindow
}

// NewFront is the front window before it opens: bootstrap hands it to the
// steps, and Show opens it.
func NewFront() *Front { return &Front{} }

type windowBox struct{ w appWindow }

// update is the shell's update: run fn on the main thread and redraw
// whichever window is there now. The window exists before anything that
// updates it starts (main).
func (f *Front) update(fn func()) { f.cur.Load().w.Update(fn) }

// raise brings the app's window to the front, and opens one if there is
// none or it has been closed: the first window at startup, a second launch
// handing over, the Dock icon on macOS. Main thread only.
func (f *Front) raise() {
	if b := f.cur.Load(); b != nil && !b.w.IsDestroyed() {
		if b.w.IsMinimized() {
			b.w.Restore()
		}
		b.w.Focus()
		return
	}
	f.cur.Store(&windowBox{f.open()})
}

// appLifecycle is the part of mygo.App the window's lifetime hangs on.
type appLifecycle interface {
	OnWindowAllClosed(fn func()) (off func())
	OnActivate(fn func(hasVisibleWindows bool)) (off func())
}

// keepRunningWithoutWindows is electron/main.js's window-all-closed and
// activate. On macOS a listener for the last window closing is what stops
// MyGo from quitting (app.go, lastWindowClosed), so the red button and
// Window ▸ Close leave the app in the Dock with the music playing, and
// re-activating it with nothing showing puts a window back. Elsewhere it
// registers nothing and closing the window quits, as it did.
func keepRunningWithoutWindows(goos string, app appLifecycle, f *Front) {
	if goos != "darwin" {
		return
	}
	app.OnWindowAllClosed(func() {})
	app.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			f.raise()
		}
	})
}

// newMainWindow is electron/main.js's createWindow: 1280×800 on the
// theme's ground (black for aria.fm's own, aria.fm-4vgw.1),
// and on macOS no title bar, the traffic lights over the content
// (darwin.go). The 360×480 minimum is the native app's own.
func newMainWindow(s *Shell) *mygo.Window {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           profile.Title(),
		Width:           1280,
		Height:          800,
		MinWidth:        360,
		MinHeight:       480,
		BackgroundColor: windowGround(s),
		// Hidden and inset on macOS, as the Electron shell's
		// titleBarStyle "hiddenInset" was: no title bar, the traffic
		// lights over the content (darwin.go).
		TitleBarStyle: titleBarStyle(),
		Content:       ui.View(s.view),
	})
	// Each window tells the shell when it loses and regains the keyboard
	// focus, which is what stops the hero's shader field (shader.go).
	watchWindowFocus(w, s, s.update)
	s.windowOpening = true
	s.clip = systemClipboard{}
	return w
}

// windowGround is the color the window is made on, before its first frame
// paints: the theme the shell starts in (aria.fm-4vgw.1).
func windowGround(s *Shell) string {
	c := s.k.Background
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
