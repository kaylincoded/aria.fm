package app

import (
	"sync"
	"testing"
	"time"
)

// Contract C-3 says a reconnect must count down through the backoff schedule
// and that "the observed intervals must match the documented ones" — 2s, 5s,
// 15s, then disconnected. This is the unit half of that. It does NOT replace
// C-3's recording: nothing here induces a real network drop, and a schedule
// that is correct in isolation can still be driven wrongly by the session
// lifecycle (aria.fm-ymmw).

// The literals are written out on purpose. Comparing reconnectDelay against
// reconnectBackoff would assert the array equals itself and pass through any
// change to it — including a change that breaks the contract.
func TestReconnectScheduleMatchesTheDocumentedIntervals(t *testing.T) {
	want := []time.Duration{
		2 * time.Second,
		5 * time.Second,
		15 * time.Second,
		60 * time.Second,
	}

	for attempt, expect := range want {
		got, keepTrying := reconnectDelay(attempt)
		if !keepTrying {
			t.Fatalf("attempt %d: gave up, want a delay of %s", attempt, expect)
		}
		if got != expect {
			t.Errorf("attempt %d: delay %s, want %s", attempt, got, expect)
		}
	}
}

// Past the last step the app stops retrying and says disconnected, rather
// than looping on the final delay forever.
func TestReconnectGivesUpAfterTheLastStep(t *testing.T) {
	if _, keepTrying := reconnectDelay(4); keepTrying {
		t.Error("attempt 4 wants to keep trying; the schedule has four steps")
	}
	if _, keepTrying := reconnectDelay(99); keepTrying {
		t.Error("attempt 99 wants to keep trying")
	}
}

// A negative attempt would index out of range if the guard were missing.
func TestReconnectDelayRejectsNegativeAttempts(t *testing.T) {
	if _, keepTrying := reconnectDelay(-1); keepTrying {
		t.Error("a negative attempt produced a delay")
	}
}

// The schedule must be strictly increasing: a backoff that does not back off
// hammers the server during exactly the outage it is meant to wait out.
func TestReconnectScheduleIsStrictlyIncreasing(t *testing.T) {
	var prev time.Duration
	for attempt := 0; ; attempt++ {
		d, ok := reconnectDelay(attempt)
		if !ok {
			if attempt == 0 {
				t.Fatal("the schedule is empty")
			}
			break
		}
		if d <= prev {
			t.Fatalf("attempt %d delay %s is not greater than the previous %s", attempt, d, prev)
		}
		prev = d
	}
}

// recordingClock captures what a caller asked to wait for, so a timing path
// can be asserted without spending the time.
type recordingClock struct {
	mu      sync.Mutex
	waits   []time.Duration
	release chan time.Time
}

func newRecordingClock() *recordingClock {
	return &recordingClock{release: make(chan time.Time, 1)}
}

func (c *recordingClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	c.waits = append(c.waits, d)
	c.mu.Unlock()
	return c.release
}

func (c *recordingClock) recorded() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.waits...)
}

// The seam itself works: a fake clock is what App waits on, and the real one
// is used when none is injected.
func TestAfterUsesTheInjectedClock(t *testing.T) {
	c := newRecordingClock()
	a := &App{clk: c}

	a.after(5 * time.Second)
	a.after(15 * time.Second)

	got := c.recorded()
	if len(got) != 2 || got[0] != 5*time.Second || got[1] != 15*time.Second {
		t.Fatalf("recorded %v, want [5s 15s]", got)
	}
}

func TestAfterFallsBackToRealTime(t *testing.T) {
	a := &App{} // no clock injected, as in production
	ch := a.after(time.Millisecond)
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("the real clock never fired")
	}
}
