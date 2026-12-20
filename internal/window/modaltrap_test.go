package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A dialog keeps the keyboard: Tab goes round what is in it and never
// reaches the page behind, Escape still closes it, and the focus goes back
// where it was (aria.fm-qt5w). Preferences and the report dialog were a
// plain overlay, so Tab walked the page under them.
func TestTabStaysInsideADialog(t *testing.T) {
	for _, c := range []struct {
		name, label string
		open        func(s *Shell, tt *ui.Tester)
	}{
		{"Preferences", "Preferences", func(s *Shell, tt *ui.Tester) {
			p := chordPresses(scPreferences)[0]
			tt.Key(p.mods, p.key)
		}},
		{"the report dialog", "Report a problem", func(s *Shell, tt *ui.Tester) {
			edit(s, tt, func() { s.openReport("") })
		}},
		{"the palette", "Command palette", func(s *Shell, tt *ui.Tester) {
			p := chordPresses(scPalette)[0]
			tt.Key(p.mods, p.key)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			arrive(tt)
			// Something on the page has the focus first, to come back to.
			opener := "Search"
			if err := tt.Focus(opener); err != nil {
				t.Fatalf("focus %q: %v", opener, err)
			}
			settle(tt)
			c.open(s, tt)
			arrive(tt)
			box, ok := dialogBox(tt, c.label)
			if !ok {
				t.Fatalf("no dialog %q among %q", c.label, tt.Texts())
			}
			for n := 1; n <= 40; n++ {
				tt.Key(0, ui.KeyTab)
				tt.Frame()
				f, ok := focusedNode(tt)
				if !ok {
					continue
				}
				if !inside(f.Bounds, box) {
					t.Fatalf("Tab %d put the focus on %q at %+v, outside %s at %+v", n, f.Name, f.Bounds, c.name, box)
				}
			}
			// A tip the keyboard's focus showed takes the first Escape, as
			// MyGo's Tooltip has it (the rail's tabs carry one); the next
			// closes the dialog.
			for range 2 {
				press(tt, ui.KeyEscape)
				arrive(tt)
				if _, still := dialogBox(tt, c.label); !still {
					break
				}
			}
			if _, still := dialogBox(tt, c.label); still {
				t.Fatalf("Escape left %s open", c.name)
			}
			if !tt.Focused(opener) {
				f, _ := focusedNode(tt)
				t.Errorf("after %s the focus is on %q, want %q back", c.name, f.Name, opener)
			}
		})
	}
}

// dialogBox is the largest element named label: the dialog, not a button
// that opens it.
func dialogBox(tt *ui.Tester, label string) (ui.Rect, bool) {
	var best ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == label && a.Bounds.W*a.Bounds.H > best.W*best.H {
			best = a.Bounds
		}
	}
	return best, best.W > 200 && best.H > 100
}

// focusedNode is the element assistive technology has the focus on.
func focusedNode(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Focused && a.Bounds.W > 0 {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

func inside(r, box ui.Rect) bool {
	return r.X >= box.X-1 && r.Y >= box.Y-1 && r.X+r.W <= box.X+box.W+1 && r.Y+r.H <= box.Y+box.H+1
}
