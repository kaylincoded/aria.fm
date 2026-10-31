package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Every rail control tips to its right — the toggle, Library and Search,
// sign out and Preferences — where a tip above would cover the control
// above it, and the toggle's would go up under the macOS traffic lights.
func TestRailControlsTipBeside(t *testing.T) {
	for _, darwin := range []bool{false, true} {
		was := darwinShell
		darwinShell = darwin
		s, tt, _ := newTestShell(t, 1280, 800, false)
		if darwin {
			tt.SetTitleBar(ui.TitleBar{Height: 66, Left: 88})
		}
		s.sidebarMode = "rail"
		settle(tt)
		for _, label := range []string{"Expand sidebar", "Library", "Search", "Sign out", "Preferences (" + modKeyName() + "+,)"} {
			b, ok := tt.Find(label)
			if !ok {
				t.Fatalf("no %q", label)
			}
			tt.Move(b.X+b.W/2, b.Y+b.H/2)
			tt.Advance(2 * time.Second)
			settle(tt)
			// The tip's light fill, the theme's inverse, to the right.
			img := tt.Image()
			y := int(b.Y + b.H/2)
			light := 0
			for x := int(b.X + b.W + 8); x < int(b.X+b.W+60); x++ {
				if p := img.RGBAAt(x, y); p.R > 200 && p.G > 200 && p.B > 200 {
					light++
				}
			}
			if light < 20 {
				t.Errorf("darwin %v: %q has no tip beside it", darwin, label)
			}
			tt.Move(640, 400)
			tt.Advance(time.Second)
			settle(tt)
		}
		darwinShell = was
	}
}
