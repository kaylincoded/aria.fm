package app

import (
	"os"
	"path/filepath"
	"testing"
)

// installLayout is a temp tree shaped like the places an install runs from.
type installLayout struct {
	mount    string // read-only, as an AppImage's squashfs mount: holds the executable
	exe      string
	userDir  string // writable: where a user keeps a downloaded AppImage
	rootDir  string // read-only: where someone else put one
	userTar  string // a writable tarball install's executable
	elseApp  string // another program's AppDir
	elseFile string // another program's .AppImage, in a writable dir
}

func newInstallLayout(t *testing.T) installLayout {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	// Resolved, as a mount point is: macOS's temp dir is behind a symlink.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mk := func(parts ...string) string {
		p := filepath.Join(append([]string{root}, parts...)...)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	touch := func(p string) string {
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	l := installLayout{
		mount:   mk(".mount_ariaXXXX"),
		userDir: mk("Applications"),
		rootDir: mk("shared"),
		elseApp: mk(".mount_other"),
	}
	l.exe = touch(filepath.Join(l.mount, "aria-fm"))
	l.userTar = touch(filepath.Join(mk("aria-fm-tarball"), "aria-fm"))
	touch(filepath.Join(l.userDir, "aria.fm-0.9.0.AppImage"))
	touch(filepath.Join(l.rootDir, "aria.fm-0.9.0.AppImage"))
	l.elseFile = touch(filepath.Join(l.userDir, "editor.AppImage"))
	for _, ro := range []string{l.mount, l.rootDir} {
		if err := os.Chmod(ro, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })
	}
	return l
}

