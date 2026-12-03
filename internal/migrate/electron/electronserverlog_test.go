package electron

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"aria.fm/internal/platform"
)

// The Electron sidecar's own log on Windows (aria.fm-i24e.25):
// %LOCALAPPDATA%\aria.fm\logs\aria-server.log and its .1, outside the config
// directory the profile sweep works in. These tests run the sweep on a temp
// replica of %LOCALAPPDATA%, with the Windows layout chosen by name
// (electronElsewhere("windows", …)), so they run on any system and no real
// cache directory is read or written.

// localAppData is that replica: what the Electron release left in the
// cache directory's logs folder, and around it what is the native app's or
// someone else's.
var localAppData = []struct {
	path     string
	electron bool
}{
	{"aria.fm/logs/aria-server.log", true},
	{"aria.fm/logs/aria-server.log.1", true},

	// The native app's cache, in the same directory.
	{"aria.fm/audio/3f/3fa9c2.file", false},
	{"aria.fm/volume/volume", false},
	{"aria.fm/THIRD-PARTY-NOTICES.txt", false},
	// Another program's folder with a file of the same name.
	{"Some Other App/logs/aria-server.log", false},
}

// buildLocalAppData writes the replica and returns its root, the stand-in
// for os.UserCacheDir().
func buildLocalAppData(t *testing.T, extra ...string) string {
	t.Helper()
	base := filepath.Join(t.TempDir(), "Local")
	write := func(rel string) {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("content of "+rel), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range localAppData {
		write(e.path)
	}
	for _, rel := range extra {
		write(rel)
	}
	return base
}

// localKept is what must be left of the replica: everything that isn't the
// Electron release's, and extra, byte for byte.
func localKept(extra ...string) map[string]string {
	kept := map[string]string{}
	for _, e := range localAppData {
		if !e.electron {
			kept[e.path] = "content of " + e.path
		}
	}
	for _, rel := range extra {
		kept[rel] = "content of " + rel
	}
	return kept
}

// windowsPlaces is electronElsewhere as it answers on Windows, with base
// for %LOCALAPPDATA%.
func windowsPlaces(base string) []electronPlace {
	return electronElsewhere("windows", func() (string, error) { return base, nil })
}

// The first native launch on Windows takes the sidecar's log with the
// profile. Before this the sweep never looked outside the config directory,
// and up to 20 MiB of log nothing writes any more stayed in the cache
// directory.
func TestSweepTakesTheSidecarLogOnWindows(t *testing.T) {
	dir := buildProfile(t, nil)
	base := buildLocalAppData(t)
	logs := filepath.Join(base, "aria.fm", "logs")

	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...)
	if err != nil || !ran {
		t.Fatalf("sweep: ran %v, err %v", ran, err)
	}
	diffTrees(t, snapshot(t, base), localKept())
	// The folder was the sidecar's alone: empty, it goes too.
	if _, err := os.Lstat(logs); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the empty %s was left behind (%v)", logs, err)
	}
	// Outside the config directory, so the record names each by its full
	// path, the folder after its files.
	want := []string{filepath.Join(logs, "aria-server.log"), filepath.Join(logs, "aria-server.log.1"), logs}
	n := len(res.Removed)
	if n < len(want) || !slices.Equal(res.Removed[n-len(want):], want) {
		t.Errorf("the result's last entries are %q, want %q", res.Removed, want)
	}
	var bytes int64
	for _, tree := range [][]struct {
		path     string
		electron bool
	}{profileTree, localAppData} {
		for _, e := range tree {
			if e.electron {
				bytes += int64(len("content of " + e.path))
			}
		}
	}
	if res.FreedBytes != bytes {
		t.Errorf("freed %d bytes, the Electron files were %d", res.FreedBytes, bytes)
	}
	snap := snapshot(t, dir)
	if marker := readMarker(t, dir, snap); !slices.Equal(marker.Removed, res.Removed) || marker.FreedBytes != bytes {
		t.Errorf("marker = %+v, result %+v", marker, res)
	}
	diffTrees(t, snap, wantKept())

	// Once: a log that reappears (an old build started again) is not the
	// sweep's to take a second time.
	again := filepath.Join(logs, "aria-server.log")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(again, []byte("written after the sweep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...); ran || err != nil {
		t.Fatalf("second sweep: ran %v, err %v", ran, err)
	}
	if b, err := os.ReadFile(again); err != nil || string(b) != "written after the sweep" {
		t.Errorf("the second sweep touched %s: %q, %v", again, b, err)
	}
}

