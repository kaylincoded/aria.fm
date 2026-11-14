//go:build linux

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// fakeRef is a hold on a process that isn't there.
type fakeRef struct {
	alive      bool
	termErr    error
	terminated int
	waited     []time.Duration
	closed     int
}

func (r *fakeRef) running() bool    { return r.alive }
func (r *fakeRef) terminate() error { r.terminated++; return r.termErr }
func (r *fakeRef) gone(d time.Duration) bool {
	r.waited = append(r.waited, d)
	return !r.alive
}
func (r *fakeRef) close() { r.closed++ }

// fakeProc is a profile directory with a SingletonLock and a process table
// made of files, so the peer's reading of both is tested with no process.
type fakeProc struct {
	t       *testing.T
	profile string
	peer    *procPeer
	refs    map[int]*fakeRef
	opened  []int
}

func newFakeProc(t *testing.T) *fakeProc {
	t.Helper()
	f := &fakeProc{t: t, profile: t.TempDir(), refs: map[int]*fakeRef{}}
	f.peer = &procPeer{
		proc:     t.TempDir(),
		hostname: func() (string, error) { return "studio-pc", nil },
		self:     100,
		open: func(pid int) (procRef, error) {
			f.opened = append(f.opened, pid)
			if r, ok := f.refs[pid]; ok {
				return r, nil
			}
			return nil, unix.ESRCH
		},
	}
	return f
}

// lock makes the profile's SingletonLock point at target, as Chromium does.
func (f *fakeProc) lock(target string) {
	f.t.Helper()
	path := filepath.Join(f.profile, singletonLock)
	_ = os.Remove(path)
	if err := os.Symlink(target, path); err != nil {
		f.t.Fatal(err)
	}
}

// process adds a running process: its executable as the kernel would show
// it, and its parent.
func (f *fakeProc) process(pid int, exe string, ppid int, comm string) *fakeRef {
	f.t.Helper()
	dir := filepath.Join(f.peer.proc, strconv.Itoa(pid))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if exe != "" {
		if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
			f.t.Fatal(err)
		}
	}
	stat := fmt.Sprintf("%d (%s) S %d %d %d 0 -1 4194304 100 0 0 0 1 1 0 0 20 0 1 0 100 1000 10\n", pid, comm, ppid, pid, pid)
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o444); err != nil {
		f.t.Fatal(err)
	}
	r := &fakeRef{alive: true}
	f.refs[pid] = r
	return r
}

// The peer finds the old app by the profile's SingletonLock and reads its
// executable from the process table, holding the process from before the
// read until it is let go.
func TestTheLockNamesTheProcessToAsk(t *testing.T) {
	f := newFakeProc(t)
	f.lock("studio-pc-4242")
	ref := f.process(4242, optShell, 1, "aria-shell")

	app, ok := f.peer.profileOwner(f.profile)
	if !ok || app.pid != 4242 || app.image != optShell {
		t.Fatalf("profileOwner = %+v, %v; want process 4242 running %s", app, ok, optShell)
	}
	if ref.closed != 0 {
		t.Error("the process was let go of before it could be asked")
	}
	if n := f.peer.askToClose(4242); n != 1 || ref.terminated != 1 {
		t.Errorf("askToClose = %d with %d requests sent, want one request", n, ref.terminated)
	}
	ref.alive = false
	if !f.peer.exited(4242, 3*time.Second) || len(ref.waited) != 1 || ref.waited[0] != 3*time.Second {
		t.Errorf("exited waited %v, want the 3s it was given, once, on the held process", ref.waited)
	}
	f.peer.release()
	if ref.closed != 1 {
		t.Errorf("the hold was closed %d times, want once", ref.closed)
	}

	// A hostname with dashes in it, and an executable removed from the disk
	// by an upgrade: the kernel's " (deleted)" is not part of its path.
	f = newFakeProc(t)
	f.peer.hostname = func() (string, error) { return "my-studio-pc", nil }
	f.lock("my-studio-pc-77")
	f.process(77, optShell+" (deleted)", 1, "aria-shell")
	if app, ok := f.peer.profileOwner(f.profile); !ok || app.pid != 77 || app.image != optShell {
		t.Errorf("an upgraded-under app: profileOwner = %+v, %v; want process 77 running %s", app, ok, optShell)
	}
}

