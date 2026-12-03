package window

import (
	"math"
	"testing"
	"time"
)

// lib/progressGlide.test.ts, case for case, against the seek clock in
// motion.go (aria.fm-cb0f.8). The 0.8.x app's instants are performance.now()
// milliseconds; here they are offsets from one time.Time, and the fill and
// thumb transforms are the one fraction the bar paints both from.

// glideDur is the suite's DUR, a three-minute track.
const glideDur = 180_000.0

// glideT0 is the suite's instant 0.
var glideT0 = time.UnixMilli(0)

// glideAt is the suite's instant ms.
func glideAt(ms float64) time.Time {
	return glideT0.Add(time.Duration(ms * float64(time.Millisecond)))
}

// glideTrace is every position the clock reports between two instants, one
// frame apart.
func glideTrace(k clock, from, to, step float64) []float64 {
	var out []float64
	for t := from; t <= to; t += step {
		out = append(out, k.read(glideAt(t), glideDur))
	}
	return out
}

func glideNonDecreasing(xs []float64) bool {
	for i := 1; i < len(xs); i++ {
		if xs[i] < xs[i-1] {
			return false
		}
	}
	return true
}

// glideCloseTo is vitest's toBeCloseTo(want, digits).
func glideCloseTo(got, want float64, digits int) bool {
	return math.Abs(got-want) < math.Pow(10, -float64(digits))/2
}

// readClock: advances at real speed while running
func TestGlideReadClockAdvancesAtRealSpeedWhileRunning(t *testing.T) {
	k := startClock(42_000, glideAt(1_000), true)
	for _, c := range []struct{ at, want float64 }{{1_000, 42_000}, {1_500, 42_500}, {3_000, 44_000}} {
		if got := k.read(glideAt(c.at), glideDur); got != c.want {
			t.Errorf("at %v: read %v, want %v", c.at, got, c.want)
		}
	}
}

// readClock: does not move while paused, however long it is left
func TestGlideReadClockDoesNotMoveWhilePaused(t *testing.T) {
	k := startClock(42_000, glideAt(1_000), false)
	if got := k.read(glideAt(61_000), glideDur); got != 42_000 {
		t.Errorf("paused a minute: read %v, want 42000", got)
	}
}

// readClock: stays inside the track
func TestGlideReadClockStaysInsideTheTrack(t *testing.T) {
	if got := startClock(glideDur-100, glideAt(0), true).read(glideAt(10_000), glideDur); got != glideDur {
		t.Errorf("past the end: read %v, want %v", got, glideDur)
	}
	if got := startClock(0, glideAt(5_000), true).read(glideAt(0), glideDur); got != 0 {
		t.Errorf("before the anchor: read %v, want 0", got)
	}
}

// reconcile: lands immediately on a disagreement too big to be drift
func TestGlideReconcileLandsOnADisagreementTooBigToBeDrift(t *testing.T) {
	// Playing along at 10s when the poll says 40s: someone seeked.
	k := startClock(10_000, glideAt(0), true)
	next := k.reconcile(40_000, glideAt(1_000), true, false, glideDur)
	if got := next.read(glideAt(1_000), glideDur); got != 40_000 {
		t.Errorf("read %v, want 40000", got)
	}
}

// reconcile: walks a small drift off instead of hopping
func TestGlideReconcileWalksASmallDriftOff(t *testing.T) {
	k := startClock(0, glideAt(0), true)
	// At t=1000 the bar shows 1000 and the poll says 1600: 600ms behind.
	next := k.reconcile(1_600, glideAt(1_000), true, false, glideDur)

	// Continuous at the seam. A hop here IS the jump this exists to prevent.
	if got := next.read(glideAt(1_000), glideDur); !glideCloseTo(got, 1_000, 6) {
		t.Errorf("at the seam: read %v, want 1000", got)
	}
	// Still converging part-way through...
	if mid := next.read(glideAt(1_600), glideDur); mid <= 1_000 || mid >= 2_200 {
		t.Errorf("mid-absorb: read %v, want strictly between 1000 and 2200", mid)
	}
	// ...and arrived by the end of the absorb, well before the next 2s poll.
	if got := next.read(glideAt(2_200), glideDur); !glideCloseTo(got, 2_800, 6) {
		t.Errorf("after the absorb: read %v, want 2800", got)
	}
}

