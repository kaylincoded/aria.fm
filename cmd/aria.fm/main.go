// aria.fm is the desktop app: the whole UI drawn with MyGo's native UI
// (github.com/egoist/mygo/ui), the player in the same process — no
// Electron, no webview. It replaced the 0.8.x releases' Electron shell and
// TypeScript frontend (aria.fm-i24e).
//
//	go run ./cmd/aria.fm            # the real player; quit any other aria.fm first, they share the device
//	go run ./cmd/aria.fm -fixture   # canned data, no account or network
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"aria.fm/app"
	"aria.fm/internal/boot"
	"aria.fm/internal/imgproxy"
)

// desktopID is the name of the desktop file the packages install
// (aria-fm.desktop), and so the program name, the Wayland app id and the
// StartupWMClass.
const desktopID = "aria-fm"

func main() {
	args := parseArgs(os.Args[1:])
	if answerArgs(args, os.Stdout) {
		return
	}

	mygo.App.SetName("aria.fm")
	setProgramName(desktopID)
	// One aria.fm at a time (Electron's requestSingleInstanceLock): a
	// second launch would start a second backend and librespot device. It
	// hands over to the first, which comes to the front. The fixture has
	// neither, so it runs beside the real app.
	if !args.fixture && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	setupLogging()
	// SIGINT and SIGTERM quit through MyGo; a closed terminal's SIGHUP
	// gets the same quit (hangup_unix.go).
	quitOnHangup(mygo.App.Quit)
	if !args.fixture {
		// Windows and Linux: an Electron aria.fm that is still running, as
		// after its own update started the installer or a package was
		// upgraded under it, is asked to close before this app starts a
		// second player on the account (electronapp.go).
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			self, _ := os.Executable()
			retireElectronApp(systemElectronPeer(), dir, self)
		}
	}
	if len(args.ignored) > 0 {
		appLog.Warn("ignoring options it doesn't know", "options", fmt.Sprintf("%q", args.ignored))
	}
	registerFonts()
	openNotices = openNoticesFile
	mygo.App.WhenReady(func() {
		// The window exists before anything that updates it starts: App's
		// events and the library load update it from their goroutines.
		// front is that window: the first, or on macOS the one the Dock
		// opened after it was closed (window.go).
		front := &frontWindow{}
		update := front.update
		var a *app.App
		var s *shell
		var rigEvents func(app.Emitter) app.Emitter
		if args.fixture {
			s = newShell(newFixture(), update)
			loadFixture(s, time.Now(), false)
		} else {
			var err error
			var images *imgproxy.Service
			// Before the window, on purpose, keyring read included: the
			// first frame has to know who is signed in (liveShell), and
			// that is what the read answers. A locked keyring's prompt
			// therefore comes up before the window does, as the Electron
			// shell waited for its sidecar before createWindow.
			if a, images, err = boot.Open(); err != nil {
				logPath := ""
				if dir, derr := mygo.App.Path(mygo.PathLogs); derr == nil {
					logPath = filepath.Join(dir, logName)
				}
				bootFailed(err, logPath, mygo.Dialog.Error, mygo.App.Exit)
				return
			}
			s = liveShell(a, update)
			// The live proof rigs' log, when $ARIA_RIG_LOG asks for it
			// (rig.go, aria.fm-i24e.12).
			rigEvents = openRigLog(s)
			s.art.images = images
			s.relaunch = restartNow(app.RunningAppImage(), func() { mygo.App.Relaunch() },
				func(fn func()) { mygo.App.OnQuit(fn) }, mygo.App.Quit, startProcess)
			if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
				s.uiPrefs = loadUIPrefs(filepath.Join(dir, "ui.json"))
				s.applyUIPrefs()
				// The Electron releases' Chromium profile is in this
				// directory too; the first native launch removes it
				// (electronprofile.go).
				logs, _ := mygo.App.Path(mygo.PathLogs)
				startProfileSweep(dir, logs)
			}
			s.st.volume = float64(a.GetLocalVolume())
			s.noticeSettings(a.SettingsRecovery())
			// Windows: the per-machine 0.8.x install the per-user
			// installer left beside this one (oldinstall.go).
			old, found := findOldInstall(machineUninstallEntry)
			s.noticeOldInstall(old, found)
		}
		front.open = func() appWindow { return newMainWindow(s) }
		front.raise()
		mygo.App.SetMenu(appMenu(runtime.GOOS, s.b.GetVersion()))
		mygo.App.OnSecondInstance(func([]string, string) { front.raise() })
		keepRunningWithoutWindows(runtime.GOOS, mygo.App, front)
		if a != nil {
			// MPRIS Raise and Quit, from a media applet: the window to the
			// front as a second launch brings it, and the app's own quit.
			app.ConnectWindow(a, func() { update(front.raise) }, mygo.App.Quit)
			a.SetEmitter(withEventCapture(rigEvents(&emitter{update: update, s: s, a: a})))
			// macOS: Now Playing and the media keys (nowplaying.go).
			startNowPlaying(a, systemNowPlaying(), s.art.coverFetch)
			go a.Startup()
			loadLive(a, s, update)
			mygo.App.OnQuit(a.Shutdown)
		}
	})
	if err := mygo.App.Run(); err != nil {
		appLog.Error("run", "err", err)
		os.Exit(1)
	}
}
