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
	tt := ui.NewTester(s.view, w, h)
	loadFixture(s, tt.Now(), idle)
	settle(tt)
	return s, tt, calls
}

// settle runs the frames and the finished background work until neither
// leaves more: what the window shows once loads have landed and motion
// has finished.
//
// The clock moves in display steps while a frame is pending, so a
// transition in flight — the page stack's slide, the bar's grow — finishes
// here instead of leaving the test looking at a half-played frame. A
// playing bar asks for frames for ever (aria.fm-epux.9), so the walk is
// capped at the longest of them: the bar's collapse, OUT_MS + SHRINK_MS.
const settleSteps = 30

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
	for i := 0; i < settleSteps && tt.FramePending(); i++ {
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
