package window

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Motion is every animation the 0.8.x app had, on MyGo's motion API
// (aria.fm-epux.9): PageStack.tsx's slide, NowPlayingBar's grow and
// collapse, lib/progressGlide's seek clock, lib/motion's press spring,
// FadeImg's fade-in and the equalizer's bars. The surfaces wearing them
// call in from shell.go, component_bar.go, component_chrome.go and component_trackrow.go.
//
// CSS's own timing functions, written out. MyGo's EaseOut and EaseIn are
// cubics where CSS's are beziers, so a port reaching for ui.EaseOut would
// be a different curve wearing the same name.
var (
	easeOut   = ui.CubicBezier(0, 0, 0.58, 1)
	easeIn    = ui.CubicBezier(0.42, 0, 1, 1)
	easeInOut = ui.CubicBezier(0.42, 0, 0.58, 1)
)

// reduceMotion is prefers-reduced-motion. Every animation here asks it
// rather than leaning on MyGo's own answer: MyGo keeps fading colors and
// opacities while the desktop asks for less motion, where the 0.8.x app's
// media queries set `transition: none` and the change was instant. It is
// read once, where it is asked: an animation made while the desktop asks
// for less motion stays still (aria.fm-gt8g).
func reduceMotion() bool {
	c := ui.Current()
	return ui.Untrack(c.Preferences).ReduceMotion
}

// at picks between two values, for the targets an animation heads toward.
func at(on bool, yes, no float32) float32 {
	if on {
		return yes
	}
	return no
}

// animateBy is a value following target, each move along the animation
// anim gives for where it heads (the way up and the way down often differ
// here), and jumping while the desktop asks for less motion. It starts at
// target, so what was already in place when it was made does not animate
// in (aria.fm-gt8g).
func animateBy(target func() float32, anim func(to float32) ui.Animation) *ui.Animated {
	return animateFrom(ui.Untrack(target), target, anim)
}

// animateFrom is animateBy for a value that starts at from, wherever it
// heads, and animates from there to its target as it is made: what
// arrives with its element, as a pushed page's card fades in.
func animateFrom(from float32, target func() float32, anim func(to float32) ui.Animation) *ui.Animated {
	first := ui.Untrack(func() ui.Animation { return anim(from) })
	x := ui.NewAnimated(from, first)
	// The desktop's setting as each move begins: switched on after the
	// value was made, the next move snaps (aria.fm-gt8g).
	ui.Watch(target, func(v, _ float32) {
		if reduceMotion() {
			x.Jump(v)
			return
		}
		x.Animate(v, anim(v))
	})
	return x
}

// PageStack.tsx's clock. DURATION_MS and EASE are exported there so
// nav-driven changes elsewhere — the sidebar's selected fill — ride the
// same clock instead of reading as a separate event (aria.fm-jkcs).
const (
	pageDur = 200 * time.Millisecond
	// SHIFT: the distance an entering or leaving card travels. A subtle
	// directional nudge, not a full-width slide — the 0.8.x app's reason
	// was that WebKitGTK's compositor janks on the latter, which does not
	// apply here, but the motion it chose is the one kept.
	pageShift = 24
)

var pageEase = easeOut

// The page stack fades through rather than across: what leaves is gone in
// the first pageOutDur, and what arrives fades in over the rest, after it.
// Cross-faded, the leaving page and the arriving one showed at once, their
// titles and rows over each other, the pages drawing no ground of their own
// (aria.fm-ea44).
const (
	pageOutDur = pageDur * 2 / 5
	pageInDur  = pageDur - pageOutDur
)

// pageFadeOut and pageFadeIn are the two halves, for the base and the
// covered cards (stackFade).
var (
	pageFadeOut = ui.Animation{Duration: pageOutDur, Ease: pageEase}
	pageFadeIn  = ui.Animation{Duration: pageInDur, Delay: pageOutDur, Ease: pageEase}
)

