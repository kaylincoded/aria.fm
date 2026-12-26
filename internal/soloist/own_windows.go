package soloist

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow} }

// startOwned starts cmd. Killed rather than quit, aria.fm leaves it running
// here, and the next start says ErrInUse (aria.fm-hlxw).
func startOwned(cmd *exec.Cmd) error { return cmd.Start() }
