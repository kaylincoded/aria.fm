package window

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Now playing panel is found at the next launch as the listener left
// it, whichever way they shut it: open stays open, shut stays shut
// (aria.fm-tjtm).
func TestNowPlayingStaysShutAfterARestart(t *testing.T) {
	shut := map[string]func(t *testing.T, s *Shell, tt *ui.Tester){
		"its X":            func(t *testing.T, s *Shell, tt *ui.Tester) { tap(t, tt, "Close now playing") },
		"the bar's button": func(t *testing.T, s *Shell, tt *ui.Tester) { tap(t, tt, "Toggle now playing") },
		"the queue":        func(t *testing.T, s *Shell, tt *ui.Tester) { edit(s, tt, func() { s.togglePanel(panelQueue) }) },
		"Escape":           func(t *testing.T, s *Shell, tt *ui.Tester) { press(tt, ui.KeyEscape) },
		"a link in it":     func(t *testing.T, s *Shell, tt *ui.Tester) { tap(t, tt, "Open artist") },
	}
	for how, close := range shut {
		t.Run(how, func(t *testing.T) {
			// A link shuts the panel only where it lies over the page
			// (aria.fm-hscg); 1280 docks it.
			w := 1280
			if how == "a link in it" {
				w = 900
			}
			path := filepath.Join(t.TempDir(), "ui.json")
			s, tt, _ := newTestShell(t, w, 900, false)
			edit(s, tt, func() { s.uiPrefs = loadUIPrefs(path) })
			edit(s, tt, func() { s.applyUIPrefs() })
			arrive(tt)
			openNowPlaying(t, s, tt)
			close(t, s, tt)
			settle(tt)
			if s.nowPlayingOpen {
				t.Fatalf("%s did not shut the panel", how)
			}
			raw, _ := os.ReadFile(path)

			again, tt2, _ := newTestShell(t, w, 900, false)
			again.uiPrefs = loadUIPrefs(path)
			again.applyUIPrefs()
			arrive(tt2)
			if again.nowPlayingOpen || shows(tt2, "ABOUT THE ARTIST") {
				t.Errorf("shut by %s, the panel was open after a restart (ui.json %q)", how, raw)
			}
		})
	}
}
