package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakePeer stands in for Windows: one process holding the profile, the
// files that exist, and a record of what was asked of it. Nothing here
// starts, signals or waits on a real process.
type fakePeer struct {
	owner   *runningApp     // nil: no Chromium on the profile
	files   map[string]bool // lower-cased paths that are regular files
	windows int             // top-level windows the owner has
	quits   bool            // whether it exits when asked

	askedDir string
	asked    []int
	waited   []time.Duration
}

func (f *fakePeer) profileOwner(dir string) (runningApp, bool) {
	f.askedDir = dir
	if f.owner == nil {
		return runningApp{}, false
	}
	return *f.owner, true
}
func (f *fakePeer) isFile(path string) bool { return f.files[strings.ToLower(path)] }
func (f *fakePeer) askToClose(pid int) int  { f.asked = append(f.asked, pid); return f.windows }
func (f *fakePeer) exited(pid int, d time.Duration) bool {
	f.waited = append(f.waited, d)
	return f.quits
}

const (
	testProfile  = `C:\Users\listener\AppData\Roaming\aria.fm`
	electronExe  = `C:\Program Files\aria.fm\aria.fm.exe`
	electronSide = `c:\program files\aria.fm\resources\aria-server.exe`
	nativeExe    = `C:\Users\listener\AppData\Local\Programs\aria.fm\aria.fm.exe`
)

// electronRunningPeer is the upgrade as QA found it: the 0.8.x app, as its
// installer laid it down, still open with its one window.
func electronRunningPeer() *fakePeer {
	return &fakePeer{
		owner:   &runningApp{pid: 4242, image: electronExe},
		files:   map[string]bool{electronSide: true},
		windows: 1,
		quits:   true,
	}
}

// The native app starting beside a running Electron aria.fm asks it to
// close and waits for it to go, so one app and one Connect device are left.
// Before this nothing looked: the two ran side by side until the user
// closed one.
func TestStartingAsksARunningElectronAppToClose(t *testing.T) {
	p := electronRunningPeer()
	if still := retireElectronApp(p, testProfile, nativeExe); still {
		t.Error("the old app quit and is reported as still running")
	}
	if p.askedDir != testProfile {
		t.Errorf("looked for the profile %q, want this app's config directory %q", p.askedDir, testProfile)
	}
	if len(p.asked) != 1 || p.asked[0] != 4242 {
		t.Fatalf("asked %v to close, want the profile's owner, process 4242, once", p.asked)
	}
	if len(p.waited) != 1 || p.waited[0] != electronExitWait {
		t.Errorf("waited %v for it, want %v once", p.waited, electronExitWait)
	}
}

// It does not go (a dialog of its own, a hang): the native app starts
// anyway, as before, and says the profile is still in use. It asked once
// and has no way to do more.
func TestAnElectronAppThatStaysIsLeftRunning(t *testing.T) {
	p := electronRunningPeer()
	p.quits = false
	if still := retireElectronApp(p, testProfile, nativeExe); !still {
		t.Error("the old app did not quit and is reported as gone: the profile sweep would run under it")
	}
	if len(p.asked) != 1 || len(p.waited) != 1 {
		t.Errorf("asked %d times and waited %d times, want once each", len(p.asked), len(p.waited))
	}

	// With no window to ask there is nothing to wait for.
	p = electronRunningPeer()
	p.windows = 0
	if still := retireElectronApp(p, testProfile, nativeExe); !still {
		t.Error("an old app with no window is reported as gone")
	}
	if len(p.waited) != 0 {
		t.Errorf("waited %v for a process that was asked nothing", p.waited)
	}
}

// Only what is provably the old aria.fm is asked anything: the process on
// this profile, whose executable is named and placed as the 0.8.x installer
// did it, with that installer's sidecar beside it, and which is not this
// program. Anything else holding the profile is left alone, and still
// counts as holding it.
func TestOnlyTheInstalledElectronAppIsAsked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		image string
		files map[string]bool
		self  string
	}{
		{"another program on the profile", `C:\Program Files\Google\Chrome\Application\chrome.exe`, map[string]bool{electronSide: true}, nativeExe},
		{"an aria.fm.exe with no sidecar beside it", electronExe, nil, nativeExe},
		{"this program itself", nativeExe, map[string]bool{`c:\users\listener\appdata\local\programs\aria.fm\resources\aria-server.exe`: true}, nativeExe},
		{"this program, spelled another way", `c:/users/LISTENER/appdata/local/programs/aria.fm/ARIA.FM.EXE`, map[string]bool{`c:\users\listener\appdata\local\programs\aria.fm\resources\aria-server.exe`: true}, nativeExe},
		{"a renamed copy", `C:\Program Files\aria.fm\aria-old.exe`, map[string]bool{electronSide: true}, nativeExe},
		{"an image with no directory", `aria.fm.exe`, map[string]bool{`\resources\aria-server.exe`: true}, nativeExe},
		{"this program's own path unknown", electronExe, map[string]bool{electronSide: true}, ""},
	} {
		p := &fakePeer{owner: &runningApp{pid: 7, image: tc.image}, files: tc.files, windows: 1, quits: true}
		still := retireElectronApp(p, testProfile, tc.self)
		if len(p.asked) != 0 || len(p.waited) != 0 {
			t.Errorf("%s: asked %v to close and waited %v", tc.name, p.asked, p.waited)
		}
		if !still {
			t.Errorf("%s: the profile is held and reported free", tc.name)
		}
	}

	// The installer let the folder be chosen: the same layout elsewhere is
	// the old app too, whatever the case of the path.
	p := &fakePeer{
		owner:   &runningApp{pid: 9, image: `D:\Apps\Music\ARIA.FM.exe`},
		files:   map[string]bool{`d:\apps\music\resources\aria-server.exe`: true},
		windows: 2, quits: true,
	}
	if still := retireElectronApp(p, testProfile, nativeExe); still || len(p.asked) != 1 {
		t.Errorf("the old app in a folder of the user's choosing: asked %v, still running %v", p.asked, still)
	}
}

