package platform

import (
	"os"

	"golang.org/x/sys/windows"
)

func isTerminal(f *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

// redirectStd repoints the std handles, which the cdylib writes to, and
// Go's own.
func redirectStd(f *os.File) {
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
	_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(f.Fd()))
	os.Stderr, os.Stdout = f, f
}

// keepStd is the stream f is, which stays what it was once redirectStd has
// repointed the std handles: redirectStd swaps the handles and Go's
// variables, and leaves this file's own handle alone.
func keepStd(f *os.File) *os.File { return f }
