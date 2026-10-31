package main

import "testing"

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
