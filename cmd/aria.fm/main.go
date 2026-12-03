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

	"github.com/egoist/mygo"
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
	mygo.App.WhenReady(func() { bootstrap(args) })
	if err := mygo.App.Run(); err != nil {
		appLog.Error("run", "err", err)
		os.Exit(1)
	}
}