// stackFade is the opacity of a page stack layer fading toward shown: in
// after what leaves has gone, out at once. Its Settled says when it has
// arrived.
func stackFade(shown func() bool) *ui.Animated {
	return animateBy(func() float32 { return at(shown(), 1, 0) }, stackAnim)
}

// cardFade is stackFade for a card, which arrives faded out and fades in
// as it is pushed, as PageStack's entering card does (aria.fm-gt8g).
func cardFade(shown func() bool) *ui.Animated {
	return animateFrom(0, func() float32 { return at(shown(), 1, 0) }, stackAnim)
}

func stackAnim(to float32) ui.Animation {
	if to == 1 {
		return pageFadeIn
	}
	return pageFadeOut
}

// pageCard is how a card comes and goes. PageStack keeps a leaving card
// mounted until its transition ends and flips an entering one to its
// resting place on the second frame; MyGo's Enter and Exit are that
// bookkeeping, so the card statuses, the double rAF and the transitionend
// safety net have no port. Positive X is from and to the right, the
// push/pop way, in both directions, as PageStack.tsx's SHIFT was. An
// arriving card waits for the leaving one to go (pageFadeIn); a leaving
// card goes at once, in the first part (aria.fm-ea44). The cards' opacity
// is stackFade's, so the Enter and Exit move them and do not fade them.
var pageCard = s.Of(
	s.Enter(s.X(pageShift)),
	s.Exit(s.X(pageShift)),
	ui.Animate(&ui.Transition{
		Animation:    pageFadeIn,
		ExitDuration: pageOutDur,
		ExitDelay:    -1,
		Pose:         true,
	}),
)

// navFill is .nav-row: the sidebar's selected fill and its glyph move on
// the page stack's clock rather than Tailwind's default 150ms.
var navFill = ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: pageDur, Ease: pageEase}})

// NowPlayingBar.tsx's two sizes and the beats between them. Arrivals
// stagger, departures don't: growing, the container opens first and
// content lands ~60ms apart; collapsing, everything transient leaves
// together, THEN the height goes.
const (
	growDur   = 320 * time.Millisecond
	shrinkDur = 260 * time.Millisecond
	inDur     = 220 * time.Millisecond
	outDur    = 140 * time.Millisecond
)

var growEase = ui.CubicBezier(0.32, 0.72, 0, 1)

// barIn is a cell's arrival: its own beat, opacity easing out and the rise
// along the container's own curve. barOut is every cell's departure, which
// has no beat because they all leave at once.
func barIn(delay time.Duration) (fade, move ui.Animation) {
	return ui.Animation{Duration: inDur, Ease: easeOut, Delay: delay},
		ui.Animation{Duration: inDur, Ease: growEase, Delay: delay}
}

func barOut() (fade, move ui.Animation) {
	a := ui.Animation{Duration: outDur, Ease: easeIn}
	return a, a
}

// barBox is NowPlayingBar's footerStyle: one surface at two sizes. On the
// way down the height waits for the content to clear (delay OUT_MS) so the
// box never collapses through artwork that is still on screen. It returns
// the box's style and its height as it moves, which the cells inside it
// stretch to.
func barBox(idle func() bool, h func() float32, border func() s.Color) (s.Attr, *ui.Animated) {
	grow := func(to float32) ui.Animation {
		if idle() {
			return ui.Animation{Duration: shrinkDur, Ease: growEase, Delay: outDur}
		}
		return ui.Animation{Duration: growDur, Ease: growEase}
	}
	height := animateBy(h, grow)
	ink := ui.AnimateColorTo(border, ui.Animation{Duration: growDur, Ease: growEase})
	return s.Of(s.Height(height.Get), s.BorderColor(ink.Get)), height
}

