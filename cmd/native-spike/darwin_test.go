package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// macOS: the window's title bar is hidden and its traffic lights inset over
// the content (Electron's titleBarStyle hiddenInset), so the brand bands drop
// their wordmark below them (pt-10 pb-2, aria.fm-air) — the Sidebar's and
// the sign-in stage's alike. Elsewhere the band is h-10.
func TestDarwinBandsClearTheTrafficLights(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	for _, darwin := range []bool{false, true} {
		darwinShell = darwin
		s, tt, _ := newTestShell(t, 1280, 800, false)
		mark, ok := tt.Find("aria")
		if !ok {
			t.Fatal("no wordmark")
		}
		if darwin && mark.Y < 40 {
			t.Errorf("darwin: the sidebar's wordmark at y=%v sits under the traffic lights", mark.Y)
		}
		if !darwin && mark.Y >= 40 {
			t.Errorf("not darwin: the wordmark at y=%v left the 40px band", mark.Y)
		}
		s.acct.signedIn = false
		settle(tt)
		mark, _ = tt.Find("aria")
		if darwin && mark.Y < 40 {
			t.Errorf("darwin: the sign-in stage's wordmark at y=%v sits under the traffic lights", mark.Y)
		}
	}
}

// With the sidebar collapsed the traffic lights are wider than the rail, so
// on macOS the back bar becomes one full-width title strip across the top:
// its controls start right of the lights, and the rail starts below it.
// In full screen, where the lights hide (TitleBar is zero), the layout is
// the usual one.
func TestDarwinRailUnderOneTitleStrip(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	darwinShell = true
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 88})
	s.sidebarMode = "rail"
	s.navAlbum("al-1")
	settle(tt)
	back, ok := tt.Find("Back")
	if !ok {
		t.Fatal("no Back")
	}
	if back.X < 88 {
		t.Errorf("Back at x=%v sits under the traffic lights", back.X)
	}
	if back.Y+back.H > 52 {
		t.Errorf("Back at %v isn't in the title strip", back)
	}
	expand, ok := tt.Find("Expand sidebar")
	if !ok {
		t.Fatal("no Expand sidebar")
	}
	if expand.Y < 52 {
		t.Errorf("the rail's toggle at y=%v is under the strip", expand.Y)
	}
	shot(t, tt, "darwin-rail-strip")

	// Full screen: no lights, no strip.
	tt.SetTitleBar(ui.TitleBar{})
	settle(tt)
	if back, _ := tt.Find("Back"); back.X < railW {
		t.Errorf("without lights Back at x=%v is over the rail", back.X)
	}
}
