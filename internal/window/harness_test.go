package window

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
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

func newTestShell(t *testing.T, w, h int, idle bool) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	return newTestShellCover(t, w, h, idle, false)
}

// newTestShellCover is newTestShell with color from the cover on or off.
// Every test written before it (aria.fm-kw5t.1) reads the theme's own
// palette while a song plays, so the tests' fixture stores it off
// (covercolor_test.go's init), as a listener who switched it off would;
// the tests of the feature turn it on.
func newTestShellCover(t *testing.T, w, h int, idle, cover bool) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	RegisterFonts()
	newFlight()
	calls := make(chan string, 64)
	f := newFixture()
	quietCover(f, !cover)
	f.calls = calls
	s := newShell(f, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, w, h)
	f.stats.end = start
	fixtureOn(s, start, idle)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, calls
}

// quietCover stores color from the cover as off (or on) in a fixture's
// settings before the window reads them (newTestShellCover).
func quietCover(f *fixture, off bool) {
	f.GetSettings()
	f.settings.UI.CoverColorOff = off
}

// testDay is the time the window tests run at: noon on a Wednesday in the
// middle of a month, in the machine's own zone. They ran on the wall
// clock's day, and on the first days of 2027 eighteen of them failed in CI
// with nothing changed: "This year" had no plays, and two days ago was last
// month (aria.fm-qy0l). ARIA_TEST_DAY (2027-01-01) runs them on another day.
// It runs on from there as the wall clock does, which it is set apart from
// by testDayOff: wallNow is the same clock.
func testDay() time.Time { return time.Now().Add(testDayOff) }

var testDayOff = func() time.Duration {
	day := os.Getenv("ARIA_TEST_DAY")
	if day == "" {
		day = "2026-12-16"
	}
	d, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		panic("ARIA_TEST_DAY: " + err.Error())
	}
	return time.Until(d.Add(12 * time.Hour))
}()

func init() { wallNow = testDay }

// newTesterNow is a tester whose clock starts at testDay, which it returns:
// the fixture's dates are relative to it. The tester's clock then moves only
// with its frames.
func newTesterNow(t testing.TB, view func(), w, h int) (*ui.Tester, time.Time) {
	start := testDay()
	return newTesterAt(t, view, w, h, start), start
}

// newTesterAt is newTesterNow with the clock starting at start. The window
// closes as the test ends, as MyGo asks of a Tester whose view holds on to
// anything that lives on (Tester.Close); left open, each stayed in memory
// for the rest of the run (aria.fm-tcc6).
func newTesterAt(t testing.TB, view func(), w, h int, start time.Time) *ui.Tester {
	tt := ui.NewTesterWith(view, float32(w), float32(h), ui.TesterOptions{Now: start})
	t.Cleanup(tt.Close)
	return tt
}

// testNow is tt's clock now. It was a package map from each tester to its
// context's clock, which no test ever left: every window a test made, its
// frame buffers with it, lived until the binary ended, ~32 MB a test, and
// the suite outgrew the machine's memory (aria.fm-tcc6). MyGo's
// Tester.Now (beta.15) is the same clock.
func testNow(tt *ui.Tester) time.Time { return tt.Now() }

// fixtureOn loads the fixture into s on its window's main thread, as a
// handler, so the revision after it shows it.
func fixtureOn(s *Shell, now time.Time, idle bool) {
	s.post(func() {
		loadFixture(s, now, idle)
		s.touch()
	})
}

// poke runs fn in s's window as a handler, on the tester's next frame, and
// bumps the revision after it: what a test that sets Shell state directly
// does so the window shows it, as v0.11 showed it on the next frame. Then
// settle (aria.fm-gt8g).
func poke(s *Shell, fn func()) { s.post(s.act(fn)) }

// checksReactivity fails t, when it ends, on what 1.0 reports as a view
// that will not follow its state: a signal read once in a view body, an
// effect that depends on nothing, a write a binding owns
// (PORTING.md, aria.fm-gt8g).
func checksReactivity(t testing.TB, tt *ui.Tester) {
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked signal reads: %v", u)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			t.Errorf("effects that depend on nothing: %v", e)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			t.Errorf("writes to owned signals: %v", w)
		}
	})
}

