package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The tests below run the sweep on temp directories shaped like a real
// config directory: the layout is the one on the desktop the finding was
// measured on (ls ~/.config/aria.fm, v0.5 to v0.8.2 and then the native
// app), which was read and not touched.

// profileTree is that directory: name → content, a trailing slash for a
// directory. electron marks what the Electron app left; the rest is the
// native app's, the user's, or nobody's we know.
var profileTree = []struct {
	path     string
	electron bool
}{
	{"blob_storage/7f3c/0", true},
	{"Cache/Cache_Data/index", true},
	{"Cache/Cache_Data/f_00001a", true},
	{"Code Cache/js/index-dir/the-real-index", true},
	{"Cookies", true},
	{"Cookies-journal", true},
	{"Crashpad/settings.dat", true},
	{"DawnGraphiteCache/data_0", true},
	{"DawnWebGPUCache/data_0", true},
	{"DevToolsActivePort", true},
	{"Dictionaries/en-US-10-1.bdic", true},
	{"DIPS", true},
	{"GPUCache/data_1", true},
	{"Local State", true},
	{"Network Persistent State", true},
	{"Partitions/statsfm-connect/Cookies", true},
	{"Partitions/statsfm-connect/Local Storage/leveldb/000003.log", true},
	{"Preferences", true},
	{"Session Storage/000003.log", true},
	{"Shared Dictionary/cache/index", true},
	{"SharedStorage", true},
	{"TransportSecurity", true},
	{"Trust Tokens", true},
	{"Trust Tokens-journal", true},
	{"logs/aria-sidecar.log", true},
	{"logs/aria-sidecar.log.1", true},
	{"logs/crash.log", true},

	// The native app's own.
	{"settings.json", false},
	{"ui.json", false},
	{"logs/aria.log", false},
	{"window-state.json", false},
	// The sidebar mode and zoom, not carried over (aria.fm-i24e.6).
	{"Local Storage/leveldb/000003.log", true},
	{"Local Storage/leveldb/MANIFEST-000001", true},
	// Not on the list: Chromium's temp files have random names, and the
	// sweep goes by name, never by pattern.
	{".org.chromium.Chromium.kPxiaq", false},
	// Nothing the sweep knows.
	{"backdrop.jpg", false},
	{"themes/my-thing.json", false},
	{"Cache.bak/keep-me", false},
}

