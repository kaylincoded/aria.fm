package main

import (
	"log"
	"strings"
	"time"
)

// An Electron aria.fm still running when the native one starts
// (aria.fm-i24e.25).
//
// On Windows that is how the upgrade from 0.8.x goes: the old app starts
// the new installer, MyGo's installer closes only programs running from its
// own folder, and its last page starts the native app beside the old one:
// two windows, two players and two devices in Connect on one account. The
// two never meet through a single-instance lock, because each has its own:
// MyGo's is a socket, Electron's is Chromium's process singleton on the
// profile directory.
//
// So before the native app starts its player it asks the old one to close,
// the way a person would: a close request to its windows, on which the
// Electron shell stops its sidecar and quits (its window-all-closed). It
// then waits for that process to exit, and starts. Nothing is ever killed.
// If the old app does not go, the native one starts anyway, as it did
// before this, and the profile sweep (electronprofile.go) stays away from a
// profile that is still in use.
//
// On Linux the same two meet another way (aria.fm-i24e.31): the Electron
// AppImage is still open when the native one is started, or the deb, AUR or
// RPM package is upgraded under a running Electron app and aria-fm is then
// launched. The old app is found by the SingletonLock in the profile, which
// names its process, and asked with SIGTERM, on which Electron quits as
// app.quit() does: before-quit stops the sidecar (electronapp_linux.go).
// macOS has no such case to answer (electronapp_other.go).

// electronExitWait is how long the old app gets to quit after its windows
// were asked to close. Its quit stops the sidecar with taskkill first,
// which takes a second or two; MyGo's installer gives its own app 10s.
const electronExitWait = 10 * time.Second

// electronImage is the executable the 0.8.x installer laid down
// (electron-builder's productName), and electronSidecar the file that
// installer put beside it and no other program has: the Go server the
// Electron shell ran. The native app's executable has the same name, which
// is why the name alone does not identify the old one.
const (
	electronImage   = "aria.fm.exe"
	electronSidecar = `resources\aria-server.exe`
)

// electronLayout is how one system's 0.8.x packages laid the old app down,
// and what asking it to close is there.
type electronLayout struct {
	image   string // the shell's executable, by name
	sidecar string // the sidecar, from the executable's directory
	// windows: paths are spelled the Windows way (either separator, case
	// not significant). Otherwise they are compared byte for byte.
	windows bool
	// asked and unasked finish the log's sentences about a request that
	// was made and one that could not be.
	asked, unasked string
}

// windowsElectron is the NSIS installer's layout, and the default: a peer
// that names no layout of its own is Windows'.
var windowsElectron = electronLayout{
	image: electronImage, sidecar: electronSidecar, windows: true,
	asked: "asked its window to close", unasked: "with no window to close",
}

// linuxElectron is every Linux package's: electron-builder named the shell
// after the npm package, aria-shell, and put the sidecar in resources/
// beside it. The deb, the tarball (and so the AUR package and the RPM, both
// /opt/aria.fm), the AppImage's mount and the Flatpak's /app/aria.fm all
// have the two in that relation.
var linuxElectron = electronLayout{
	image: "aria-shell", sidecar: "resources/aria-server",
	asked: "asked it to quit (SIGTERM)", unasked: "and could not be sent SIGTERM",
}

// runningApp is a process that has a Chromium profile open.
type runningApp struct {
	pid   int
	image string // the executable's full path
}

// electronPeer is the operating system's side of this, behind an interface
// so the decisions below are tested without a second process. It has no
// way to end a process, on purpose.
type electronPeer interface {
	// profileOwner returns the process holding Chromium's singleton for
	// the profile directory dir, with its executable's path. ok is false
	// when there is none or anything about it could not be read.
	profileOwner(dir string) (app runningApp, ok bool)
	// isFile reports whether path is a regular file.
	isFile(path string) bool
	// askToClose sends a close request to each top-level window of pid
	// and returns how many it asked.
	askToClose(pid int) int
	// exited waits up to d for pid to exit and reports whether it did.
	exited(pid int, d time.Duration) bool
}