// reconcile: never runs backwards while absorbing, in either direction
func TestGlideReconcileNeverRunsBackwardsWhileAbsorbing(t *testing.T) {
	ahead := startClock(0, glideAt(0), true).reconcile(1_000-snapMS, glideAt(1_000), true, false, glideDur)
	behind := startClock(0, glideAt(0), true).reconcile(1_000+snapMS, glideAt(1_000), true, false, glideDur)
	// The worst case is the largest error that is still absorbed rather
	// than snapped: absorb it faster than real time and the bar has to
	// reverse.
	if !glideNonDecreasing(glideTrace(ahead, 1_000, 5_000, 16)) {
		t.Error("a bar ahead of the poll ran backwards while absorbing")
	}
	if !glideNonDecreasing(glideTrace(behind, 1_000, 5_000, 16)) {
		t.Error("a bar behind the poll ran backwards while absorbing")
	}
}

// reconcile: lands on a track change even when the gap is small enough to absorb
func TestGlideReconcileLandsOnATrackChange(t *testing.T) {
	// The gap must be under SNAP_MS, or size alone would snap and hard
	// would never be the reason. Identity is not a magnitude.
	k := startClock(0, glideAt(0), true)
	if got := k.read(glideAt(400), glideDur); got != 400 {
		t.Fatalf("read %v before the change, want 400", got)
	}
	next := k.reconcile(0, glideAt(400), true, true, glideDur)
	if got := next.read(glideAt(400), glideDur); got != 0 {
		t.Errorf("at the change: read %v, want 0", got)
	}
	if got := next.read(glideAt(500), glideDur); got != 100 {
		t.Errorf("100ms on: read %v, want 100", got)
	}
}

// reconcile: lands rather than converging when nothing is playing
func TestGlideReconcileLandsWhenNothingIsPlaying(t *testing.T) {
	// Converging needs a frame loop, and a paused player does not run one.
	k := startClock(42_000, glideAt(0), false)
	next := k.reconcile(42_400, glideAt(1_000), false, false, glideDur)
	for _, at := range []float64{1_000, 9_000} {
		if got := next.read(glideAt(at), glideDur); got != 42_400 {
			t.Errorf("at %v: read %v, want 42400", at, got)
		}
	}
}

// setRunning: freezes where the bar is, not where the last poll left the anchor
func TestGlideSetRunningFreezesWhereTheBarIs(t *testing.T) {
	// The poll is up to two seconds behind a local pause. Re-anchoring on
	// it would step the bar backwards at the moment the button was pressed.
	paused := startClock(42_000, glideAt(0), true).setRunning(false, glideAt(1_700), glideDur)
	for _, at := range []float64{1_700, 30_000} {
		if got := paused.read(glideAt(at), glideDur); got != 43_700 {
			t.Errorf("at %v: read %v, want 43700", at, got)
		}
	}
}

// setRunning: resumes from where it froze
func TestGlideSetRunningResumesFromWhereItFroze(t *testing.T) {
	playing := startClock(43_700, glideAt(1_700), false).setRunning(true, glideAt(9_000), glideDur)
	if got := playing.read(glideAt(9_000), glideDur); got != 43_700 {
		t.Errorf("at resume: read %v, want 43700", got)
	}
	if got := playing.read(glideAt(10_000), glideDur); got != 44_700 {
		t.Errorf("a second on: read %v, want 44700", got)
	}
}

// setRunning: leaves a clock already in that state alone
func TestGlideSetRunningLeavesAClockInThatStateAlone(t *testing.T) {
	k := startClock(42_000, glideAt(0), true)
	if got := k.setRunning(true, glideAt(5_000), glideDur); got != k {
		t.Errorf("setRunning(true) on a running clock gave %+v, want it unchanged", got)
	}
}

