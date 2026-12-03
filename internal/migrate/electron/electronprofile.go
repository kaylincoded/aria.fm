package electron

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"aria.fm/internal/work"
)

// The Electron releases kept their Chromium profile in the directory the
// native app keeps settings.json and ui.json in (Electron's userData is
// MyGo's: ~/.config/aria.fm, ~/Library/Application Support/aria.fm,
// %APPDATA%\aria.fm). Nothing reads it any more and nothing removed it: on
// the desktop it was 1.1 GB, most of it Cache (aria.fm-i24e.19.45).
//
// The first native launch removes it, once. What it removes is a list of
// names, each with the kind of thing Chromium keeps under that name. An
// entry that isn't on the list, or is on it and isn't that kind of thing (a
// symlink where a directory should be), is left exactly as it is: the
// directory is the user's, and the app's own files live in it.

// entryKind is what an entry must be on disk to be removed.
type entryKind int

const (
	kindFile entryKind = iota
	kindDir
	// kindLink is Chromium's singleton trio: symlinks whose targets are a
	// host-pid, a cookie and a socket path. The link is removed, never
	// what it names.
	kindLink
)

// electronProfile is the Chromium profile of the Electron releases, by
// name: what Electron 42 wrote into userData, as found in a profile used
// from v0.5 to v0.8.2, with the rest of Chromium's fixed names for the
// same directory.
//
// "Local Storage" holds the sidebar mode and the zoom the Electron app
// remembered. They are not carried into ui.json: both start at their
// defaults after the switch, which one click and a key press restore
// (aria.fm-i24e.6). It was kept out of the first list while that was open,
// so it came in with version 2.
var electronProfile = []struct {
	name string
	kind entryKind
}{
	{"blob_storage", kindDir},
	{"Cache", kindDir},
	{"Code Cache", kindDir},
	{"Crashpad", kindDir},
	{"DawnCache", kindDir},
	{"DawnGraphiteCache", kindDir},
	{"DawnWebGPUCache", kindDir},
	{"Dictionaries", kindDir},
	{"GPUCache", kindDir},
	{"GrShaderCache", kindDir},
	{"IndexedDB", kindDir},
	{"Local Storage", kindDir},
	// Windows: the network service's own directory (its Cookies live here).
	{"Network", kindDir},
	{"Partitions", kindDir},
	{"Service Worker", kindDir},
	{"Session Storage", kindDir},
	{"ShaderCache", kindDir},
	{"Shared Dictionary", kindDir},
	{"shared_proto_db", kindDir},
	{"VideoDecodeStats", kindDir},
	{"WebStorage", kindDir},

	{"Cookies", kindFile},
	{"Cookies-journal", kindFile},
	{"DevToolsActivePort", kindFile},
	{"DIPS", kindFile},
	{"Local State", kindFile},
	// Windows: the process singleton there, a file held open while the
	// Electron app runs, so removing it fails until that app has quit.
	{"lockfile", kindFile},
	{"Network Persistent State", kindFile},
	{"Preferences", kindFile},
	{"SharedStorage", kindFile},
	{"TransportSecurity", kindFile},
	{"Trust Tokens", kindFile},
	{"Trust Tokens-journal", kindFile},
	// The shell's record of its sidecar's pid (electron/main.js).
	{"sidecar.pid", kindFile},

	{singletonLock, kindLink},
	{"SingletonCookie", kindLink},
	{"SingletonSocket", kindLink},
}

// electronLogs are the Electron shell's own files in the logs directory,
// which is the native app's too: aria.log beside them is ours.
var electronLogs = []string{"aria-sidecar.log", "aria-sidecar.log.1", "crash.log"}

// electronPlace is a directory outside the profile and the logs directory
// that an Electron release wrote into: the files it kept there, by name.
// The directory was that release's alone, so once those are gone and it is
// empty it goes too; with anything else in it, it stays.
type electronPlace struct {
	dir   string
	names []string
}

// electronServerLogs are the sidecar's own log and its one rotation
// (cmd/aria-server/logging_windows.go, up to v0.8.2).
var electronServerLogs = []string{"aria-server.log", "aria-server.log.1"}

