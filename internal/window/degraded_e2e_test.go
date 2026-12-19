package window

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// e2e/degraded.spec.ts (aria.fm-qdud): a session state change must not
// remount the library, which would lose its loaded pages and its scroll.
// A remounted library refetches, so the refetch is what's counted.
func TestSessionDropsKeepTheLibrary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		states []string
		shows  string
	}{
		// a terminal account state does not remount the library, and
		// scroll position survives it
		{"terminal", []string{sessionPremiumRequired}, "aria.fm needs Spotify Premium"},
		// a connectivity blip keeps the library and shows the banner
		{"blip", []string{string(app.SessionReconnecting), string(app.SessionDisconnected)}, "Disconnected from Spotify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			f := s.b.(*fixture)
			r, _ := tt.Find("Sleeptalk")
			for range 6 {
				tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 200)
				settle(tt)
			}
			// The list's scroll offset stands for the row v0.11's
			// ListState named first: MyGo 1.0's ScrollState says where
			// the list is scrolled to, not which row (aria.fm-gt8g).
			first := s.songs.list.Y()
			if first == 0 {
				t.Fatal("the list didn't scroll")
			}
			fetched := f.savedFetches.Load()
			for _, st := range tc.states {
				poke(s, func() { s.acct.session = st })
				settle(tt)
			}
			if !tt.HasText(tc.shows) {
				t.Errorf("no %q during the drop: %q", tc.shows, tt.Texts())
			}
			poke(s, func() { s.acct.session = string(app.SessionConnected) })
			settle(tt)
			if got := f.savedFetches.Load(); got != fetched {
				t.Errorf("the library fetched %d more pages: it remounted", got-fetched)
			}
			if again := s.songs.list.Y(); again != first {
				t.Errorf("scrolled to %v, back at %v after the drop", first, again)
			}
		})
	}
}
