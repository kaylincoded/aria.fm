//go:build !windows && !linux

package main

// systemElectronPeer is Windows' (electronapp_windows.go) and Linux's
// (electronapp_linux.go). Nothing is asked of a running Electron aria.fm on
// macOS, because the two don't come to run side by side there
// (aria.fm-i24e.31):
//
// The native app is the same bundle, /Applications/aria.fm.app with the
// identifier fm.aria.desktop, put where the Electron one was: by the dmg, or
// by the 0.8.x updater, which swaps the bundle and quits. Opening an app
// whose bundle is already running, from the Dock, Finder, Spotlight or
// `open`, brings the running one to the front; it starts no second process.
// So with the old app still open the new one does not start until the old
// one is quit, and the profile sweep waits on its SingletonLock meanwhile
// (electronRunning). Two can be made to run only by starting the executable
// inside the bundle by hand or with `open -n`.
//
// The remedy would not be the same few lines either: there is no /proc to
// read the old app's executable from. Not checked on a Mac.
func systemElectronPeer() electronPeer { return nil }
