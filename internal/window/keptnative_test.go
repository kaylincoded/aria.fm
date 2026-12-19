package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Differences from the 0.8.x app the QA sweep found and judged harmless, kept as
// the native app has them and recorded in PARITY.md as deliberate deviations
// (aria.fm-i24e.19.47, decided in aria.fm-i24e.20). Each test holds the native side, so it stays a
// decision rather than an accident: one that fails is one that changed.

// Ctrl/⌘+, opens Preferences while a text field has the focus. In the 0.8.x app
// the typing guard sits above that chord, alone of the five, so it does
// nothing there.
func TestPreferencesChordWhileTyping(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Fatal("setup: the filter isn't focused")
	}
	tt.Key(ui.Ctrl, ui.KeyComma)
	settle(tt)
	if !s.preferencesOpen {
		t.Errorf("Ctrl+, with the filter focused didn't open Preferences")
	}
}

// Under the sign-out confirm, a modal, Space is the dialog's: it presses
// the focused button and playback is left alone. The 0.8.x app's window handler
// runs under the dialog too and toggles playback.
func TestSpaceUnderTheSignOutConfirm(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	handled(s, tt, func() { s.confirmSignOut = true })
	settle(tt)
	drain(calls)
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := pbQuiet(calls); hasCall(got, "pause") || hasCall(got, "play") || !s.st.playing {
		t.Errorf("Space under the sign-out confirm reached the transport: calls %q, playing %v", got, s.st.playing)
	}
}

// Escape over the credits modal closes the modal and leaves the page under
// it. The 0.8.x app's handler doesn't stop the event, so one press closes the
// modal and pops the page as well.
func TestEscapeOnCreditsKeepsThePage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	handled(s, tt, func() { s.navAlbum("al-1") })
	settle(tt)
	tr := fixtureSongs[0]
	handled(s, tt, func() { s.creditsFor = &tr })
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.creditsFor != nil {
		t.Errorf("Escape left the credits modal open")
	}
	if !s.nav.canBack() {
		t.Errorf("Escape closed the credits modal and popped the page under it")
	}
	// The same over the sign-out confirm.
	handled(s, tt, func() { s.confirmSignOut = true })
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.confirmSignOut || !s.nav.canBack() {
		t.Errorf("Escape over the sign-out confirm: open %v, page kept %v", s.confirmSignOut, s.nav.canBack())
	}
}
