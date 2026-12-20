package app

import (
	"errors"
	"time"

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

// StatsTop is one page of a whole ranking of a range, which the Overview
// shows the head of (aria.fm-wl67.19).
func (a *App) StatsTop(q history.TopQuery) (*history.TopPage, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	page, err := h.Top(q)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

// StatsRecap is the Stats page's Recap of one week, month or year
// (aria.fm-wl67.9).
func (a *App) StatsRecap(q history.RecapQuery) (*history.Recap, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	r, err := h.Recap(q)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// StatsRecents is one page of the Stats page's Recents tab: the plays q
// selects, newest first, and what each of their days came to on the clock
// of loc (aria.fm-wl67.7).
func (a *App) StatsRecents(q history.Query, loc *time.Location) (*history.RecentsPage, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	page, err := h.Recents(q, loc)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

// StatsOwn is what the listener has played of one artist or one album,
// which its page shows beside what the provider says (aria.fm-wl67.8).
func (a *App) StatsOwn(q history.OwnQuery) (*history.Own, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	own, err := h.Own(q)
	if err != nil {
		return nil, err
	}
	return &own, nil
}

// StatsArtist is one artist's page in Stats (aria.fm-zb1b): what the
// listener's plays of it came to in a range, its tracks and albums, and
// its last twelve months. It reads the database, so it is called beside
// the main thread.
func (a *App) StatsArtist(q history.ArtistQuery) (*history.ArtistPage, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	p, err := h.Artist(q)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// StatsTrackPlays is how many times each of the tracks named has been
// played: the count a page shows on the rows it lists (aria.fm-wl67.8).
func (a *App) StatsTrackPlays(refs []string) (map[string]int, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	return h.TrackPlays(refs)
}

// ErrNoSuchPlay is returned when the play to remove is not in the history:
// it was removed already.
var ErrNoSuchPlay = errors.New("that play is no longer in the history")

// RemoveFromHistory removes one play from aria.fm's copy of the history,
// by the id its row carries. The provider's own record is not touched.
func (a *App) RemoveFromHistory(playID int64) error {
	h, err := a.playLog()
	if err != nil {
		return err
	}
	ok, err := h.Delete(playID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoSuchPlay
	}
	return nil
}

// StatsFirstPlay is when the oldest play in the log started, unix
// milliseconds, and zero for an empty log: no date before it has anything
// to show (aria.fm-wl67.18).
func (a *App) StatsFirstPlay() (int64, error) {
	h, err := a.playLog()
	if err != nil {
		return 0, err
	}
	first, _, ok, err := h.Span()
	if err != nil || !ok {
		return 0, err
	}
	return first, nil
}
