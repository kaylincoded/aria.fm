package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"
)

// placedFake stands in for Linux: one process on the profile, the files on
// disk and the children it has, by exact path. Nothing here starts, signals
// or waits on a real process.
type placedFake struct {
	owner    *runningApp
	files    map[string]bool
	children map[int][]string // pid → executables its children run
	quits    bool
	deaf     bool // the request can't be made

	asked    []int
	waited   []time.Duration
	released int
}

func (f *placedFake) profileOwner(string) (runningApp, bool) {
	if f.owner == nil {
		return runningApp{}, false
	}
	return *f.owner, true
}
func (f *placedFake) isFile(path string) bool { return f.files[path] }
func (f *placedFake) askToClose(pid int) int {
	f.asked = append(f.asked, pid)
	if f.deaf {
		return 0
	}
	return 1
}
func (f *placedFake) exited(_ int, d time.Duration) bool {
	f.waited = append(f.waited, d)
	return f.quits
}
func (f *placedFake) layout() electronLayout { return linuxElectron }
func (f *placedFake) runsAsChild(pid int, path string) bool {
	for _, exe := range f.children[pid] {
		if exe == path {
			return true
		}
	}
	return false
}
func (f *placedFake) release() { f.released++ }

const (
	linuxProfile = "/home/listener/.config/aria.fm"
	linuxNative  = "/usr/bin/aria-fm"
	optShell     = "/opt/aria.fm/aria-shell"
	optSidecar   = "/opt/aria.fm/resources/aria-server"
)

// captureLog returns what the app logs while fn runs.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() { log.SetOutput(prev); log.SetFlags(flags) }()
	fn()
	return buf.String()
}

// The two ways an Electron aria.fm comes to be running when the native one
// starts on Linux, as each package laid it down: both are asked to quit,
// once, and waited for (aria.fm-i24e.31). Before this no system but Windows
// asked: the two ran side by side, two players and two Connect devices.
func TestALinuxElectronAppIsAskedToQuit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		image    string
		files    map[string]bool
		children []string
	}{
		{"the AppImage, still mounted and open", "/tmp/.mount_aria.fXa1B2c/aria-shell",
			map[string]bool{"/tmp/.mount_aria.fXa1B2c/resources/aria-server": true}, nil},
		{"the deb, AUR or RPM install, files in place", optShell, map[string]bool{optSidecar: true}, []string{optSidecar}},
		{"a tarball unpacked in the home directory", "/home/listener/apps/aria-fm-v0.8.2-linux-x86_64/aria-shell",
			map[string]bool{"/home/listener/apps/aria-fm-v0.8.2-linux-x86_64/resources/aria-server": true}, nil},
		// The package manager removed both files; the shell and the sidecar
		// it started go on running from them.
		{"the package upgraded under the running app", optShell, nil, []string{optSidecar}},
	} {
		p := &placedFake{
			owner: &runningApp{pid: 4242, image: tc.image}, files: tc.files,
			children: map[int][]string{4242: tc.children}, quits: true,
		}
		var still bool
		out := captureLog(t, func() { still = retireElectronApp(p, linuxProfile, linuxNative) })
		if still {
			t.Errorf("%s: it quit and is reported as still running", tc.name)
		}
		if len(p.asked) != 1 || p.asked[0] != 4242 {
			t.Errorf("%s: asked %v to quit, want the profile's owner, process 4242, once", tc.name, p.asked)
		}
		if len(p.waited) != 1 || p.waited[0] != electronExitWait {
			t.Errorf("%s: waited %v for it, want %v once", tc.name, p.waited, electronExitWait)
		}
		if p.released != 1 {
			t.Errorf("%s: let go of the process %d times, want once", tc.name, p.released)
		}
		// The log says what was done on this system, which is not a window
		// message.
		if !strings.Contains(out, "asked it to quit (SIGTERM)") || strings.Contains(out, "window to close") {
			t.Errorf("%s: the log reads %q", tc.name, out)
		}
	}
}

