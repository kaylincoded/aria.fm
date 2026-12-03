//go:build unix

package electron

import (
	"errors"

	"golang.org/x/sys/unix"
)

// processAlive reports whether pid names a process: signal 0 reaches it, or
// would if it were ours to signal.
func processAlive(pid int) bool {
	err := unix.Kill(pid, 0)
	return err == nil || errors.Is(err, unix.EPERM)
}
