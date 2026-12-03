package window

import (
	"time"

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
func (s *Shell) zoomHud(c *ui.Context, _ float32) {
	k := &s.k
	z := s.zoom()
	now := c.Now()
	// App.tsx takes every spelling: Ctrl or ⌘ on any host
	// (`e.metaKey || e.ctrlKey`), and the key shifted or not, so "+" and
	// "=" zoom in and "-" and "_" zoom out. A chord arrives at the key that
	// carries it, as the browser's does.
	chord := func(key ui.Key, shifted bool) bool {
		for _, mod := range []ui.Modifiers{ui.Ctrl, ui.Super, ui.Ctrl | ui.Super} {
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
		c.After(left)
	}
	ui.Overlay(c, func() {
		w, _ := c.Size()
		s.body(ui.Row(c)).Key("zoom-hud").Absolute().Top(0).Left(0).Width(w).Justify(ui.Center).Children(func() {
			// bg-card/90 over a backdrop-blur-md (backdropblur.go).
			pill := ui.Row(c).PaddingX(14).PaddingY(6).Gap(6).Radius(roundFull).AlignItems(ui.Center).
				BorderWidth(1).BorderColor(k.Border).Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1))
			y, o, a := float32(12), float32(1), zoomIn
			if !shown {
				y, o, a = -1.6*zoomPillH, 0, zoomOut
			}
			if !reduceMotion(c) {
				y, o = pill.AnimateTo("y", y, a), pill.AnimateTo("o", o, a)
			}
			pill.Translate(0, y).Opacity(o).Hidden(!shown && pill.Settled("y") && pill.Settled("o"))
			backdropBlur(pill, 12, theme.WithAlpha(k.Card, 0.9), -1).Children(func() {
				// Labeled: a bare "125%" could be volume or anything else.
				textXS.on(ui.Text(c, "Scale:")).TextColor(k.MutedForeground)
				textXS.on(ui.Text(c, zoomLabel(z.factor))).FontFeatures("tnum").TextColor(theme.WithAlpha(k.Foreground, 0.9))
			})
		})
	})
}
