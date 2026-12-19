package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// Every dialog's scrim blurs the app behind it as the command palette's
// does, backdrop-blur-sm's 8px (aria.fm-owz3); the 0.8.x app's modals had the
// tint alone, and so did the port. Measured as TestPaletteBackdropBlurIsEight
// measures it: across the Shuffle pill's hard top edge, a Gaussian's
// 10%-to-90% rise is 2.56 of its standard deviations, 20.5px at 8 and none
// unblurred.
func TestDialogsBackdropBlurIsEight(t *testing.T) {
	for _, d := range []struct {
		name, label string
		open        func(s *Shell)
	}{
		{"preferences", "Preferences", func(s *Shell) { s.preferencesOpen = true }},
		{"sign-out", "", func(s *Shell) { s.confirmSignOut = true }},
		{"whats-new", "", func(s *Shell) {
			s.b.(*fixture).conn.notes = fixtureNotes
			s.pendingWhatsNew()
		}},
		{"credits", "", func(s *Shell) { s.requestCredits(&fixtureSongs[3]) }},
		{"playlist-delete", "", func(s *Shell) {
			s.deletePlaylist(&types.Playlist{ID: "pl-1", Name: "Late Night Drive"})
		}},
	} {
		t.Run(d.name, func(t *testing.T) {
			gpu(t)
			s, tt, _ := newTestShell(t, 1280, 800, false)
			pill, ok := tt.Find("Shuffle")
			if !ok {
				t.Fatal("no Shuffle button to blur")
			}
			handled(s, tt, func() { d.open(s) })
			settle(tt)
			tt.Advance(400 * time.Millisecond)
			settle(tt)
			shot(t, tt, "dialog-blur-"+d.name+"-1280")
			img := tt.Image()
			x := int(pill.X + pill.W/2)
			red := func(y int) float64 { return float64(img.RGBAAt(x, y).R) }
			top := int(pill.Y)
			outside, inside := red(top-40), red(top+int(pill.H/2))
			if inside-outside < 15 {
				t.Fatalf("the pill reads %v against %v outside it: nothing to measure (is the dialog over it?)", inside, outside)
			}
			crossing := func(frac float64) float64 {
				level := outside + (inside-outside)*frac
				for y := top - 40; y < top+int(pill.H/2); y++ {
					if a, b := red(y), red(y+1); a < level && b >= level {
						return float64(y) + (level-a)/(b-a)
					}
				}
				t.Fatalf("the edge never crosses %v%%", frac*100)
				return 0
			}
			rise := crossing(0.9) - crossing(0.1)
			if sigma := rise / 2.563; sigma < 7 || sigma > 9 {
				t.Errorf("behind %s the pill's edge rises over %.1fpx, a blur of %.1f; the palette's is 8", d.name, rise, sigma)
			}
		})
	}
}