// buildProfile writes the tree into a fresh directory and returns it. only
// filters what is written: nil writes everything.
func buildProfile(t *testing.T, only func(path string, electron bool) bool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "aria.fm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range profileTree {
		if only != nil && !only(e.path, e.electron) {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(e.path))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("content of "+e.path), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// snapshot is every file and symlink under dir, slash-separated, with a
// file's content or a link's target; directories are implied.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			got[rel] = "-> " + target
		default:
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			got[rel] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// wantKept is what must be left of the tree: every non-Electron file,
// byte for byte.
func wantKept() map[string]string {
	kept := map[string]string{}
	for _, e := range profileTree {
		if !e.electron {
			kept[e.path] = "content of " + e.path
		}
	}
	return kept
}

func diffTrees(t *testing.T, got, want map[string]string) {
	t.Helper()
	for p, w := range want {
		if g, ok := got[p]; !ok {
			t.Errorf("%s is gone; the sweep must not touch it", p)
		} else if g != w {
			t.Errorf("%s changed: %q", p, g)
		}
	}
	var extra []string
	for p := range got {
		if _, ok := want[p]; !ok {
			extra = append(extra, p)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("left behind: %q", extra)
	}
}

// readMarker reads cutover.json and takes it out of a snapshot.
func readMarker(t *testing.T, dir string, snap map[string]string) profileSweep {
	t.Helper()
	raw, ok := snap[profileSweepFile]
	if !ok {
		t.Fatalf("the sweep left no %s, so it would run again at every launch", profileSweepFile)
	}
	delete(snap, profileSweepFile)
	var m profileSweep
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("%s: %v\n%s", profileSweepFile, err, raw)
	}
	return m
}

// The first native launch removes the Electron profile and nothing else
// (aria.fm-i24e.19.45). Before this there was no sweep at all: 1.1 GB on
// the desktop it was measured on stayed until the user found it.
func TestSweepRemovesTheElectronProfileAndNothingElse(t *testing.T) {
	dir := buildProfile(t, nil)
	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != nil || !ran {
		t.Fatalf("sweep: ran %v, err %v", ran, err)
	}
	snap := snapshot(t, dir)
	marker := readMarker(t, dir, snap)
	diffTrees(t, snap, wantKept())

	// What it says it took is what was the Electron app's, top level by
	// top level, and the bytes it counted are theirs.
	want := map[string]bool{}
	var bytes int64
	for _, e := range profileTree {
		if !e.electron {
			continue
		}
		top, _, _ := strings.Cut(e.path, "/")
		if top == "logs" {
			top = e.path
		}
		want[top] = true
		bytes += int64(len("content of " + e.path))
	}
	got := map[string]bool{}
	for _, r := range res.Removed {
		got[filepath.ToSlash(r)] = true
	}
	for name := range want {
		if !got[name] {
			t.Errorf("the result does not list %s as removed: %q", name, res.Removed)
		}
	}
	if len(got) != len(want) {
		t.Errorf("removed %q, want %d entries", res.Removed, len(want))
	}
	if res.FreedBytes != bytes {
		t.Errorf("freed %d bytes, the Electron files were %d", res.FreedBytes, bytes)
	}
	if marker.Version != profileSweepVersion || marker.At.IsZero() || !slices.Equal(marker.Removed, res.Removed) || marker.FreedBytes != bytes {
		t.Errorf("marker = %+v", marker)
	}
}

// It runs once: with the marker there, a profile that reappears (an old
// Electron build started again, a backup restored) is not the sweep's to
// take a second time.
func TestSweepRunsOnce(t *testing.T) {
	dir := buildProfile(t, nil)
	if _, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); err != nil {
		t.Fatal(err)
	}
	if !profileSwept(dir) {
		t.Fatal("profileSwept is false after a sweep")
	}
	again := filepath.Join(dir, "Cache", "Cache_Data", "index")
	if err := os.MkdirAll(filepath.Dir(again), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(again, []byte("back"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != nil || ran || len(res.Removed) != 0 {
		t.Fatalf("second sweep: ran %v, removed %q, err %v", ran, res.Removed, err)
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Errorf("the second launch changed the directory:\nbefore %q\nafter  %q", keys(before), keys(after))
	}
}

// A directory that never had an Electron install: nothing is removed,
// nothing but the marker is written, and the next launch doesn't look.
func TestSweepOnADirectoryWithNoElectronProfile(t *testing.T) {
	dir := buildProfile(t, func(path string, electron bool) bool {
		return path == "settings.json" || path == "ui.json" || path == "logs/aria.log"
	})
	want := snapshot(t, dir)
	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != nil || !ran {
		t.Fatalf("sweep: ran %v, err %v", ran, err)
	}
	if len(res.Removed) != 0 || res.FreedBytes != 0 {
		t.Errorf("removed %q (%d bytes) from a directory with no profile", res.Removed, res.FreedBytes)
	}
	snap := snapshot(t, dir)
	marker := readMarker(t, dir, snap)
	if !maps.Equal(snap, want) {
		t.Errorf("the directory changed: %q, was %q", keys(snap), keys(want))
	}
	if marker.Removed == nil {
		t.Errorf("marker's removed list is null, want an empty list")
	}
	if !profileSwept(dir) {
		t.Error("not recorded, so every launch would look again")
	}
}

// A directory holding only things the sweep doesn't know: every one of
// them is there afterwards, unchanged.
func TestSweepLeavesUnknownEntries(t *testing.T) {
	dir := buildProfile(t, func(path string, electron bool) bool { return !electron })
	if _, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); err != nil {
		t.Fatal(err)
	}
	snap := snapshot(t, dir)
	readMarker(t, dir, snap)
	diffTrees(t, snap, wantKept())
}

// No config directory at all (a first install): nothing is created.
func TestSweepWithNoDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "aria.fm")
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); ran || err != nil {
		t.Fatalf("ran %v, err %v", ran, err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the sweep created %s (%v)", dir, err)
	}
}