// Anything about the lock's owner that can't be read, or that says it is
// not a process to ask, and the peer names nobody: the app then starts as
// it did before.
func TestALockThatNamesNobodyToAsk(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(f *fakeProc)
		// opens is whether a hold on a process may have been taken.
		opens bool
	}{
		{"no lock", func(f *fakeProc) {}, false},
		{"a lock that is a file, not Chromium's link", func(f *fakeProc) {
			if err := os.WriteFile(filepath.Join(f.profile, singletonLock), []byte("studio-pc-4242"), 0o644); err != nil {
				f.t.Fatal(err)
			}
			f.process(4242, optShell, 1, "aria-shell")
		}, false},
		{"a lock with no pid", func(f *fakeProc) { f.lock("studio-pc"); f.process(4242, optShell, 1, "aria-shell") }, false},
		{"a lock written on another machine", func(f *fakeProc) {
			f.lock("laptop-4242")
			f.process(4242, optShell, 1, "aria-shell")
		}, false},
		{"this machine's name can't be read", func(f *fakeProc) {
			f.peer.hostname = func() (string, error) { return "", errors.New("no hostname") }
			f.lock("studio-pc-4242")
			f.process(4242, optShell, 1, "aria-shell")
		}, false},
		{"the lock names this process", func(f *fakeProc) {
			f.lock("studio-pc-100")
			f.process(100, optShell, 1, "aria-shell")
		}, false},
		{"the process is gone (a lock left by a crash)", func(f *fakeProc) { f.lock("studio-pc-4242") }, true},
		{"its executable can't be read", func(f *fakeProc) {
			f.lock("studio-pc-4242")
			f.process(4242, "", 1, "aria-shell")
		}, true},
		{"it exited while its executable was read", func(f *fakeProc) {
			f.lock("studio-pc-4242")
			f.process(4242, optShell, 1, "aria-shell").alive = false
		}, true},
		{"the kernel has no pidfd", func(f *fakeProc) {
			f.lock("studio-pc-4242")
			f.process(4242, optShell, 1, "aria-shell")
			f.peer.open = func(int) (procRef, error) { return nil, unix.ENOSYS }
		}, false},
	} {
		f := newFakeProc(t)
		tc.build(f)
		app, ok := f.peer.profileOwner(f.profile)
		if ok {
			t.Errorf("%s: profileOwner named process %d (%s)", tc.name, app.pid, app.image)
		}
		if !tc.opens && len(f.opened) != 0 {
			t.Errorf("%s: took hold of %v", tc.name, f.opened)
		}
		for pid, r := range f.refs {
			if r.terminated != 0 {
				t.Errorf("%s: process %d was sent a request", tc.name, pid)
			}
			if r.closed != 1 && slices.Contains(f.opened, pid) {
				t.Errorf("%s: the hold on process %d was closed %d times, want once", tc.name, pid, r.closed)
			}
		}
		// And with nobody named, nothing can be asked by number.
		if n := f.peer.askToClose(4242); n != 0 {
			t.Errorf("%s: askToClose(4242) = %d with no process held", tc.name, n)
		}
		if f.peer.exited(4242, time.Second) {
			t.Errorf("%s: a process that was never held is reported as gone", tc.name)
		}
	}
}