// barCell is NowPlayingBar's cell(): a transient cell rises and fades in
// on its own beat when the bar grows, and leaves with everything else when
// it collapses. A collapsed cell takes no pointer, as cell()'s
// pointerEvents says: the caller gives the element .Disabled(idle).DimDisabled(false).
func barCell(idle func() bool, delay time.Duration) s.Attr {
	pick := func(fade bool) func(float32) ui.Animation {
		return func(float32) ui.Animation {
			f, m := barIn(delay)
			if idle() {
				f, m = barOut()
			}
			if fade {
				return f
			}
			return m
		}
	}
	o := animateBy(func() float32 { return at(idle(), 0, 1) }, pick(true))
	y := animateBy(func() float32 { return at(idle(), 6, 0) }, pick(false))
	return s.Of(ui.LiveOpacity(o), ui.LivePose(func() s.Transform { return s.Transform{Y: y.Get()} }))
}

// barArt is NowPlayingBar's artCell: cell(60), except that the artwork
// grows into place rather than sliding. The caller disables it while idle.
func barArt(idle func() bool) s.Attr {
	pick := func(fade bool) func(float32) ui.Animation {
		return func(float32) ui.Animation {
			f, m := barIn(60 * time.Millisecond)
			if idle() {
				f, m = barOut()
			}
			if fade {
				return f
			}
			return m
		}
	}
	o := animateBy(func() float32 { return at(idle(), 0, 1) }, pick(true))
	g := animateBy(func() float32 { return at(idle(), 0.86, 1) }, pick(false))
	return s.Of(ui.LiveOpacity(o), ui.LivePose(func() s.Transform { v := g.Get(); return s.Transform{Scale: v} }))
}

// barLabel is NowPlayingBar's labelCell: the idle label is the last thing
// in and the first thing out — it belongs to the collapsed state, so it
// waits for the collapse to finish. The caller disables it while not idle.
// It returns the opacity too, for the caller to take the label away at
// once when the first track's cells arrive whole.
func barLabel(idle func() bool) (s.Attr, *ui.Animated) {
	o := animateBy(func() float32 { return at(idle(), 1, 0) }, func(to float32) ui.Animation {
		if to == 1 {
			return ui.Animation{Duration: inDur, Ease: easeOut, Delay: outDur + shrinkDur - 140*time.Millisecond}
		}
		return ui.Animation{Duration: outDur, Ease: easeIn}
	})
	return ui.LiveOpacity(o), o
}

// lib/motion's CONTROL_SPRING. The overshoot bezier (a gentle back-out) is
// what makes the grow feel sprung rather than eased — it lands a hair past
// target and settles.
const springDur = 200 * time.Millisecond

var springEase = ui.CubicBezier(0.34, 1.56, 0.64, 1)

// controlSpring is the one sanctioned hover animation in the app: a
// springy grow on the controls you operate — transport buttons, hearts,
// slider thumbs. Browse surfaces stay still by design. Press gives a small
// dip from the hovered size (115 -> 105); anything deeper reads as the
// control flinching. A parked control must not look live, so it does not
// spring, and neither does anything while the desktop asks for less
// motion. In 1.0 it is style states, which update without running any
// binding.
//
// The desktop's setting is followed as it changes, as the 0.8.x app's
// media query was: read once as the control was made, a control made
// before it was switched on kept springing (aria.fm-gt8g).
func controlSpring() s.Attr {
	c := ui.Current()
	return s.Dynamic(func() s.Attr {
		if c.Preferences().ReduceMotion {
			return springStill
		}
		return springing
	})
}

var (
	springing = s.Of(
		s.Hover(s.Scale(1.15)),
		s.Pressed(s.Scale(1.05)),
		s.Disabled(s.Scale(1)),
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: springDur, Ease: springEase}}),
	)
	springStill = s.Of()
)

// imgFade is FadeImg.tsx: artwork fades in when its bytes arrive, but
// paints at once if it was already decoded when the element was first
// built (aria.fm-2ew3) — otherwise a row scrolled back into view would
// fade all over again. animateBy starts at where ready puts it, which is
// that.
const imgFadeDur = 300 * time.Millisecond

func imgFade(ready func() bool) *ui.Animated {
	return animateBy(func() float32 { return at(ready(), 1, 0) }, func(float32) ui.Animation {
		return ui.Animation{Duration: imgFadeDur, Ease: easeOut}
	})
}

