package updater

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// withSource points detection at a marker holding line ("" for none) and
// at a PATH holding only helpers.
func withSource(t *testing.T, line string, helpers ...string) {
	t.Helper()
	t.Setenv("FLATPAK_ID", "")
	dir := t.TempDir()
	oldFile, oldRooms, oldLook, oldDpkg := installSourceFile, caskrooms, lookPath, dpkgList
	installSourceFile = filepath.Join(dir, "install-source")
	dpkgList = filepath.Join(dir, "aria-fm.list")
	caskrooms = []string{filepath.Join(dir, "no-caskroom")}
	lookPath = func(name string) (string, error) {
		for _, h := range helpers {
			if h == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { installSourceFile, caskrooms, lookPath, dpkgList = oldFile, oldRooms, oldLook, oldDpkg })
	if line != "" {
		if err := os.WriteFile(installSourceFile, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInstallSourceFromTheMarker(t *testing.T) {
	cases := []struct {
		name, line string
		helpers    []string
		want       InstallSource
	}{
		{"AUR stable, yay", "aur aria-fm-bin", []string{"yay"},
			InstallSource{"aur", "aria-fm-bin", ChannelStable, "aria-fm-beta-bin", "yay -S aria-fm-beta-bin"}},
		{"AUR beta, paru preferred", "aur aria-fm-beta-bin", []string{"yay", "paru"},
			InstallSource{"aur", "aria-fm-beta-bin", ChannelBeta, "aria-fm-bin", "paru -S aria-fm-bin"}},
		{"AUR with no helper: no command", "aur aria-fm-bin", nil,
			InstallSource{"aur", "aria-fm-bin", ChannelStable, "aria-fm-beta-bin", ""}},
		{"COPR: no beta channel yet", "copr aria-fm", []string{"yay"},
			InstallSource{"copr", "aria-fm", ChannelStable, "", ""}},
		{"no marker", "", nil, InstallSource{Manager: "unknown", Channel: ChannelStable}},
		{"malformed marker", "aur", nil, InstallSource{Manager: "unknown", Channel: ChannelStable}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withSource(t, c.line, c.helpers...)
			if got := DetectInstallSource(true); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// The deb carries no marker; dpkg's own file list identifies it.
func TestInstallSourceFromDpkg(t *testing.T) {
	withSource(t, "")
	if err := os.WriteFile(dpkgList, []byte("/opt/aria-fm/aria-fm\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := InstallSource{Manager: "apt", Package: "aria-fm", Channel: ChannelStable}
	if got := DetectInstallSource(true); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A self-updating install has no source, even with a stray marker around,
// and a flatpak is a flatpak wherever its files are.
func TestInstallSourceSelfUpdatingAndFlatpak(t *testing.T) {
	withSource(t, "aur aria-fm-bin", "yay")
	if got := DetectInstallSource(false); got != (InstallSource{}) {
		t.Errorf("self-updating install: %+v", got)
	}
	t.Setenv("FLATPAK_ID", "fm.aria.Client")
	if got := DetectInstallSource(false); got.Manager != "flatpak" || got.Package != "fm.aria.Client" || got.SwitchCommand != "" {
		t.Errorf("flatpak: %+v", got)
	}
}
