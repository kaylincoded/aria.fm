package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// aria.fm-0hrx.12: Preferences ▸ Playback's Crossfade and Automix.

// Crossfade steps from Off through the seconds to 12, each step saved, and
// stops there; Automix says it is not available and why.
func TestCrossfadeStepsFromOffToTwelveSeconds(t *testing.T) {
	s, tt, calls := openPlayback(t)
	for _, want := range []string{
		"Crossfade",
		"Fades each song into the next. The songs of one album still play straight through.",
		"Off",
		"Automix",
		"Not available. Automix blends songs on their beats, and aria.fm's player can't read a song's beats or tempo.",
	} {
		if !tt.HasText(want) {
			t.Errorf("Playback lacks %q", want)
		}
	}
	step := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		arrive(tt)
	}
	step("Longer crossfade")
	step("Longer crossfade")
	if got := strings.Join(called(calls), " "); got != "set-crossfade:1 set-crossfade:2" || !tt.HasText("2 s") {
		t.Fatalf("two steps up called %q and show %q", got, tt.Texts())
	}
	// The rows are the tab's last: scroll the pane to them for the shot.
	for range 4 {
		tt.Scroll(ui.Point{X: 760, Y: 400}, 0, 2000)
		arrive(tt)
	}
	shot(t, tt, "prefs-crossfade")
	step("Shorter crossfade")
	if got := strings.Join(called(calls), " "); got != "set-crossfade:1" || !tt.HasText("1 s") {
		t.Fatalf("a step down called %q", got)
	}
	handled(s, tt, func() { s.prefs().settings.Playback.Crossfade = maxCrossfade })
	settle(tt)
	step("Longer crossfade")
	if got := called(calls); len(got) != 0 || !tt.HasText("12 s") {
		t.Fatalf("a step past 12 s called %q", got)
	}
	s.b.(*fixture).failSet = true
	step("Shorter crossfade")
	if !tt.HasText("12 s") || !tt.HasText("Couldn't save setting: nope") {
		t.Fatalf("a failed save left %q", tt.Texts())
	}
}

// Where crossfade can't work, the row is dimmed, takes no press, and says
// why under it.
func TestCrossfadeWhereItCannotWorkSaysWhy(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	note := "Crossfade needs a newer version of aria.fm's player."
	s.b.(*fixture).crossfadeNote = note
	handled(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	handled(s, tt, func() { s.prefs().tab = "playback" })
	arrive(tt)
	called(calls)
	if !tt.HasText(note) {
		t.Fatalf("no note: %q", tt.Texts())
	}
	for range 4 {
		tt.Scroll(ui.Point{X: 760, Y: 400}, 0, 2000)
		arrive(tt)
	}
	shot(t, tt, "prefs-crossfade-unavailable")
	_ = tt.Click("Longer crossfade")
	arrive(tt)
	if got := called(calls); len(got) != 0 {
		t.Fatalf("the dimmed stepper called %q", got)
	}
}
