package webapi

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// aria.fm-j71: doRaw retried 429 and 5xx on a fixed 500ms and ignored
// Spotify's Retry-After. Retrying sooner than the server asked is another
// request the rate limiter counts, which is how a 429 becomes a longer one.

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		header string
		want   time.Duration
		wantOK bool
	}{
		{"absent", "", 0, false},
		{"whitespace only", "   ", 0, false},
		{"seconds", "3", 3 * time.Second, true},
		{"zero seconds", "0", 0, true},
		{"padded seconds", "  7  ", 7 * time.Second, true},
		// A negative delay is the server saying "now", not a malformed
		// header — treating it as unparseable would be a different decision
		// with the same-looking result.
		{"negative seconds", "-5", 0, true},
		{"http-date in the future", "Sun, 13 Sep 2026 12:00:30 GMT", 30 * time.Second, true},
		{"http-date in the past", "Sun, 13 Sep 2026 11:59:30 GMT", 0, true},
		// Unparseable must be ok=false, so the caller falls back to its own
		// backoff. Reading it as zero would turn a bad header into a hot retry.
		{"nonsense", "soon", 0, false},
		{"float seconds", "1.5", 0, false},
		{"empty-ish date", "Sun, 13 Sep", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := parseRetryAfter(c.header, now)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if got != c.want {
				t.Fatalf("delay = %v, want %v", got, c.want)
			}
		})
	}
}

// scriptedRT answers with a scripted sequence and records when each request
// arrived, so the GAP between attempts can be asserted — which is the whole
// behaviour under test.
type scriptedRT struct {
	mu       sync.Mutex
	times    []time.Time
	statuses []int
	header   string
}

func (rt *scriptedRT) RoundTrip(*http.Request) (*http.Response, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.times = append(rt.times, time.Now())
	i := len(rt.times) - 1
	status := 200
	if i < len(rt.statuses) {
		status = rt.statuses[i]
	}
	h := make(http.Header)
	if rt.header != "" && status >= 400 {
		h.Set("Retry-After", rt.header)
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(`{"error":{"status":` + strconv.Itoa(status) + `,"message":"nope"}}`)),
		Header:     h,
	}, nil
}

func (rt *scriptedRT) gap() time.Duration {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if len(rt.times) < 2 {
		return 0
	}
	return rt.times[1].Sub(rt.times[0])
}

func (rt *scriptedRT) attempts() int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return len(rt.times)
}

func clientWith(rt http.RoundTripper) *Client {
	c := New(staticToken("tok"))
	c.http = &http.Client{Transport: rt}
	return c
}

// A Retry-After longer than the fixed backoff must be waited out, not
// undercut.
func TestRetryAfterIsHonouredWhenLongerThanTheFixedBackoff(t *testing.T) {
	rt := &scriptedRT{statuses: []int{429, 200}, header: "1"}
	c := clientWith(rt)

	if _, err := c.doRaw(context.Background(), "GET", "/v1/me", nil, nil); err != nil {
		t.Fatalf("doRaw: %v", err)
	}
	if rt.attempts() != 2 {
		t.Fatalf("attempts = %d, want 2", rt.attempts())
	}
	if gap := rt.gap(); gap < time.Second {
		t.Errorf("waited %v before retrying; the server asked for 1s", gap)
	}
}

// The decision itself, as a table. Driving these through doRaw would mean
// sleeping for each case, and the sub-second row cannot be produced through
// doRaw at all in a deterministic way — Retry-After in seconds cannot express
// less than a second, so only an HTTP-date lands there.
//
// That row is the reason this function exists as a function. An earlier
// version inlined the rules in doRaw, and a mutation that let the header
// shorten the backoff SURVIVED the whole suite: with seconds granularity
// nothing could ever reach the floor, so the branch was unreachable through
// the only door the tests had.
func TestRetryWait(t *testing.T) {
	cases := []struct {
		name       string
		retryAfter time.Duration
		wantDelay  time.Duration
		wantRetry  bool
	}{
		{"no header", 0, retryDelay, true},
		{"server said now", 0, retryDelay, true},
		{"sub-second, only reachable via an http-date", 200 * time.Millisecond, retryDelay, true},
		{"just under the fixed backoff", retryDelay - time.Nanosecond, retryDelay, true},
		{"exactly the fixed backoff", retryDelay, retryDelay, true},
		{"longer than the backoff", 2 * time.Second, 2 * time.Second, true},
		{"exactly the cap", maxRetryAfter, maxRetryAfter, true},
		{"just over the cap", maxRetryAfter + time.Nanosecond, 0, false},
		{"far over the cap", 10 * time.Minute, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			delay, retry := retryWait(c.retryAfter)
			if retry != c.wantRetry {
				t.Fatalf("retry = %v, want %v", retry, c.wantRetry)
			}
			if retry && delay != c.wantDelay {
				t.Fatalf("delay = %v, want %v", delay, c.wantDelay)
			}
		})
	}
}

// Past the cap the call gives up rather than blocking a user's click for as
// long as the server asked. The 429 is returned, not swallowed.
func TestRetryAfterBeyondTheCapDoesNotRetry(t *testing.T) {
	rt := &scriptedRT{statuses: []int{429, 200}, header: "600"}
	c := clientWith(rt)

	start := time.Now()
	status, err := c.doRaw(context.Background(), "GET", "/v1/me", nil, nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("a 429 past the cap returned no error")
	}
	if status != 429 {
		t.Errorf("status = %d, want 429", status)
	}
	if rt.attempts() != 1 {
		t.Errorf("attempts = %d, want 1 — it should not have retried", rt.attempts())
	}
	if elapsed > time.Second {
		t.Errorf("blocked for %v; the point of the cap is not to wait", elapsed)
	}
}

// No header at all: unchanged behaviour, one retry after the fixed backoff.
func TestNoRetryAfterKeepsTheFixedBackoff(t *testing.T) {
	rt := &scriptedRT{statuses: []int{500, 200}}
	c := clientWith(rt)

	if _, err := c.doRaw(context.Background(), "GET", "/v1/me", nil, nil); err != nil {
		t.Fatalf("doRaw: %v", err)
	}
	if rt.attempts() != 2 {
		t.Fatalf("attempts = %d, want 2", rt.attempts())
	}
	if gap := rt.gap(); gap < retryDelay {
		t.Errorf("waited %v, less than the %v fixed backoff", gap, retryDelay)
	}
}

// Retry-After is not a 429-only header: a 503 carries it too, and the same
// rule applies.
func TestRetryAfterIsHonouredOn503(t *testing.T) {
	rt := &scriptedRT{statuses: []int{503, 200}, header: "1"}
	c := clientWith(rt)

	if _, err := c.doRaw(context.Background(), "GET", "/v1/me", nil, nil); err != nil {
		t.Fatalf("doRaw: %v", err)
	}
	if gap := rt.gap(); gap < time.Second {
		t.Errorf("waited %v; the server asked for 1s", gap)
	}
}
