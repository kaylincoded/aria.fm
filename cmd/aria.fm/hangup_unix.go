//go:build unix

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

// quitOnHangup makes SIGHUP quit the app the way SIGINT and SIGTERM do.
//
// MyGo takes those two (its quitOnSignals) and runs App.Quit, so the quit
// listeners run: the single-instance lock is released and App.Shutdown
// stops playback and saves. SIGHUP it leaves at the default, which ends the
// process on the spot. That is the signal a terminal sends the program it
// started when its window is closed, and what a session sends at logout, so
// an aria.fm started from a terminal died there with none of that run
// (aria.fm-i24e.25).
func quitOnHangup(quit func()) {
	hangupQuits(signal.Ignored, signal.Notify, quit, os.Exit)
}

// hangupQuits is quitOnHangup over the signal package's two calls, which a
// test stands in for: nothing has to signal the test process.
//
// The first SIGHUP quits; a second, while that quit is still under way,
// exits at once with the shell's status for a signal death, as MyGo's
// handler does for its two. A SIGHUP the parent had ignored (nohup, or a
// shell's disown) stays ignored: the point of those is that the program
// outlives the terminal.
func hangupQuits(ignored func(os.Signal) bool, notify func(chan<- os.Signal, ...os.Signal), quit func(), exit func(int)) {
	if ignored(syscall.SIGHUP) {
		return
	}
	ch := make(chan os.Signal, 1)
	notify(ch, syscall.SIGHUP)
	go func() {
		<-ch
		// To the log file; the terminal this went to is likely gone.
		log.Print("aria.fm: the terminal hung up (SIGHUP): quitting")
		quit()
		<-ch
		exit(128 + int(syscall.SIGHUP))
	}()
}
