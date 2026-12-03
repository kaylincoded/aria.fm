//go:build unix

package platform

import (
	"os"

	"golang.org/x/sys/unix"
)

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
	return err == nil
}

// redirectStd points fds 1 and 2 at f, so the Go runtime's own writes and
// the cdylib's land there too.
func redirectStd(f *os.File) {
	_ = unix.Dup2(int(f.Fd()), 1)
	_ = unix.Dup2(int(f.Fd()), 2)
}

// keepStd is another descriptor for the stream f is, which stays what it
// was once redirectStd has pointed f's own at the log file. Nil when it
// can't be had. Close-on-exec: a child gets the standard three and no more.
func keepStd(f *os.File) *os.File {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 3)
	if err != nil {
		return nil
	}
	return os.NewFile(uintptr(fd), f.Name())
}
