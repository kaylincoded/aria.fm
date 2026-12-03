package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Signed out, the 0.8.x app binds no global keys at all (useGlobalShortcuts'
// effect returns on `!signedIn`), so Space presses the focused button as it
// does anywhere. The root claimed it for the transport before the stage had
// decided there was no transport (aria.fm-i24e.19.47).
func TestSpaceOnTheSignInStage(t *testing.T) {
	_, tt, calls := signedOut(t, 1280, 800)
	drain(calls)
	for i := 0; i < 6 && !tt.Focused(signInPrimary); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused(signInPrimary) {
		t.Fatalf("couldn't tab to %q", signInPrimary)
	}
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := pbQuiet(calls); len(got) != 1 || got[0] != "sign-in" {
		t.Errorf("Space on the focused sign-in button called %q, want one sign-in", got)
	}
}
