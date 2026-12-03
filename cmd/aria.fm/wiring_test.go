package main

import (
	"os"
	"strings"
	"testing"
)

// The tests here hold main's wiring: what it calls, in what order, before
// MyGo's event loop takes the main thread. What each call does is tested
// in its own package (aria.fm-supe.8.1).

// The hangup handler does nothing unless main mounts it on the app's quit,
// before the event loop takes the main thread.
func TestMainMountsTheHangupHandler(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	main := string(src)
	mount := strings.Index(main, "platform.QuitOnHangup(mygo.App.Quit)")
	run := strings.Index(main, "mygo.App.Run()")
	if mount < 0 || run < 0 || mount > run {
		t.Errorf("main.go does not call platform.QuitOnHangup(mygo.App.Quit) before mygo.App.Run() (at %d, Run at %d)", mount, run)
	}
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
	call := strings.Index(main, "electron.RetireApp(electron.SystemPeer(), dir, self)")
	ready := strings.Index(main, "mygo.App.WhenReady(")
	lock := strings.Index(main, "mygo.App.RequestSingleInstanceLock()")
	if call < 0 || ready < 0 || lock < 0 || lock >= call || call >= ready {
		t.Fatalf("main.go: the single-instance lock at %d, electron.RetireApp at %d, WhenReady at %d; want them in that order", lock, call, ready)
	}
	guard := strings.LastIndex(main[:call], "if !args.Fixture {")
	if guard < 0 || strings.Contains(main[guard:call], "\n\t}\n") {
		t.Error("main.go: the fixture run would ask a real app to close")
	}
}

// The sweep is mounted: main starts it for the real app, with the user-data
// directory, and not for the fixture, which has no profile of its own and
// runs beside a real one.
func TestMainStartsTheSweepForTheRealAppOnly(t *testing.T) {
	fixture, real := funcSource(t, "bootstrap.go", "openFixture"), funcSource(t, "bootstrap.go", "openLive")
	if strings.Contains(fixture, "electron.StartProfileSweep(") {
		t.Error("the fixture run starts the sweep")
	}
	if !strings.Contains(real, "electron.StartProfileSweep(dir, logs)") || !strings.Contains(real, "mygo.App.Path(mygo.PathUserData)") {
		t.Error("the real app does not start the sweep on its user-data directory")
	}
}
