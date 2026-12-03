package main

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

// fakeWindow stands in for *mygo.Window: Update runs fn at once (MyGo
// posts it to the main thread, for a closed window too), and the rest is
// recorded.
type fakeWindow struct {
	id                   int
	destroyed, minimized bool
	updates              int
	restored, focused    int
}

func (w *fakeWindow) Update(fn func())  { fn(); w.updates++ }
func (w *fakeWindow) IsDestroyed() bool { return w.destroyed }
func (w *fakeWindow) IsMinimized() bool { return w.minimized }
func (w *fakeWindow) Restore()          { w.minimized = false; w.restored++ }
func (w *fakeWindow) Focus()            { w.focused++ }

// fakeApp is mygo.App's lifecycle as MyGo runs it: closing the last
// window quits unless someone listens for it (app.go, lastWindowClosed).
type fakeApp struct {
	allClosed []func()
	activate  []func(bool)
	quit      bool
}

func (a *fakeApp) OnWindowAllClosed(fn func()) func() {
	a.allClosed = append(a.allClosed, fn)
	return func() {}
}
func (a *fakeApp) OnActivate(fn func(bool)) func() {
	a.activate = append(a.activate, fn)
	return func() {}
}

// closeLastWindow is the red button on the only window.
func (a *fakeApp) closeLastWindow(w *fakeWindow) {
	w.destroyed = true
	if len(a.allClosed) == 0 {
		a.quit = true
		return
	}
	for _, fn := range a.allClosed {
		fn()
	}
}

// clickDock is the Dock icon: macOS reports whether a window is showing.
func (a *fakeApp) clickDock(hasVisibleWindows bool) {
	for _, fn := range a.activate {
		fn(hasVisibleWindows)
	}
}

func newFakeFront() (*frontWindow, *[]*fakeWindow) {
	var made []*fakeWindow
	f := &frontWindow{}
	f.open = func() appWindow {
		w := &fakeWindow{id: len(made) + 1}
		made = append(made, w)
		return w
	}
	return f, &made
}

// *mygo.Window and mygo.App are what the fakes stand in for.
var (
	_ appWindow    = (*mygo.Window)(nil)
	_ appLifecycle = mygo.App
)

// On macOS closing the window leaves the app running, and the Dock icon
// brings a window back on the same shell (aria.fm-i24e.19.44). The native
// app registered nothing, so MyGo quit and the music stopped; Electron on
// macOS kept its sidecar playing and re-created the window on activate.
func TestMacKeepsRunningWithoutAWindow(t *testing.T) {
	front, made := newFakeFront()
	app := &fakeApp{}
	front.raise()
	keepRunningWithoutWindows("darwin", app, front)
	first := (*made)[0]

	app.closeLastWindow(first)
	if app.quit {
		t.Fatal("closing the window quit the app: nothing listens for the last window closing")
	}

	// The player goes on reporting while there is no window, and the
	// shell has to take it in, or the window that comes back shows the
	// track that was playing when the old one closed.
	state := "track one"
	front.update(func() { state = "track two" })
	if state != "track two" {
		t.Fatal("an update sent with no window open was dropped")
	}
	if len(*made) != 1 {
		t.Fatalf("an update opened a window: %d", len(*made))
	}

	app.clickDock(false)
	if len(*made) != 2 {
		t.Fatalf("the Dock icon made %d windows in all, want a second one", len(*made))
	}
	second := (*made)[1]
	front.update(func() {})
	if second.updates != 1 {
		t.Errorf("updates still go to the closed window (%d reached the new one)", second.updates)
	}

	// Clicked again with the window showing: nothing new.
	app.clickDock(true)
	if len(*made) != 2 || second.focused != 0 {
		t.Errorf("the Dock icon with a window showing: %d windows, focused %d times", len(*made), second.focused)
	}
	// Minimized to the Dock, macOS says nothing is visible: the same
	// window comes back, not a third.
	second.minimized = true
	app.clickDock(false)
	if len(*made) != 2 || second.restored != 1 || second.focused != 1 {
		t.Errorf("a minimized window: %d windows, restored %d, focused %d", len(*made), second.restored, second.focused)
	}
}

// Everywhere else closing the window quits, as Electron's
// window-all-closed did off macOS: nothing is registered, so MyGo's own
// rule applies.
func TestOtherPlatformsQuitWithTheWindow(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		front, made := newFakeFront()
		app := &fakeApp{}
		front.raise()
		keepRunningWithoutWindows(goos, app, front)
		if len(app.allClosed) != 0 || len(app.activate) != 0 {
			t.Errorf("%s: registered %d close and %d activate listeners", goos, len(app.allClosed), len(app.activate))
		}
		app.closeLastWindow((*made)[0])
		if !app.quit {
			t.Errorf("%s: closing the window left the app running", goos)
		}
	}
}

// A second launch hands over to the first: its window comes forward,
// restored if it was minimized. On macOS, with the window closed, that is
// a new window.
func TestSecondLaunchRaisesTheWindow(t *testing.T) {
	front, made := newFakeFront()
	front.raise()
	w := (*made)[0]
	w.minimized = true
	front.raise()
	if w.restored != 1 || w.focused != 1 || len(*made) != 1 {
		t.Errorf("minimized: restored %d, focused %d, %d windows", w.restored, w.focused, len(*made))
	}
	front.raise()
	if w.restored != 1 || w.focused != 2 {
		t.Errorf("showing: restored %d, focused %d", w.restored, w.focused)
	}
	w.destroyed = true
	front.raise()
	if len(*made) != 2 {
		t.Errorf("closed: %d windows, want a new one", len(*made))
	}
}

// Backend goroutines update the window while the main thread replaces it.
// Run with -race; without the atomic this is a data race on the window.
func TestUpdatesRaceAReopen(t *testing.T) {
	front := &frontWindow{}
	var mu sync.Mutex
	n := 0
	front.open = func() appWindow { return &countingWindow{mu: &mu, n: &n} }
	front.raise()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				front.update(func() {})
			}
		}()
	}
	for range 50 {
		front.cur.Load().w.(*countingWindow).destroy()
		front.raise()
	}
	wg.Wait()
	if n != 800 {
		t.Errorf("%d of 800 updates ran", n)
	}
}

type countingWindow struct {
	mu        *sync.Mutex
	n         *int
	destroyed bool
}

func (w *countingWindow) Update(fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn()
	*w.n++
}
func (w *countingWindow) destroy()          { w.mu.Lock(); w.destroyed = true; w.mu.Unlock() }
func (w *countingWindow) IsDestroyed() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.destroyed }
func (w *countingWindow) IsMinimized() bool { return false }
func (w *countingWindow) Restore()          {}
func (w *countingWindow) Focus()            {}

// The lifecycle is mounted: main opens its window through front, sends
// updates and second launches there, and registers the macOS rule on the
// real mygo.App.
func TestMainMountsTheWindowLifecycle(t *testing.T) {
	// The lifecycle is mounted by bootstrap's steps since aria.fm-supe.4.
	src, err := os.ReadFile("bootstrap.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"update := front.update",
		"front.open = func() appWindow { return newMainWindow(s) }",
		"mygo.App.OnSecondInstance(func([]string, string) { front.raise() })",
		"keepRunningWithoutWindows(runtime.GOOS, mygo.App, front)",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("bootstrap.go lacks %q", want)
		}
	}
}
