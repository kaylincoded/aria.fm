package window

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Following the desktop (omarchy.go, docs/theming.md). Every test here
// gives the reader a state directory of its own: none reads the theme of
// the machine it runs on.

// noDesktopTheme is where the suite's reader looks unless a test says
// otherwise: a state directory that is never made, so nothing is there.
// The reader's root is XDG_STATE_HOME, which is what a test sets
// (fakeDesktop, with t.Setenv, which puts this back).
var noDesktopTheme = filepath.Join(os.TempDir(), "aria.fm-tests-no-desktop-theme")

func init() { _ = os.Setenv("XDG_STATE_HOME", noDesktopTheme) }

// fakeDesktop points the reader at an empty state directory and hands back
// what a desktop does to it: set swaps a theme in the way omarchy-theme-set
// does (rm -rf current/theme, mv the next one in, then write theme.name),
// and clear takes the theme away.
func fakeDesktop(t *testing.T) (set func(name, background, foreground string), clear func()) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Omarchy is followed on linux only")
	}
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	current := filepath.Join(state, "omarchy", "current")
	if err := os.MkdirAll(current, 0o755); err != nil {
		t.Fatal(err)
	}
	set = func(name, background, foreground string) {
		t.Helper()
		next := filepath.Join(current, "next-theme")
		colors := fmt.Sprintf("mode = \"dark\"\naccent = \"#657ea7\"\nbackground = %q\nforeground = %q\n", background, foreground)
		err := os.MkdirAll(next, 0o755)
		if err == nil {
			err = os.WriteFile(filepath.Join(next, "colors.toml"), []byte(colors), 0o644)
		}
		if err == nil {
			err = os.RemoveAll(filepath.Join(current, "theme"))
		}
		if err == nil {
			err = os.Rename(next, filepath.Join(current, "theme"))
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(current, "theme.name"), []byte(name+"\n"), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	clear = func() {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(current, "theme")); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(current, "theme.name"))
	}
	return set, clear
}

// settleUntil settles until ok, for at most a few seconds of real time: the
// desktop is read beside the main thread, on the wall clock.
func settleUntil(tt *ui.Tester, ok func() bool) bool {
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
		settle(tt)
		if ok() {
			return true
		}
	}
	return false
}

// endThemeFade walks the tester's clock past a pick's cross-fade.
func endThemeFade(tt *ui.Tester) {
	tt.Advance(2 * themeFadeDur)
	settle(tt)
}

func openAppearance(s *Shell, tt *ui.Tester) {
	s.update(func() {
		s.preferencesOpen = true
		s.prefs().tab = "appearance"
	})
	settle(tt)
}

func omarchyTiles(tt *ui.Tester) []string {
	var out []string
	for _, x := range tt.Texts() {
		if len(x) >= 7 && x[:7] == "Omarchy" {
			out = append(out, x)
		}
	}
	return out
}

const (
	tokyoNightBG, tokyoNightFG = "#1a1b26", "#a9b1d6"
	nordBG, nordFG             = "#2e3440", "#d8dee9"
)

// The desktop moved on while another theme was selected: Preferences reads
// it again when it opens, so the tile and the pick are today's theme.
func TestOmarchyPickedAfterTheDesktopMoved(t *testing.T) {
	set, _ := fakeDesktop(t)
	set("tokyo-night", tokyoNightBG, tokyoNightFG)
	s, tt := shellOverBackend(t, newFixture(), 1280, 800, nil) // stored theme: aria
	defer s.followDesktop(false)
	set("nord", nordBG, nordFG)
	openAppearance(s, tt)
	shot(t, tt, "omarchy-tile-after-the-desktop-moved")
	if !tt.HasText("Omarchy: Nord") || tt.HasText("Omarchy: Tokyo Night") {
		t.Fatalf("the desktop is on Nord; the picker offers %q: the palette was read once, at boot", omarchyTiles(tt))
	}
	pickTile(t, tt, "Omarchy: Nord")
	settle(tt)
	endThemeFade(tt)
	if got := hexOf(s.k.Background); got != nordBG {
		t.Errorf("picked Omarchy with the desktop on Nord (%s): the app is on %s", nordBG, got)
	}
	// And it stays: the follower has nothing to correct.
	time.Sleep(omarchyPoll + 200*time.Millisecond)
	endThemeFade(tt)
	if got := hexOf(s.k.Background); got != nordBG {
		t.Errorf("a poll later the app is on %s, want %s", got, nordBG)
	}
}

