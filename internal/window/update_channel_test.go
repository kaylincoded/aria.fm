package window

import (
	"testing"
	"time"

	"aria.fm/internal/updater"
	"github.com/egoist/mygo/ui"
)

// The update channel (aria.fm-pekr.4): a self-updating install chooses
// Stable or Beta, and the choice is written through.
func TestUpdateChannelWritesTheChoice(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	if !tt.HasText("Update channel") || !tt.HasText("Stable") {
		t.Fatalf("no update channel row: %q", tt.Texts())
	}
	if got := s.prefs().channel; got != "stable" {
		t.Fatalf("the control starts on %q", got)
	}
	if err := tt.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "set-channel:beta" {
		t.Errorf("Beta called %q", got)
	}
	settle(tt)
	if got := s.prefs().channel; got != "beta" {
		t.Errorf("the control shows %q after choosing Beta", got)
	}
	shot(t, tt, "prefs-update-channel")
}

func TestUpdateChannelRollsBackOnFailure(t *testing.T) {
	s, tt, _ := openPrefs(t, 1280, 800)
	s.b.(*fixture).failSet = true
	if err := tt.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.prefs().channel; got != "stable" {
		t.Errorf("the failed save left the control on %q", got)
	}
	if !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("no toast for the failure: %q", tt.Texts())
	}
}

// openPrefsInstalledBy opens Preferences on an install a package manager
// made.
func openPrefsInstalledBy(t *testing.T, src updater.InstallSource) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.b.(*fixture).source = src
	s.update(func() { s.preferencesOpen = true })
	settle(tt)
	return s, tt
}

// An AUR install has no control: it gets the command that swaps in the beta
// package, to copy, never to run.
func TestAURInstallShowsTheSwitchCommand(t *testing.T) {
	s, tt := openPrefsInstalledBy(t, updater.InstallSource{
		Manager: "aur", Package: "aria-fm-bin", Channel: updater.ChannelStable,
		OtherPackage: "aria-fm-beta-bin", SwitchCommand: "yay -S aria-fm-beta-bin",
	})
	for _, want := range []string{
		"Installed from the AUR as aria-fm-bin. To get beta builds, run:",
		"yay -S aria-fm-beta-bin",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Stable") || tt.HasText("Beta") {
		t.Error("a package manager's install shows the Stable / Beta control")
	}
	shot(t, tt, "prefs-update-channel-aur")
	if err := tt.Click("Copy"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The button itself confirms, as UpdateChannelRow's does on main
	// (`{copied ? "Copied" : "Copy"}`); it raises no toast.
	if _, ok := tt.Find("Copied"); !ok {
		t.Errorf("no confirmation: %q", tt.Texts())
	}
	if s.pendingClipboard != "" {
		t.Errorf("the command never reached the clipboard: %q pending", s.pendingClipboard)
	}
}

// Copying the switch command: the button reads "Copied" for 1.5s and then
// "Copy" again, and nothing else announces it (UpdateChannelRow's copy on
// main: setCopied(true), then false after 1500ms; a toast only for a
// failure, which a native clipboard write has none of).
func TestCopyingTheSwitchCommandSaysCopiedOnTheButton(t *testing.T) {
	s, tt := openPrefsInstalledBy(t, updater.InstallSource{
		Manager: "aur", Package: "aria-fm-bin", Channel: updater.ChannelStable,
		OtherPackage: "aria-fm-beta-bin", SwitchCommand: "yay -S aria-fm-beta-bin",
	})
	if err := tt.Click("Copy"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "prefs-update-channel-copied")
	if got := tt.Clipboard(); got != "yay -S aria-fm-beta-bin" {
		t.Errorf("the clipboard holds %q", got)
	}
	if len(s.toasts.items) != 0 {
		t.Errorf("copying raised a toast, %q; the TSX's button says it", s.toasts.items[0].msg)
	}
	if _, ok := tt.Find("Copy"); ok {
		t.Error("the button still reads Copy")
	}
	if _, ok := tt.Find("Copied"); !ok {
		t.Errorf("the button does not read Copied: %q", tt.Texts()[len(tt.Texts())-12:])
	}
	tt.Advance(1400 * time.Millisecond)
	settle(tt)
	if _, ok := tt.Find("Copied"); !ok {
		t.Error("Copied left before its 1.5s")
	}
	tt.Advance(200 * time.Millisecond)
	settle(tt)
	if _, ok := tt.Find("Copy"); !ok {
		t.Errorf("1.6s on, the button does not read Copy again")
	}
	// A second copy starts the 1.5s again, and leaving the tab ends it.
	if err := tt.Click("Copy"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Cache"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("General"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.Find("Copy"); !ok {
		t.Error("back on General the button still reads Copied: the row remounts in the TSX")
	}
}

func TestManagerWithoutBetasSaysWhereTheyAre(t *testing.T) {
	_, tt := openPrefsInstalledBy(t, updater.InstallSource{Manager: "copr", Package: "aria-fm", Channel: updater.ChannelStable})
	want := "Installed from COPR, which has no beta builds yet. " + betaElsewhere
	if !tt.HasText(want) {
		t.Errorf("missing %q: %q", want, tt.Texts())
	}
	if tt.HasText("Copy") {
		t.Error("a Copy button with no command")
	}
}
