package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// e2e/preferences.spec.ts: the settings path stays inside the dialog at
// every width — neither past its edge nor squeezed off, with the Playback
// tab's EQ making the pane tall.
func TestSettingsPathStaysInsideTheDialog(t *testing.T) {
	for _, w := range []int{463, 520, 600, 900} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			s, tt, _ := newTestShell(t, w, 885, false)
			tt.Key(ui.Cmd, ui.KeyComma)
			settle(tt)
			if !s.preferencesOpen {
				t.Fatal("Ctrl+, didn't open Preferences")
			}
			if err := tt.Click("Playback"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			dialog, ok := tt.Find("Preferences")
			if !ok {
				t.Fatal("no dialog named Preferences")
			}
			path, ok := tt.Find("/HOME/LISTENER/.CONFIG/ARIA.FM/SETTINGS.JSON")
			if !ok {
				t.Fatalf("no settings path: %q", tt.Texts())
			}
			if path.Y+path.H > dialog.Y+dialog.H+1 || path.Y >= dialog.Y+dialog.H || path.H < 8 {
				t.Errorf("the path at %v, the dialog ends at %v", path, dialog.Y+dialog.H)
			}
		})
	}
}
