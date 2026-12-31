package window

import (
	"fmt"
	"os"
	"testing"
	"time"

	"aria.fm/internal/theme"
)

// TestLightPagesSheet writes Preferences, Stats, Search and an artist page
// on every light built-in, at a wide and a phone width, with color from
// the cover off and on, for the eye (aria.fm-4vgw).
func TestLightPagesSheet(t *testing.T) {
	if os.Getenv("ARIA_SHOTS") == "" {
		t.Skip("writes screenshots only; set ARIA_SHOTS")
	}
	only := os.Getenv("ARIA_LIGHT_ONLY")
	for _, e := range theme.Catalog {
		if e.Doc.Mode != "light" || (only != "" && only != e.Doc.Slug) {
			continue
		}
		for _, cover := range []bool{false, true} {
			for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 800}} {
				s, tt, _ := newTestShellCover(t, sz.w, sz.h, false, cover)
				edit(s, tt, func() { s.applyTheme("builtin:" + e.Doc.Slug) })
				tt.Advance(2 * coverFadeDur)
				settle(tt)
				name := func(what string) string {
					return fmt.Sprintf("lp-%s-%s-cover%v-%d", e.Doc.Slug, what, cover, sz.w)
				}
				edit(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
				tt.Advance(time.Second)
				settle(tt)
				shot(t, tt, name("artist"))
				edit(s, tt, func() { s.navigate(route{kind: "stats"}) })
				tt.Advance(time.Second)
				settle(tt)
				shot(t, tt, name("stats"))
				onShell(s, tt, func() { s.nav.reset("search") })
				settle(tt)
				typeSearch(tt, "night", searchDebounce)
				tt.Advance(time.Second)
				settle(tt)
				shot(t, tt, name("search"))
				for _, tab := range []string{"appearance", "playback", "cache"} {
					edit(s, tt, func() { s.prefs().tab = tab; s.preferencesOpen = true })
					tt.Advance(time.Second)
					settle(tt)
					shot(t, tt, name("prefs-"+tab))
				}
				edit(s, tt, func() { s.preferencesOpen = false })
				settle(tt)
			}
		}
	}
}
