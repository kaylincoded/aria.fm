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
// EOF is proof of death: the write end of the pipe stays open exactly as long
// as the shell holds it, so EOF arrives however the shell goes away — SIGKILL
// included, where no signal ever reaches us. A read ERROR proves nothing. The
// fd can break while the shell is perfectly healthy, and exiting on that trades
// a rare orphaned sidecar for a self-inflicted brick of a running app. So an
// error is only fatal once the parent pid confirms the death independently.
//
// startPPID/nowPPID are os.Getppid() sampled at startup and at the read's end.
// On unix a dead parent reparents us (to pid 1, or to the nearest subreaper),
// so the value changes. On windows it never does — our process entry records
// the creating pid statically and keeps it after the parent dies — so the
// confirmation always fails there and a read error is never fatal. That is the
// safe direction to be wrong in, and it costs nothing real: windows delivers a
// broken shell pipe as ERROR_BROKEN_PIPE, which Go's reader reports as EOF, so
// actual shell deaths take the EOF path there too.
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

// watchdog holds the shell-lifetime watchdog's dependencies. They are injected
// rather than called directly so the exit decision is reachable from a test
// without a real pipe, a real parent, or a real os.Exit.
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

	// The pipe is dead but the shell is not, so the primary signal is gone for
	// good — a broken fd does not heal, and re-reading it would spin. Degrade
	// to polling the parent pid, which still catches the shell dying later on
	// every platform that reparents us.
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
// finished within grace.
//
// Every step of the interrupt cleanup can block indefinitely — audioPlayer.Close
// waits on oto, which parks forever on a sink-less audio device (aria.fm-pak) —
// and iris's interrupt listener neither bounds its tasks nor exits the process
// afterwards, so a stuck cleanup left the sidecar alive with :34115 held and
// /health still answering 200. Callers exit regardless of the result; the
// return value only decides how loud the log line is.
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
