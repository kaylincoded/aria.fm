//go:build windows

package main

import (
	"log"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// rotateAtBytes is the startup-rotation threshold. With one .1
// generation kept, on-disk logs cap at roughly 2× this (plus whatever a
// single very long session appends past the threshold before its next
// restart — rotation happens at startup only, because the Rust logger
// holds the raw file handle and can't follow a mid-session swap).
const rotateAtBytes = 10 << 20

// setupLogging routes the sidecar's stderr — Go log AND the librespot
// cdylib's env_logger — into a size-rotated file under
// %LOCALAPPDATA%\aria.fm\logs. The release sidecar is a GUI-subsystem
// binary spawned by the GUI Electron shell, so its std handles point
// nowhere: without this, every log line (including the aria.fm-2ve stop
// diagnostics) is dropped on windows. Best-effort — a failure falls
// back to the (void) default rather than blocking startup.
func setupLogging() {
	base, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return
	}
	dir := filepath.Join(base, "aria.fm", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, "aria-server.log")

	if fi, err := os.Stat(path); err == nil && fi.Size() > rotateAtBytes {
		old := path + ".1"
		_ = os.Remove(old)
		_ = os.Rename(path, old)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}

	log.SetOutput(f)
	os.Stderr = f
	os.Stdout = f
	// The cdylib's env_logger writes to the Win32 std handles, not Go's
	// os.Stderr var — repoint those too, before librespot.Open loads it.
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
	_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(f.Fd()))

	log.Printf("aria-server: logging to %s", path)
}