// A request is only ever made of the process that was checked: a number
// that is not the held one asks nobody.
func TestOnlyTheHeldProcessIsAsked(t *testing.T) {
	f := newFakeProc(t)
	f.lock("studio-pc-4242")
	ref := f.process(4242, optShell, 1, "aria-shell")
	other := f.process(4243, optShell, 1, "aria-shell")
	if _, ok := f.peer.profileOwner(f.profile); !ok {
		t.Fatal("no owner")
	}
	if n := f.peer.askToClose(4243); n != 0 || other.terminated != 0 || ref.terminated != 0 {
		t.Errorf("askToClose(4243) = %d: sent %d to it and %d to the held one, want none", n, other.terminated, ref.terminated)
	}
	if f.peer.exited(4243, time.Second) {
		t.Error("a process that is not the held one is reported as gone")
	}

	// A request the system refuses is no request; one that finds the
	// process already gone counts, and the wait confirms it.
	ref.termErr = unix.EPERM
	if n := f.peer.askToClose(4242); n != 0 {
		t.Errorf("a refused request counted as %d", n)
	}
	ref.termErr = unix.ESRCH
	if n := f.peer.askToClose(4242); n != 1 {
		t.Errorf("a request to a process that had just gone counted as %d, want 1", n)
	}

	// Looking again lets go of the first hold.
	if _, ok := f.peer.profileOwner(f.profile); !ok || ref.closed != 1 {
		t.Errorf("a second look: the first hold was closed %d times, want once", ref.closed)
	}
}

// The sidecar as a running child: the process table is searched for a child
// of the shell running the sidecar's path, on disk or not.
func TestTheSidecarIsFoundAsTheShellsChild(t *testing.T) {
	f := newFakeProc(t)
	f.process(4242, optShell+" (deleted)", 1, "aria-shell")
	f.process(4300, optSidecar+" (deleted)", 4242, "aria-server")
	f.process(4301, "/opt/aria.fm/chrome_crashpad_handler", 4242, "chrome_crashpad")
	// Another user's process: its exe can't be read.
	f.process(5000, "", 1, "systemd")
	// Not a process at all.
	if err := os.MkdirAll(filepath.Join(f.peer.proc, "self"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.peer.proc, "uptime"), []byte("1 1\n"), 0o444); err != nil {
		t.Fatal(err)
	}

	if !f.peer.runsAsChild(4242, optSidecar) {
		t.Error("the shell's sidecar, removed from the disk and still running, was not found")
	}
	if f.peer.runsAsChild(4242, "/opt/aria.fm/resources/aria-serve") {
		t.Error("a path that is a prefix of the sidecar's matched")
	}
	if f.peer.runsAsChild(1, optSidecar) {
		t.Error("the sidecar was found as a child of a process that is not its parent")
	}

	// On disk still, and a name the kernel's line can't be split on by
	// spaces or its first parenthesis.
	f = newFakeProc(t)
	f.process(4300, optSidecar, 4242, "aria) R 1 (x")
	if !f.peer.runsAsChild(4242, optSidecar) {
		t.Error("a sidecar whose command name holds spaces and parentheses was not found")
	}
	if f.peer.runsAsChild(1, optSidecar) {
		t.Error("the parent was read out of the command name")
	}
}

// The stand-in for an Electron shell, for the tests below. It is this test
// binary, started under the name aria-shell: it says "ready" once it is
// listening, and on SIGTERM either quits by its own handler as an app does
// (mode quit: exit 10) or says "heard" and stays (mode stay). It ends when
// its stdin closes, so none is left behind, with exit 3 if it was ever sent
// SIGTERM and 0 if not.
func TestElectronStandIn(t *testing.T) {
	mode := os.Getenv("ARIA_TEST_ELECTRON_STANDIN")
	if mode == "" {
		return
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	closed := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(closed) }()
	fmt.Println("ready")
	heard := false
	for {
		select {
		case <-term:
			if mode == "quit" {
				os.Exit(10)
			}
			heard = true
			fmt.Println("heard")
		case <-closed:
			if heard {
				os.Exit(3)
			}
			os.Exit(0)
		}
	}
}

// standIn is a running stand-in and the profile whose lock names it.
type standIn struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	lines   *bufio.Reader
	profile string
	image   string
}