// The desktop moves while Preferences is already open on the picker: the
// tile is the one read at open, and picking it must still land on what the
// desktop wears now, not on what the tile was painted from.
func TestOmarchyPickLandsOnTheDesktopAsItIsNow(t *testing.T) {
	set, _ := fakeDesktop(t)
	set("tokyo-night", tokyoNightBG, tokyoNightFG)
	s, tt := shellOverBackend(t, newFixture(), 1280, 800, nil)
	defer s.followDesktop(false)
	openAppearance(s, tt)
	if !tt.HasText("Omarchy: Tokyo Night") {
		t.Fatalf("the picker offers %q", omarchyTiles(tt))
	}
	set("nord", nordBG, nordFG)
	pickTile(t, tt, "Omarchy: Tokyo Night")
	if !settleUntil(tt, func() bool { return tt.HasText("Omarchy: Nord") }) {
		t.Errorf("picked Omarchy with the desktop on Nord: the tile still reads %q", omarchyTiles(tt))
	}
	endThemeFade(tt)
	if got := hexOf(s.k.Background); got != nordBG {
		t.Errorf("picked Omarchy with the desktop on Nord (%s): the app is on %s and stays there, since the follower took the file as it is now for what was applied", nordBG, got)
	}
}

// A desktop theme that shows up after boot is offered at the next open, and
// one that went away while something else was selected is not.
func TestOmarchyOfferFollowsTheDesktop(t *testing.T) {
	set, clear := fakeDesktop(t)
	s, tt := shellOverBackend(t, newFixture(), 1280, 800, nil)
	defer s.followDesktop(false)
	openAppearance(s, tt)
	if got := omarchyTiles(tt); len(got) != 0 {
		t.Fatalf("no desktop theme, and the picker offers %q", got)
	}
	s.update(func() { s.closePreferences() })
	settle(tt)

	set("nord", nordBG, nordFG)
	openAppearance(s, tt)
	if !tt.HasText("Omarchy: Nord") {
		t.Errorf("a desktop theme appeared after boot and the picker does not offer it: %q", omarchyTiles(tt))
	}
	s.update(func() { s.closePreferences() })
	settle(tt)

	clear()
	openAppearance(s, tt)
	if got := omarchyTiles(tt); len(got) != 0 {
		t.Errorf("the desktop theme is gone and the picker still offers %q", got)
	}
}

// Selected, the palette in use outlives the desktop theme it came from:
// opening Preferences reads the desktop again and must not drop it.
func TestOmarchySelectedSurvivesTheThemeGoingAway(t *testing.T) {
	set, clear := fakeDesktop(t)
	set("tokyo-night", tokyoNightBG, tokyoNightFG)
	s, tt := shellOverBackend(t, fixtureWithTheme("omarchy"), 1280, 800, nil)
	defer s.followDesktop(false)
	if got := hexOf(s.k.Background); got != tokyoNightBG {
		t.Fatalf("boot: the app is on %s, want the desktop's %s", got, tokyoNightBG)
	}
	clear()
	openAppearance(s, tt)
	time.Sleep(omarchyPoll + 200*time.Millisecond)
	settle(tt)
	if got := hexOf(s.k.Background); got != tokyoNightBG {
		t.Errorf("the desktop theme went away mid-run: the app moved to %s", got)
	}
	if !tt.HasText("Omarchy: Tokyo Night") {
		t.Errorf("the selected tile is gone from the picker: %q", tt.Texts())
	}
	// It comes back as something else, and is followed.
	set("nord", nordBG, nordFG)
	if !settleUntil(tt, func() bool { return hexOf(s.k.Background) == nordBG }) {
		t.Errorf("the desktop came back on Nord and the app is on %s", hexOf(s.k.Background))
	}
	if !tt.HasText("Omarchy: Nord") {
		t.Errorf("the tile was not renamed: %q", omarchyTiles(tt))
	}
}

// No test reads the desktop theme of the machine it runs on: the grid in
// Appearance, and every screenshot of it, would differ between an Omarchy
// desktop and CI (aria.fm-i24e.19.50). The suite's reader starts with no
// desktop theme at all (noDesktopTheme, below); a test that wants one makes
// it with fakeDesktop.
func TestTheSuiteSeesNoDesktopThemeOfItsOwnMachine(t *testing.T) {
	if doc, ok := readOmarchy(); ok {
		t.Fatalf("the reader found %q under %s: a test would see this machine's desktop theme", doc.Name, omarchyCurrent())
	}
	s, tt, _ := openPrefs(t, 1280, 800)
	openAppearance(s, tt)
	if got := omarchyTiles(tt); len(got) != 0 {
		t.Errorf("Appearance offers %q with no desktop theme set up by the test", got)
	}
	if s.theme().ctx.omarchy != nil {
		t.Errorf("the theme engine holds a desktop theme: %q", s.theme().ctx.omarchy.Name)
	}
}

// pickTile clicks a theme tile, scrolling the pane to it first: below the
// fold the tile takes no click in 1.0's tester, where v0.11's clicked it
// clipped (aria.fm-gt8g). The wheel brings it into view.
func pickTile(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for range 20 {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %q tile", name)
		}
		if r.Y+r.H < 600 {
			break
		}
		tt.Wheel(ui.Point{X: 720, Y: 400}, 0, 120, true, 0)
		settle(tt)
	}
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
}