// landUpdate lands a function a goroutine handed to update: posted to the
// window, it runs as a handler on the tester's next frame, as Window.Update
// runs it in the app. A test reading testUpdates itself lands what it takes
// with this, never by calling it (aria.fm-gt8g).
func landUpdate(fn func()) {
	if testPost != nil {
		testPost(fn)
		return
	}
	fn()
}

// testPost is the post of the Shell whose root was made last: what lands
// the work its goroutines hand to update, as a handler, in its window.
var testPost func(func())

// testShell is the shell the last newTestShell made, which settle waits on.
var testShell *Shell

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

// flight counts the background work (background, shell.go) one shell
// started and not yet ended. Each newTestShell starts a count of its own,
// so work an earlier test left held is not waited on by the next.
type flight struct{ n atomic.Int64 }

var (
	curFlight atomic.Pointer[flight]
	// ended wakes a settle waiting on work in flight when a piece ends.
	ended = make(chan struct{}, 1)
)

func init() {
	viewMade = func(s *Shell) { testPost = s.post }
	curFlight.Store(&flight{})
	fixtureHold = holdOn
	background = func(fn func()) {
		f := curFlight.Load()
		f.n.Add(1)
		go func() {
			defer func() {
				f.n.Add(-1)
				select {
				case ended <- struct{}{}:
				default:
				}
			}()
			fn()
		}()
	}
}

// newFlight starts the count settle waits on afresh.
func newFlight() { curFlight.Store(&flight{}) }

// Gates hold a fake backend call open on purpose, so a test can look at
// the window mid-load: the call waits in holdOn until the test lets it go,
// all at once with openGate or one call per letOne. While it waits, settle
// does not wait on it; both count it back in before they let go, so the
// settle after waits for its answer.
var gates struct {
	sync.Mutex
	held map[chan struct{}][]*heldCall
}

// heldCall is one call waiting at a gate, and the count it left.
type heldCall struct {
	f   *flight
	out bool // counted back in
}

// holdOn waits at gate until openGate or letOne, from background work.
func holdOn(gate chan struct{}) {
	gates.Lock()
	select {
	case <-gate: // open already, or a letOne waiting for a call
		gates.Unlock()
		return
	default:
	}
	c := &heldCall{f: curFlight.Load()}
	if c.f.n.Add(-1) < 0 {
		gates.Unlock()
		panic("holdOn: a held call outside background work, which settle does not count")
	}
	if gates.held == nil {
		gates.held = map[chan struct{}][]*heldCall{}
	}
	gates.held[gate] = append(gates.held[gate], c)
	gates.Unlock()
	select {
	case ended <- struct{}{}:
	default:
	}
	<-gate
	gates.Lock()
	if !c.out { // let go by a plain send or close: count it back in now
		c.out = true
		c.f.n.Add(1)
		q := gates.held[gate]
		for i := range q {
			if q[i] == c {
				gates.held[gate] = append(q[:i:i], q[i+1:]...)
				break
			}
		}
	}
	gates.Unlock()
}

// openGate lets go of every call held on gate, as close(gate) does.
func openGate(gate chan struct{}) {
	gates.Lock()
	defer gates.Unlock()
	for _, c := range gates.held[gate] {
		c.out = true
		c.f.n.Add(1)
	}
	delete(gates.held, gate)
	close(gate)
}

// letOne lets go of one call held on gate, as gate <- struct{}{} does,
// waiting for one to arrive if none is held yet.
func letOne(gate chan struct{}) {
	gates.Lock()
	if q := gates.held[gate]; len(q) > 0 {
		q[0].out = true
		q[0].f.n.Add(1)
		gates.held[gate] = q[1:]
	}
	gates.Unlock()
	gate <- struct{}{}
}

