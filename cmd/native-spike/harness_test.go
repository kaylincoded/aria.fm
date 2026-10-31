package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The test harness every page's tests use.
//
//	s, tt, calls := newTestShell(t, 1280, 800, false)
//	s.navigate(route{kind: "album", id: "al-1"})
//	settle(tt)                      // let loads land and the frame redraw
//	shot(t, tt, "album-1280")       // writes $SPIKE_SHOTS/album-1280.png
//
// The fixture (fixture.go) answers the backend; add the methods a new page
// calls there.

// testUpdates carries work finished beside the main thread back to the
// test's goroutine, as Window.Update carries it to the main thread.
var testUpdates = make(chan func(), 1024)

func newTestShell(t *testing.T, w, h int, idle bool) (*shell, *ui.Tester, chan string) {
	t.Helper()
	registerFonts()
	calls := make(chan string, 64)
	f := newFixture()
	f.calls = calls
	s := newShell(f, func(fn func()) { testUpdates <- fn })
	testShell = s
	tt := ui.NewTester(s.view, w, h)
	loadFixture(s, tt.Now(), idle)
	settle(tt)
	return s, tt, calls
}

// testShell is the shell the last newTestShell made, which settle waits on.
var testShell *shell

// settleSteps caps the clock walk below at a page transition and a little:
// a stale flag must not hang a test.
const settleSteps = 20

// settle runs the frames and the finished background work until neither
// leaves more, then walks the clock while a page transition is in flight —
// mid-slide the page underneath is still in the window, and a test that
// looked then would find both its labels and the new page's (aria.fm-epux.9).
//
// The walk is bounded by navTransitioning, not by FramePending: a playing
// bar asks for frames for ever, so a wall-clock cap would run on every
// call and every test reading a clock of its own — a reconnect countdown,
// a timestamp — would drift by it. A test with nothing sliding pays no
// clock at all. settleMotion in motion_test.go is the one that waits on
// the bar and the rest.
func settle(tt *ui.Tester) {
	tt.Frame()
	quiet := 0
	for quiet < 3 {
		select {
		case fn := <-testUpdates:
			fn()
			tt.Frame()
			quiet = 0
		case <-time.After(20 * time.Millisecond):
			quiet++
		}
	}
	for i := 0; i < settleSteps && testShell != nil && testShell.navTransitioning; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

// next is the next call the UI made of the fixture.
func next(t *testing.T, calls chan string) string {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case c := <-calls:
			return c
		case fn := <-testUpdates:
			fn()
		case <-deadline:
			t.Fatal("the UI asked nothing of the backend")
			return ""
		}
	}
}

// shot writes the last frame to $SPIKE_SHOTS/<name>.png, when that is set,
// for looking at.
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SPIKE_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