// seekClock: lands exactly and keeps playing
func TestGlideSeekLandsExactlyAndKeepsPlaying(t *testing.T) {
	next := startClock(42_000, glideAt(0), true).seekTo(90_000, glideAt(1_000), glideDur)
	if got := next.read(glideAt(1_000), glideDur); got != 90_000 {
		t.Errorf("at the seek: read %v, want 90000", got)
	}
	if got := next.read(glideAt(2_000), glideDur); got != 91_000 {
		t.Errorf("a second on: read %v, want 91000", got)
	}
}

// seekClock: stays put when the seek happened while paused
func TestGlideSeekStaysPutWhilePaused(t *testing.T) {
	next := startClock(0, glideAt(0), false).seekTo(90_000, glideAt(1_000), glideDur)
	if got := next.read(glideAt(5_000), glideDur); got != 90_000 {
		t.Errorf("read %v, want 90000", got)
	}
}

// seekClock: cannot be dragged outside the track
func TestGlideSeekCannotBeDraggedOutsideTheTrack(t *testing.T) {
	k := startClock(0, glideAt(0), true)
	if got := k.seekTo(-5_000, glideAt(0), glideDur).read(glideAt(0), glideDur); got != 0 {
		t.Errorf("seek before the start: read %v, want 0", got)
	}
	if got := k.seekTo(glideDur+5_000, glideAt(0), glideDur).read(glideAt(0), glideDur); got != glideDur {
		t.Errorf("seek past the end: read %v, want %v", got, glideDur)
	}
}

// fillTransform: resolves a single frame of playback
func TestGlideFillResolvesASingleFrame(t *testing.T) {
	// If one frame at 1x rounds to the same fill as the last, the bar is
	// stepping again. The bar paints the fraction as a float32 width.
	if float32(seekFrac(42_000, glideDur)) == float32(seekFrac(42_016, glideDur)) {
		t.Error("one 16ms frame does not move the fill")
	}
}

// fillTransform: is empty with no track and never leaves the track
func TestGlideFillIsEmptyWithNoTrackAndNeverLeavesTheTrack(t *testing.T) {
	// translateX(-100%) is an empty fill, translateX(0%) a full one.
	for _, c := range []struct{ pos, dur, want float64 }{
		{42_000, 0, 0},
		{-1, glideDur, 0},
		{glideDur * 2, glideDur, 1},
	} {
		if got := seekFrac(c.pos, c.dur); got != c.want {
			t.Errorf("fill at %v of %v: %v, want %v", c.pos, c.dur, got, c.want)
		}
	}
}

// thumbTransform: resolves a single frame of playback
func TestGlideThumbResolvesASingleFrame(t *testing.T) {
	// The thumb has to clear the same bar the fill does (aria.fm-v27k). The
	// dot is painted at r.X + r.W*at, from the same float32 fraction.
	const w = 1600
	if w*float32(seekFrac(42_000, glideDur)) == w*float32(seekFrac(42_016, glideDur)) {
		t.Error("one 16ms frame does not move the thumb")
	}
}

// thumbTransform: tracks the fill exactly, offset by the hundred percent it is slid
func TestGlideThumbTracksTheFillExactly(t *testing.T) {
	// Two elements, one position. In component_bar.go the fill's width and the dot's
	// center are both r.W*seekFrac, so the fill's right edge and the thumb
	// are one number; here as the two transforms' percentages.
	for _, ms := range []float64{0, 1, 4_321, 90_000, glideDur - 1, glideDur} {
		fill := seekFrac(ms, glideDur)*100 - 100
		thumb := seekFrac(ms, glideDur) * 100
		if !glideCloseTo(thumb, fill+100, 4) {
			t.Errorf("at %v: thumb %v%%, fill %v%%", ms, thumb, fill)
		}
	}
}

// thumbTransform: sits at the start with no track and never leaves the track
func TestGlideThumbSitsAtTheStartWithNoTrack(t *testing.T) {
	for _, c := range []struct{ pos, dur, want float64 }{
		{42_000, 0, 0},
		{-1, glideDur, 0},
		{glideDur * 2, glideDur, 1},
	} {
		if got := seekFrac(c.pos, c.dur); got != c.want {
			t.Errorf("thumb at %v of %v: %v, want %v", c.pos, c.dur, got, c.want)
		}
	}
}
