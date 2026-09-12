package app

import "time"

// clock is the seam that lets a timing-dependent path be driven without
// spending its wall time. Walking the reconnect schedule for real costs 82
// seconds, which is not a unit test (aria.fm-ymmw).
type clock interface {
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// after routes through the injected clock when there is one. Nil-safe, like
// every other dependency on App, so existing construction is unchanged.
func (a *App) after(d time.Duration) <-chan time.Time {
	if a.clk == nil {
		return time.After(d)
	}
	return a.clk.After(d)
}

// reconnectDelay reports how long to wait before reconnect attempt n, and
// whether to keep trying at all.
//
// Split out of scheduleReconnect so the schedule is assertable: that function
// returns early on a nil *librespot.Session, a concrete type a test cannot
// construct, so the whole policy was unreachable. Narrowing librespot is a
// separate job; this makes the decision testable now.
func reconnectDelay(attempt int) (time.Duration, bool) {
	if attempt < 0 || attempt >= len(reconnectBackoff) {
		return 0, false
	}
	return reconnectBackoff[attempt], true
}
