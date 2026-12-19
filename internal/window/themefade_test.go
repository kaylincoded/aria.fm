package window

import (
	"testing"
	"time"
)

// lib/theme/apply.ts: a theme picked in Preferences swaps inside a view
// transition, the browser's default 250ms cross-fade, where the boot-time
// apply (animate: false) and reduced motion are instant.
func TestThemePickCrossfades(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	settle(tt)
	p := s.prefs()
	from := s.k.Background
	other := ""
	for _, ch := range themeChoices(s.theme().ctx) {
		if ch.ref != p.settings.UI.Theme && ch.ref != nativeTheme && ch.ref != "" {
			other = ch.ref
			break
		}
	}
	if other == "" {
		t.Fatal("no second theme to pick")
	}
	// A handler's pick, run on the window's main thread as the click runs
	// it: the fade's frame loop is the window's (aria.fm-gt8g).
	s.post(s.act(func() {
		s.chooseTheme(p, other)
	}))
	to := resolveTheme(other, s.theme().ctx).application.k.Background
	if from == to {
		t.Skip("the two themes share a background")
	}
	tt.Frame()
	if s.k.Background != from {
		t.Errorf("the pick cut to %v at once, want a fade from %v", s.k.Background, from)
	}
	tt.Advance(125 * time.Millisecond)
	tt.Frame()
	if mid := s.k.Background; mid == from || mid == to {
		t.Errorf("mid-fade the background is %v, an end (%v → %v)", mid, from, to)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if s.k.Background != to {
		t.Errorf("after the fade the background is %v, want %v", s.k.Background, to)
	}
}
