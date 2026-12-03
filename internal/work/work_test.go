package work

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"aria.fm/internal/logx"
)

// lockedBuffer is read by the test while the work's goroutine writes it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func capture(t *testing.T) *lockedBuffer {
	t.Helper()
	var buf lockedBuffer
	restore, err := logx.Install(&buf, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	return &buf
}

// A panic in one-shot work is reported with its stack, and the process
// goes on: the test itself is still running to check.
func TestGoRecoversAndReportsAPanic(t *testing.T) {
	buf := capture(t)
	var wg sync.WaitGroup
	wg.Add(1)
	Go(logx.Area("ui"), "loadAlbum", func() {
		defer wg.Done()
		panic("assignment to entry in nil map")
	})
	wg.Wait()
	// The report is written after fn's deferred Done, on the same
	// goroutine; wait for it.
	for range 100 {
		if strings.Contains(buf.String(), "goroutine") {
			break
		}
		waitABit()
	}
	out := buf.String()
	for _, want := range []string{"ERROR ui", "panic in loadAlbum, recovered", "assignment to entry in nil map", "\n    goroutine ", "work_test.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestGoRunsWorkThatDoesNotPanicWithNoReport(t *testing.T) {
	buf := capture(t)
	done := make(chan struct{})
	Go(logx.Area("ui"), "fine", func() { close(done) })
	<-done
	waitABit()
	if buf.String() != "" {
		t.Errorf("logged %q for work that did not panic", buf.String())
	}
}
