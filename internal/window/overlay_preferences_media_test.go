package window

import (
	"testing"
)

const mediaControlsTitle = "Show in the system's media controls"

// General's switch over the system's media controls: the frame's words,
// on as the settings come, under What's New and over the hotkey hints.
func TestGeneralHasTheMediaControlsSwitch(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	for _, want := range []string{
		mediaControlsTitle,
		"The song, its artwork and play, pause and skip, in the desktop's own media panel and on media keys.",
	} {
		if !tt.HasText(want) {
			t.Fatalf("no %q among %q", want, tt.Texts())
		}
	}
	row := place(t, tt, mediaControlsTitle)
	if above, below := place(t, tt, "Show What's New after updates"), place(t, tt, "Hotkey hints"); row.Y <= above.Y || row.Y >= below.Y {
		t.Errorf("the row is at %v, What's New at %v and the hotkey hints at %v", row.Y, above.Y, below.Y)
	}
	if !s.prefs().settings.UI.MediaControls {
		t.Fatal("the switch comes off")
	}
	shot(t, tt, "prefs-general-media-controls-1280")
	drain(calls)

	// Off at once: the backend hears it from the press, not from a save
	// button or the dialog closing.
	clickToggle(t, tt, 1280, mediaControlsTitle)
	if got := next(t, calls); got != "set-media-controls:off" {
		t.Errorf("the switch called %q", got)
	}
	settle(tt)
	if s.prefs().settings.UI.MediaControls || s.b.(*fixture).settings.UI.MediaControls {
		t.Error("still on after the switch")
	}
	clickToggle(t, tt, 1280, mediaControlsTitle)
	if got := next(t, calls); got != "set-media-controls:on" {
		t.Errorf("the switch called %q", got)
	}
	settle(tt)
	if !s.prefs().settings.UI.MediaControls {
		t.Error("still off after the second press")
	}
	// The rows around it did not move for either press.
	if again := place(t, tt, mediaControlsTitle); again != row {
		t.Errorf("the row moved from %+v to %+v", row, again)
	}
}

// A save that fails puts the switch back and says so.
func TestTheMediaControlsSwitchRollsBack(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	s.b.(*fixture).failSet = true
	clickToggle(t, tt, 1280, mediaControlsTitle)
	settle(tt)
	if !s.prefs().settings.UI.MediaControls {
		t.Error("the failed save kept the new value")
	}
	if !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("no toast for the failure: %q", tt.Texts())
	}
}

// Where there is no bridge the switch would turn nothing, and is not
// drawn; the rows that are there stand as they do without it.
func TestNoMediaControlsSwitchWithoutABridge(t *testing.T) {
	_, with, _ := openPrefs(t, 1280, 800)
	gap := place(t, with, "Hotkey hints").Y - place(t, with, "Show What's New after updates").Y

	f := newFixture()
	f.noMediaControls = true
	s, tt := shellOverBackend(t, f, 1280, 800, func(s *Shell) { s.preferencesOpen = true })
	if !s.prefs().loaded {
		t.Fatal("Preferences never settled")
	}
	if tt.HasText(mediaControlsTitle) {
		t.Error("a switch over a bridge that is not there")
	}
	bare := place(t, tt, "Hotkey hints").Y - place(t, tt, "Show What's New after updates").Y
	if bare >= gap {
		t.Errorf("without the row the hotkey hints are %v under What's New, with it %v", bare, gap)
	}
}
