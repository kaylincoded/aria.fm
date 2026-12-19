package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// Display scale (lib/zoom.ts and ZoomHud.tsx, aria.fm-js84).
//
// The chords are the discoverable half of Preferences ▸ General's stepper:
// mod +/-/0 anywhere in the app. Native zoom is the window's, not CSS —
// Context.SetZoom lays the view out in a window 1/z its size and draws it
// at z the resolution, which is what the 0.8.x Electron shell's webFrame
// zoom did.

func init() { registerOverlay("zoom-hud", (*Shell).zoomHud) }

// zoomSteps is Chromium's ladder, trimmed at both ends to the range where
// this layout still holds together: the sidebar rail and the transport bar
// have real minimum widths, and past 150% the now-playing bar starts eating
// the page.
var zoomSteps = []float32{0.8, 0.9, 1, 1.1, 1.25, 1.5}

const defaultZoom float32 = 1

// zoomHold is how long the readout stays up after the last step.
const zoomHold = 1500 * time.Millisecond

// ZoomHud.tsx's slide: in from above on a deceleration, out on an
// acceleration, like the press states. zoomPillH is the pill's height
// (py-1.5, a text-xs line and the border), so it can park 160% of it above
// the window's top edge, fully clear, as the TSX's translateY(-160%) does.
var (
	zoomIn  = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}
	zoomOut = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0.4, 0, 1, 1)}
)

const zoomPillH = 30

// zoomState is the module state lib/zoom.ts keeps: the factor, and when it
// last announced itself. announced is zero until the first change, so the
// pill never shows on boot.
type zoomState struct {
	factor    float32
	announced time.Time
	// applied is the factor the window was last set to, so SetZoom is
	// called on a change and not every frame.
	applied float32
}

func (s *Shell) zoom() *zoomState {
	return featureState(s, "zoom", func() *zoomState {
		return &zoomState{factor: defaultZoom, applied: defaultZoom}
	})
}

func nearestZoomStep(f float32) float32 {
	best := zoomSteps[0]
	for _, s := range zoomSteps {
		if abs32(s-f) < abs32(best-f) {
			best = s
		}
	}
	return best
}

// zoomStep moves one notch along the ladder. Clamps at the ends rather than
// wrapping — a zoom control that jumps from 150% to 80% is a trap.
func (s *Shell) zoomStep(direction int, now time.Time) {
	z := s.zoom()
	i := 0
	for j, step := range zoomSteps {
		if step == nearestZoomStep(z.factor) {
			i = j
		}
	}
	next := zoomSteps[min(max(i+direction, 0), len(zoomSteps)-1)]
	s.setZoom(next, now)
}

func (s *Shell) zoomReset(now time.Time) { s.setZoom(defaultZoom, now) }

// setZoom applies a factor and announces it. A keypress at either end of
// the ladder, or mod+0 while already at 100%, still re-announces: silence
// reads as a dropped keystroke, not as a limit (aria.fm-js84).
func (s *Shell) setZoom(next float32, now time.Time) {
	z := s.zoom()
	z.factor = nearestZoomStep(next)
	z.announced = now
	s.saveUIPrefs()
}

func zoomLabel(f float32) string { return itoa(int(f*100+0.5)) + "%" }

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// zoomHud is ZoomHud.tsx, and the chords that drive it. A keyboard zoom has
// no visible control, so this pill shows the scale you landed on, then
// leaves. Top center, the one band no other surface owns. It slides in from
// above and back out, and stays built once it has shown, as the TSX's
// stays mounted: the first readout appears in place and every later one
// slides in. Parked, it is hidden rather than only transparent. With less
// motion asked for it appears and goes at once.
func (s *Shell) zoomHud(_ float32) {
	c := ui.Current()
	k := &s.k
	z := s.zoom()
	now := c.Now()
	// App.tsx takes every spelling: Ctrl or ⌘ on any host
	// (`e.metaKey || e.ctrlKey`), and the key shifted or not, so "+" and
	// "=" zoom in and "-" and "_" zoom out. A chord arrives at the key that
	// carries it, as the browser's does.
	chord := func(key ui.Key, shifted bool) bool {
		for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super, ui.Ctrl | ui.Super} {
			// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
			if c.Shortcut(mod, key) || (shifted && c.Shortcut(mod|ui.Shift, key)) {
				return true
			}
		}
		return false
	}
	switch {
	case chord(ui.KeyMinus, true):
		s.zoomStep(-1, now)
	case chord(ui.KeyEqual, true):
		s.zoomStep(1, now)
	case chord(ui.Key0, false):
		s.zoomReset(now)
	}
	if z.factor != z.applied {
		z.applied = z.factor
		c.SetZoom(z.factor)
	}
	if z.announced.IsZero() {
		return
	}
	// Every step restarts the clock, so holding the chord down keeps the
	// readout up and it dismisses once you stop, not mid-gesture.
	left := zoomHold - now.Sub(z.announced)
	shown := left > 0
	if shown {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		w, _ := c.Size()
		// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.body(ui.Row()).Key("zoom-hud").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(w), style.Justify(style.Center)).Children(func() {
			// bg-card/90 over a backdrop-blur-md (backdropblur.go).
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			pill := ui.Row().Style(style.Padding(6, 14, 6, 14), style.Gap(6), style.Radius(roundFull), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}))
			y, o, a := float32(12), float32(1), zoomIn
			if !shown {
				y, o, a = -1.6*zoomPillH, 0, zoomOut
			}
			if !reduceMotion() {
				// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
				y, o = pill.AnimateTo("y", y, a), pill.AnimateTo("o", o, a)
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
			pill.Translate(0, y).Style(ui.LiveOpacity(o)).Hidden(!shown && pill.Settled("y") && pill.Settled("o"))
			backdropBlur(pill, 12, theme.WithAlpha(k.Card, 0.9), -1).Children(func() {
				// Labeled: a bare "125%" could be volume or anything else.
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("Scale:")).Style(style.TextColor(k.MutedForeground))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(zoomLabel(z.factor))).Style(style.FontFeatures("tnum"), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			})
		})
	})
}
