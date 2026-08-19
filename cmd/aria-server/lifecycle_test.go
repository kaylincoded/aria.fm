package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClassifyStdinEnd(t *testing.T) {
	readErr := errors.New("input/output error")

	cases := []struct {
		name          string
		err           error
		startPPID     int
		nowPPID       int
		wantShellGone bool
		wantCause     string // substring
	}{
		{
			name:          "eof with live parent is still fatal",
			err:           nil,
			startPPID:     4242,
			nowPPID:       4242,
			wantShellGone: true,
			wantCause:     "EOF on stdin",
		},
		{
			name:          "explicit io.EOF is treated as eof",
			err:           io.EOF,
			startPPID:     4242,
			nowPPID:       1,
			wantShellGone: true,
			wantCause:     "EOF on stdin",
		},
		{
			name:          "wrapped io.EOF is treated as eof",
			err:           fmtWrap(io.EOF),
			startPPID:     4242,
			nowPPID:       4242,
			wantShellGone: true,
			wantCause:     "EOF on stdin",
		},
		{
			name:          "read error with unchanged parent is NOT fatal",
			err:           readErr,
			startPPID:     4242,
			nowPPID:       4242,
			wantShellGone: false,
			wantCause:     "the pipe broke and the shell did not",
		},
		{
			name:          "read error with reparented pid is fatal",
			err:           readErr,
			startPPID:     4242,
			nowPPID:       1,
			wantShellGone: true,
			wantCause:     "parent pid changed 4242 -> 1",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := classifyStdinEnd(c.err, c.startPPID, c.nowPPID)
			if got.shellGone != c.wantShellGone {
				t.Errorf("shellGone = %v, want %v (cause %q)", got.shellGone, c.wantShellGone, got.cause)
			}
			if !strings.Contains(got.cause, c.wantCause) {
				t.Errorf("cause = %q, want it to contain %q", got.cause, c.wantCause)
			}
		})
	}
}

// fmtWrap wraps err so errors.Is still unwraps to it.
func fmtWrap(err error) error {
	return &wrapped{err}
}

type wrapped struct{ err error }

func (w *wrapped) Error() string { return "read failed: " + w.err.Error() }
func (w *wrapped) Unwrap() error { return w.err }

// errReader returns data (if any) and then always fails, standing in for a pipe
// whose fd broke mid-life.
type errReader struct {
	data []byte
	err  error
	done bool
}

func (r *errReader) Read(p []byte) (int, error) {
	if !r.done && len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	r.done = true
	return 0, r.err
}

// testWatchdog builds a watchdog whose every side effect is captured.
type watchdogProbe struct {
	mu       sync.Mutex
	logs     []string
	exitCode int
	exited   bool
	sleeps   int
}

func (p *watchdogProbe) logf(format string, v ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.logs = append(p.logs, fmt.Sprintf(format, v...))
}

func (p *watchdogProbe) log() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.logs, "\n")
}

func TestWatchdogRunExitsOnEOF(t *testing.T) {
	p := &watchdogProbe{}
	w := watchdog{
		stdin:     strings.NewReader("ignored payload"),
		getppid:   func() int { return 4242 },
		uptime:    func() time.Duration { return 90 * time.Second },
		sleep:     func(time.Duration) { t.Fatal("must not poll after a clean EOF") },
		logf:      p.logf,
		exit:      func(code int) { p.exited, p.exitCode = true, code },
		pollEvery: time.Millisecond,
	}

	w.run()

	if !p.exited || p.exitCode != 0 {
		t.Errorf("exited = %v with code %d, want true with 0", p.exited, p.exitCode)
	}
	logged := p.log()
	for _, want := range []string{"EOF on stdin", "15 bytes read", "1m30s"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %q; got:\n%s", want, logged)
		}
	}
}

func TestWatchdogRunSurvivesReadErrorWhileParentLives(t *testing.T) {
	// The parent never changes, so pollParent would spin forever. Bail out of
	// the sleep hook after a few rounds to assert the watchdog is polling and
	// has NOT exited.
	const rounds = 3
	p := &watchdogProbe{}
	stop := errors.New("stop polling")

	w := watchdog{
		stdin:   &errReader{data: []byte("hi"), err: errors.New("input/output error")},
		getppid: func() int { return 4242 },
		uptime:  func() time.Duration { return time.Minute },
		logf:    p.logf,
		exit:    func(int) { t.Fatal("must not exit while the parent pid is unchanged") },
		sleep: func(time.Duration) {
			p.sleeps++
			if p.sleeps >= rounds {
				panic(stop)
			}
		},
		pollEvery: time.Millisecond,
	}

	func() {
		defer func() {
			if r := recover(); r != nil && r != stop {
				panic(r)
			}
		}()
		w.run()
	}()

	if p.sleeps != rounds {
		t.Errorf("polled %d times, want %d", p.sleeps, rounds)
	}
	logged := p.log()
	for _, want := range []string{"read error on stdin", "input/output error", "the pipe broke and the shell did not", "2 bytes read", "degraded to polling"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %q; got:\n%s", want, logged)
		}
	}
}