func envOf(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

// An AppImage's executable sits in a read-only squashfs mount
// (/tmp/.mount_*), and $APPIMAGE names the file the updater replaces. The
// write probe beside the executable failed, so the one self-updating Linux
// install read as package-managed: Preferences hid the updater and the
// launch check returned early (aria.fm-i24e.19.10).
func TestAppImageIsNotAManagedInstall(t *testing.T) {
	l := newInstallLayout(t)
	env := envOf(map[string]string{
		"APPIMAGE": filepath.Join(l.userDir, "aria.fm-0.9.0.AppImage"),
		"APPDIR":   l.mount,
	})
	if managedInstall("linux", l.exe, env) {
		t.Errorf("an AppImage in a directory the user can write (%s) reads as package-managed", l.userDir)
	}
	// Left in the directory after a probe, the updater's own temp files
	// would pile up beside the user's AppImage.
	entries, _ := os.ReadDir(l.userDir)
	if len(entries) != 2 {
		t.Errorf("the probe left files beside the AppImage: %d entries", len(entries))
	}
}

// Every install that is managed today stays managed.
func TestManagedInstallsStayManaged(t *testing.T) {
	l := newInstallLayout(t)
	ownImage := filepath.Join(l.userDir, "aria.fm-0.9.0.AppImage")
	for _, c := range []struct {
		name string
		goos string
		exe  string
		env  map[string]string
		want bool
	}{
		{"an AppImage where the user can't write", "linux", l.exe,
			map[string]string{"APPIMAGE": filepath.Join(l.rootDir, "aria.fm-0.9.0.AppImage"), "APPDIR": l.mount}, true},
		{"deb, under /opt", "linux", "/opt/aria-fm/aria-fm", nil, true},
		{"AUR and RPM, under /usr", "linux", "/usr/lib/aria-fm/aria-fm", nil, true},
		{"a root-owned tarball", "linux", l.exe, nil, true},
		{"a tarball the user owns", "linux", l.userTar, nil, false},
		// Started from a terminal or launcher that is itself an AppImage,
		// the process inherits that program's APPIMAGE and APPDIR: they say
		// nothing about this install, and its file is not ours to replace.
		{"deb, started from another program's AppImage", "linux", "/opt/aria-fm/aria-fm",
			map[string]string{"APPIMAGE": l.elseFile, "APPDIR": l.elseApp}, true},
		{"Flatpak or a root-owned tarball, started from another program's AppImage", "linux", l.exe,
			map[string]string{"APPIMAGE": l.elseFile, "APPDIR": l.elseApp, "FLATPAK_ID": "fm.aria.Client"}, true},
		{"a root-owned tarball with a stray APPIMAGE and no APPDIR", "linux", l.exe,
			map[string]string{"APPIMAGE": l.elseFile}, true},
		{"a tarball the user owns, started from another program's AppImage", "linux", l.userTar,
			map[string]string{"APPIMAGE": filepath.Join(l.rootDir, "aria.fm-0.9.0.AppImage"), "APPDIR": l.elseApp}, false},
		{"macOS takes no notice of APPIMAGE", "darwin", l.exe,
			map[string]string{"APPIMAGE": ownImage, "APPDIR": l.mount}, true},
		{"Windows, installed", "windows", `C:\Program Files\aria.fm\aria.fm.exe`, nil, false},
		{"Windows, from the Store", "windows", `C:\Program Files\WindowsApps\Cmdly.ariafm_1.0\aria.fm.exe`, nil, true},
	} {
		if got := managedInstall(c.goos, c.exe, envOf(c.env)); got != c.want {
			t.Errorf("%s: managed = %v, want %v", c.name, got, c.want)
		}
	}
}

// The AppImage this process runs from is named only when the executable is
// inside the mount the runtime made for it.
func TestRunningAppImage(t *testing.T) {
	l := newInstallLayout(t)
	image := filepath.Join(l.userDir, "aria.fm-0.9.0.AppImage")
	link := filepath.Join(t.TempDir(), "mnt")
	if err := os.Symlink(l.mount, link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		exe  string
		env  map[string]string
		want string
	}{
		{"ours", l.exe, map[string]string{"APPIMAGE": image, "APPDIR": l.mount}, image},
		{"APPDIR through a symlink", l.exe, map[string]string{"APPIMAGE": image, "APPDIR": link}, image},
		{"APPDIR with a trailing slash", l.exe, map[string]string{"APPIMAGE": image, "APPDIR": l.mount + "/"}, image},
		{"no APPDIR", l.exe, map[string]string{"APPIMAGE": image}, ""},
		{"no APPIMAGE", l.exe, map[string]string{"APPDIR": l.mount}, ""},
		{"someone else's", l.exe, map[string]string{"APPIMAGE": l.elseFile, "APPDIR": l.elseApp}, ""},
		{"a sibling whose name starts the same", l.exe, map[string]string{"APPIMAGE": image, "APPDIR": l.mount[:len(l.mount)-1]}, ""},
	} {
		if got := runningAppImage(c.exe, envOf(c.env)); got != c.want {
			t.Errorf("%s: runningAppImage = %q, want %q", c.name, got, c.want)
		}
	}
}

// An AppImage moved away while it runs is still a self-updating install:
// the updater refuses the update and says why (updater.AppImageMovedError).
// The probe looked beside where the image had been, so with that directory
// gone or renamed the install read as a package manager's, and Preferences
// told the user their package manager updates it (aria.fm-i24e.33).
func TestAMovedAppImageIsNotAPackageInstall(t *testing.T) {
	l := newInstallLayout(t)
	for _, c := range []struct{ name, image string }{
		{"its directory is gone too", filepath.Join(filepath.Dir(l.userDir), "Old Applications", "aria.fm-0.9.0.AppImage")},
		{"gone from a directory the user can't write", filepath.Join(l.rootDir, "aria.fm-0.8.9.AppImage")},
		{"gone from a directory the user can write", filepath.Join(l.userDir, "aria.fm-0.8.9.AppImage")},
	} {
		env := envOf(map[string]string{"APPIMAGE": c.image, "APPDIR": l.mount})
		if managedInstall("linux", l.exe, env) {
			t.Errorf("%s: an AppImage that moved away reads as package-managed", c.name)
		}
	}
}