// Only the two names go. Anything else in that folder stays, and so does
// the folder.
func TestSweepLeavesWhatElseIsInTheSidecarLogFolder(t *testing.T) {
	extra := []string{
		"aria.fm/logs/notes.txt",
		"aria.fm/logs/aria.log",
		"aria.fm/logs/aria-server.log.2",
		"aria.fm/logs/aria-server.log.bak",
		"aria.fm/logs/old/aria-server.log",
	}
	dir := buildProfile(t, nil)
	base := buildLocalAppData(t, extra...)
	res, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...)
	if err != nil {
		t.Fatal(err)
	}
	diffTrees(t, snapshot(t, base), localKept(extra...))
	if logs := filepath.Join(base, "aria.fm", "logs"); slices.Contains(res.Removed, logs) {
		t.Errorf("the result claims %s was removed", logs)
	}
}

// A name on the list that is not a file is not the sidecar's log, and a
// logs folder that is a link is not the folder the sidecar made: neither is
// followed, and both are left as they are.
func TestSweepFollowsNoLinkToTheSidecarLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	outside := t.TempDir()
	for _, f := range []string{"aria-server.log", "aria-server.log.1", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(outside, f), []byte("outside "+f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	precious := snapshot(t, outside)

	t.Run("the folder is a link", func(t *testing.T) {
		dir := buildProfile(t, nil)
		base := buildLocalAppData(t)
		logs := filepath.Join(base, "aria.fm", "logs")
		if err := os.RemoveAll(logs); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, logs); err != nil {
			t.Fatal(err)
		}
		res, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...)
		if err != nil {
			t.Fatal(err)
		}
		if after := snapshot(t, outside); !maps.Equal(precious, after) {
			t.Fatalf("files behind the link changed: %q, were %q", keys(after), keys(precious))
		}
		if target, err := os.Readlink(logs); err != nil || target != outside {
			t.Errorf("the link itself was touched: %q, %v", target, err)
		}
		for _, r := range res.Removed {
			if strings.HasPrefix(r, base) {
				t.Errorf("the result claims %s was removed", r)
			}
		}
	})

	t.Run("a name is a link, the other a directory", func(t *testing.T) {
		dir := buildProfile(t, nil)
		base := buildLocalAppData(t)
		logs := filepath.Join(base, "aria.fm", "logs")
		log0, log1 := filepath.Join(logs, "aria-server.log"), filepath.Join(logs, "aria-server.log.1")
		for _, p := range []string{log0, log1} {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(filepath.Join(outside, "aria-server.log"), log0); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(log1, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(log1, "inside"), []byte("a directory, not the sidecar's file"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...)
		if err != nil {
			t.Fatal(err)
		}
		if after := snapshot(t, outside); !maps.Equal(precious, after) {
			t.Fatalf("files behind the link changed: %q, were %q", keys(after), keys(precious))
		}
		snap := snapshot(t, base)
		if got := snap["aria.fm/logs/aria-server.log"]; got != "-> "+filepath.Join(outside, "aria-server.log") {
			t.Errorf("the aria-server.log link was touched: %q", got)
		}
		if got := snap["aria.fm/logs/aria-server.log.1/inside"]; got != "a directory, not the sidecar's file" {
			t.Errorf("a directory named aria-server.log.1 was touched: %q", got)
		}
		for _, r := range res.Removed {
			if strings.HasPrefix(r, base) {
				t.Errorf("the result claims %s was removed", r)
			}
		}
	})
}

// A log that can't be removed yet (on Windows, the sidecar of an Electron
// aria.fm that is still running holds it open) is reported and the sweep is
// not recorded, so the next launch finishes it.
func TestSweepRetriesASidecarLogItCouldNotRemove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory this user may not write")
	}
	dir := buildProfile(t, nil)
	base := buildLocalAppData(t)
	logs := filepath.Join(base, "aria.fm", "logs")
	if err := os.Chmod(logs, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(logs, 0o700) })

	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...)
	if err == nil || !ran {
		t.Fatalf("ran %v, err %v; want the failure reported", ran, err)
	}
	if profileSwept(dir) {
		t.Fatal("recorded as swept with the sidecar's log still there")
	}
	for _, r := range res.Removed {
		if strings.HasPrefix(r, base) {
			t.Errorf("the result claims %s was removed", r)
		}
	}
	if _, err := os.Lstat(filepath.Join(logs, "aria-server.log")); err != nil {
		t.Fatalf("the test's premise failed, the held file is gone: %v", err)
	}

	if err := os.Chmod(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), windowsPlaces(base)...); err != nil || !ran {
		t.Fatalf("the retry: ran %v, err %v", ran, err)
	}
	if !profileSwept(dir) {
		t.Error("the retry finished and was not recorded")
	}
	diffTrees(t, snapshot(t, base), localKept())
}

