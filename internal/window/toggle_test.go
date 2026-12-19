package window

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Toggle.tsx's knob slides and its pill changes color on Tailwind's
// default 150ms transition (transition-transform, transition-colors); it
// did not jump. Less motion asked for, it does.
func TestToggleKnobSlides(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		for _, start := range []bool{false, true} {
			s, _, _ := newTestShell(t, 400, 300, false)
			on := start
			tt := ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(s.k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(s.k.Background)).Children(func() {
					if s.toggleSwitch("toggle", on, "Toggle") {
						on = !on
					}
				})
			}, 60, 30)
			if reduced {
				tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
			}
			tt.Frame()
			// The edge of the knob's resting place it has not reached
			// mid-slide: x 31 going on (the knob ends at 18..32), x 4
			// going off (3..17); and the pill, clear of the knob on the
			// far side.
			lead, pill := 31, 5
			if start {
				lead, pill = 4, 32
			}
			r, ok := tt.Find("Toggle")
			if !ok || r.W != 36 || r.H != 20 {
				t.Fatalf("the switch is %v (found %v), want a 36×20 pill", r, ok)
			}
			x, y := int(r.X), int(r.Y+r.H/2)
			knob := func() bool { return closeTo(tt.Image().RGBAAt(x+lead, y), toRGBA(s.k.PrimaryFg)) }
			fill := func() color.RGBA { return tt.Image().RGBAAt(x+pill, y) }
			from := fill()
			if knob() {
				t.Fatalf("reduced=%v on=%v: the knob is at its far edge before the click", reduced, start)
			}
			if err := tt.Click("Toggle"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
			tt.Frame()
			mid, midFill := knob(), fill()
			tt.Advance(time.Second)
			tt.Frame()
			if on == start {
				t.Fatal("the click did not toggle")
			}
			if !knob() {
				t.Fatalf("reduced=%v on=%v: the knob never reached its far edge", reduced, start)
			}
			to := fill()
			if reduced {
				if !mid || midFill != to {
					t.Errorf("reduced motion, from on=%v: 60ms in the knob at its edge is %v and the pill %v (want %v), want both at once", start, mid, midFill, to)
				}
				continue
			}
			if mid {
				t.Errorf("from on=%v: 60ms into the slide the knob is already at its far edge: it jumped", start)
			}
			if midFill == from || midFill == to {
				t.Errorf("from on=%v: 60ms in the pill is %v, an end (%v → %v), want a blend", start, midFill, from, to)
			}
		}
	}
}

// closeTo is c within a few levels of want per channel, for antialiased
// edges.
func closeTo(c, want color.RGBA) bool {
	d := func(a, b uint8) bool { x := int(a) - int(b); return x > -24 && x < 24 }
	return d(c.R, want.R) && d(c.G, want.G) && d(c.B, want.B)
}
