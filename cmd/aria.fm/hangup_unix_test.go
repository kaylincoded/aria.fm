//go:build unix

package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hangupRig stands in for the signal package: it keeps the channel the
// handler registered, so a test delivers a SIGHUP by sending on it and no
// process is signalled.
type hangupRig struct {
	ignored bool
	ch      chan<- os.Signal
	sigs    []os.Signal
	quits   chan struct{}
	exits   chan int
}

func newHangupRig(ignored bool) *hangupRig {
	return &hangupRig{ignored: ignored, quits: make(chan struct{}, 4), exits: make(chan int, 4)}
}

func (r *hangupRig) start() {
	hangupQuits(
		func(os.Signal) bool { return r.ignored },
		func(ch chan<- os.Signal, sigs ...os.Signal) { r.ch, r.sigs = ch, sigs },
		func() { r.quits <- struct{}{} },
		func(code int) { r.exits <- code },
	)
}

// within waits for what the handler's goroutine does, with a deadline; a
// fixed sleep would read the state before the goroutine got there.
func within[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing after 10s", what)
		panic("unreachable")
	}
}

func TestHangupQuitsTheApp(t *testing.T) {
	r := newHangupRig(false)
	r.start()
	if r.ch == nil {
		t.Fatal("nothing listens for SIGHUP: closing the terminal ends the process without the quit listeners")
	}
	if len(r.sigs) != 1 || r.sigs[0] != syscall.SIGHUP {
		t.Fatalf("listens for %v, want SIGHUP alone (SIGINT and SIGTERM are MyGo's)", r.sigs)
	}

	r.ch <- syscall.SIGHUP
	within(t, r.quits, "the first SIGHUP: App.Quit")
	select {
	case code := <-r.exits:
		t.Fatalf("the first SIGHUP exited with %d: the quit listeners (Shutdown) would not run", code)
	default:
	}

	// A second one while the quit is still under way stops waiting for it.
	r.ch <- syscall.SIGHUP
	if code := within(t, r.exits, "the second SIGHUP: exit"); code != 129 {
		t.Errorf("exit status %d, want 129 (128 + SIGHUP)", code)
	}
	select {
	case <-r.quits:
		t.Error("the second SIGHUP asked to quit again instead of exiting")
	default:
	}
}

// nohup and a shell's disown hand the program an ignored SIGHUP so that it
// outlives the terminal. Listening for it would undo that.
func TestAnIgnoredHangupStaysIgnored(t *testing.T) {
	r := newHangupRig(true)
	r.start()
	if r.ch != nil {
		t.Fatalf("listens for %v although the parent ignored SIGHUP: an aria.fm started under nohup would quit with its terminal", r.sigs)
	}
}

// The handler does nothing unless main mounts it on the app's quit, before
// the event loop takes the main thread.
func TestMainMountsTheHangupHandler(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	main := string(src)
	mount := strings.Index(main, "quitOnHangup(mygo.App.Quit)")
	run := strings.Index(main, "mygo.App.Run()")
	if mount < 0 || run < 0 || mount > run {
		t.Errorf("main.go does not call quitOnHangup(mygo.App.Quit) before mygo.App.Run() (at %d, Run at %d)", mount, run)
	}
	unix, err := os.ReadFile("hangup_unix.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unix), "hangupQuits(signal.Ignored, signal.Notify, quit, os.Exit)") {
		t.Error("hangup_unix.go: quitOnHangup no longer hands hangupQuits the signal package's Ignored and Notify")
	}
}