func TestWatchdogRunExitsOnReadErrorOnceParentIsGone(t *testing.T) {
	p := &watchdogProbe{}
	// Alive for the read and the immediate re-check, reparented by the 2nd poll.
	calls := 0
	getppid := func() int {
		calls++
		if calls <= 3 {
			return 4242
		}
		return 1
	}

	w := watchdog{
		stdin:     &errReader{err: errors.New("broken pipe")},
		getppid:   getppid,
		uptime:    func() time.Duration { return 2 * time.Minute },
		sleep:     func(time.Duration) { p.sleeps++ },
		logf:      p.logf,
		exit:      func(code int) { p.exited, p.exitCode = true, code },
		pollEvery: time.Millisecond,
	}

	w.run()

	if !p.exited || p.exitCode != 0 {
		t.Errorf("exited = %v with code %d, want true with 0", p.exited, p.exitCode)
	}
	if p.sleeps == 0 {
		t.Error("expected at least one poll before exiting")
	}
	if logged := p.log(); !strings.Contains(logged, "parent pid changed 4242 -> 1") {
		t.Errorf("log missing the reparent notice; got:\n%s", logged)
	}
}

func TestPollParentReturnsNewPPID(t *testing.T) {
	calls := 0
	slept := 0
	w := watchdog{
		getppid: func() int {
			calls++
			if calls < 3 {
				return 4242
			}
			return 7
		},
		sleep:     func(time.Duration) { slept++ },
		pollEvery: time.Millisecond,
	}

	if got := w.pollParent(4242); got != 7 {
		t.Errorf("pollParent = %d, want 7", got)
	}
	if slept != 3 {
		t.Errorf("slept %d times, want 3", slept)
	}
}

func TestRunBoundedShutdown(t *testing.T) {
	t.Run("cleanup that finishes reports true", func(t *testing.T) {
		ran := false
		if ok := runBoundedShutdown(func() { ran = true }, time.Minute); !ok {
			t.Error("runBoundedShutdown = false, want true")
		}
		if !ran {
			t.Error("cleanup did not run")
		}
	})

	t.Run("cleanup that blocks reports false and does not block the caller", func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)

		start := time.Now()
		ok := runBoundedShutdown(func() { <-release }, 20*time.Millisecond)
		elapsed := time.Since(start)

		if ok {
			t.Error("runBoundedShutdown = true, want false for a cleanup that never returns")
		}
		if elapsed > time.Second {
			t.Errorf("caller blocked for %s, want it bounded by the grace period", elapsed)
		}
	})
}

// TestWatchdogRunExitsOnRealPipeEOF drives the watchdog against a genuine os
// pipe, so the EOF it reacts to is the kernel's and not a strings.Reader's —
// that is the exact signal the Electron shell's stdin lifeline produces when it
// dies.
func TestWatchdogRunExitsOnRealPipeEOF(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()

	p := &watchdogProbe{}
	exited := make(chan int, 1)
	wd := watchdog{
		stdin:     r,
		getppid:   func() int { return os.Getpid() },
		uptime:    func() time.Duration { return time.Second },
		sleep:     func(time.Duration) { t.Error("must not poll after a real EOF") },
		logf:      p.logf,
		exit:      func(code int) { exited <- code },
		pollEvery: time.Millisecond,
	}

	go wd.run()

	if _, err := w.Write([]byte("shell noise")); err != nil {
		t.Fatalf("write to pipe: %v", err)
	}
	// Closing the write end is what a dying shell does to our stdin.
	if err := w.Close(); err != nil {
		t.Fatalf("close pipe writer: %v", err)
	}

	select {
	case code := <-exited:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watchdog did not react to pipe EOF")
	}

	logged := p.log()
	for _, want := range []string{"EOF on stdin", "11 bytes read"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %q; got:\n%s", want, logged)
		}
	}
}
