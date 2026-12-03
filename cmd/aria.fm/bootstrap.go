package main

import (
	"context"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"aria.fm/app"
	"aria.fm/internal/boot"
	"aria.fm/internal/migrate/electron"
	"aria.fm/internal/platform"
)

// bootstrap is everything aria.fm starts once MyGo is ready, in order, and
// the one place to read to know what runs (aria.fm-supe.4): the backend
// and the shell (openLive, or openFixture for -fixture), the window
// (showWindow), then the backend's events, loops and live data
// (startBackend). main does what has to happen before MyGo is ready: the
// arguments, the single-instance lock, the log, the Electron hand-over.
//
// The window exists before anything that updates it starts: App's events
// and the library load update it from their goroutines. front is that
// window: the first, or on macOS the one the Dock opened after it was
// closed (window.go).
func bootstrap(args platform.LaunchArgs) {
	// ctx is the app's run, ended on quit: the window's ticks stop with it.
	ctx, quit := context.WithCancel(context.Background())
	mygo.App.OnQuit(quit)
	front := &frontWindow{}
	update := front.update
	var a *app.App
	var s *shell
	var rigEvents func(app.Emitter) app.Emitter
	if args.Fixture {
		s = openFixture(update)
	} else {
		var ok bool
		if a, s, rigEvents, ok = openLive(ctx, update); !ok {
			return
		}
	}
	showWindow(front, s)
	if a != nil {
		startBackend(ctx, a, s, front, update, rigEvents)
	}
}

// openFixture is the -fixture shell: canned data, no account, no network,
// and nothing that touches a real profile, so it runs beside the real app.
func openFixture(update func(func())) *shell {
	s := newShell(newFixture(), update)
	loadFixture(s, time.Now(), false)
	return s
}

// openLive builds the backend and the shell on it, and everything the
// shell is handed before its first frame. ok is false when the backend
// could not be built; bootFailed has told the user and ended the process.
func openLive(ctx context.Context, update func(func())) (a *app.App, s *shell, rigEvents func(app.Emitter) app.Emitter, ok bool) {
	// Before the window, on purpose, keyring read included: the first
	// frame has to know who is signed in (liveShell), and that is what the
	// read answers. A locked keyring's prompt therefore comes up before the
	// window does, as the Electron shell waited for its sidecar before
	// createWindow.
	a, images, err := boot.Open()
	if err != nil {
		logPath := ""
		if dir, derr := mygo.App.Path(mygo.PathLogs); derr == nil {
			logPath = filepath.Join(dir, platform.LogName)
		}
		platform.BootFailed(err, logPath, mygo.Dialog.Error, mygo.App.Exit)
		return nil, nil, nil, false
	}
	s = liveShell(a, update)
	// The live proof rigs' log, when $ARIA_RIG_LOG asks for it (rig.go,
	// aria.fm-i24e.12).
	rigEvents = openRigLog(ctx, s)
	s.art.images = images
	s.relaunch = platform.RestartNow(app.RunningAppImage(), func() { mygo.App.Relaunch() },
		func(fn func()) { mygo.App.OnQuit(fn) }, mygo.App.Quit, platform.StartProcess)
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		s.uiPrefs = loadUIPrefs(filepath.Join(dir, "ui.json"))
		s.applyUIPrefs()
		// The Electron releases' Chromium profile is in this directory
		// too; the first native launch removes it (electronprofile.go).
		logs, _ := mygo.App.Path(mygo.PathLogs)
		electron.StartProfileSweep(dir, logs)
	}
	s.st.volume = float64(a.GetLocalVolume())
	s.noticeSettings(a.SettingsRecovery())
	// Windows: the per-machine 0.8.x install the per-user installer left
	// beside this one (oldinstall.go).
	old, found := findOldInstall(machineUninstallEntry)
	s.noticeOldInstall(old, found)
	return a, s, rigEvents, true
}

// showWindow opens the window on s and the app-level menus and hooks that
// raise it.
func showWindow(front *frontWindow, s *shell) {
	front.open = func() appWindow { return newMainWindow(s) }
	front.raise()
	mygo.App.SetMenu(platform.AppMenu(runtime.GOOS, s.b.GetVersion()))
	mygo.App.OnSecondInstance(func([]string, string) { front.raise() })
	keepRunningWithoutWindows(runtime.GOOS, mygo.App, front)
}

// startBackend connects the backend to the window and the desktop, then
// starts it: its events reach the shell, its loops run, and the live data
// loads.
func startBackend(ctx context.Context, a *app.App, s *shell, front *frontWindow, update func(func()), rigEvents func(app.Emitter) app.Emitter) {
	// MPRIS Raise and Quit, from a media applet: the window to the front
	// as a second launch brings it, and the app's own quit.
	app.ConnectWindow(a, func() { update(front.raise) }, mygo.App.Quit)
	a.SetEmitter(withEventCapture(rigEvents(&emitter{update: update, s: s, a: a})))
	// macOS: Now Playing and the media keys (nowplaying.go).
	startNowPlaying(a, systemNowPlaying(), s.art.coverFetch)
	// Startup starts the playback and reach loops; a panic in it ends the
	// app, as theirs do (aria.fm-supe.4).
	go a.Startup()
	loadLive(ctx, a, s, update)
	mygo.App.OnQuit(a.Shutdown)
}