// Windows alone. On Linux and macOS the Electron shell captured its
// sidecar's output into the logs directory (aria-sidecar.log), the sidecar
// wrote no file of its own, and a logs folder in the cache directory there
// is not the app's to look into.
func TestTheSidecarLogIsWindowsOnly(t *testing.T) {
	base := buildLocalAppData(t)
	asked := false
	cache := func() (string, error) { asked = true; return base, nil }
	for _, goos := range []string{"linux", "darwin", "freebsd"} {
		if places := electronElsewhere(goos, cache); len(places) != 0 {
			t.Errorf("%s: %+v, want nothing outside the config directory", goos, places)
		}
	}
	if asked {
		t.Error("the cache directory was asked for on a system the sidecar wrote no log on")
	}
	dir := buildProfile(t, nil)
	if _, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"), electronElsewhere("linux", cache)...); err != nil {
		t.Fatal(err)
	}
	kept := localKept()
	for _, e := range localAppData {
		kept[e.path] = "content of " + e.path
	}
	diffTrees(t, snapshot(t, base), kept)

	// Windows: the folder is <cache>\aria.fm\logs and the names are the
	// sidecar's two, exact, and not the native app's own log.
	places := windowsPlaces(base)
	if len(places) != 1 || places[0].dir != filepath.Join(base, "aria.fm", "logs") {
		t.Fatalf("windows: %+v, want the one folder %s", places, filepath.Join(base, "aria.fm", "logs"))
	}
	if !slices.Equal(places[0].names, []string{"aria-server.log", "aria-server.log.1"}) {
		t.Errorf("windows: names %q", places[0].names)
	}
	for _, name := range places[0].names {
		if name == platform.LogName || name == platform.LogName+".1" || strings.ContainsAny(name, `*?[]/\`) {
			t.Errorf("the list holds %q", name)
		}
	}
	// No cache directory to be had: nothing to sweep there, and no path
	// made from an empty one.
	if places := electronElsewhere("windows", func() (string, error) { return "", errors.New("%LocalAppData% is not defined") }); len(places) != 0 {
		t.Errorf("with no cache directory: %+v", places)
	}
}

// The real app's sweep is the one that looks there: StartProfileSweep asks
// for the running system's places with the real cache directory.
func TestTheSweepIsStartedWithTheSidecarLog(t *testing.T) {
	src, err := os.ReadFile("electronprofile.go")
	if err != nil {
		t.Fatal(err)
	}
	_, start, ok := strings.Cut(string(src), "func StartProfileSweep(")
	if !ok {
		t.Fatal("electronprofile.go no longer has StartProfileSweep")
	}
	if !strings.Contains(start, "sweepElectronProfile(dir, logs, electronElsewhere(runtime.GOOS, os.UserCacheDir)...)") {
		t.Error("StartProfileSweep does not hand the sweep electronElsewhere(runtime.GOOS, os.UserCacheDir)")
	}
}
