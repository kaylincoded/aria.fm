package platform

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

// TestLoggingTerminalChild is the child half of
// TestTheLogOutlivesTheTerminal: SetupLogging with stderr a terminal, a
// line, a wait until the parent has taken the terminal away (it closes our
// stdin when it has), and a second line, as a quit after SIGHUP logs.
func TestLoggingTerminalChild(t *testing.T) {
	dir := os.Getenv("ARIA_TEST_TTY_LOGDIR")
	if dir == "" {
		t.Skip("child half; run by TestTheLogOutlivesTheTerminal")
	}
	mygo.App.SetPath(mygo.PathLogs, dir)
	SetupLogging()
	log.Print("CHILD-BEFORE-HANGUP")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	log.Print("CHILD-AFTER-HANGUP")
	log.Print("CHILD-LAST-LINE")
	os.Exit(0)
}

// openPty is a pseudo-terminal: the master, and the path of its other end.
func openPty(t *testing.T) (master *os.File, slave string) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminals here: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		_ = m.Close()
		t.Skipf("unlock the pty: %v", err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		_ = m.Close()
		t.Skipf("name the pty: %v", err)
	}
	return m, fmt.Sprintf("/dev/pts/%d", n)
}

// Started from a terminal, the log went through io.MultiWriter(terminal,
// file), which stops at the first writer that fails. Close the terminal and
// every later line failed there and never reached aria.log: the quit that
// SIGHUP starts (aria.fm-i24e.25) logged nothing, exactly when the terminal
// could no longer show it (aria.fm-i24e.33).
func TestTheLogOutlivesTheTerminal(t *testing.T) {
	master, slavePath := openPty(t)
	defer func() { _ = master.Close() }()
	slave, err := os.OpenFile(slavePath, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open the pty's other end: %v", err)
	}
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdinW.Close() }()

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run", "^TestLoggingTerminalChild$")
	cmd.Env = append(os.Environ(), "ARIA_TEST_TTY_LOGDIR="+dir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdinR, slave, slave
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = slave.Close()
	_ = stdinR.Close()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	// The terminal shows the log while it is there. Read until the first
	// line has arrived, so the terminal goes away after it and not before.
	shown := make(chan string, 1)
	go func() {
		var got strings.Builder
		buf := make([]byte, 4096)
		for !strings.Contains(got.String(), "CHILD-BEFORE-HANGUP") {
			n, err := master.Read(buf)
			got.Write(buf[:n])
			if err != nil {
				break
			}
		}
		shown <- got.String()
	}()
	select {
	case got := <-shown:
		if !strings.Contains(got, "CHILD-BEFORE-HANGUP") {
			t.Fatalf("the terminal was not shown the log: %q", got)
		}
	case err := <-exited:
		t.Fatalf("the child ended before logging to its terminal: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatal("the child logged nothing to its terminal in 60s")
	}

	// The terminal goes: with the master closed, a write to the other end
	// fails. Then the child is let on to its later lines.
	_ = master.Close()
	if _, err := stdinW.WriteString("go on\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("the child: %v", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the child did not finish in 60s")
	}

	raw, err := os.ReadFile(filepath.Join(dir, LogName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CHILD-BEFORE-HANGUP", "CHILD-AFTER-HANGUP", "CHILD-LAST-LINE"} {
		if n := strings.Count(string(raw), want); n != 1 {
			t.Errorf("aria.log has %q %d times, want once:\n%s", want, n, raw)
		}
	}
}
