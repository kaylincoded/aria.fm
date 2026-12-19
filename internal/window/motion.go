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
// media queries set `transition: none` and the change was instant.
func reduceMotion() bool { c := ui.Current(); return c.Preferences().ReduceMotion }

// at picks between two values, for the targets an animation heads toward.
func at(on bool, yes, no float32) float32 {
	if on {
		return yes
	}
	return no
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
// after what leaves has gone, out at once.
func stackFade(e ui.Element, shown bool) float32 {
	if shown {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		return e.AnimateTo("fade", 1, pageFadeIn)
	}
	return e.AnimateTo("fade", 0, pageFadeOut)
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
// pageTransition is how a card comes and goes. PageStack keeps a leaving
// card mounted until its transition ends and flips an entering one to its
// resting place on the second frame; MyGo's Enter and Exit are that
// bookkeeping, so the card statuses, the double rAF and the transitionend
// safety net have no port. Positive X is from and to the right, the
// push/pop way, in both directions, as PageStack.tsx's SHIFT was.
var pageTransition = ui.ElementTransition{
	// An arriving card waits for the leaving one to go (pageFadeIn); a
	// leaving card goes at once, in the first part (aria.fm-ea44).
	Animation:    &pageFadeIn,
	ExitDuration: pageOutDur,
	ExitDelay:    -1,
	Enter:        &ui.Motion{X: pageShift},
	Exit:         &ui.Motion{X: pageShift},
}

// pageFade is the page stack's whole beat, for what rides along with it.
var pageFade = ui.Animation{Duration: pageDur, Ease: pageEase}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// navFill is .nav-row: the sidebar's selected fill and its glyph move on
// the page stack's clock rather than Tailwind's default 150ms.
var navFill = ui.ElementTransition{Colors: true, Duration: pageDur, Ease: pageEase}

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
// the height this frame, which the cells inside it stretch to.
func barBox(e ui.Element, idle bool, h float32, border s.Color) float32 {
	if reduceMotion() {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		e.Height(h).BorderColor(border)
		return h
	}
	a := ui.Animation{Duration: growDur, Ease: growEase}
	if idle {
		a = ui.Animation{Duration: shrinkDur, Ease: growEase, Delay: outDur}
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	h = e.AnimateTo("height", h, a)
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	e.Height(h).BorderColor(e.AnimateColor("border", border, a))
	return h
}

// barCell is NowPlayingBar's cell(): a transient cell rises and fades in
// on its own beat when the bar grows, and leaves with everything else when
// it collapses. A collapsed cell takes no pointer, as cell()'s
// pointerEvents says.
func barCell(e ui.Element, idle bool, delay time.Duration) ui.Element {
	o, y := at(idle, 0, 1), at(idle, 6, 0)
	e.Disabled(idle)
	if reduceMotion() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		return e.Style(ui.LiveOpacity(o)).Translate(0, y)
	}
	fade, move := barIn(delay)
	if idle {
		fade, move = barOut()
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	e.Style(ui.LiveOpacity(e.AnimateTo("cell", o, fade)))
	return e.Translate(0, e.AnimateTo("rise", y, move))
}

// barArt is NowPlayingBar's artCell: cell(60), except that the artwork
// grows into place rather than sliding.
func barArt(e ui.Element, idle bool) ui.Element {
	o, g := at(idle, 0, 1), at(idle, 0.86, 1)
	e.Disabled(idle)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if reduceMotion() {
		// TODO(mygo 1.0): an element's transform is attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate, s.Skew…, or s.Pose(s.Transform{…}), or ui.Transforms([]s.Transform{…}) in the order given); painting takes a ui.Matrix (p.Transform)
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		return e.Style(ui.LiveOpacity(o)).Transform(ui.Scaling(g, g))
	}
	fade, move := barIn(60 * time.Millisecond)
	if idle {
		fade, move = barOut()
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	g = e.AnimateTo("grow", g, move)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	return e.Style(ui.LiveOpacity(e.AnimateTo("cell", o, fade))).Transform(ui.Scaling(g, g))
}

// barLabel is NowPlayingBar's labelCell: the idle label is the last thing
// in and the first thing out — it belongs to the collapsed state, so it
// waits for the collapse to finish.
func barLabel(e ui.Element, idle bool) ui.Element {
	o := at(idle, 1, 0)
	e.Disabled(!idle)
	if reduceMotion() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		return e.Style(ui.LiveOpacity(o))
	}
	a := ui.Animation{Duration: outDur, Ease: easeIn}
	if idle {
		a = ui.Animation{Duration: inDur, Ease: easeOut, Delay: outDur + shrinkDur - 140*time.Millisecond}
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return e.Style(ui.LiveOpacity(e.AnimateTo("label", o, a)))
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
// motion.
func controlSpring(e ui.Element) ui.Element {
	g := float32(1)
	// TODO(mygo 1.0): IsDisabled is gone: a drawing reads p.Disabled(), true while the element or one it is inside is disabled
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case e.IsDisabled() || reduceMotion():
	case e.Pressed():
		g = 1.05
	case e.Hovered():
		g = 1.15
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	return e.AnimatePose(s.Transform{Scale: g}, ui.Animation{Duration: springDur, Ease: springEase})
}

// imgFade is FadeImg.tsx: artwork fades in when its bytes arrive, but
// paints at once if it was already decoded when the element was first
// built (aria.fm-2ew3) — otherwise a row scrolled back into view would
// fade all over again. host is the element that stands in both states, so
// the value starts where it should.
const imgFadeDur = 300 * time.Millisecond

func imgFade(host ui.Element, ready bool) float32 {
	o := at(ready, 1, 0)
	if reduceMotion() {
		return o
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return host.AnimateTo("img", o, ui.Animation{Duration: imgFadeDur, Ease: easeOut})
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
// the third 120ms, the fourth 180ms and every later one 240ms. since is
// when this section was first built; i is its place among them.
// MyGo plays an Enter only in a parent that was there the frame before, and
// the sections arrive with their parent, so this keeps its own clock.
const sectionInDur = 300 * time.Millisecond

func sectionIn(e ui.Element, since time.Time, i int) ui.Element {
	c := ui.Current()
	if reduceMotion() || since.IsZero() {
		return e
	}
	delay := time.Duration(min(i, 4)) * 60 * time.Millisecond
	t := float64(c.Now().Sub(since)-delay) / float64(sectionInDur)
	if t >= 1 {
		return e
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	p := float32(0)
	if t > 0 {
		p = float32(1 - (1-t)*(1-t)*(1-t)) // close to ease-out's curve
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	return e.Style(ui.LiveOpacity(p)).Translate(0, 6*(1-p))
}

// sectionFade is sectionIn's fade without its rise: a section fades in on
// the same beat where it rests. Fading and rising at once, a section painted
// into a MyGo layer that, on the GPU at some widths, was drawn 12 DIPs above
// the layout for the length of the entrance and then snapped down: the
// artist page jumped on open (aria.fm-ya9g). Without the fade it could not
// be made to jump, nor faded without the rise, which keeps the fade the
// entrance reads by (aria.fm-tt8o). The artist page's sections use this.
func sectionFade(e ui.Element, since time.Time, i int) ui.Element {
	c := ui.Current()
	if reduceMotion() || since.IsZero() {
		return e
	}
	delay := time.Duration(min(i, 4)) * 60 * time.Millisecond
	t := float64(c.Now().Sub(since)-delay) / float64(sectionInDur)
	if t >= 1 {
		return e
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	p := float32(0)
	if t > 0 {
		p = float32(1 - (1-t)*(1-t)*(1-t))
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	return e.Style(ui.LiveOpacity(p))
}

// loaderSpin is lucide's Loader2 with animate-spin: the three-quarter arc
// turning once a second, linearly. ui.Spinner is AppKit's spokes, which is
// not the glyph the 0.8.x app showed.
func loaderSpin(size float32, ink s.Color) ui.Element {
	g := ui.Icon(icon("loader-2")).Style(s.FontSize(size), s.TextColor(ink), s.NoShrink(true))
	if !reduceMotion() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
		g.Rotate(g.Loop("spin", time.Second, ui.Linear) * 360)
	}
	return g
}
