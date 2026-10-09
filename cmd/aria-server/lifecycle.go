package main

import (
	"errors"
	"fmt"
	"io"
	"time"
)

// watchdogEnv gates the shell-lifetime watchdog. Only the Electron shell sets
// it, and only when it spawned us with a piped stdin it intends to hold open
// for our whole life.
const watchdogEnv = "ARIA_SHELL_WATCHDOG"

// orphanPollEvery is how often the watchdog re-checks the parent pid after a
// stdin read error has cost it its primary signal.
const orphanPollEvery = 5 * time.Second

// shutdownGrace bounds the interrupt cleanup path before we exit anyway.
const shutdownGrace = 5 * time.Second

// watchdogVerdict is what the watchdog made of a stdin read that ended.
type watchdogVerdict struct {
	// shellGone reports whether the shell is *provably* dead. Only then is
	// exiting the right move.
	shellGone bool
	// cause names which path fired and why, for the log line.
	cause string
}

// classifyStdinEnd decides what the end of the stdin read means.
//
// EOF is proof of death, SIGKILL included: the write end stays open exactly as
// long as the shell holds it. A read ERROR proves nothing, since the fd can
// break under a healthy shell, so it is fatal only once the parent pid has
// changed too (startPPID/nowPPID are os.Getppid() at startup and at the read's
// end). On unix a dead parent reparents us. On windows the ppid never changes,
// so a read error is never fatal there; real shell deaths still arrive as EOF
// (ERROR_BROKEN_PIPE).
func classifyStdinEnd(err error, startPPID, nowPPID int) watchdogVerdict {
	if err == nil || errors.Is(err, io.EOF) {
		return watchdogVerdict{
			shellGone: true,
			cause:     "EOF on stdin — the shell closed its end of the pipe",
		}
	}
	if nowPPID != startPPID {
		return watchdogVerdict{
			shellGone: true,
			cause: fmt.Sprintf("read error on stdin (%v) AND parent pid changed %d -> %d, so the shell really is gone",
				err, startPPID, nowPPID),
		}
	}
	return watchdogVerdict{
		shellGone: false,
		cause: fmt.Sprintf("read error on stdin (%v) but parent pid %d is unchanged, so the pipe broke and the shell did not",
			err, startPPID),
	}
}

// watchdog holds the shell-lifetime watchdog's dependencies, injected so the
// exit decision is testable without a real pipe, parent, or os.Exit.
type watchdog struct {
	stdin     io.Reader
	getppid   func() int
	uptime    func() time.Duration
	sleep     func(time.Duration)
	logf      func(format string, v ...any)
	exit      func(code int)
	pollEvery time.Duration
}

// run blocks until the shell is provably gone, then exits the process.
//
// The exit is deliberately hard rather than graceful: the interrupt path can
// still block in audioPlayer.Close (aria.fm-pak) and an orphan holding :34115
// bricks the next launch, while an abandoned sidecar has nothing worth
// flushing.
func (w watchdog) run() {
	startPPID := w.getppid()

	n, err := io.Copy(io.Discard, w.stdin)
	v := classifyStdinEnd(err, startPPID, w.getppid())
	w.logf("aria-server: stdin watchdog fired after %s: %s (%d bytes read)",
		w.uptime().Round(time.Second), v.cause, n)

	if v.shellGone {
		w.logf("aria-server: exiting (watchdog)")
		w.exit(0)
		return
	}

	// A broken fd does not heal and re-reading it would spin, so fall back to
	// polling the parent pid.
	w.logf("aria-server: stdin watchdog degraded to polling the parent pid every %s", w.pollEvery)
	nowPPID := w.pollParent(startPPID)
	w.logf("aria-server: stdin watchdog: parent pid changed %d -> %d after %s — exiting (watchdog)",
		startPPID, nowPPID, w.uptime().Round(time.Second))
	w.exit(0)
}

// pollParent blocks until os.Getppid stops reporting startPPID, then returns
// the new value. On windows it never returns, which is the intended fail-safe:
// see classifyStdinEnd.
func (w watchdog) pollParent(startPPID int) int {
	for {
		w.sleep(w.pollEvery)
		if now := w.getppid(); now != startPPID {
			return now
		}
	}
}

// runBoundedShutdown runs cleanup on its own goroutine and reports whether it
// finished within grace. Cleanup can block forever (audioPlayer.Close parks on
// a sink-less audio device, aria.fm-pak) and iris neither bounds it nor exits,
// so callers exit regardless; the result only sets how loud the log line is.
func runBoundedShutdown(cleanup func(), grace time.Duration) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		cleanup()
	}()
	select {
	case <-done:
		return true
	case <-time.After(grace):
		return false
	}
}