// Only what is provably the old aria.fm is asked. A pid in a stale
// SingletonLock that now belongs to another program, a shell with no
// sidecar on disk or running, another program's child at that path, this
// program: left alone, and still counted as holding the profile.
func TestOnlyTheLinuxElectronAppIsAsked(t *testing.T) {
	for _, tc := range []struct {
		name     string
		image    string
		files    map[string]bool
		children map[int][]string
		self     string
	}{
		{"the lock's pid now belongs to another program", "/usr/lib/firefox/firefox", map[string]bool{optSidecar: true}, nil, linuxNative},
		{"another program in the old app's folder", "/opt/aria.fm/chrome_crashpad_handler", map[string]bool{optSidecar: true}, nil, linuxNative},
		{"an aria-shell with no sidecar, on disk or running", optShell, nil, nil, linuxNative},
		{"the sidecar runs, as some other process's child", optShell, nil, map[int][]string{1: {optSidecar}}, linuxNative},
		{"its child runs something else", optShell, nil, map[int][]string{7: {"/opt/aria.fm/chrome_crashpad_handler"}}, linuxNative},
		{"a name that differs by case", "/opt/aria.fm/Aria-Shell", map[string]bool{optSidecar: true}, nil, linuxNative},
		{"a longer name", "/opt/aria.fm/aria-shell-old", map[string]bool{optSidecar: true}, nil, linuxNative},
		{"an image with no directory", "aria-shell", map[string]bool{"/resources/aria-server": true}, nil, linuxNative},
		{"this program itself", optShell, map[string]bool{optSidecar: true}, nil, optShell},
		{"this program's own path unknown", optShell, map[string]bool{optSidecar: true}, nil, ""},
	} {
		p := &placedFake{owner: &runningApp{pid: 7, image: tc.image}, files: tc.files, children: tc.children, quits: true}
		var still bool
		out := captureLog(t, func() { still = retireElectronApp(p, linuxProfile, tc.self) })
		if len(p.asked) != 0 || len(p.waited) != 0 {
			t.Errorf("%s: asked %v to quit and waited %v", tc.name, p.asked, p.waited)
		}
		if !still {
			t.Errorf("%s: the profile is held and reported free", tc.name)
		}
		if p.released != 1 {
			t.Errorf("%s: let go of the process %d times, want once", tc.name, p.released)
		}
		if !strings.Contains(out, "leaving it alone") {
			t.Errorf("%s: nothing in the log says it was left alone: %q", tc.name, out)
		}
	}
}

// It does not go, or can't be asked: the native app starts beside it, as
// before, and reports the profile as held, so the sweep stays away.
func TestALinuxElectronAppThatStaysIsLeftRunning(t *testing.T) {
	p := &placedFake{owner: &runningApp{pid: 4242, image: optShell}, files: map[string]bool{optSidecar: true}}
	var still bool
	out := captureLog(t, func() { still = retireElectronApp(p, linuxProfile, linuxNative) })
	if !still || len(p.asked) != 1 || len(p.waited) != 1 {
		t.Errorf("it stayed: still running %v, asked %v, waited %v; want true, once, once", still, p.asked, p.waited)
	}
	if !strings.Contains(out, "did not quit within 10s") {
		t.Errorf("the log does not say it stayed: %q", out)
	}

	p = &placedFake{owner: &runningApp{pid: 4242, image: optShell}, files: map[string]bool{optSidecar: true}, deaf: true}
	out = captureLog(t, func() { still = retireElectronApp(p, linuxProfile, linuxNative) })
	if !still || len(p.waited) != 0 {
		t.Errorf("it could not be asked: still running %v, waited %v; want true and no wait", still, p.waited)
	}
	if !strings.Contains(out, "could not be sent SIGTERM") {
		t.Errorf("the log does not say the request failed: %q", out)
	}

	// Nothing on the profile: nothing asked, nothing held.
	p = &placedFake{}
	if retireElectronApp(p, linuxProfile, linuxNative) || len(p.asked) != 0 || p.released != 1 {
		t.Errorf("with no Chromium on the profile: asked %v, released %d", p.asked, p.released)
	}
}

// The Windows wording is the Windows peer's still: its log is what that
// system's manual test reads.
func TestTheWindowsHandOverSaysWhatItDid(t *testing.T) {
	p := electronRunningPeer()
	out := captureLog(t, func() { retireElectronApp(p, testProfile, nativeExe) })
	if !strings.Contains(out, "asked its window to close") || strings.Contains(out, "SIGTERM") {
		t.Errorf("the Windows log reads %q", out)
	}
	p = electronRunningPeer()
	p.windows = 0
	out = captureLog(t, func() { retireElectronApp(p, testProfile, nativeExe) })
	if !strings.Contains(out, "with no window to close") {
		t.Errorf("the Windows log for an app with no window reads %q", out)
	}
}
