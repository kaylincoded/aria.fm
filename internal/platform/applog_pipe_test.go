package platform

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// TestLoggingChild is the child half of TestStderrElsewhereStillGetsTheLog:
// SetupLogging with the logs directory pointed at ARIA_TEST_LOGDIR, one
// line through the log, one written straight to stderr, and a panic on a
// goroutine, as a crashing app would.
func TestLoggingChild(t *testing.T) {
	dir := os.Getenv("ARIA_TEST_LOGDIR")
	if dir == "" {
		t.Skip("child half; run by TestStderrElsewhereStillGetsTheLog")
	}
	mygo.App.SetPath(mygo.PathLogs, dir)
	SetupLogging()
	log.Print("CHILD-LOG-LINE")
	fmt.Fprintln(os.Stderr, "CHILD-RAW-STDERR")
	go func() { panic("CHILD-PANIC") }()
	select {}
}

// With stderr a pipe or a file (`aria-fm 2>&1 | tee out.txt`, `aria-fm 2>
// err.log`, a launcher that captures output, the journal), the log file
// took fds 1 and 2 and the pipe got nothing at all; the Electron shell
// tee'd its sidecar's output (electron/sidecar-log.js). Now whoever is
// listening gets the log and any crash, and aria.log still gets everything
// (aria.fm-i24e.19.51).
func TestStderrElsewhereStillGetsTheLog(t *testing.T) {
	run := func(t *testing.T, stderr func(dir string) (w *os.File, read func() string)) (logFile, sink string) {
		t.Helper()
		dir := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run", "^TestLoggingChild$")
		cmd.Env = append(os.Environ(), "ARIA_TEST_LOGDIR="+dir)
		w, read := stderr(dir)
		if w != nil {
			defer func() { _ = w.Close() }()
			cmd.Stdout, cmd.Stderr = w, w
		}
		var piped bytes.Buffer
		if w == nil && read == nil {
			cmd.Stdout, cmd.Stderr = &piped, &piped // os/exec makes the pipe
			read = piped.String
		}
		if err := cmd.Run(); err == nil {
			t.Fatal("the child didn't crash")
		}
		raw, _ := os.ReadFile(filepath.Join(dir, LogName))
		if read != nil {
			sink = read()
		}
		return string(raw), sink
	}
	// What aria.log holds whatever stderr is: all of it, the crash once.
	wholeLog := func(t *testing.T, logFile string) {
		t.Helper()
		for _, want := range []string{"CHILD-LOG-LINE", "CHILD-RAW-STDERR", "panic: CHILD-PANIC", "goroutine "} {
			if !strings.Contains(logFile, want) {
				t.Errorf("aria.log lacks %q:\n%s", want, logFile)
			}
		}
		for _, once := range []string{"CHILD-LOG-LINE", "panic: CHILD-PANIC"} {
			if n := strings.Count(logFile, once); n != 1 {
				t.Errorf("aria.log has %q %d times, want once", once, n)
			}
		}
	}
	listenerGets := func(t *testing.T, what, sink string) {
		t.Helper()
		for _, want := range []string{"CHILD-LOG-LINE", "panic: CHILD-PANIC", "goroutine "} {
			if !strings.Contains(sink, want) {
				t.Errorf("%s got %d bytes and lacks %q: %q", what, len(sink), want, sink)
			}
		}
	}

	t.Run("a pipe", func(t *testing.T) {
		logFile, sink := run(t, func(string) (*os.File, func() string) { return nil, nil })
		wholeLog(t, logFile)
		listenerGets(t, "the pipe", sink)
	})
	t.Run("a file", func(t *testing.T) {
		logFile, sink := run(t, func(dir string) (*os.File, func() string) {
			path := filepath.Join(dir, "err.log")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			return f, func() string { b, _ := os.ReadFile(path); return string(b) }
		})
		wholeLog(t, logFile)
		listenerGets(t, "err.log", sink)
	})
	// Nobody listening: as before, the file takes fds 1 and 2.
	t.Run("the null device", func(t *testing.T) {
		logFile, _ := run(t, func(string) (*os.File, func() string) {
			f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			return f, nil
		})
		wholeLog(t, logFile)
	})
	// A restarted instance inherits the first one's fd 2, which is aria.log
	// itself: a copy "for the listener" would write every line twice.
	t.Run("aria.log itself", func(t *testing.T) {
		logFile, _ := run(t, func(dir string) (*os.File, func() string) {
			f, err := os.OpenFile(filepath.Join(dir, LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			return f, nil
		})
		wholeLog(t, logFile)
	})
}