// startStandIn starts the test binary as name in a folder laid out as the
// Electron packages were (withSidecar: resources/aria-server beside it) and
// makes a profile's SingletonLock name it.
func startStandIn(t *testing.T, name, mode string, withSidecar bool) *standIn {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	install := t.TempDir()
	// Resolved, as /proc/<pid>/exe will be.
	if install, err = filepath.EvalSymlinks(install); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(install, name)
	if err := os.Link(self, image); err != nil {
		// Another filesystem: a copy.
		raw, rerr := os.ReadFile(self)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if err := os.WriteFile(image, raw, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if withSidecar {
		if err := os.MkdirAll(filepath.Join(install, "resources"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(install, "resources", "aria-server"), []byte("#!/bin/false\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(image, "-test.run=^TestElectronStandIn$")
	cmd.Env = append(os.Environ(), "ARIA_TEST_ELECTRON_STANDIN="+mode)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &standIn{cmd: cmd, stdin: stdin, lines: bufio.NewReader(stdout), profile: t.TempDir(), image: image}
	t.Cleanup(func() {
		// Its lifeline: with stdin closed it exits by itself.
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	s.expect(t, "ready")
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host+"-"+strconv.Itoa(cmd.Process.Pid), filepath.Join(s.profile, singletonLock)); err != nil {
		t.Fatal(err)
	}
	return s
}

// expect reads the stand-in's next line, which is how the tests wait on it:
// on what it says, not on the clock.
func (s *standIn) expect(t *testing.T, want string) {
	t.Helper()
	line, err := s.lines.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != want {
		t.Fatalf("the stand-in said %q (%v), want %q", line, err, want)
	}
}

// finish closes the stand-in's stdin and returns how it ended.
func (s *standIn) finish() error {
	_ = s.stdin.Close()
	return s.cmd.Wait()
}

func nativeSelf(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return self
}

// The whole hand-over on a real kernel, short of Electron itself: a process
// laid out and named as the old app, found through a real SingletonLock and
// the real /proc, is asked with a signal it can answer, quits by its own
// handler, and is seen to have gone.
func TestARunningElectronAppIsAskedAndGoes(t *testing.T) {
	s := startStandIn(t, "aria-shell", "quit", true)
	var still bool
	out := captureLog(t, func() { still = retireElectronApp(systemElectronPeer(), s.profile, nativeSelf(t)) })
	if still {
		t.Errorf("the old app is reported as still running; the log: %s", out)
	}
	// It ran its own handler and left by it: exit 10. A process ended by a
	// signal it could not catch reports the signal instead, and one that
	// was never asked ends with its lifeline, exit 0.
	var exit *exec.ExitError
	if err := s.finish(); !errors.As(err, &exit) || exit.ExitCode() != 10 {
		t.Errorf("the old app ended with %v, want the quit of its own SIGTERM handler (exit 10)", err)
	}
	if !strings.Contains(out, s.image) || !strings.Contains(out, "the previous version quit") {
		t.Errorf("the log does not name the app and say it quit: %s", out)
	}
}

// One that hears the request and stays is left running: asked once, waited
// for, never made to go.
func TestARunningElectronAppThatStaysIsNotMadeToGo(t *testing.T) {
	s := startStandIn(t, "aria-shell", "stay", true)
	p := systemElectronPeer()
	app, ok := p.profileOwner(s.profile)
	if !ok || app.pid != s.cmd.Process.Pid || app.image != s.image {
		t.Fatalf("profileOwner = %+v, %v; want process %d running %s", app, ok, s.cmd.Process.Pid, s.image)
	}
	if !isElectronInstall(p, linuxElectron, app, nativeSelf(t)) {
		t.Fatal("a process laid out as the old app was not taken for it")
	}
	if n := p.askToClose(app.pid); n != 1 {
		t.Fatalf("askToClose = %d, want 1", n)
	}
	// It has the request; from here it is only waited on.
	s.expect(t, "heard")
	if p.exited(app.pid, 50*time.Millisecond) {
		t.Error("a process that stayed is reported as gone")
	}
	p.(placedPeer).release()
	// Still there, and ended by nothing but its lifeline: exit 3 is its
	// word that the one signal it got was the request.
	var exit *exec.ExitError
	if err := s.finish(); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("the old app ended with %v, want its own exit 3 after its stdin closed", err)
	}
}

// A process on the lock that is not the old app is sent nothing: the same
// binary under another name, one with the old name and no sidecar, and the
// case of a pid that passed to another program.
func TestAProcessThatIsNotTheElectronAppIsSentNothing(t *testing.T) {
	for _, tc := range []struct {
		desc, name  string
		withSidecar bool
	}{
		{"another program holding the lock's pid", "some-other-app", true},
		{"an aria-shell with no sidecar beside it or running", "aria-shell", false},
	} {
		s := startStandIn(t, tc.name, "stay", tc.withSidecar)
		var still bool
		out := captureLog(t, func() { still = retireElectronApp(systemElectronPeer(), s.profile, nativeSelf(t)) })
		if !still {
			t.Errorf("%s: the profile is held and reported free", tc.desc)
		}
		if !strings.Contains(out, "leaving it alone") {
			t.Errorf("%s: the log does not say it was left alone: %s", tc.desc, out)
		}
		// Exit 0 is its word that no SIGTERM ever reached it.
		if err := s.finish(); err != nil {
			t.Errorf("%s: it ended with %v, want exit 0: it was sent a signal", tc.desc, err)
		}
	}

	// This process itself on the lock.
	profile := t.TempDir()
	host, _ := os.Hostname()
	if err := os.Symlink(host+"-"+strconv.Itoa(os.Getpid()), filepath.Join(profile, singletonLock)); err != nil {
		t.Fatal(err)
	}
	if retireElectronApp(systemElectronPeer(), profile, nativeSelf(t)) {
		t.Error("a lock naming this process was taken for another app on the profile")
	}
}

// The upgraded-under case on the real /proc: the shell's sidecar is its
// child, running from a path whose file is gone.
func TestARunningSidecarIsFoundInTheRealProcessTable(t *testing.T) {
	s := startStandIn(t, "aria-server", "stay", false)
	p := systemElectronPeer().(*procPeer)
	if !p.runsAsChild(os.Getpid(), s.image) {
		t.Fatalf("%s runs as this test's child and was not found", s.image)
	}
	if err := os.Remove(s.image); err != nil {
		t.Fatal(err)
	}
	if !p.runsAsChild(os.Getpid(), s.image) {
		t.Errorf("%s, removed from the disk and still running, was not found", s.image)
	}
	if p.runsAsChild(1, s.image) {
		t.Error("found as a child of a process that is not its parent")
	}
}

// The system's peer on Linux reads the real process table and can make one
// request, SIGTERM, of the process it holds, and nothing harsher.
func TestTheLinuxPeerOnlyEverAsks(t *testing.T) {
	p, ok := systemElectronPeer().(*procPeer)
	if !ok || p.proc != "/proc" || p.self != os.Getpid() || p.open == nil || p.hostname == nil {
		t.Fatalf("systemElectronPeer() = %#v; want the peer on /proc for this process", systemElectronPeer())
	}
	if lay := p.layout(); lay.image != "aria-shell" || lay.sidecar != "resources/aria-server" || lay.windows {
		t.Errorf("the Linux layout is %+v; the 0.8.x packages laid down aria-shell with resources/aria-server beside it", lay)
	}
	src, err := os.ReadFile("electronapp_linux.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(src)
	for _, harsh := range []string{"SIGKILL", "SIGQUIT", "SIGABRT", "SIGSTOP", "SIGINT", "SIGHUP", "unix.Kill(", "syscall.Kill(", "os.FindProcess", ".Kill()", "Tgkill", "exec.Command"} {
		if strings.Contains(code, harsh) {
			t.Errorf("electronapp_linux.go uses %s; the old app is only ever asked to quit", harsh)
		}
	}
	if n := strings.Count(code, "PidfdSendSignal("); n != 1 || !strings.Contains(code, "unix.PidfdSendSignal(int(f), unix.SIGTERM, nil, 0)") {
		t.Errorf("electronapp_linux.go sends a signal in %d places; want one, SIGTERM through the held pidfd", n)
	}
}