// Symlinks are never followed. A known name that is a link to somewhere
// else is not the directory Chromium kept and is left as it is; a link
// inside a swept directory goes with the directory, and what it pointed at
// stays.
func TestSweepNeverFollowsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	dir := buildProfile(t, func(path string, electron bool) bool { return !strings.HasPrefix(path, "Cache/") })
	outside := t.TempDir()
	music := filepath.Join(outside, "music")
	if err := os.MkdirAll(music, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.flac", "b.flac"} {
		if err := os.WriteFile(filepath.Join(music, f), []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	precious := snapshot(t, outside)

	// "Cache" itself is a link out of the directory (someone moved their
	// cache to a bigger disk, or anything else).
	if err := os.Symlink(music, filepath.Join(dir, "Cache")); err != nil {
		t.Fatal(err)
	}
	// A link inside a real profile directory, and a file named like a
	// directory on the list.
	if err := os.Symlink(music, filepath.Join(dir, "GPUCache", "link-out")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "Code Cache")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Code Cache"), []byte("a file, not Chromium's directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, outside); !maps.Equal(precious, after) {
		t.Fatalf("files outside the config directory changed: %q, were %q", keys(after), keys(precious))
	}
	snap := snapshot(t, dir)
	if got := snap["Cache"]; got != "-> "+music {
		t.Errorf("the Cache symlink was touched: %q", got)
	}
	if got := snap["Code Cache"]; got != "a file, not Chromium's directory" {
		t.Errorf("a file named Code Cache was touched: %q", got)
	}
	if _, ok := snap["GPUCache/link-out"]; ok {
		t.Errorf("GPUCache was left behind")
	}
	for _, r := range res.Removed {
		if r == "Cache" || r == "Code Cache" {
			t.Errorf("the result claims %s was removed", r)
		}
	}
}

// With an Electron aria.fm still running on the profile (its SingletonLock
// names a live process) the sweep touches nothing and is not recorded, so
// the launch after that app quits does it. A lock left by a crash names a
// dead process and goes with the rest.
func TestSweepWaitsForARunningElectronApp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Chromium's singleton is not a symlink on Windows")
	}
	host, err := os.Hostname()
	if err != nil {
		t.Skip(err)
	}
	dir := buildProfile(t, nil)
	lock := filepath.Join(dir, singletonLock)
	if err := os.Symlink(fmt.Sprintf("%s-%d", host, os.Getpid()), lock); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	_, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if !errors.Is(err, errElectronRunning) || ran {
		t.Fatalf("ran %v, err %v; want errElectronRunning", ran, err)
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Fatalf("the directory changed under a running Electron app")
	}
	if profileSwept(dir) {
		t.Fatal("recorded as swept, so it would never run")
	}

	// A profile on another machine's lock can't be asked: leave it.
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fmt.Sprintf("%s-elsewhere-%d", host, 1), lock); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); !errors.Is(err, errElectronRunning) {
		t.Fatalf("another host's lock: err %v, want errElectronRunning", err)
	}

	// The app has quit, or crashed and left its lock: a pid nothing has.
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fmt.Sprintf("%s-%d", host, deadPID(t)), lock); err != nil {
		t.Fatal(err)
	}
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); err != nil || !ran {
		t.Fatalf("after the Electron app is gone: ran %v, err %v", ran, err)
	}
	snap := snapshot(t, dir)
	readMarker(t, dir, snap)
	diffTrees(t, snap, wantKept())
}

// deadPID is a pid no process has: a child that has exited and been
// reaped.
func deadPID(t *testing.T) int {
	t.Helper()
	p, err := os.StartProcess(os.Args[0], []string{os.Args[0], "-test.run=^$"}, &os.ProcAttr{})
	if err != nil {
		t.Skipf("can't start a process to learn a dead pid: %v", err)
	}
	pid := p.Pid
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	if processAlive(pid) {
		t.Skipf("pid %d was reused at once", pid)
	}
	return pid
}

// A profile that can't be finished is reported and not recorded: the next
// launch tries again, and finishes once whatever held it is gone.
func TestSweepRetriesWhatItCouldNotRemove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory this user may not write")
	}
	dir := buildProfile(t, nil)
	held := filepath.Join(dir, "Cache", "Cache_Data")
	if err := os.Chmod(held, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(held, 0o700) })

	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err == nil || !ran {
		t.Fatalf("ran %v, err %v; want the failure reported", ran, err)
	}
	if profileSwept(dir) {
		t.Fatal("recorded as swept with Cache still there")
	}
	if slices.Contains(res.Removed, "Cache") {
		t.Errorf("the result claims Cache was removed: %q", res.Removed)
	}
	if _, err := os.Lstat(filepath.Join(held, "index")); err != nil {
		t.Fatalf("the test's premise failed, the held file is gone: %v", err)
	}

	if err := os.Chmod(held, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); err != nil || !ran {
		t.Fatalf("the retry: ran %v, err %v", ran, err)
	}
	snap := snapshot(t, dir)
	readMarker(t, dir, snap)
	diffTrees(t, snap, wantKept())
}