// placedPeer is a peer on a system whose packages laid the old app down
// their own way, and where a package manager can take the files from under
// a running app, which the Windows installer cannot (it closes what runs
// from its folder, and an open image there can't be removed).
type placedPeer interface {
	layout() electronLayout
	// runsAsChild reports whether a child process of pid is running the
	// executable at path, whether or not that file is still on disk.
	runsAsChild(pid int, path string) bool
	// release lets go of whatever profileOwner took hold of.
	release()
}

// retireElectronApp asks an Electron aria.fm running on the profile dir to
// close and waits for it. self is this executable's path.
//
// It acts only on what is provably the old app: the process that holds the
// Chromium singleton of exactly this app's config directory, whose
// executable is named as the 0.8.x package named it, is not this program,
// and has that package's sidecar beside it. With any of that unread or
// different it does nothing.
//
// It reports whether a Chromium process still has the profile open when it
// returns, which is what the profile sweep must know.
func retireElectronApp(p electronPeer, dir, self string) (stillRunning bool) {
	if p == nil || dir == "" {
		return false
	}
	lay := windowsElectron
	placed, _ := p.(placedPeer)
	if placed != nil {
		lay = placed.layout()
		defer placed.release()
	}
	app, ok := p.profileOwner(dir)
	if !ok {
		return false
	}
	if !isElectronInstall(p, lay, app, self) {
		log.Printf("aria.fm: process %d (%s) has the profile in %s open and could not be shown to be the Electron aria.fm as it was installed; leaving it alone", app.pid, app.image, dir)
		return true
	}
	if n := p.askToClose(app.pid); n == 0 {
		log.Printf("aria.fm: the previous version is running (process %d, %s) %s; starting beside it", app.pid, app.image, lay.unasked)
		return true
	}
	log.Printf("aria.fm: the previous version is still running (process %d, %s): %s", app.pid, app.image, lay.asked)
	if !p.exited(app.pid, electronExitWait) {
		log.Printf("aria.fm: the previous version did not quit within %s; starting beside it. Close its window to leave one aria.fm running", electronExitWait)
		return true
	}
	log.Printf("aria.fm: the previous version quit")
	return false
}

// isElectronInstall reports whether app is the Electron app as its package
// laid it down, and not this program.
//
// The sidecar is the tell: no other program has one where the shell's
// package put it. It is there as a file, or, where the package was upgraded
// under the running app and both files are gone from the disk, as the child
// process the shell started from that path.
func isElectronInstall(p electronPeer, lay electronLayout, app runningApp, self string) bool {
	dir, base := lay.split(app.image)
	if dir == "" || !lay.same(base, lay.image) {
		return false
	}
	if self == "" || lay.same(app.image, self) {
		return false
	}
	sidecar := dir + lay.separator() + lay.sidecar
	if p.isFile(sidecar) {
		return true
	}
	placed, ok := p.(placedPeer)
	return ok && placed.runsAsChild(app.pid, sidecar)
}

func (l electronLayout) separator() string {
	if l.windows {
		return `\`
	}
	return "/"
}

// split splits a path at its last separator.
func (l electronLayout) split(path string) (dir, base string) {
	if l.windows {
		return splitWindowsPath(path)
	}
	i := strings.LastIndexByte(path, '/')
	if i < 0 {
		return "", path
	}
	return path[:i], path[i+1:]
}

// same reports whether two names or paths are one, as the layout's system
// spells them.
func (l electronLayout) same(a, b string) bool {
	if l.windows {
		return sameWindowsPath(a, b)
	}
	return a == b
}

// splitWindowsPath splits a Windows path at its last separator. It is
// string work, not path/filepath, so that it does the same wherever the
// tests run.
func splitWindowsPath(path string) (dir, base string) {
	path = strings.ReplaceAll(path, "/", `\`)
	i := strings.LastIndexByte(path, '\\')
	if i < 0 {
		return "", path
	}
	return path[:i], path[i+1:]
}

// sameWindowsPath reports whether two Windows paths name the same file as
// far as spelling can tell: separators and a trailing one aside, and
// without regard to case.
func sameWindowsPath(a, b string) bool {
	norm := func(s string) string {
		return strings.TrimRight(strings.ReplaceAll(s, "/", `\`), `\`)
	}
	return strings.EqualFold(norm(a), norm(b))
}
