package window

import "testing"

// lib/queueCount.test.ts, case for case, against shell.go's
// formatQueueCount (aria.fm-cb0f.8, aria.fm-bq4w). The badge counts what
// the listener queued by hand. Past 99 the exact number stops being
// information and starts being a wide badge.

// formatQueueCount: renders small counts exactly
func TestQueueCountRendersSmallCountsExactly(t *testing.T) {
	for _, c := range []struct {
		n    int
		want string
	}{{0, "0"}, {1, "1"}, {99, "99"}} {
		if got := formatQueueCount(c.n); got != c.want {
			t.Errorf("formatQueueCount(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

// formatQueueCount: caps at 99+
func TestQueueCountCapsAt99Plus(t *testing.T) {
	for _, n := range []int{100, 1000} {
		if got := formatQueueCount(n); got != "99+" {
			t.Errorf("formatQueueCount(%d) = %q, want 99+", n, got)
		}
	}
}
