package soloist

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// standIn makes a run of this test binary play a part: aria.fm, or the
// program it starts. The value is the part and where to report.
const standIn = "ARIA_SOLOIST_STAND_IN"

func standInCommand(t *testing.T, part, addr string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestStandIn$")
	cmd.Env = append(os.Environ(), standIn+"="+part, standIn+"_ADDR="+addr)
	return cmd
}

// TestStandIn is not a test: it is both programs of the one below.
func TestStandIn(t *testing.T) {
	addr := os.Getenv(standIn + "_ADDR")
	switch os.Getenv(standIn) {
	case "":
		t.Skip("plays a part for TestItGoesWithAKilledApp")
	case "app":
		// From a goroutine that ends, as a play's does: on Linux the tie is to
		// the thread that starts the program.
		done := make(chan error)
		go func() { done <- startOwned(standInCommand(t, "program", addr)) }()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	case "program":
		// The connection is open for as long as this process is there.
		if _, err := net.Dial("tcp", addr); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Minute)
}

// Killed or crashed, aria.fm runs nothing of its own on the way out, and what
// it started has to go all the same: it would hold the data directory, and
// could play on with no window to stop it from (aria.fm-hlxw.3).
func TestItGoesWithAKilledApp(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	app := standInCommand(t, "app", ln.Addr().String())
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Process.Kill() }()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(30 * time.Second))
	program, err := ln.Accept()
	if err != nil {
		t.Fatalf("the program never started: %v", err)
	}
	defer func() { _ = program.Close() }()

	gone := func(within time.Duration) bool {
		_ = program.SetReadDeadline(time.Now().Add(within))
		_, err := program.Read(make([]byte, 1))
		return !errors.Is(err, os.ErrDeadlineExceeded)
	}
	if gone(time.Second) {
		t.Fatal("it went while the app was there")
	}
	_ = app.Process.Kill()
	_ = app.Wait()
	if !gone(5 * time.Second) {
		t.Error("it outlived the app")
	}
}
