package window

import (
	"fmt"
	"testing"
	"time"
)

// TestLightTour writes the main surfaces on a light theme, with color from
// the cover off and on, for the eye (aria.fm-4vgw).
func TestLightTour(t *testing.T) {
	for _, cover := range []bool{false, true} {
		for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
			s, tt, _ := newTestShellCover(t, sz.w, sz.h, false, cover)
			edit(s, tt, func() { s.applyTheme("builtin:rose-pine-dawn") })
			tt.Advance(2 * coverFadeDur)
			settle(tt)
			name := func(what string) string { return fmt.Sprintf("light-%s-cover%v-%d", what, cover, sz.w) }
			shot(t, tt, name("library"))
			for _, step := range []struct {
				what string
				fn   func()
			}{
				{"album", func() { s.navigate(route{kind: "album", id: "al-1"}) }},
				{"stats", func() { s.navigate(route{kind: "stats"}) }},
				{"nowplaying", func() {
					if sz.w >= bpMD {
						s.showPanel(panelNowPlaying)
					}
				}},
				{"lyrics", func() { s.lyricsOpen = true }},
				{"prefs", func() { s.lyricsOpen = false; s.prefs().tab = "appearance"; s.preferencesOpen = true }},
			} {
				edit(s, tt, step.fn)
				tt.Advance(time.Second)
				settle(tt)
				shot(t, tt, name(step.what))
			}
		}
	}
}
