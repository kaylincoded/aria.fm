package app

import "time"

// clock lets tests drive timing-dependent paths without spending wall time
// (aria.fm-ymmw).
type clock interface {
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// after routes through the injected clock when there is one; a nil clock
// means real time.
func (a *App) after(d time.Duration) <-chan time.Time {
	if a.clk == nil {
		return time.After(d)
	}
	return a.clk.After(d)
}

// reconnectDelay reports how long to wait before reconnect attempt n, and
// whether to keep trying at all. Separate from scheduleReconnect so tests can
// assert the schedule without a *librespot.Session.
func reconnectDelay(attempt int) (time.Duration, bool) {
	if attempt < 0 || attempt >= len(reconnectBackoff) {
		return 0, false
	}
	return reconnectBackoff[attempt], true
}