// settle runs the frames and the finished background work until no work
// is in flight and none is left to land, then walks the clock while a page
// transition is in flight — mid-slide the page underneath is still in the
// window, and a test that looked then would find both its labels and the
// new page's (aria.fm-epux.9).
//
// It waits on the work background started, counted, not on a stretch of
// quiet: work sends its answer before it ends, so once the count is zero
// everything that finished is in testUpdates, and settle returns as soon
// as that is drained (aria.fm-lbce). Work started with plain go is not
// waited on.
//
// The walk is bounded by a move of the page stack, not by Animating: a playing
// bar asks for frames for ever, so a wall-clock cap would run on every
// call and every test reading a clock of its own — a reconnect countdown,
// a timestamp — would drift by it. A test with nothing sliding pays no
// clock at all. settleMotion in motion_test.go is the one that waits on
// the bar and the rest.
//
// Background work that re-arms itself — a fetch asked for again by the
// frame its own failure drew — never ends, nor does work held that is
// never let go. settle gives either settleLimit and then fails the test
// (settleStuck); alive is the helper for measuring such work.
func settle(tt *ui.Tester) {
	// A test that wrote Shell state directly (s.navigate, s.nav.reset,
	// s.openPalette, a field), as v0.11 tests did, sees it shown: the
	// revision is bumped in the window, as a handler's write bumps it,
	// before the frame (reactive.go's touch, aria.fm-gt8g).
	if s := testShell; s != nil && s.post != nil {
		s.post(s.touch)
	}
	tt.Frame()
	f := curFlight.Load()
	deadline := time.Now().Add(settleLimit)
	stuck := func() {
		settleStuck(fmt.Sprintf("settle: background work was still in flight after %v (%d pieces): it re-arms itself, "+
			"something asked for again by the frame its own answer drew, or it is held and never let go. "+
			"alive() runs the window for a set time to count it.", settleLimit, f.n.Load()))
	}
	land := func(fn func()) bool {
		// Posted, it runs in the tester's window as a handler, on its
		// next frame.
		landUpdate(fn)
		tt.Frame()
		if time.Now().After(deadline) {
			stuck()
			return false
		}
		return true
	}
	for {
		select {
		case fn := <-testUpdates:
			if !land(fn) {
				return
			}
			continue
		default:
		}
		if f.n.Load() == 0 {
			// Work that ended between the look above and the count sent
			// its answer first: look once more.
			select {
			case fn := <-testUpdates:
				if !land(fn) {
					return
				}
				continue
			default:
			}
			break
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			stuck()
			return
		}
		select {
		case fn := <-testUpdates:
			if !land(fn) {
				return
			}
		case <-ended:
		case <-time.After(wait):
			stuck()
			return
		}
	}
	// A page transition still moving is let finish, so what a test reads
	// is the window at rest. Only a move of the stack since the last
	// settle walks the clock, and no further than the transition: a
	// playing bar animates for ever, so walking while anything animates
	// would drift every test that reads a clock of its own (a reconnect
	// countdown, a timestamp) by the walk on every settle (aria.fm-gt8g;
	// v0.11 walked while navTransitioning, which 1.0's stack no longer
	// sets).
	if sh := testShell; sh != nil && (settledNav.s != sh || settledNav.gen != sh.nav.gen) {
		settledNav.s, settledNav.gen = sh, sh.nav.gen
		for walked := time.Duration(0); walked < pageDur+32*time.Millisecond && tt.Animating(); walked += 16 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
		}
	}
	tt.Frame()
}

// settledNav is the stack move the last settle let finish.
var settledNav struct {
	s   *Shell
	gen int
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
			landUpdate(fn)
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
	limit, stuckWas := settleLimit, settleStuck
	defer func() { settleLimit, settleStuck = limit, stuckWas }()
	type stuck string
	settleLimit = 300 * time.Millisecond
	settleStuck = func(msg string) { panic(stuck(msg)) }
	// Each piece of work that lands sends the next, as a fetch retried
	// from the frame its failure drew does.
	stop := make(chan struct{})
	var rearm func()
	rearm = func() {
		background(func() {
			select {
			case <-stop:
			case testUpdates <- rearm:
			}
		})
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
	// Work that ends is still waited out, however long one settle takes:
	// under the usual limit, not the 300ms that made the loop above fail
	// fast, which 50 frames drawn under the race detector on busy cores
	// can outlast.
	settleLimit = limit
	n := 0
	var more func()
	more = func() {
		if n++; n < 50 {
			background(func() { testUpdates <- more })
		}
	}
	more()
	settle(tt)
	if n != 50 {
		t.Errorf("settle left work unfinished: %d of 50 pieces landed", n)
	}
}
