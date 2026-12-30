package window

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// newCountingShell is newTestShell with the view builds counted, which is
// how the seek line's claim — that it glides from the painter and leaves
// the view alone — is read from outside (aria.fm-epux.9). A 1.0 view is
// made once; what v0.11 built a view for, 1.0 does by bumping the
// revision, which every binding on the Shell's state runs again after. So
// a build here is a revision (aria.fm-gt8g).
func newCountingShell(t *testing.T, w, h int) (*Shell, *ui.Tester, *int) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	builds := 0
	tt, start := newTesterNow(t, func() {
		s.view()
		ui.Watch(s.rev.Get, func(_, _ uint64) { builds++ })
	}, w, h)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, &builds
}

// settleMotion is settle plus the clock, for a test that wants the motion
// it started to have finished. settle itself does not move the clock: a
// playing bar asks for frames for ever, so the walk has to be capped by
// wall time rather than by what is still moving, and every test reading a
// clock of its own would drift by that cap on every call. The cap is the
// longest transition in the app, the bar's collapse (OUT_MS + SHRINK_MS).
func settleMotion(tt *ui.Tester) {
	settle(tt)
	for i := 0; i < 30 && tt.FrameRequested(); i++ {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

// reduce makes the desktop ask for less motion.
func reduce(tt *ui.Tester) {
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	settleMotion(tt)
}

// seekFill is how far the played part of the seek line reaches, in pixels:
// the longest run of brand-colored pixels from the left edge along the
// bar's top. Pixels, not the value behind them — a position the view holds
// would read the same whether or not anything was ever painted.
func seekFill(t *testing.T, tt *ui.Tester) int {
	t.Helper()
	img := tt.Image()
	b := img.Bounds()
	want := theme.AriaTokens.Primary
	best := 0
	for y := b.Max.Y - barH - 2; y < b.Max.Y-barH+6; y++ {
		run := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			if !near(img.RGBAAt(x, y), want) {
				break
			}
			run++
		}
		if run > best {
			best = run
		}
	}
	return best
}

func near(got color.RGBA, want style.Color) bool {
	d := func(a, b uint8) int { return int(a) - int(b) }
	return abs(d(got.R, want.R)) <= 2 && abs(d(got.G, want.G)) <= 2 && abs(d(got.B, want.B)) <= 2 && got.A > 250
}

// The seek line glides on the frames between view builds: over a second of
// playback the line moves, and the view is built about once — for the
// timestamp beside it, which is the only thing there a frame is needed for
// (aria.fm-yvdb).
func TestSeekLineGlidesWithoutBuildingTheView(t *testing.T) {
	s, tt, builds := newCountingShell(t, 1280, 800)
	// Off the library, which carries the playing track's row and so its
	// equalizer: that glyph asks for frames of its own (it is painted, for
	// the same reason this line is), and a window it is drawn in would
	// glide whether or not the line ever asked for anything. al-2 holds
	// three tracks, none of them the one playing.
	s.navigate(route{kind: "album", id: "al-2"})
	// The page's own arrival is motion too: "More by" fades in as the
	// artist's albums land (aria.fm-0hrx.16). Let it end, so what is
	// counted below is the gliding alone.
	settleMotion(tt)
	// al-2 is Without Me / Neon Grave / Dreamstate, and the library it
	// covers is hidden once the slide is over, so no row on screen is the
	// one playing. (The bar names the track too; the bar draws no glyph.)
	if tt.HasText("Liked Songs · 412 tracks") {
		t.Fatalf("the library is still in the window, and with it the playing track's row: %q", tt.Texts())
	}
	was := seekFill(t, tt)
	if was <= 0 {
		t.Fatalf("no seek line painted")
	}
	*builds = 0
	// Advance draws the frames the window asks for; a Frame() here would
	// add view builds of its own and hide the thing being measured.
	tt.Advance(time.Second)
	now := seekFill(t, tt)
	// 1280px of bar, a 3:40 track: a second is 1280/220 ≈ 5.8px.
	if now-was < 4 || now-was > 8 {
		t.Errorf("a second of playback moved the line %dpx (from %d), want about 6", now-was, was)
	}
	// One tick for the timestamp; a view built per frame would be sixty.
	if *builds > 2 {
		t.Errorf("the view was built %d times in a second of gliding", *builds)
	}

	// A second is also long enough to hold that one tick, and a line that
	// only moved when the timestamp did would travel the same distance in
	// one step. So measure again inside a window with no build in it at
	// all: whatever moves there was painted without the view.
	*builds = 0
	for i := 0; i < 70 && *builds == 0; i++ {
		tt.Advance(16 * time.Millisecond) // step over the next tick
	}
	*builds = 0
	was = seekFill(t, tt)
	tt.Advance(400 * time.Millisecond)
	if *builds != 0 {
		t.Fatalf("a tick landed in the measured window (%d builds); it is not a clean read", *builds)
	}
	if got := seekFill(t, tt); got-was < 1 {
		t.Errorf("400ms with no view built moved the line %dpx (from %d): it is not gliding, it is stepping", got-was, was)
	}
}

// Paused, the window asks for nothing at all: no frame loop, no timer.
func TestPausedAsksForNoFrames(t *testing.T) {
	_, tt, builds := newCountingShell(t, 1280, 800)
	if !tt.FrameRequested() {
		t.Fatal("playing, nothing asked for a frame")
	}
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	// The press leaves the pointer on the button, whose spring is still
	// settling; let it.
	tt.Advance(time.Second)
	*builds = 0
	if tt.FrameRequested() {
		t.Error("paused, the window still asks for frames")
	}
	was := seekFill(t, tt)
	tt.Advance(5 * time.Second)
	if got := seekFill(t, tt); got != was {
		t.Errorf("paused five seconds, the line moved from %d to %d", was, got)
	}
	if *builds != 0 {
		t.Errorf("paused, the view was built %d times", *builds)
	}
}

// Under reduced motion the line steps once a second rather than running a
// frame loop, and it still keeps time.
func TestReducedMotionSeekLineSteps(t *testing.T) {
	_, tt, builds := newCountingShell(t, 1280, 800)
	reduce(tt)
	was := seekFill(t, tt)
	*builds = 0
	tt.Advance(2 * time.Second)
	if got := seekFill(t, tt); got-was < 8 || got-was > 16 {
		t.Errorf("two seconds stepped the line %dpx (from %d), want about 12", got-was, was)
	}
	if *builds > 3 {
		t.Errorf("reduced motion built the view %d times in two seconds", *builds)
	}
}

// A push slides the detail card in from the right while the base fades
// out; once it has landed the base is gone from the window altogether, and
// a pop brings it back.
//
// The cross-fade is read as a dip: both layers are part-way through, and
// with ordinary alpha — MyGo has no plus-lighter, which is what the
// 0.8.x app summed them with — the page passes below either end on the way.
// A cut would step from one end straight to the other.
func TestPageStackSlidesAndFades(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	const base = "Liked Songs · 412 tracks"
	// A playlist's own line, which the library does not carry. A playlist,
	// not an album: it has no hero (PlaylistPage registers none), so what
	// the window reads mid-slide is the two pages' cross-fade alone, not
	// the backdrop riding the same curve under a panel that dims it.
	const card = "by Kaylin · 9 tracks · 30m 06s"
	if !tt.HasText(base) {
		t.Fatalf("no base to start from: %q", tt.Texts())
	}
	// Warm the playlist, so the push being measured waits for no load and
	// every frame of it is the slide. settle finishes a slide in flight,
	// which is exactly what this test must not let it do.
	s.navigate(route{kind: "playlist", id: "pl-1"})
	settle(tt)
	s.nav.back()
	settle(tt)
	baseLum := contentLum(t, tt)

	poke(s, func() { s.navigate(route{kind: "playlist", id: "pl-1"}) })
	tt.Frame()
	tt.Advance(30 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find(card)
	if !ok {
		t.Fatalf("the card never appeared: %q", tt.Texts())
	}
	if !tt.HasText(base) {
		t.Error("the base left before the card arrived")
	}
	pushLum := contentLum(t, tt)
	shot(t, tt, "motion-push-mid")

	settleMotion(tt)
	rest, ok := tt.Find(card)
	if !ok {
		t.Fatal("the card is gone")
	}
	cardLum := contentLum(t, tt)
	if mid.X <= rest.X || mid.X-rest.X > pageShift {
		t.Errorf("the card came from %v and rests at %v; the nudge is %d", mid.X, rest.X, pageShift)
	}
	if tt.HasText(base) {
		t.Error("the base is still in the window under the card")
	}
	if pushLum >= baseLum || pushLum >= cardLum {
		t.Errorf("mid-push the page reads %.2f between the base's %.2f and the card's %.2f: that is a cut, not a cross-fade", pushLum, baseLum, cardLum)
	}

	poke(s, func() { s.nav.back() })
	tt.Frame()
	tt.Advance(30 * time.Millisecond)
	tt.Frame()
	// The leaving card is a copy MyGo keeps, inert and so unfindable by
	// name; what it is doing is read off the window instead.
	if !tt.HasText(base) {
		t.Error("the base did not come back under the leaving card")
	}
	popLum := contentLum(t, tt)
	shot(t, tt, "motion-pop-mid")
	settleMotion(tt)
	rested := contentLum(t, tt)
	if popLum >= rested || popLum >= cardLum {
		t.Errorf("mid-pop the page reads %.2f between the card's %.2f and the base's %.2f: that is a cut, not a cross-fade", popLum, cardLum, rested)
	}
	if math.Abs(rested-baseLum) > 0.5 {
		t.Errorf("the pop settled at %.2f where the base started at %.2f", rested, baseLum)
	}
	if tt.HasText(card) {
		t.Error("the card is still in the window after the pop")
	}
}

// Under reduced motion a page change is a cut: the 0.8.x app's media query
// sets `transition: none`, so one frame later the window already reads
// what it will read at rest — the base, and the card over it.
func TestReducedMotionPageChangeIsInstant(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	reduce(tt)
	// Warmed first, as in TestPageStackSlidesAndFades: settle finishes a
	// slide, so the push being measured gets none of it.
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	s.nav.back()
	settle(tt)

	poke(s, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Liked Songs · 412 tracks") {
		t.Errorf("the base is still fading under the card: %q", tt.Texts())
	}
	card, ok := tt.Find("October 2015 · 14 tracks · 49m 30s")
	if !ok {
		t.Fatalf("the card did not arrive in one frame: %q", tt.Texts())
	}
	one := rectLum(t, tt, card)
	settleMotion(tt)
	if rested := rectLum(t, tt, card); math.Abs(one-rested) > 0.5 {
		t.Errorf("one frame into the push the card reads %.2f and settles at %.2f: that is a fade, not a cut", one, rested)
	}

	// And the leaving card, which MyGo would otherwise fade in place.
	poke(s, func() { s.nav.back() })
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if tt.HasText("October 2015 · 14 tracks · 49m 30s") {
		t.Errorf("the card is still leaving: %q", tt.Texts())
	}
	one = rectLum(t, tt, card)
	settleMotion(tt)
	if rested := rectLum(t, tt, card); math.Abs(one-rested) > 0.5 {
		t.Errorf("one frame into the pop the window reads %.2f where it settles at %.2f: the card is still leaving", one, rested)
	}
}

// barHeight is how tall the bar is, read from the window rather than from
// the value behind it: the run of rows along the bottom that are not the
// page's background, in a column the bar fills and the page does not.
func barHeight(t *testing.T, tt *ui.Tester) int {
	t.Helper()
	img := tt.Image()
	b := img.Bounds()
	// The page's left padding, beside the sidebar: a quarter of the way
	// across is a Library row's title, which ends a few pixels above the
	// bar and read as more of it.
	x := sidebarW + 12
	n := 0
	for y := b.Max.Y - 1; y > b.Min.Y; y-- {
		if near(img.RGBAAt(x, y), theme.AriaTokens.Background) {
			break
		}
		n++
	}
	return n
}

// rectLum is the mean brightness of one box of the window, for reading a
// single element's opacity off the pixels: contentLum over the whole page
// is too coarse for a card holding three lines of text.
func rectLum(t *testing.T, tt *ui.Tester, r ui.Rect) float64 {
	t.Helper()
	img := tt.Image()
	b := img.Bounds()
	sum, n := 0.0, 0
	for y := int(r.Y); y < int(r.Y+r.H) && y < b.Max.Y; y++ {
		for x := int(r.X); x < int(r.X+r.W) && x < b.Max.X; x++ {
			p := img.RGBAAt(x, y)
			sum += 0.299*float64(p.R) + 0.587*float64(p.G) + 0.114*float64(p.B)
			n++
		}
	}
	if n == 0 {
		t.Fatalf("nothing to read at %v", r)
	}
	return sum / float64(n)
}

// contentLum is the mean brightness of the page area — the sidebar and the
// bar left out — which is how a cross-fade is read from outside: a cut
// would land on the new page's value in one frame, a fade passes through
// the values between.
func contentLum(t *testing.T, tt *ui.Tester) float64 {
	t.Helper()
	img := tt.Image()
	b := img.Bounds()
	sum, n := 0.0, 0
	for y := b.Min.Y + bandH + 8; y < b.Max.Y-barH-8; y += 2 {
		for x := b.Min.X + sidebarW + 8; x < b.Max.X-8; x += 2 {
			p := img.RGBAAt(x, y)
			sum += 0.299*float64(p.R) + 0.587*float64(p.G) + 0.114*float64(p.B)
			n++
		}
	}
	return sum / float64(n)
}

// Collapsing, the content leaves first and the height waits for it: the
// box never closes through artwork that is still on screen (aria.fm-bq4w).
func TestBarCollapseWaitsForItsContent(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if h := barHeight(t, tt); h < barH-2 || h > barH+2 {
		t.Fatalf("the loaded bar is %dpx, want %d", h, barH)
	}
	poke(s, func() { s.st.apply(nil, testNow(tt)) })
	tt.Frame()
	// OUT_MS is the whole departure; the height has not begun. Read
	// 20ms before its end, as v0.11 read it: 1.0 times an animation a
	// handler starts from the frame before the handler's (the poke's
	// Frame is 16ms into it), and Advance ends on a frame of its own,
	// 16ms on (aria.fm-gt8g).
	tt.Advance(outDur - 20*time.Millisecond - 32*time.Millisecond)
	if h := barHeight(t, tt); h < barH-2 {
		t.Errorf("the height began at %dpx before the content had left", h)
	}
	shot(t, tt, "motion-bar-collapsing")
	settleMotion(tt)
	if h := barHeight(t, tt); h < stripH-2 || h > stripH+2 {
		t.Errorf("the collapsed strip is %dpx, want %d", h, stripH)
	}
	if !tt.HasText("Nothing playing") {
		t.Errorf("the strip's label never arrived: %q", tt.Texts())
	}
}

// Growing, the container opens on its own clock and the content lands
// after it, each cell a beat behind the one above.
func TestBarGrowsBeforeItsContent(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	if h := barHeight(t, tt); h < stripH-2 || h > stripH+2 {
		t.Fatalf("the idle strip is %dpx, want %d", h, stripH)
	}
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ProgressMs: 150_000, RepeatState: "off"}, testNow(tt))
	})
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if h := barHeight(t, tt); h <= stripH+2 {
		t.Errorf("40ms in the bar is still %dpx; the container opens first", h)
	}
	shot(t, tt, "motion-bar-growing")
	settleMotion(tt)
	if h := barHeight(t, tt); h < barH-2 || h > barH+2 {
		t.Errorf("the grown bar is %dpx, want %d", h, barH)
	}
}

