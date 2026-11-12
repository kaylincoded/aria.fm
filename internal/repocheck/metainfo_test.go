package repocheck

import (
	"encoding/xml"
	"os"
	"regexp"
	"strings"
	"testing"
)

// metainfoFile is the one AppStream file: the Flatpak installs it as it is,
// and scripts/package-native.sh copies it into the tarball AUR and RPM
// install, so GNOME Software and KDE Discover show it for every Linux
// package.
const metainfoFile = "../../packaging/flatpak/fm.aria.Client.metainfo.xml"

// The metainfo describes the app that ships: one native executable, under
// the project's attribution (aria.fm-i24e.19.46). It said "a Go sidecar
// paired with an Electron shell", "Chromium renders the UI", and named a
// person as the developer.
func TestMetainfoDescribesTheNativeApp(t *testing.T) {
	src, err := os.ReadFile(metainfoFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Developer struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"name"`
		} `xml:"developer"`
		Description struct {
			Inner string `xml:",innerxml"`
		} `xml:"description"`
		Launchable string `xml:"launchable"`
	}
	if err := xml.Unmarshal(src, &doc); err != nil {
		t.Fatalf("%s does not parse: %v", metainfoFile, err)
	}
	if got := strings.TrimSpace(doc.Developer.Name); got != "Cmdly" {
		t.Errorf("developer name = %q, want %q (attribution is the project's, never a person's)", got, "Cmdly")
	}
	if doc.Developer.ID != "dev.cmdly" {
		t.Errorf("developer id = %q, want dev.cmdly", doc.Developer.ID)
	}
	// Comments too: a software center doesn't show them, but the next
	// person to edit the file reads them as the reason for what is there.
	stale := regexp.MustCompile(`(?i)electron|chromium|sidecar|webview|web view`)
	for i, line := range strings.Split(string(src), "\n") {
		if m := stale.FindString(line); m != "" {
			t.Errorf("%s:%d mentions %q; the app is one native executable: %s", metainfoFile, i+1, m, strings.TrimSpace(line))
		}
	}
	if !strings.Contains(doc.Description.Inner, "librespot") {
		t.Errorf("the description no longer says how playback works (librespot)")
	}
	// package-native.sh rewrites exactly this line for the tarball and
	// refuses to build when it doesn't match.
	if doc.Launchable != "fm.aria.Client.desktop" {
		t.Errorf("launchable = %q, want fm.aria.Client.desktop (scripts/package-native.sh rewrites it)", doc.Launchable)
	}
}