// Nothing on the profile, no profile directory known, or a system where the
// two can't come to run side by side (macOS; electronapp_other.go): nothing
// is asked.
func TestNoElectronAppNothingAsked(t *testing.T) {
	p := &fakePeer{}
	if retireElectronApp(p, testProfile, nativeExe) || len(p.asked) != 0 {
		t.Errorf("with no Chromium on the profile: asked %v", p.asked)
	}
	p = electronRunningPeer()
	if retireElectronApp(p, "", nativeExe) || p.askedDir != "" || len(p.asked) != 0 {
		t.Errorf("with no profile directory: looked in %q, asked %v", p.askedDir, p.asked)
	}
	if retireElectronApp(nil, testProfile, nativeExe) {
		t.Error("with no peer: reported an app still running")
	}
	asks := runtime.GOOS == "windows" || runtime.GOOS == "linux"
	if peer := systemElectronPeer(); (peer != nil) != asks {
		t.Errorf("systemElectronPeer() = %v on %s; Windows and Linux have one, by the singleton window and by SingletonLock", peer, runtime.GOOS)
	}
}

// The profile sweep keeps away from a profile an Electron aria.fm still has
// open, by the system's own answer where SingletonLock is not it: an old
// app that was asked to close and stayed keeps every file, and the sweep is
// not recorded, so the launch after it has gone does it.
func TestSweepWaitsWhileTheSystemSaysTheProfileIsHeld(t *testing.T) {
	prev := profileHeldOpen
	t.Cleanup(func() { profileHeldOpen = prev })

	dir := buildProfile(t, nil)
	before := snapshot(t, dir)
	held, asked := true, ""
	profileHeldOpen = func(d string) bool { asked = d; return held }

	res, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs"))
	if err != errElectronRunning || ran {
		t.Fatalf("with the profile held: ran %v, err %v; want errElectronRunning and nothing done", ran, err)
	}
	if asked != dir {
		t.Errorf("asked about %q, want the profile directory %q", asked, dir)
	}
	if len(res.Removed) != 0 || profileSwept(dir) {
		t.Errorf("removed %q, recorded as swept: %v", res.Removed, profileSwept(dir))
	}
	after := snapshot(t, dir)
	if len(after) != len(before) {
		t.Fatalf("the held profile went from %d files to %d", len(before), len(after))
	}
	for p, want := range before {
		if after[p] != want {
			t.Errorf("%s changed under the running app", p)
		}
	}

	// It has quit by the next launch.
	held = false
	if _, ran, err := sweepElectronProfile(dir, filepath.Join(dir, "logs")); err != nil || !ran {
		t.Fatalf("after it quit: ran %v, err %v", ran, err)
	}
	snap := snapshot(t, dir)
	readMarker(t, dir, snap)
	diffTrees(t, snap, wantKept())
}

// main asks before the app is ready, so before the backend and its Connect
// device start, for the real app only; and the Win32 side can ask a window
// to close and nothing harsher.
func TestMainRetiresTheElectronAppBeforeStarting(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	main := string(src)
	call := strings.Index(main, "retireElectronApp(systemElectronPeer(), dir, self)")
	ready := strings.Index(main, "mygo.App.WhenReady(")
	lock := strings.Index(main, "mygo.App.RequestSingleInstanceLock()")
	if call < 0 || ready < 0 || lock < 0 || !(lock < call && call < ready) {
		t.Fatalf("main.go: the single-instance lock at %d, retireElectronApp at %d, WhenReady at %d; want them in that order", lock, call, ready)
	}
	guard := strings.LastIndex(main[:call], "if !args.fixture {")
	if guard < 0 || strings.Contains(main[guard:call], "\n\t}\n") {
		t.Error("main.go: the fixture run would ask a real app to close")
	}

	win, err := os.ReadFile("electronapp_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, harsh := range []string{"TerminateProcess", "taskkill", "PROCESS_TERMINATE", "ExitProcess", "WM_QUIT", "WM_DESTROY", "EndTask"} {
		if strings.Contains(string(win), harsh) {
			t.Errorf("electronapp_windows.go uses %s; the old app is only ever asked to close", harsh)
		}
	}
	if !strings.Contains(string(win), "procPostMessageW.Call(uintptr(h), wmClose, 0, 0)") {
		t.Error("electronapp_windows.go no longer posts WM_CLOSE to the old app's windows")
	}
}