// The first track to load takes the idle label away at once, as v0.11's
// bar did: the track's cells arrive whole on that first load, and a label
// still fading under them read as "…ying" drawn through the new title
// (bar-artists-ellipsis-622, motion-bar-growing; aria.fm-gt8g.24). The
// band read is the 12px gap between the artwork and the title's column,
// where the label's "yi" falls and nothing of the track is drawn.
func TestBarIdleLabelLeavesWithTheFirstTrack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	r, ok := tt.Find("Nothing playing")
	if !ok {
		t.Fatalf("no idle label: %q", tt.Texts())
	}
	card := luma(toRGBA(s.k.Card))
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ProgressMs: 150_000, RepeatState: "off"}, testNow(tt))
	})
	for i := 0; i < 8; i++ {
		tt.Frame()
		img := tt.Image()
		b := img.Bounds()
		h := barHeight(t, tt)
		peak := card
		for y := b.Max.Y - h + 4; y < b.Max.Y-1; y++ {
			for x := int(r.X) + 57; x < int(r.X)+67; x++ {
				peak = max(peak, luma(img.RGBAAt(x, y)))
			}
		}
		if peak > card+12 {
			shot(t, tt, "bar-idle-label-ghost")
			t.Fatalf("frame %d after the first track loaded: the idle label still inks the gap beside the artwork (luma %d over the card's %d)", i, peak, card)
		}
	}
}

