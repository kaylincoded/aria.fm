package upstream

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is a settable now.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func reset(t *testing.T) *fakeClock {
	t.Helper()
	c := &fakeClock{t: time.Unix(0, 0)}
	mu.Lock()
	inflight, busy, now = 0, 0, c.now
	mu.Unlock()
	t.Cleanup(func() { now = time.Now })
	return c
}

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func ok() rt {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("hello"))}, nil
	}
}

// Busy is a union: two overlapping requests count their overlap once, and
// the gap between requests isn't counted at all.
func TestBusyIsAUnionOfIntervals(t *testing.T) {
	c := reset(t)
	tr := Transport(ok())
	req, _ := http.NewRequest(http.MethodGet, "https://example.org/", nil)

	a, _ := tr.RoundTrip(req) // t=0: A starts
	c.add(10 * time.Millisecond)
	b, _ := tr.RoundTrip(req) // t=10: B starts, overlapping A
	c.add(20 * time.Millisecond)
	_ = a.Body.Close() // t=30: A ends, B still in flight
	c.add(10 * time.Millisecond)
	_, _ = io.ReadAll(b.Body) // t=40: B read to EOF
	if got := Busy(); got != 40*time.Millisecond {
		t.Fatalf("busy = %v, want 40ms (0..40, overlap once)", got)
	}
	_ = b.Body.Close() // EOF already ended it; Close mustn't end it twice
	c.add(50 * time.Millisecond)
	if got := Busy(); got != 40*time.Millisecond {
		t.Fatalf("idle time counted, or B ended twice: busy = %v", got)
	}
	r, _ := tr.RoundTrip(req) // t=90: C starts
	c.add(5 * time.Millisecond)
	if got := Busy(); got != 45*time.Millisecond {
		t.Fatalf("an open interval isn't counted: busy = %v", got)
	}
	_ = r.Body.Close()
}

// A failed request is in flight until it fails.
func TestFailedRequestEnds(t *testing.T) {
	c := reset(t)
	tr := Transport(rt(func(*http.Request) (*http.Response, error) {
		c.add(7 * time.Millisecond)
		return nil, io.ErrUnexpectedEOF
	}))
	req, _ := http.NewRequest(http.MethodGet, "https://example.org/", nil)
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatal("want the error")
	}
	c.add(100 * time.Millisecond)
	if got := Busy(); got != 7*time.Millisecond {
		t.Fatalf("busy = %v, want 7ms", got)
	}
}
