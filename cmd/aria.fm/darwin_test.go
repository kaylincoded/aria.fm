package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// macOS, with the traffic lights showing: one title band, titleBandH tall,
// across the top in every mode. Expanded, the sidebar's band holds the
// lights and the wordmark beside them, the back bar beside it the same
// height, so their rules meet; collapsed, the band runs across the window
// with Back right of the lights and the rail below. The sign-in stage's band
// is the sidebar's, so the mark doesn't move when sign-in lands. In full
// screen (TitleBar zero) everything is the usual h-10.
func TestDarwinTitleBand(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	darwinShell = true
	lights := ui.TitleBar{Height: 66, Left: 88}

	for _, mode := range []string{"expanded", "rail"} {
		t.Run(mode, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			tt.SetTitleBar(lights)
			s.sidebarMode = mode
			s.navAlbum("al-1")
			settle(tt)
			back, ok := tt.Find("Back")
			if !ok {
				t.Fatal("no Back")
			}
			if mid := back.Y + back.H/2; mid < titleBandH/2-3 || mid > titleBandH/2+3 {
				t.Errorf("Back centered at y=%v, not in the %vpx title band", mid, titleBandH)
			}
			if back.X < lights.Left {
				t.Errorf("Back at x=%v under the lights", back.X)
			}
			shot(t, tt, "darwin-title-band-"+mode)
			if mode == "expanded" {
				mark, _ := tt.Find("aria")
				if mark.X < lights.Left || mark.Y+mark.H > titleBandH {
					t.Errorf("the wordmark at %v isn't beside the lights in the band", mark)
				}
			} else {
				expand, _ := tt.Find("Expand sidebar")
				if expand.Y < titleBandH {
					t.Errorf("the rail's toggle at y=%v is in the title band", expand.Y)
				}
			}
		})
	}

	t.Run("sign-in", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		tt.SetTitleBar(lights)
		settle(tt)
		inShell, _ := tt.Find("aria")
		s.acct.signedIn = false
		settle(tt)
		onStage, _ := tt.Find("aria")
		// Within the half pixel the sidebar's bottom rule takes from its
		// band, which the stage's band doesn't draw.
		if inShell.X != onStage.X || abs32(inShell.Y-onStage.Y) > 1 {
			t.Errorf("the mark moves from %v (stage) to %v (sidebar)", onStage, inShell)
		}
	})

	t.Run("full screen", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		tt.SetTitleBar(ui.TitleBar{})
		settle(tt)
		if mark, _ := tt.Find("aria"); mark.Y > bandH {
			t.Errorf("with no lights the wordmark at y=%v left the h-10 band", mark.Y)
		}
	})
}
