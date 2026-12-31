// aria.fm is the desktop app: the whole UI drawn with MyGo's native UI
// (github.com/egoist/mygo/ui), the player in the same process — no
// Electron, no webview. It replaced the 0.8.x releases' Electron shell and
// TypeScript frontend (aria.fm-i24e).
//
//	go run ./cmd/aria.fm            # the real player; quit any other aria.fm first, they share the device
//	go run ./cmd/aria.fm -fixture   # canned data, no account or network
package main

import (
	"aria.fm/internal/profile"
	"fmt"
	"os"

	"github.com/egoist/mygo"

	"aria.fm/internal/logx"
	"aria.fm/internal/migrate/electron"
	"aria.fm/internal/platform"
	"aria.fm/internal/window"
)

func main() {
	args := platform.ParseArgs(os.Args[1:])
	if platform.AnswerArgs(args, os.Stdout) {
		return
	}

	// Before anything reads a path, the keyring or the lock: each profile
	// has its own of all three (aria.fm-lvd1).
	if err := platform.UseProfile(args); err != nil {
		fmt.Fprintf(os.Stderr, "aria.fm: %v\n", err)
		os.Exit(2)
	}
	mygo.App.SetName(profile.ID())
	platform.SetProgramName(platform.DesktopID)
	// One aria.fm at a time (Electron's requestSingleInstanceLock): a
	// second launch would start a second backend and librespot device. It
	// hands over to the first, which comes to the front. The fixture has
	// neither, so it runs beside the real app.
	if !args.Fixture && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	platform.SetupLogging()
	// SIGINT and SIGTERM quit through MyGo; a closed terminal's SIGHUP
	// gets the same quit (hangup_unix.go).
	platform.QuitOnHangup(mygo.App.Quit)
	if !args.Fixture {
		// Windows and Linux: an Electron aria.fm that is still running, as
		// after its own update started the installer or a package was
		// upgraded under it, is asked to close before this app starts a
		// second player on the account (electronapp.go).
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			self, _ := os.Executable()
			electron.RetireApp(electron.SystemPeer(), dir, self)
		}
	}
	if len(args.Ignored) > 0 {
		appLog.Warn("ignoring options it doesn't know", "options", fmt.Sprintf("%q", args.Ignored))
	}
	window.RegisterFonts()
	window.EnableNotices()
	window.EnableFileDialogs()
	mygo.App.WhenReady(func() { bootstrap(args) })
	if err := mygo.App.Run(); err != nil {
		appLog.Error("run", "err", err)
		os.Exit(1)
	}
}

// appLog is main's log area: startup and the event loop's end.
var appLog = logx.Area("app")
