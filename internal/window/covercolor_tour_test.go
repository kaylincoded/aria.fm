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

// TestCoverColorCovers writes the Library and the lyrics under very
// different covers and over a tinted theme, for the eye (aria.fm-kw5t.1).
func TestCoverColorCovers(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
		s, tt, _ := coverShell(t, sz.w, sz.h)
		for _, c := range []struct {
			name  string
			song  int
			theme string
		}{{"blue", 0, ""}, {"warm", 2, ""}, {"rose-catppuccin", 3, "builtin:catppuccin-mocha"}, {"warm-solarized", 2, "builtin:solarized-dark"}} {
			if c.theme != "" {
				edit(s, tt, func() { s.applyTheme(c.theme) })
			}
			playCoverTrack(s, tt, &fixtureSongs[c.song])
			tt.Advance(2 * coverFadeDur)
			settle(tt)
			shot(t, tt, fmt.Sprintf("covers-%s-library-%d", c.name, sz.w))
			edit(s, tt, func() { s.lyricsOpen = true })
			tt.Advance(time.Second)
			settle(tt)
			shot(t, tt, fmt.Sprintf("covers-%s-lyrics-%d", c.name, sz.w))
			edit(s, tt, func() { s.lyricsOpen = false })
			settle(tt)
		}
	}
}