// The list is names, each one exact, and holds none of the app's own files
// or anything a pattern would be needed for.
func TestTheSweepListIsNamesOnly(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range electronProfile {
		if seen[e.name] {
			t.Errorf("%q is listed twice", e.name)
		}
		seen[e.name] = true
		if strings.ContainsAny(e.name, `*?[]/\`) || e.name == "." || e.name == ".." || e.name == "" {
			t.Errorf("%q is not a plain name", e.name)
		}
	}
	for _, mine := range []string{"settings.json", "ui.json", "logs", "aria.log", profileSweepFile, "window-state.json", "themes"} {
		if seen[mine] {
			t.Errorf("%q is on the list; it is not the Electron app's to lose", mine)
		}
	}
	for _, name := range electronLogs {
		if name == logName || name == logName+".1" || strings.ContainsAny(name, `*?[]/\`) {
			t.Errorf("electronLogs holds %q", name)
		}
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// The sweep is mounted: main starts it for the real app, with the user-data
// directory, and not for the fixture, which has no profile of its own and
// runs beside a real one.
func TestMainStartsTheSweepForTheRealAppOnly(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	fixture, real, ok := strings.Cut(string(src), "} else {")
	if !ok {
		t.Fatal("main.go no longer has the fixture/real branch this test reads")
	}
	if strings.Contains(fixture, "startProfileSweep(") {
		t.Error("the fixture run starts the sweep")
	}
	if !strings.Contains(real, "startProfileSweep(dir, logs)") || !strings.Contains(real, "mygo.App.Path(mygo.PathUserData)") {
		t.Error("the real app does not start the sweep on its user-data directory")
	}
}

// A profile the first list swept (version 1, which left "Local Storage" for
// aria.fm-i24e.6) is swept once more, and that takes "Local Storage" and
// nothing of what version 1 left on purpose. The import was decided
// against, so nothing reads it first. With the Electron app on the profile
// it waits, as every sweep does, and records nothing.
func TestSweepTakesLocalStorageFromAProfileTheFirstListSwept(t *testing.T) {
	dir := buildProfile(t, func(path string, electron bool) bool {
		return !electron || strings.HasPrefix(path, "Local Storage/")
	})
	v1 := `{"electron_profile_sweep": 1, "at": "2026-11-01T10:00:00Z", "removed": ["Cache"], "freed_bytes": 10}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, profileSweepFile), []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	if profileSwept(dir) {
		t.Fatal("a version 1 marker reads as swept: Local Storage would never be taken")
	}

	if runtime.GOOS != "windows" {
		host, err := os.Hostname()
		if err != nil {
			t.Fatal(err)
		}
		lock := filepath.Join(dir, singletonLock)
		if err := os.Symlink(fmt.Sprintf("%s-%d", host, os.Getpid()), lock); err != nil {
			t.Fatal(err)
		}
		if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); !errors.Is(err, errElectronRunning) || ran {
			t.Fatalf("with the Electron app on the profile: ran %v, err %v", ran, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "Local Storage", "leveldb", "000003.log")); err != nil {
			t.Fatalf("Local Storage was touched under a running app: %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, profileSweepFile)); string(raw) != v1 {
			t.Errorf("the marker changed under a running app: %s", raw)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	}

	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != nil || !ran {
		t.Fatalf("sweep over a version 1 marker: ran %v, err %v", ran, err)
	}
	if !slices.Equal(res.Removed, []string{"Local Storage"}) {
		t.Errorf("removed %q, want Local Storage alone", res.Removed)
	}
	snap := snapshot(t, dir)
	if m := readMarker(t, dir, snap); m.Version != 2 {
		t.Errorf("marker version %d after the second list, want 2", m.Version)
	}
	diffTrees(t, snap, wantKept())
}
