package window

import (
	"fmt"
	"testing"
	"time"
)

// TestCoverColorTour writes the surfaces color from the cover touches, at
// a wide and a phone width, for the eye (aria.fm-kw5t.1). It asserts
// nothing past what the harness checks; ARIA_SHOTS is the point.
func TestCoverColorTour(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
		s, tt, _ := newTestShellCover(t, sz.w, sz.h, false, true)
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		name := func(what string) string { return fmt.Sprintf("tour-%s-%d", what, sz.w) }
		shot(t, tt, name("library"))
		edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, name("album"))
		edit(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, name("artist"))
		edit(s, tt, func() { s.navigate(route{kind: "stats"}) })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, name("stats"))
		if sz.w >= bpMD {
			edit(s, tt, func() { s.showPanel(panelNowPlaying) })
			tt.Advance(time.Second)
			settle(tt)
			shot(t, tt, name("nowplaying"))
			edit(s, tt, func() { s.togglePanel(panelNowPlaying) })
			settle(tt)
		}
		edit(s, tt, func() { s.lyricsOpen = true })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, name("lyrics"))
		edit(s, tt, func() { s.lyricsOpen = false; s.prefs().tab = "appearance"; s.preferencesOpen = true })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, name("prefs"))
	}
}
