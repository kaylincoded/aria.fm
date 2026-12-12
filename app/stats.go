package app

import (
	"errors"

	"aria.fm/internal/history"
)

// ErrNoHistory is returned by the stats calls when no play log is connected:
// the app was started with the history off, or the log could not be opened.
var ErrNoHistory = errors.New("the listening history is not available")

// playLog is the connected play log, or ErrNoHistory. The stats read it
// whether or not recording is switched on: turning recording off keeps what
// is already there.
func (a *App) playLog() (*history.Store, error) {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	if a.history == nil {
		return nil, ErrNoHistory
	}
	return a.history, nil
}

// StatsOverview is the Stats page's Overview for one range (aria.fm-wl67.4).
// It reads the database, so it is called beside the main thread.
func (a *App) StatsOverview(q history.OverviewQuery) (*history.Overview, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	o, err := h.Overview(q)
	if err != nil {
		return nil, err
	}
	return &o, nil
}
