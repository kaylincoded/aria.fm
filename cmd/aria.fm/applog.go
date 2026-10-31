package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/egoist/mygo"
)

// The app's log file, what Electron's sidecar-log was for the sidecar
// (aria.fm-zj0k). Launched from a desktop entry (systemd --user / uwsm),
// fds 1 and 2 point at /dev/null and a Go panic doesn't dump core, so without
// it a crash leaves nothing behind.

const (
	logName = "aria.log"
	// rotateAtBytes is the rotate-at-open threshold; with one .1
	// generation, logs cap at roughly twice this. Rotation is at open only
	// because librespot's logger holds the raw fd and can't follow a swap.
	rotateAtBytes = 10 << 20
)

// openLog opens dir/aria.log for appending, first moving it to aria.log.1
// when it has grown past maxBytes.
func openLog(dir string, maxBytes int64) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, logName)
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxBytes {
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// setupLogging sends the log, panics included, to the app's logs directory.
// Without a terminal the file takes over fds 1 and 2, which also catches
// the librespot cdylib's env_logger; with one, the terminal keeps the output
// and the file gets a copy of the log and any crash. Best-effort: a failure
// never blocks startup.
func setupLogging() {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	f, err := openLog(dir, rotateAtBytes)
	if err != nil {
		return
	}
	if isTerminal(os.Stderr) {
		// The terminal keeps the output; the file gets a copy of the log,
		// and the crash report, which the runtime writes to the terminal.
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	} else {
		// fd 2 is the file now, so the runtime's crash report lands there
		// already: SetCrashOutput too would write it twice, interleaved.
		redirectStd(f)
		log.SetOutput(f)
	}
	log.Printf("aria.fm: logging to %s", f.Name())
}