// electronElsewhere is what the Electron releases left outside the config
// directory, for the system the app runs on.
//
// Windows only: the sidecar there was a GUI-subsystem program with nowhere
// to print, so it logged to %LOCALAPPDATA%\aria.fm\logs\aria-server.log
// itself (rotated at 10 MiB to .1). %LOCALAPPDATA%\aria.fm is the cache
// directory, which the native app still uses; its logs are in MyGo's logs
// directory under %APPDATA%, so nothing writes that file or that folder any
// more (aria.fm-i24e.25). On Linux and macOS the shell captured the
// sidecar's output into aria-sidecar.log (electronLogs) and there is no
// such file, so the cache directory there is not looked at.
func electronElsewhere(goos string, cacheDir func() (string, error)) []electronPlace {
	if goos != "windows" {
		return nil
	}
	base, err := cacheDir()
	if err != nil || base == "" {
		return nil
	}
	return []electronPlace{{dir: filepath.Join(base, "aria.fm", "logs"), names: electronServerLogs}}
}

const (
	// singletonLock is Chromium's process singleton: a symlink to
	// "<host>-<pid>" while an Electron aria.fm has this profile open.
	singletonLock = "SingletonLock"
	// profileSweepFile records that the sweep ran, so it runs once.
	profileSweepFile = "cutover.json"
	// profileSweepVersion is the list's; a marker from an older list lets
	// the sweep run once more. 2: "Local Storage" (aria.fm-i24e.6).
	profileSweepVersion = 2
)

// profileSweep is cutover.json: when the sweep ran and what it took.
type profileSweep struct {
	Version    int       `json:"electron_profile_sweep"`
	At         time.Time `json:"at"`
	Removed    []string  `json:"removed"`
	FreedBytes int64     `json:"freed_bytes"`
}

// errElectronRunning says an Electron aria.fm still has the profile open.
var errElectronRunning = errors.New("an Electron aria.fm is still running on this profile")

// profileSwept reports whether dir's marker says this list was swept.
func profileSwept(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, profileSweepFile))
	if err != nil {
		return false
	}
	var m profileSweep
	return json.Unmarshal(raw, &m) == nil && m.Version >= profileSweepVersion
}

// sweepElectronProfile removes the Electron profile from dir, the Electron
// shell's logs from logs, and what the Electron releases left in each of
// elsewhere, unless the marker says it has been done. It returns what it
// removed, entries outside dir and logs by their full path; ran is false
// when there was nothing to do (already swept, or no such directory).
//
// It writes the marker only after a sweep with no failure, so a profile it
// couldn't finish (a file still held open, a directory it may not write)
// is tried again at the next launch. With an Electron aria.fm running on
// the profile it touches nothing and returns errElectronRunning.
func sweepElectronProfile(dir, logs string, elsewhere ...electronPlace) (res profileSweep, ran bool, err error) {
	if fi, statErr := os.Lstat(dir); statErr != nil || !fi.IsDir() {
		return res, false, nil
	}
	if profileSwept(dir) {
		return res, false, nil
	}
	if electronRunning(dir) {
		return res, false, errElectronRunning
	}
	res.Version = profileSweepVersion
	res.Removed = []string{}
	var failed []error
	remove := func(parent, name string, kind entryKind) {
		path := filepath.Join(parent, name)
		fi, err := os.Lstat(path)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failed = append(failed, err)
			}
			return
		}
		// Lstat, so a symlink is a symlink here whatever it points at.
		mode := fi.Mode()
		switch {
		case kind == kindDir && mode.IsDir(),
			kind == kindFile && mode.IsRegular(),
			kind == kindLink && mode&fs.ModeSymlink != 0:
		default:
			migrateLog.Info("leaving a path: the Electron app kept a "+kind.String()+" there, and this is "+describeMode(mode), "path", path)
			return
		}
		size := treeSize(path)
		// RemoveAll unlinks a symlink it meets inside the tree; it never
		// descends through one.
		if err := os.RemoveAll(path); err != nil {
			failed = append(failed, err)
			return
		}
		rel := name
		switch parent {
		case dir:
		case logs:
			rel = filepath.Join(filepath.Base(parent), name)
		default:
			rel = path
		}
		res.Removed = append(res.Removed, rel)
		res.FreedBytes += size
	}
	for _, e := range electronProfile {
		remove(dir, e.name, e.kind)
	}
	if logs != "" {
		for _, name := range electronLogs {
			remove(logs, name, kindFile)
		}
	}
	for _, place := range elsewhere {
		// A real directory, or it isn't the one the Electron release made:
		// a link named like it is not followed to what it names.
		fi, err := os.Lstat(place.dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failed = append(failed, err)
			}
			continue
		}
		if !fi.IsDir() {
			migrateLog.Info("leaving a path: the Electron app kept a directory there, and this is "+describeMode(fi.Mode()), "path", place.dir)
			continue
		}
		for _, name := range place.names {
			remove(place.dir, name, kindFile)
		}
		// os.Remove takes a directory only when it is empty.
		if left, err := os.ReadDir(place.dir); err == nil && len(left) == 0 && os.Remove(place.dir) == nil {
			res.Removed = append(res.Removed, place.dir)
		}
	}
	if len(failed) > 0 {
		return res, true, fmt.Errorf("%d entries could not be removed, will retry next launch: %w", len(failed), errors.Join(failed...))
	}
	res.At = time.Now().UTC().Truncate(time.Second)
	raw, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return res, true, err
	}
	if err := os.WriteFile(filepath.Join(dir, profileSweepFile), append(raw, '\n'), 0o644); err != nil {
		return res, true, fmt.Errorf("the sweep finished but could not be recorded: %w", err)
	}
	return res, true, nil
}

