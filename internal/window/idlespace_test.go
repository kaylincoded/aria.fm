package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// App.tsx's handleTogglePlayback has no "nothing loaded" guard
// (aria.fm-i24e.19.21): with playback null, `pb?.is_playing ?? false` is
// false, so Space asks for Resume, which the backend turns into a play on
// this device (app.Resume: playWithRetry with the device id alone) — Space
// on a freshly opened app picks up what the account last had. The bar itself
// stays as it is until the backend says something is playing.
func TestSpaceOnAnIdleBarSendsResume(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, true)
	drain(calls)
	if s.st.track != nil {
		t.Fatal("setup: the idle fixture has a track loaded")
	}
	tt.Key(0, ui.KeySpace)
	settle(tt)
	got := pbQuiet(calls)
	if len(got) != 1 || got[0] != "play" {
		t.Errorf("Space with nothing loaded called %q; TSX calls Resume, once", got)
	}
	if s.st.playing || s.st.track != nil || s.st.clk.running {
		t.Errorf("Space with nothing loaded changed the bar: playing %v, track %v, clock running %v",
			s.st.playing, s.st.track, s.st.clk.running)
	}
	if !tt.HasText("Nothing playing") {
		t.Errorf("the idle strip is gone: %q", tt.Texts())
	}
}
