package platform

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
)

func glibProgramName(t *testing.T) string {
	t.Helper()
	glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("no GLib here: %v", err)
	}
	var gGetPrgname func() string
	purego.RegisterLibFunc(&gGetPrgname, glib, "g_get_prgname")
	return gGetPrgname()
}

// The program name GTK reads is the desktop file's name whatever the
// process was started as (aria.fm-i24e.19.51). Under `go test` the process
// is aria.fm.test, as a launch through /usr/bin/aria is `aria`.
func TestProgramNameIsTheDesktopFiles(t *testing.T) {
	if before := glibProgramName(t); before == DesktopID {
		t.Fatalf("GLib's program name is already %q: this test can't tell", before)
	}
	SetProgramName(DesktopID)
	if got := glibProgramName(t); got != DesktopID {
		t.Errorf("GLib's program name is %q, want %q, which aria-fm.desktop and its StartupWMClass name", got, DesktopID)
	}
}

// desktopKey reads one key of a desktop entry file.
func desktopKey(t *testing.T, path, key string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return v
		}
	}
	return ""
}

// The packages' desktop entry is MyGo's, which has neither key and no
// setting for them, so package-native.sh adds them: Keywords so a search
// for the service's name finds the app, as the Electron packages' entry
// did, and StartupWMClass naming the program name main sets. The Flatpak's entry is
// a file in the repo and has both.
func TestDesktopEntriesNameTheProgram(t *testing.T) {
	flatpak := "../../packaging/flatpak/fm.aria.Client.desktop"
	if got := desktopKey(t, flatpak, "StartupWMClass"); got != DesktopID {
		t.Errorf("%s: StartupWMClass=%q, want %q", flatpak, got, DesktopID)
	}
	keywords := desktopKey(t, flatpak, "Keywords")
	if len(strings.Split(strings.TrimSuffix(keywords, ";"), ";")) < 2 {
		t.Errorf("%s: Keywords=%q", flatpak, keywords)
	}
	script, err := os.ReadFile("../../scripts/package-native.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Keywords=" + keywords, "StartupWMClass=" + DesktopID} {
		if !regexp.MustCompile(`(?m)^\s*desktop_key .*'` + regexp.QuoteMeta(line) + `'$`).Match(script) {
			t.Errorf("scripts/package-native.sh doesn't add %q to the packages' desktop entry", line)
		}
	}
}
