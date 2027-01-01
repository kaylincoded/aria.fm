package window

import (
	"fmt"
	"os"
	"testing"
	"time"

	"aria.fm/internal/theme"
)

// TestLightTour writes the main surfaces on a light theme, with color from
// the cover off and on, for the eye (aria.fm-4vgw).
func TestLightTour(t *testing.T) {
	for _, cover := range []bool{false, true} {
		for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
			s, tt, _ := newTestShellCover(t, sz.w, sz.h, false, cover)
			edit(s, tt, func() { s.applyTheme("builtin:" + tourTheme()) })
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

// TestLightCatalogSheet writes every light built-in on the library and the
// album page, color from the cover on, for a contact sheet (aria.fm-8p9u).
func TestLightCatalogSheet(t *testing.T) {
	if os.Getenv("ARIA_SHOTS") == "" {
		t.Skip("writes screenshots only; set ARIA_SHOTS")
	}
	for _, e := range theme.Catalog {
		if e.Doc.Mode != "light" {
			continue
		}
		for _, cover := range []bool{false, true} {
			s, tt, _ := newTestShellCover(t, 1280, 800, false, cover)
			edit(s, tt, func() { s.applyTheme("builtin:" + e.Doc.Slug) })
			tt.Advance(2 * coverFadeDur)
			settle(tt)
			shot(t, tt, fmt.Sprintf("sheet-%s-cover%v-library", e.Doc.Slug, cover))
			edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
			tt.Advance(time.Second)
			settle(tt)
			shot(t, tt, fmt.Sprintf("sheet-%s-cover%v-album", e.Doc.Slug, cover))
		}
	}
}

// tourTheme is the tour's theme: ARIA_LIGHT_ONLY's, or Rosé Pine Dawn.
func tourTheme() string {
	if slug := os.Getenv("ARIA_LIGHT_ONLY"); slug != "" {
		return slug
	}
	return "rose-pine-dawn"
}
