package main

import (
	"fmt"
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
//	shot(t, tt, "album-1280")       // writes $ARIA_SHOTS/album-1280.png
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
	settlesFor(t)
	tt := ui.NewTester(s.view, w, h)
	loadFixture(s, tt.Now(), idle)
	settle(tt)
	return s, tt, calls
}

// testShell is the shell the last newTestShell made, which settle waits on.
var testShell *shell

// testT is the running test, where its shell came from newTestShell: the
// one a settle that can't end is failed in.
var testT testing.TB

// settlesFor names t as the test settle fails, until it ends.
func settlesFor(t testing.TB) {
	testT = t
	t.Cleanup(func() {
		if testT == t {
			testT = nil
		}
	})
}

// settleLimit is how long settle lets background work go on landing before
// it calls the test stuck. Work that ends, however much of it, goes quiet
// well inside it; work that re-arms itself never does.
var settleLimit = 30 * time.Second

// settleStuck ends a settle that can't: it fails the running test, or,
// where the test made its shell some other way, panics with the same words
// so the trace names it. Either way the suite fails instead of spinning
// until go test's timeout (aria.fm-i24e.19.2).
var settleStuck = func(msg string) {
	if testT != nil {
		testT.Fatal(msg)
	}
	panic(msg)
}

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
//
// Background work that re-arms itself — a fetch asked for again by the
// frame its own failure drew — never goes quiet. settle gives it
// settleLimit and then fails the test (settleStuck); alive is the helper
// for measuring such work.
func settle(tt *ui.Tester) {
	tt.Frame()
	quiet := 0
	start := time.Now()
	for quiet < 3 {
		select {
		case fn := <-testUpdates:
			fn()
			tt.Frame()
			quiet = 0
			if time.Since(start) > settleLimit {
				settleStuck(fmt.Sprintf("settle: background work was still landing after %v, so it re-arms itself: "+
					"something is asked for again by the frame its own answer drew. alive() runs the window for a set time to count it.", settleLimit))
				return
			}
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

// shot writes the last frame to $ARIA_SHOTS/<name>.png, when that is set,
// for looking at.
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("ARIA_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// settle used to wait for ever on work that re-arms itself, so a request
// loop hung the suite until go test's timeout instead of failing the test
// that found it (aria.fm-i24e.19.2).
func TestSettleFailsWhenBackgroundWorkReArmsItself(t *testing.T) {
	_, tt, _ := newTestShell(t, 640, 480, true)
	defer func(d time.Duration, f func(string)) { settleLimit, settleStuck = d, f }(settleLimit, settleStuck)
	type stuck string
	settleLimit = 300 * time.Millisecond
	settleStuck = func(msg string) { panic(stuck(msg)) }
	// Each piece of work that lands sends the next, as a fetch retried
	// from the frame its failure drew does.
	stop := make(chan struct{})
	var rearm func()
	rearm = func() {
		go func() {
			select {
			case <-stop:
			case testUpdates <- rearm:
			}
		}()
	}
	rearm()
	var said string
	func() {
		defer func() {
			if r := recover(); r != nil {
				msg, ok := r.(stuck)
				if !ok {
					panic(r)
				}
				said = string(msg)
			}
		}()
		settle(tt)
	}()
	close(stop)
	discardUpdates()
	if said == "" {
		t.Fatal("settle returned as if the work had gone quiet")
	}
	// Work that ends is still waited out, however long one settle takes.
	n := 0
	var more func()
	more = func() {
		if n++; n < 50 {
			go func() { testUpdates <- more }()
		}
	}
	more()
	settle(tt)
	if n != 50 {
		t.Errorf("settle left work unfinished: %d of 50 pieces landed", n)
	}
}