// The equalizer glyph's geometry: three 3px bars 2px apart in a 14px box
// (w-[3px], gap-[2px], h-3.5), each a quarter-second behind the one
// before, resting at the staggered heights .eq-bar gives them.
const (
	eqBar  = 3
	eqGap  = 2
	eqH    = 14
	eqW    = 3*eqBar + 2*eqGap
	eqBeat = 250 * time.Millisecond
)

var eqRest = [3]float32{0.4, 0.75, 0.55}

// eqBounce is @keyframes eq-bounce read at now: scaleY from 0.3 up to 1
// and back over a second, each half along ease-in-out, delay a beat behind
// the bar before it. The phase comes from the clock rather than from a
// start time, so a glyph built mid-song joins the others in step and a
// window out of sight comes back where the time puts it.
func eqBounce(now time.Time, delay time.Duration) float32 {
	const period = int64(1000)
	ms := ((now.UnixMilli()-delay.Milliseconds())%period + period) % period
	p := float32(ms) / float32(period)
	if p < 0.5 {
		return 0.3 + 0.7*easeInOut(p*2)
	}
	return 1 - 0.7*easeInOut((p-0.5)*2)
}

// The playback clock behind the seek bar, lib/progressGlide.ts
// (aria.fm-yvdb).
//
// The position is an anchor — a position and the instant it was true —
// read against the frame's clock whenever a frame needs it, so the line
// glides from the painter and the view is built only once a second, for
// the timestamp. A progress bar is not worth 60 view builds a second.
type clock struct {
	// anchorMs is the track position at takenAt.
	anchorMs float64
	takenAt  time.Time
	// offsetMs is the signed disagreement (what was shown minus what was
	// true) still being walked off, over absorbMs from takenAt.
	offsetMs float64
	absorbMs float64
	// running is whether the anchor advances with the clock.
	running bool
}

const (
	// snapMS: past this much disagreement with the poll it is not drift,
	// it is a seek, a track change or a stall, and the bar lands on the
	// polled value at once rather than being wrong for the whole glide.
	snapMS = 1000.0
	// absorbRatio: a drift is walked off over twice its own size, so the
	// bar converges at half speed at most and never runs backwards to do
	// it.
	absorbRatio = 2.0
	// minAbsorbMS is the floor on the walk-off, so a tiny correction is
	// still a glide and not a hop.
	minAbsorbMS = 250.0
	// reducedTick is how often a reduced-motion bar steps. The timestamp
	// beside it changes once a second and nothing finer is legible there,
	// so that is the cadence: one repaint, no frame loop at all.
	reducedTick = time.Second
)

func startClock(positionMs float64, now time.Time, running bool) clock {
	return clock{anchorMs: max(0, positionMs), takenAt: now, running: running}
}

// read is the position to draw at now. Same clock, same instant, same
// answer.
func (k clock) read(now time.Time, durationMs float64) float64 {
	elapsed := max(0, float64(now.Sub(k.takenAt))/float64(time.Millisecond))
	base := k.anchorMs
	if k.running {
		base += elapsed
	}
	left := 0.0
	if k.absorbMs > 0 {
		left = k.offsetMs * max(0, 1-elapsed/k.absorbMs)
	}
	return min(max(base+left, 0), max(0, durationMs))
}

// reconcile folds in an authoritative reading. The poll always wins; the
// only question is whether it wins by landing or by converging. hard is
// for an identity change — a different track — where there is no drift to
// speak of, only a different song.
func (k clock) reconcile(truthMs float64, now time.Time, running, hard bool, durationMs float64) clock {
	truth := max(0, truthMs)
	err := k.read(now, durationMs) - truth
	// Nothing moving means nothing to converge with: a frozen bar easing
	// toward a new value would need a frame loop, and a paused player has
	// no reason to run one.
	if hard || !running || !k.running || math.Abs(err) > snapMS {
		return clock{anchorMs: truth, takenAt: now, running: running}
	}
	return clock{
		anchorMs: truth,
		takenAt:  now,
		offsetMs: err,
		absorbMs: max(minAbsorbMS, math.Abs(err)*absorbRatio),
		running:  running,
	}
}

