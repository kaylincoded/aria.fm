//go:build !windows

package main

import (
	"os/signal"
	"syscall"
	"testing"
)

// A librespot thread writing to a dropped socket must not be able to kill the
// sidecar (aria.fm-0in3). The disposition is process-wide, so asserting it is
// the whole contract: with SIGPIPE ignored, the write returns EPIPE instead of
// terminating us from a thread the Go runtime does not own.
func TestIgnoreSIGPIPE(t *testing.T) {
	if signal.Ignored(syscall.SIGPIPE) {
		t.Fatal("SIGPIPE already ignored before ignoreSIGPIPE — test proves nothing")
	}
	ignoreSIGPIPE()
	t.Cleanup(func() { signal.Reset(syscall.SIGPIPE) })
	if !signal.Ignored(syscall.SIGPIPE) {
		t.Error("SIGPIPE still armed after ignoreSIGPIPE; a librespot socket error can kill the sidecar")
	}
}
