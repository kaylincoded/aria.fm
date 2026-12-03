package platform

import (
	"os"
	"strconv"
	"syscall"
)

// keepInheritedFromChildren marks every descriptor this process was started
// with, past the standard three, close-on-exec. The AppImage runtime hands
// its child the pipe that keeps the squashfs mounted, with no such flag:
// passed on to the instance a restart starts, it would hold the old
// version's mount, and the replaced file's blocks, for as long as the new
// one runs. Go opens its own descriptors close-on-exec already.
func keepInheritedFromChildren() {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return
	}
	for _, e := range entries {
		if fd, err := strconv.Atoi(e.Name()); err == nil && fd > 2 {
			syscall.CloseOnExec(fd)
		}
	}
}