// setRunning is play or pause. The bar freezes where it IS rather than
// where the last poll said it was: a local pause is instant and the poll
// is up to two seconds behind it, so re-anchoring on the poll here would
// step the bar backwards at the exact moment the listener pressed the
// button. The next poll reconciles.
func (k clock) setRunning(running bool, now time.Time, durationMs float64) clock {
	if k.running == running {
		return k
	}
	return startClock(k.read(now, durationMs), now, running)
}

// seekTo is a position the listener chose: local truth, ahead of any poll,
// and never absorbed.
func (k clock) seekTo(positionMs float64, now time.Time, durationMs float64) clock {
	return startClock(min(max(positionMs, 0), max(0, durationMs)), now, k.running)
}

// seekFrac is how much of the seek line is played, 0 to 1: the one
// position fillTransform and thumbTransform both slide by, so the dot
// never separates from the end of the line it sits on (aria.fm-v27k). No
// track is an empty line, and nothing outside the track is drawn.
func seekFrac(positionMs, durationMs float64) float64 {
	if durationMs <= 0 {
		return 0
	}
	return min(max(positionMs/durationMs, 0), 1)
}

// untilTick is how long until the timestamp beside the bar changes. The
// 0.8.x app rendered only when Math.floor(ms / 1000) did, and a
// reduced-motion bar steps on that same beat and nothing finer.
func (k clock) untilTick(now time.Time, durationMs float64) time.Duration {
	if !k.running {
		return reducedTick
	}
	left := 1000 - math.Mod(k.read(now, durationMs), 1000)
	d := time.Duration(left * float64(time.Millisecond))
	if d <= 0 {
		return reducedTick
	}
	return d
}

// sectionsIn is globals.css's .sections-in: each section of a page fades
// in and rises 6px over 300ms ease-out, the second 60ms after the first,
// the third 120ms, the fourth 180ms and every later one 240ms; i is the
// section's place among them. It plays once, when the section mounts.
const sectionInDur = 300 * time.Millisecond

func sectionAnim(i int) ui.Animation {
	return ui.Animation{Duration: sectionInDur, Ease: easeOut, Delay: time.Duration(min(i, 4)) * 60 * time.Millisecond}
}

func sectionIn(i int) s.Attr {
	if reduceMotion() {
		return s.Of()
	}
	p := ui.NewAnimated(0, sectionAnim(i))
	p.Set(1)
	return s.Of(ui.LiveOpacity(p), ui.LivePose(func() s.Transform { return s.Transform{Y: 6 * (1 - p.Get())} }))
}

// sectionFade is sectionIn's fade without its rise: a section fades in on
// the same beat where it rests. Fading and rising at once, a section painted
// into a MyGo layer that, on the GPU at some widths, was drawn 12 DIPs above
// the layout for the length of the entrance and then snapped down: the
// artist page jumped on open (aria.fm-ya9g). Without the fade it could not
// be made to jump, nor faded without the rise, which keeps the fade the
// entrance reads by (aria.fm-tt8o). The artist page's sections use this.
func sectionFade(i int) s.Attr {
	if reduceMotion() {
		return s.Of()
	}
	p := ui.NewAnimated(0, sectionAnim(i))
	p.Set(1)
	return ui.LiveOpacity(p)
}

// loaderSpin is lucide's Loader2 with animate-spin: the three-quarter arc
// turning once a second, linearly. ui.Spinner is AppKit's spokes, which is
// not the glyph the 0.8.x app showed.
func loaderSpin(size float32, ink s.Color) ui.Element {
	g := ui.Icon(icon("loader-2")).Style(s.FontSize(size), s.TextColor(ink), s.NoShrink(true))
	if !reduceMotion() {
		turn := ui.Loop(time.Second, ui.Linear)
		g.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: turn.Get() * 360} }))
	}
	return g
}
