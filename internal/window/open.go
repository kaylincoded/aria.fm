package window

import (
	"aria.fm/internal/profile"
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"aria.fm/app"
	"aria.fm/internal/boot"
	"aria.fm/internal/migrate/electron"
	"aria.fm/internal/platform"
	"aria.fm/internal/report"
)

// The steps bootstrap runs, in its order (cmd/aria.fm/bootstrap.go,
// aria.fm-supe.4, aria.fm-supe.8.2).

// OpenFixture is the -fixture shell: canned data, no account, no network,
// and nothing that touches a real profile, so it runs beside the real app.
func OpenFixture(front *Front) *Shell {
	s := newShell(newFixture(), front.update)
	loadFixture(s, time.Now(), false)
	return s
}

// OpenLive builds the backend and the shell on it, and everything the
// shell is handed before its first frame. ok is false when the backend
// could not be built; bootFailed has told the user and ended the process.
func OpenLive(ctx context.Context, front *Front) (a *app.App, s *Shell, rigEvents func(app.Emitter) app.Emitter, ok bool) {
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
	s = liveShell(a, front.update)
	// The live proof rigs' log, when $ARIA_RIG_LOG asks for it (rig.go,
	// aria.fm-i24e.12).
	rigEvents = openRigLog(ctx, s)
	s.art.images = images
	s.relaunch = platform.RestartNow(app.RunningAppImage(), func() { mygo.App.Relaunch() },
		func(fn func()) { mygo.App.OnQuit(fn) }, mygo.App.Quit, platform.StartProcess)
	// The bug report's log and draft (overlay_report.go, aria.fm-gxdu.5).
	if dir, err := mygo.App.Path(mygo.PathLogs); err == nil {
		s.reportLogPath = filepath.Join(dir, platform.LogName)
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		s.reportDraftPath = filepath.Join(dir, report.DraftName)
	}
	s.captureWindow = func() ([]byte, error) {
		if b := front.cur.Load(); b != nil {
			if w, ok := b.w.(interface{ CapturePage() ([]byte, error) }); ok && !b.w.IsDestroyed() {
				return w.CapturePage()
			}
		}
		return nil, errors.New("no window to capture")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		s.uiPrefs = loadUIPrefs(filepath.Join(dir, "ui.json"))
		s.applyUIPrefs()
		s.openLibraryLast(filepath.Join(dir, "library.json"))
		// The Electron releases' Chromium profile is in this directory
		// too; the first native launch removes it (electronprofile.go).
		logs, _ := mygo.App.Path(mygo.PathLogs)
		// They had no profiles, so only the default one has it to remove.
		if profile.Name() == "" {
			electron.StartProfileSweep(dir, logs)
		}
	}
	s.st.volume = float64(a.GetLocalVolume())
	s.noticeSettings(a.SettingsRecovery())
	// Windows: the per-machine 0.8.x install the per-user installer left
	// beside this one (oldinstall.go).
	old, found := findOldInstall(machineUninstallEntry)
	s.noticeOldInstall(old, found)
	return a, s, rigEvents, true
}

// Show opens the window on s and the app-level menus and hooks that
// raise it.
func Show(front *Front, s *Shell) {
	askForBackdropBlur(runtime.GOOS)
	front.open = func() appWindow { return newMainWindow(s) }
	front.raise()
	mygo.App.SetMenu(platform.AppMenu(runtime.GOOS, s.b.GetVersion()))
	mygo.App.OnSecondInstance(func([]string, string) { front.raise() })
	keepRunningWithoutWindows(runtime.GOOS, mygo.App, front)
}

// StartBackend connects the backend to the window and the desktop, then
// starts it: its events reach the shell, its loops run, and the live data
// loads.
func StartBackend(ctx context.Context, a *app.App, s *Shell, front *Front, rigEvents func(app.Emitter) app.Emitter) {
	update := front.update
	// MPRIS Raise and Quit, from a media applet: the window to the front
	// as a second launch brings it, and the app's own quit.
	app.ConnectWindow(a, func() { update(front.raise) }, mygo.App.Quit)
	// The events change the Shell's state, so they land through the shell's
	// update, which bumps the revision after them: through the window's
	// alone the window showed none of them (aria.fm-gt8g).
	a.SetEmitter(withEventCapture(rigEvents(&emitter{update: s.update, s: s, a: a})))
	// macOS: Now Playing and the media keys (nowplaying.go).
	startNowPlaying(a, systemNowPlaying(), s.art.coverFetch)
	// Startup starts the playback and reach loops; a panic in it ends the
	// app, as theirs do (aria.fm-supe.4).
	go a.Startup()
	loadLive(ctx, a, s, update)
	mygo.App.OnQuit(a.Shutdown)
}
