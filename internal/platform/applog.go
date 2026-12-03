package platform

import (
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"aria.fm/internal/logx"
	"github.com/egoist/mygo"
)

// The app's log file, as the old Electron app's electron/sidecar-log.js
// kept one for the sidecar it had (aria.fm-zj0k). Launched from a desktop
// entry (systemd --user / uwsm), fds 1 and 2 point at /dev/null and a Go
// panic doesn't dump core, so without it a crash leaves nothing behind.

const (
	LogName = "aria.log"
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
	path := filepath.Join(dir, LogName)
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxBytes {
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// stdSink is where a standard stream goes, as far as logging cares.
type stdSink int

const (
	// sinkNone: nobody is listening. Closed, the null device, or aria.log
	// itself, which a restarted instance inherits as its fd 2.
	sinkNone stdSink = iota
	sinkTerminal
	// sinkElsewhere: a pipe, a file, the journal's socket.
	sinkElsewhere
)

// sinkOf says where std goes; logFile is the open aria.log.
func sinkOf(std, logFile *os.File) stdSink {
	fi, err := std.Stat()
	if err != nil {
		return sinkNone
	}
	if isTerminal(std) {
		return sinkTerminal
	}
	if fi.Mode()&os.ModeCharDevice != 0 {
		return sinkNone // the null device
	}
	if lf, err := logFile.Stat(); err == nil && os.SameFile(fi, lf) {
		return sinkNone
	}
	return sinkElsewhere
}

// alsoTo is the log file with a copy for whoever holds the stream the app
// was started with, a terminal included. The copy is best effort: a reader
// that went away, or a terminal that was closed, must not cost the file its
// lines.
type alsoTo struct {
	file io.Writer
	also io.Writer
}

func (w alsoTo) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	_, _ = w.also.Write(p)
	return n, err
}

// SetupLogging sends the log, panics included, to the app's logs directory.
// With a terminal, the terminal keeps the output and the file gets a copy
// of the log and any crash, and goes on getting the log when the terminal
// is closed. Otherwise the file takes over fds 1 and 2,
// which also catches the librespot cdylib's env_logger; and when the stream
// the app was started with goes somewhere (a pipe, a file, the journal),
// that still gets the log and any crash, where it used to get nothing
// (aria.fm-i24e.19.51). Best-effort: a failure never blocks startup.
func SetupLogging() {
	out, where := io.Writer(os.Stderr), ""
	// Installed on every path out, the early ones to stderr: a log that
	// couldn't be opened still has its levels.
	defer func() { installLog(out, os.Getenv(logx.EnvLevels), where) }()
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	f, err := openLog(dir, rotateAtBytes)
	if err != nil {
		return
	}
	switch sinkOf(os.Stderr, f) {
	case sinkTerminal:
		// The terminal keeps the output; the file gets a copy of the log,
		// and the crash report, which the runtime writes to the terminal.
		// Not io.MultiWriter, which stops at the first writer that fails:
		// once the terminal is closed every line failed there and none
		// reached the file, the quit's own included (aria.fm-i24e.33).
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		out = alsoTo{file: f, also: os.Stderr}
	case sinkElsewhere:
		// Kept before the file takes fd 2. The runtime writes a crash to
		// fd 2, now the file, and to this as well: once each.
		listener := keepStd(os.Stderr)
		redirectStd(f)
		if listener == nil {
			out = f
			break
		}
		_ = debug.SetCrashOutput(listener, debug.CrashOptions{})
		out = alsoTo{file: f, also: listener}
	default:
		// fd 2 is the file now, so the runtime's crash report lands there
		// already: SetCrashOutput too would write it twice, interleaved.
		redirectStd(f)
		out = f
	}
	where = f.Name()
}

// installLog puts aria.fm's log, the file at where when there is one, every area and the standard log package
// alike, on out at the levels ARIA_LOG asks for (aria.fm-supe.2). A spec
// that doesn't parse keeps info everywhere and says so, rather than
// silencing anything.
func installLog(out io.Writer, spec, where string) {
	_, err := logx.Install(out, spec)
	if where != "" {
		appLog.Info("aria.fm: logging to " + where)
	}
	if err != nil {
		appLog.Warn("ignoring "+logx.EnvLevels, "err", err)
		return
	}
	if spec != "" {
		appLog.Info("log levels", logx.EnvLevels, spec)
	}
}