func (k entryKind) String() string {
	switch k {
	case kindDir:
		return "directory"
	case kindLink:
		return "symlink"
	}
	return "file"
}

// describeMode names what an entry is, for the log.
func describeMode(mode fs.FileMode) string {
	switch {
	case mode&fs.ModeSymlink != 0:
		return "a symlink"
	case mode.IsDir():
		return "a directory"
	case mode.IsRegular():
		return "a file"
	}
	return "something else (" + mode.Type().String() + ")"
}

// treeSize is the bytes under path, counting a symlink as itself.
func treeSize(path string) int64 {
	var n int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			n += fi.Size()
		}
		return nil
	})
	return n
}

// profileHeldOpen reports whether a Chromium process has the profile in dir
// open, where the system has its own way to tell and SingletonLock is not
// it: Windows sets this (electronapp_windows.go), where the singleton is a
// window titled with the profile's path. nil elsewhere.
var profileHeldOpen func(dir string) bool

// electronRunning reports whether an Electron aria.fm has dir open: its
// SingletonLock names a process that is alive on this machine, or one on
// another machine, which can't be asked (a home directory on a network
// share). A lock left by a crash names a dead process and is swept with
// the rest. Where the lock isn't a symlink (Windows) the system's own
// answer is asked, profileHeldOpen: an old app that was asked to close at
// startup and has not gone (electronapp.go) keeps its profile, and a file
// it holds open would fail the sweep half way through otherwise
// (aria.fm-i24e.25).
func electronRunning(dir string) bool {
	if profileHeldOpen != nil && profileHeldOpen(dir) {
		return true
	}
	lockHost, pid, ok := singletonOwner(dir)
	if !ok {
		return false
	}
	if host, err := os.Hostname(); err == nil && host != lockHost {
		return true
	}
	return processAlive(pid)
}

// singletonOwner reads dir's SingletonLock: the machine and the process
// Chromium wrote into it. ok is false with no lock or one that doesn't read
// as "<hostname>-<pid>".
func singletonOwner(dir string) (host string, pid int, ok bool) {
	target, err := os.Readlink(filepath.Join(dir, singletonLock))
	if err != nil {
		return "", 0, false
	}
	// A hostname may hold dashes.
	i := strings.LastIndexByte(target, '-')
	if i < 0 {
		return "", 0, false
	}
	pid, err = strconv.Atoi(target[i+1:])
	if err != nil || pid <= 0 {
		return "", 0, false
	}
	return target[:i], pid, true
}

// StartProfileSweep runs the sweep beside the main thread (a gigabyte of
// cache takes a moment to unlink) and says in the log what it did. Nothing
// here touches the UI.
func StartProfileSweep(dir, logs string) {
	work.Go(migrateLog, "the Electron profile sweep", func() {
		res, ran, err := sweepElectronProfile(dir, logs, electronElsewhere(runtime.GOOS, os.UserCacheDir)...)
		switch {
		case errors.Is(err, errElectronRunning):
			migrateLog.Info("not removing the Electron profile yet", "dir", dir, "err", err)
		case err != nil:
			migrateLog.Warn("removing the Electron profile", "dir", dir, "err", err)
		case ran && len(res.Removed) > 0:
			migrateLog.Info("removed the Electron profile left behind", "dir", dir, "entries", len(res.Removed),
				"mib", fmt.Sprintf("%.1f", float64(res.FreedBytes)/(1<<20)), "removed", strings.Join(res.Removed, ", "))
		}
	})
}