// Under reduced motion the bar changes size with no beats at all.
func TestReducedMotionBarIsInstant(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	reduce(tt)
	poke(s, func() { s.st.apply(nil, testNow(tt)) })
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if h := barHeight(t, tt); h < stripH-2 || h > stripH+2 {
		t.Errorf("reduced motion left the bar at %dpx, want %d at once", h, stripH)
	}
}

// CONTROL_SPRING: the pointer grows a control you operate, and lets it
// settle back.
func TestControlSpringGrowsUnderThePointer(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	rest, ok := tt.Find("Pause")
	if !ok {
		t.Fatal("no transport")
	}
	tt.MoveTo(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tt.Advance(springDur)
	tt.Frame()
	grown, _ := tt.Find("Pause")
	if grown.W <= rest.W*1.1 {
		t.Errorf("hovered, the button is %v wide against %v at rest; CONTROL_SPRING grows it to 1.15", grown.W, rest.W)
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Advance(springDur)
	tt.Frame()
	back, _ := tt.Find("Pause")
	if math.Abs(float64(back.W-rest.W)) > 0.5 {
		t.Errorf("the pointer left and the button stayed at %v, not %v", back.W, rest.W)
	}
}

func TestReducedMotionControlDoesNotSpring(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	reduce(tt)
	rest, _ := tt.Find("Pause")
	tt.MoveTo(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tt.Advance(springDur)
	tt.Frame()
	if got, _ := tt.Find("Pause"); math.Abs(float64(got.W-rest.W)) > 0.5 {
		t.Errorf("reduced motion still grew the button from %v to %v", rest.W, got.W)
	}
}

// The clock: lib/progressGlide's reconcile, setRunning and seek, which the
// line is read from.
func TestClockAbsorbsDriftAndSnapsOnASeek(t *testing.T) {
	t0 := time.Unix(0, 0)
	const dur = 200_000.0

	// A small disagreement is walked off rather than jumped: the bar never
	// runs backwards, and converges at half speed at most.
	k := startClock(10_000, t0, true)
	at := t0.Add(500 * time.Millisecond) // the bar shows 10500
	k = k.reconcile(10_200, at, true, false, dur)
	if got := k.read(at, dur); math.Abs(got-10_500) > 1 {
		t.Errorf("the bar jumped to %v on a 300ms drift; it should still show 10500", got)
	}
	if got := k.read(at.Add(600*time.Millisecond), dur); math.Abs(got-10_800) > 1 {
		t.Errorf("after the walk-off the bar shows %v, want the truth, 10800", got)
	}

	// Past SNAP_MS it is not drift: the bar lands on the poll at once.
	k = startClock(10_000, t0, true)
	at = t0.Add(500 * time.Millisecond)
	k = k.reconcile(40_000, at, true, false, dur)
	if got := k.read(at, dur); got != 40_000 {
		t.Errorf("a 29s disagreement left the bar at %v, not 40000", got)
	}

	// Pausing freezes the bar where it IS, not where the last poll said.
	k = startClock(10_000, t0, true)
	at = t0.Add(1500 * time.Millisecond)
	k = k.setRunning(false, at, dur)
	if got := k.read(at.Add(10*time.Second), dur); got != 11_500 {
		t.Errorf("paused at 11500 the bar reads %v ten seconds later", got)
	}

	// A seek is local truth, ahead of any poll, and never absorbed.
	k = k.seekTo(90_000, at, dur)
	if got := k.read(at, dur); got != 90_000 {
		t.Errorf("after a seek to 90000 the bar reads %v", got)
	}
	if got := k.seekTo(dur+5000, at, dur).read(at, dur); got != dur {
		t.Errorf("a seek past the end reads %v, want the track's end", got)
	}
}

// The equalizer's bars rest at staggered heights and bounce a beat apart.
func TestEqBounce(t *testing.T) {
	// eq-bounce is 0.3 at the turn, 1 at the half, and symmetric.
	base := time.UnixMilli(0)
	for _, c := range []struct {
		at   time.Duration
		want float32
	}{{0, 0.3}, {500 * time.Millisecond, 1}, {1000 * time.Millisecond, 0.3}} {
		if got := eqBounce(base.Add(c.at), 0); math.Abs(float64(got-c.want)) > 0.001 {
			t.Errorf("eq-bounce at %v is %v, want %v", c.at, got, c.want)
		}
	}
	// The second bar is a quarter-second behind the first.
	if a, b := eqBounce(base.Add(250*time.Millisecond), 250*time.Millisecond), eqBounce(base, 0); a != b {
		t.Errorf("the delayed bar is at %v where the first was %v", a, b)
	}
}

// Reduced motion switched on after an animated value was made snaps its
// next move: animateBy read the setting once, as the value was made, so
// everything built on it went on animating (aria.fm-gt8g).
func TestAnimateBySnapsOnceReducedMotionIsOn(t *testing.T) {
	to := ui.NewSignal[float32](0)
	var x *ui.Animated
	tt, _ := newTesterNow(t, func() {
		x = animateBy(to.Get, func(float32) ui.Animation { return ui.Animation{Duration: time.Second} })
	}, 100, 100)
	checksReactivity(t, tt)
	to.Set(1)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if v := x.Peek(); v <= 0 || v >= 1 {
		t.Fatalf("with motion, 116ms into a second's move the value is %v; want between", v)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	to.Set(0)
	tt.Frame()
	if v := x.Peek(); v != 0 {
		t.Errorf("reduced motion switched on, the next move is at %v a frame in; want 0 at once", v)
	}
}
