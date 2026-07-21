//go:build windows

package app

import "os/exec"

// djTerminate hard-kills on Windows — there is no SIGTERM to trap, and
// byodj's Windows story starts when byodj itself supports Windows
// (MPRIS-based, so not yet).
func djTerminate(cmd *exec.Cmd) {
	_ = cmd.Process.Kill()
}
