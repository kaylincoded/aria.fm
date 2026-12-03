package tick

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aria.fm/internal/logx"
)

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

func TestATickRunsUntilItsContextEndsAndSaysSo(t *testing.T) {
	var buf lockedBuffer
	restore, _ := logx.Install(&buf, "")
	defer restore()
	ctx, cancel := context.WithCancel(context.Background())
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		Run(ctx, logx.Area("x"), Tick{Name: "probe", Every: time.Millisecond, Immediately: true, Run: func() {
			if runs.Add(1) == 3 {
				cancel()
			}
		}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the tick did not stop when its context ended")
	}
	n := runs.Load()
	time.Sleep(5 * time.Millisecond)
	if runs.Load() != n {
		t.Error("the tick ran after it stopped")
	}
	out := buf.String()
	for _, want := range []string{"tick started  tick=probe every=1ms", "tick stopped  tick=probe"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
}

// A run that outlasts the interval delays the next; two never run at once.
func TestRunsNeverOverlap(t *testing.T) {
	restore, _ := logx.Install(&lockedBuffer{}, "")
	defer restore()
	ctx, cancel := context.WithCancel(context.Background())
	var inside, worst, runs atomic.Int32
	done := make(chan struct{})
	go func() {
		Run(ctx, logx.Area("x"), Tick{Name: "slow", Every: time.Millisecond, Run: func() {
			if n := inside.Add(1); n > worst.Load() {
				worst.Store(n)
			}
			time.Sleep(3 * time.Millisecond)
			inside.Add(-1)
			if runs.Add(1) == 5 {
				cancel()
			}
		}})
		close(done)
	}()
	<-done
	if w := worst.Load(); w != 1 {
		t.Errorf("%d runs at once", w)
	}
}

// Without Immediately the first run waits an interval.
func TestTheFirstRunWaitsUnlessImmediately(t *testing.T) {
	restore, _ := logx.Install(&lockedBuffer{}, "")
	defer restore()
	for _, now := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		ran := make(chan struct{}, 1)
		go Run(ctx, logx.Area("x"), Tick{Name: "once", Every: time.Hour, Immediately: now, Run: func() { ran <- struct{}{} }})
		select {
		case <-ran:
			if !now {
				t.Error("ran before its interval without Immediately")
			}
		case <-time.After(50 * time.Millisecond):
			if now {
				t.Error("Immediately did not run at start")
			}
		}
		cancel()
	}
}
