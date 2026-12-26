//go:build !linux && !windows

package soloist

import "os/exec"

func hideWindow(*exec.Cmd) {}

// startOwned starts cmd. Killed rather than quit, aria.fm leaves it running
// here, and the next start says ErrInUse (aria.fm-hlxw).
func startOwned(cmd *exec.Cmd) error { return cmd.Start() }
