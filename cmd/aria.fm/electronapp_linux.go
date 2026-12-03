//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// The Linux side of electronapp.go (aria.fm-i24e.31).
//
// Chromium's process singleton here is SingletonLock in the profile, a
// symlink to "<hostname>-<pid>": the Electron shell's main process, which
// is the one to ask. Its executable is read from /proc/<pid>/exe.
//
// The process is held by a pidfd from before its executable is read until
// the wait for it is over, and the request goes through that descriptor. A
// pid number can pass to another program between two looks at it; a pidfd
// stays with the process it was opened on, so the process that was checked
// is the one that is asked and the one that is waited for. A kernel with no
// pidfd (before 5.3) can't give that, and nothing is asked there.
//
// Asking is SIGTERM, what a session manager sends at logout. Electron
// installs Chromium's shutdown-signal handler for it and runs Browser::Quit,
// the same as app.quit(): before-quit fires, where the 0.8.x shell stops its
// sidecar (electron/main.js: `app.on('before-quit', stopServer)`), its
// window closes and the process exits. The shell has no handler of its own
// for the signal and nothing that refuses a close. Nothing harsher is ever
// sent: this file has no way to end a process that will not go.

// procRef is a hold on one process: the one it was opened on, whatever
// becomes of its pid number.
type procRef interface {
	// running reports whether the process has not exited.
	running() bool
	// terminate sends it SIGTERM.
	terminate() error
	// gone waits up to d for it to exit and reports whether it did.
	gone(d time.Duration) bool
	close()
}

// procPeer reads the singleton and the process table. Its fields are the
// system's own outside the tests.
type procPeer struct {
	proc     string // the proc filesystem
	hostname func() (string, error)
	self     int // this process
	open     func(pid int) (procRef, error)

	// held is the process profileOwner returned, by its pid.
	held    procRef
	heldPid int
}

func systemElectronPeer() electronPeer {
	return &procPeer{proc: "/proc", hostname: os.Hostname, self: os.Getpid(), open: openPidfd}
}

func (p *procPeer) layout() electronLayout { return linuxElectron }

// unlinked is what the kernel appends to the path of an executable that
// has been removed from the disk under its process, as a package upgrade
// does.
const unlinked = " (deleted)"

func (p *procPeer) profileOwner(dir string) (runningApp, bool) {
	p.release()
	lockHost, pid, ok := singletonOwner(dir)
	if !ok || pid == p.self {
		return runningApp{}, false
	}
	// A lock written on another machine (a home directory on a network
	// share) names a process this one can't see or ask.
	if host, err := p.hostname(); err != nil || host != lockHost {
		return runningApp{}, false
	}
	ref, err := p.open(pid)
	if err != nil {
		if !errors.Is(err, unix.ESRCH) {
			migrateLog.Info("a process has the profile open and can't be held to look at; leaving it alone", "pid", pid, "dir", dir, "err", err)
		}
		return runningApp{}, false
	}
	image, err := os.Readlink(filepath.Join(p.proc, strconv.Itoa(pid), "exe"))
	// Still running after its executable was read: the path is this
	// process's, not that of a later one with its number.
	if err != nil || !ref.running() {
		ref.close()
		return runningApp{}, false
	}
	p.held, p.heldPid = ref, pid
	return runningApp{pid: pid, image: strings.TrimSuffix(image, unlinked)}, true
}

func (p *procPeer) isFile(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode().IsRegular()
}

// runsAsChild looks through the process table for a child of pid whose
// executable is path, on disk or removed from it.
func (p *procPeer) runsAsChild(pid int, path string) bool {
	entries, err := os.ReadDir(p.proc)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if n, err := strconv.Atoi(e.Name()); err != nil || n <= 0 {
			continue
		}
		exe, err := os.Readlink(filepath.Join(p.proc, e.Name(), "exe"))
		if err != nil || strings.TrimSuffix(exe, unlinked) != path {
			continue
		}
		if parentOf(filepath.Join(p.proc, e.Name(), "stat")) == pid {
			return true
		}
	}
	return false
}

// parentOf reads the parent's pid out of a /proc/<pid>/stat, or 0. The
// line is "pid (comm) state ppid ..." and comm may hold anything, spaces
// and parentheses included, so the fields are counted from its last ")".
func parentOf(statPath string) int {
	raw, err := os.ReadFile(statPath)
	if err != nil {
		return 0
	}
	i := strings.LastIndexByte(string(raw), ')')
	if i < 0 {
		return 0
	}
	fields := strings.Fields(string(raw[i+1:]))
	if len(fields) < 2 {
		return 0
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return ppid
}

// askToClose sends the held process SIGTERM. It answers 1 for the one
// request made, 0 when none could be.
func (p *procPeer) askToClose(pid int) int {
	if p.held == nil || pid != p.heldPid {
		return 0
	}
	if err := p.held.terminate(); err != nil && !errors.Is(err, unix.ESRCH) {
		migrateLog.Warn("a process could not be asked to quit", "pid", pid, "err", err)
		return 0
	}
	// ESRCH: it went by itself in the meantime, which exited will find.
	return 1
}

func (p *procPeer) exited(pid int, d time.Duration) bool {
	if p.held == nil || pid != p.heldPid {
		return false
	}
	return p.held.gone(d)
}

func (p *procPeer) release() {
	if p.held != nil {
		p.held.close()
	}
	p.held, p.heldPid = nil, 0
}

// pidfd is the kernel's hold on a process.
type pidfd int

func openPidfd(pid int) (procRef, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, err
	}
	return pidfd(fd), nil
}

func (f pidfd) running() bool {
	exited, err := f.poll(0)
	return err == nil && !exited
}

func (f pidfd) terminate() error {
	return unix.PidfdSendSignal(int(f), unix.SIGTERM, nil, 0)
}

func (f pidfd) gone(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		left := max(time.Until(deadline), 0)
		exited, err := f.poll(left)
		if errors.Is(err, unix.EINTR) && left > 0 {
			continue
		}
		return err == nil && exited
	}
}

// poll waits up to d on the descriptor, which becomes readable when the
// process exits, reaped by its parent or not.
func (f pidfd) poll(d time.Duration) (exited bool, err error) {
	fds := []unix.PollFd{{Fd: int32(f), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, int(d.Milliseconds()))
	return n > 0, err
}

func (f pidfd) close() { _ = unix.Close(int(f)) }
