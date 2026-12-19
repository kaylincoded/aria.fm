package window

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
		s.update(func() { s.sidebarMode = "rail" })
		settle(tt)
		for _, label := range []string{"Expand sidebar", "Library", "Search", "Sign out", "Preferences (" + modKeyName() + "+,)"} {
			b, ok := tt.Find(label)
			if !ok {
				t.Fatalf("no %q", label)
			}
			tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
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
			tt.MoveTo(ui.Point{X: 640, Y: 400})
			tt.Advance(time.Second)
			settle(tt)
		}
		darwinShell = was
	}
}

// Sidebar.tsx's rail brand: the mark IS the toggle. The "a." monogram, its
// dot in the brand color (--mono-dot falls back to it outside the sign-in
// mark), until the pointer or the keyboard focus comes to
// it, when it becomes the expand glyph.
func TestRailToggleIsTheMonogram(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.sidebarMode = "rail" })
	settle(tt)
	b, ok := tt.Find("Expand sidebar")
	if !ok {
		t.Fatalf("no %q: %q", "Expand sidebar", tt.Texts())
	}
	dot := func() int {
		img := tt.Image()
		n := 0
		for y := int(b.Y); y < int(b.Y+b.H); y++ {
			for x := int(b.X); x < int(b.X+b.W); x++ {
				p := img.RGBAAt(x, y)
				// The dot is ~2px at 22px: count rose, not the exact token.
				if int(p.R) > int(p.G)+60 && int(p.R) > int(p.B)+30 {
					n++
				}
			}
		}
		return n
	}
	if dot() < 1 {
		t.Error("the rail's toggle shows no monogram dot at rest")
	}
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	if dot() >= 1 {
		t.Error("hovered, the toggle still shows the monogram, not the expand glyph")
	}
}
