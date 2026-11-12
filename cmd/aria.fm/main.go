// aria.fm is the desktop app: the whole UI drawn with MyGo's native UI
// (github.com/egoist/mygo/ui), the player in the same process — no
// Electron, no webview. It began as the spike aria.fm-bw5s and replaced the
// Electron shell and its TypeScript frontend (aria.fm-i24e).
//
//	go run ./cmd/aria.fm            # the real player; quit any other aria.fm first, they share the device
//	go run ./cmd/aria.fm -fixture   # canned data, no account or network
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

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
	if len(args.ignored) > 0 {
		log.Printf("aria.fm: ignoring options it doesn't know: %q", args.ignored)
	}
	registerFonts()
	openNotices = openNoticesFile
	mygo.App.WhenReady(func() {
		// The window exists before anything that updates it starts: App's
		// events and the library load call win.Update from their goroutines.
		var win *mygo.Window
		update := func(fn func()) { win.Update(fn) }
		var a *app.App
		var s *shell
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
			s.art.images = images
			s.relaunch = restartNow(app.RunningAppImage(), mygo.App.Relaunch,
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
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "aria.fm",
			Width:           1280,
			Height:          800,
			MinWidth:        360,
			MinHeight:       480,
			BackgroundColor: "#000000",
			// Electron's titleBarStyle "hiddenInset" on macOS: no title
			// bar, the traffic lights over the content (darwin.go).
			TitleBarStyle: titleBarStyle(),
			Content:       ui.View(s.view),
		})
		mygo.App.SetMenu(appMenu(runtime.GOOS, s.b.GetVersion()))
		raise := func() {
			if win.IsMinimized() {
				win.Restore()
			}
			win.Focus()
		}
		mygo.App.OnSecondInstance(func([]string, string) { raise() })
		if a != nil {
			// MPRIS Raise and Quit, from a media applet: the window to the
			// front as a second launch brings it, and the app's own quit.
			app.ConnectWindow(a, func() { update(raise) }, mygo.App.Quit)
			a.SetEmitter(withEventCapture(&emitter{update: update, s: s, a: a}))
			go a.Startup()
			loadLive(a, s, update)
			mygo.App.OnQuit(a.Shutdown)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
