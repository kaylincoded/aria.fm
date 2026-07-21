//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

// djTerminate asks the daemon to exit cleanly; byodj traps SIGTERM and
// shuts its event loop down.
func djTerminate(cmd *exec.Cmd) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
}
