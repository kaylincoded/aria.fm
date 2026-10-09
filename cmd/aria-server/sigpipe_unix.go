//go:build !windows

package main

import (
	"os/signal"
	"syscall"
)

// ignoreSIGPIPE takes SIGPIPE off the table for the whole process
// (aria.fm-0in3).
//
// librespot writes sockets from threads the Go runtime never created. A
// SIGPIPE on such a thread is forwarded to the prior handler, SIG_DFL, which
// silently kills the process; a Rust cdylib never sets SIG_IGN itself.
// Ignoring it turns those writes back into EPIPE, which callers handle. Shell
// death is detected through stdin, not a signal, so nothing is lost.
func ignoreSIGPIPE() { signal.Ignore(syscall.SIGPIPE) }
