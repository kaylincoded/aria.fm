package history

import (
	"fmt"
	"time"
)

// The feed of the Stats page's Recents tab (aria.fm-wl67.7): the plays
// themselves, newest first, with what each of their days came to.

// RecentsPage is one page of the feed.
type RecentsPage struct {
	Plays []Play `json:"plays"`
	// Next is where the page ended, and More whether anything follows.
	Next Cursor `json:"next"`
	More bool   `json:"more"`
	// Days is what was listened to on each day a play of the page began
	// on, by its date (YYYY-MM-DD) in the time zone asked for. It counts
	// the plays that count, CountedMs or longer, of the whole day: not
	// only those on this page, and not only those a search matched.
	Days map[string]Stat `json:"days"`
}

// Recents returns one page of the plays q selects, newest first, and the
// totals of the days they began on. loc is the listener's time zone; nil
// is UTC.
func (s *Store) Recents(q Query, loc *time.Location) (RecentsPage, error) {
	if loc == nil {
		loc = time.UTC
	}
	var page RecentsPage
	var err error
	if page.Plays, page.Next, page.More, err = s.Find(q); err != nil || len(page.Plays) == 0 {
		return page, err
	}
	// The page runs newest to oldest: its days lie between its ends.
	newest := time.UnixMilli(page.Plays[0].PlayedAtMs).In(loc)
	oldest := time.UnixMilli(page.Plays[len(page.Plays)-1].PlayedAtMs).In(loc)
	from := startOfDay(oldest.Year(), oldest.Month(), oldest.Day(), loc)
	to := startOfDay(newest.Year(), newest.Month(), newest.Day()+1, loc)
	days, err := s.PerDay(Filter{FromMs: from.UnixMilli(), ToMs: to.UnixMilli(), MinMsPlayed: CountedMs}, loc)
	if err != nil {
		return page, err
	}
	on := map[string]bool{}
	for _, p := range page.Plays {
		on[time.UnixMilli(p.PlayedAtMs).In(loc).Format(time.DateOnly)] = true
	}
	page.Days = make(map[string]Stat, len(on))
	for _, d := range days.Days {
		if on[d.Date] {
			page.Days[d.Date] = d.Stat
		}
	}
	return page, nil
}

// Delete removes one play, by its id, and reports whether it was there.
// The row leaves the file too, as with DeleteRange.
func (s *Store) Delete(id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM plays WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("history: delete play: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	return true, s.compact()
}
