package main

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// reduceMotion is prefers-reduced-motion. Every animation here asks it
// rather than leaning on MyGo's own answer: MyGo keeps fading colors and
// opacities while the desktop asks for less motion, where the 0.8.x app's
// media queries set `transition: none` and the change was instant.
func reduceMotion() bool { c := ui.Current(); return c.Preferences().ReduceMotion }

// controlSpring is the one sanctioned hover animation in the app: a
// springy grow on the controls you operate. In 1.0 it is states of the
// style, animated by a transition, with no hover poll (aria.fm-gt8g.1).
// The reduced-motion branch is the transition's own: a Transition skips
// pose motion while the desktop asks for less.
var controlSpring = s.Of(
	s.Hover(s.Scale(1.15)),
	s.Pressed(s.Scale(1.05)),
	s.Disabled(s.Scale(1)),
	ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}),
)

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

// easeInOut is the CSS ease-in-out curve, near enough for the glyph.
func easeInOut(p float32) float32 {
	return float32(0.5 - 0.5*math.Cos(math.Pi*float64(p)))
}
