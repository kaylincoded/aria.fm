//go:build !windows

package main

import (
	"os/signal"
	"syscall"
)

// ignoreSIGPIPE takes SIGPIPE off the table for the whole process
// (aria.fm-0in3).
//
// librespot runs its dealer, spclient and audio transfers on threads the Go
// runtime never created. When one of those sockets goes away mid-write — a
// dealer disconnect is routine, and one preceded the 2026-09-11 death by
// milliseconds — the kernel raises SIGPIPE on that thread. The Go runtime
// forwards a signal it sees on a foreign thread to whatever handler was
// installed before it, which for SIGPIPE is SIG_DFL: terminate. Nothing else
// in the process disarms it either, because a Rust cdylib never runs the std
// startup that would have set SIG_IGN.
//
// So the sidecar was killed, silently (SIGPIPE dumps no core), by a socket
// error that every other program treats as an errno. Ignoring it turns those
// writes back into the EPIPE the callers on both sides already handle.
//
// This does not weaken shell-death detection: the shell is watched through
// the stdin lifeline above, not through a signal.
func ignoreSIGPIPE() { signal.Ignore(syscall.SIGPIPE) }
