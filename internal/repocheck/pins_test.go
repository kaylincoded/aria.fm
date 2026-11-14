package repocheck

import (
	"regexp"
	"strings"
	"testing"
)

// Launcher pins made against the Electron releases (aria.fm-i24e.25). A pin
// in a dock or panel names a desktop id, and the Electron packages' ids are
// not the native one's: the deb installed aria-shell.desktop (the 0.8.0
// deb's file list) and the tarball that AUR and RPM install from carried
// aria.desktop (v0.8.2's scripts/package-electron.sh); every native package
// installs aria-fm.desktop. The pin is dropped at the upgrade.
//
// The decision is to let it go and say so in the release notes, rather than
// keep the old ids installed as hidden entries: a pin on a hidden entry
// opens the app, and the dock then shows the running app as a second icon
// beside it (packaging/README.md, "Launcher pins"). So each package
// installs exactly one desktop entry, and this holds the recipes to that.

// desktopFile finds a desktop file's name in a recipe line.
var desktopFile = regexp.MustCompile(`[A-Za-z0-9._-]+\.desktop\b`)

// desktopNames is the set of desktop file names text mentions on the lines
// that keep(line) accepts.
func desktopNames(text string, keep func(line string) bool) map[string]bool {
	names := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "#") || !keep(line) {
			continue
		}
		for _, name := range desktopFile.FindAllString(line, -1) {
			names[name] = true
		}
	}
	return names
}

func only(t *testing.T, where string, got map[string]bool, want string) {
	t.Helper()
	if len(got) != 1 || !got[want] {
		t.Errorf("%s: desktop entries %v, want %s alone", where, keysOfSet(got), want)
	}
}

func keysOfSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestEveryPackageInstallsOneDesktopEntry(t *testing.T) {
	const entry = "aria-fm.desktop"
	script := read(t, "scripts/package-native.sh")

	// The tarball and the AppImage: what the script puts into $STAGE and
	// $APPDIR. appimagetool also wants exactly one in the AppDir.
	for _, dest := range []string{`"$STAGE/`, `"$APPDIR/`} {
		only(t, "scripts/package-native.sh into "+dest+`"`, desktopNames(script, func(line string) bool {
			return strings.Contains(line, dest)
		}), entry)
	}
	// The deb: MyGo writes its one entry, and finish-deb is not asked for
	// another (it refuses a package that has two).
	finish := strings.Index(script, "\n  go run ./cmd/finish-deb -deb ")
	if finish < 0 {
		t.Fatal("scripts/package-native.sh does not run cmd/finish-deb on the deb")
	}
	call, _, _ := strings.Cut(script[finish+1:], "\n\n")
	if strings.Contains(call, "-alias") {
		t.Errorf("the deb is given a second desktop entry:\n%s", call)
	}

	// AUR (stable and beta) and RPM: what they install under applications/.
	for _, recipe := range []string{"packaging/aur/PKGBUILD", "packaging/aur-beta/PKGBUILD", "packaging/rpm/aria-fm.spec"} {
		only(t, recipe, desktopNames(read(t, recipe), func(line string) bool {
			return strings.Contains(line, "/applications/")
		}), entry)
	}

	// The id that did not change must stay what it was: its pins survive.
	if !exists("packaging/flatpak/fm.aria.Client.desktop") {
		t.Error("the Flatpak's desktop entry is no longer fm.aria.Client.desktop; its pins name that id")
	}
}
