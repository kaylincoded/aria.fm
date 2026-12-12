package history

import (
	"fmt"
	"time"
)

// The Stats page's Recap in one call: one week, month or year, what was on
// top of it, what was new in it, and how it went day by day
// (aria.fm-wl67.9).

// Compared is the range p's totals are set against. A period that is over
// is compared with the whole period before it. One that holds now is still
// running, and is compared with as much of the period before as has passed
// of this one: Monday to Wednesday with last Monday to Wednesday, the 1st to
// the 11th with the 1st to the 11th, January 1 to this date with January 1
// to this date last year. A whole week beside half of one would always look
// like a fall.
func (p Period) Compared(now time.Time) (r Range, running bool) {
	prev := p.Prev()
	r = Range{FromMs: prev.Start.UnixMilli(), ToMs: prev.End.UnixMilli()}
	if !p.Holds(now) {
		return r, false
	}
	loc := p.Start.Location()
	_, m, d := now.In(loc).Date()
	py, pm, pd := prev.Start.Date()
	var end time.Time
	switch p.Kind {
	case Year:
		end = startOfDay(py, m, d+1, loc)
	case Month:
		end = startOfDay(py, pm, d+1, loc)
	default:
		back := (int(now.In(loc).Weekday()) - int(p.WeekStart) + 7) % 7
		end = startOfDay(py, pm, pd+back+1, loc)
	}
	// A 31st has no match in a month of 30 days: the whole month then.
	if end.Before(prev.End) {
		r.ToMs = end.UnixMilli()
	}
	return r, true
}

// RecapQuery asks for the Recap of one period.
type RecapQuery struct {
	Period Period
	// Now decides whether the period is still running: see Compared.
	Now time.Time
	// Tracks is how many of the top tracks to return, and New how many of
	// the artists first played in the period; <= 0 means 50.
	Tracks, New int
}

// Recap is what the Stats page's Recap tab shows of one period.
type Recap struct {
	// Totals is the period's counted plays, and Previous the same for the
	// range Compared gives. Running says the period holds now.
	Totals   Totals `json:"totals"`
	Previous Totals `json:"previous"`
	Running  bool   `json:"running"`
	// Firsts counts what was played for the first time in the period.
	Firsts Firsts `json:"firsts"`

	// Artists and Albums are the first of each list by plays, or empty;
	// Tracks is the top of the list. PreviousArtists is the top artist of
	// the compared range, to say whether the period's is the same.
	Artists         []TopItem `json:"artists"`
	Tracks          []TopItem `json:"tracks"`
	Albums          []TopItem `json:"albums"`
	PreviousArtists []TopItem `json:"previous_artists"`
	// New is the artists first played in the period, most played first.
	New []TopItem `json:"new"`

	// Dates is the period's plays by hour, weekday and month, and Days
	// every calendar day of it in order, days with nothing included.
	Dates DateStats `json:"dates"`
	Days  []Day     `json:"days"`

	// Held is every play in the log, of any length and any date, and
	// FirstMs when the oldest of them started: there is no period to step
	// back to before it.
	Held    int   `json:"held"`
	FirstMs int64 `json:"first_ms"`
}

// Recap answers q.
func (s *Store) Recap(q RecapQuery) (Recap, error) {
	p := q.Period
	f := p.Filter()
	loc := p.Start.Location()
	var out Recap
	var err error
	fail := func(what string) (Recap, error) {
		return Recap{}, fmt.Errorf("history: recap %s: %w", what, err)
	}
	if out.Held, err = s.Count(); err != nil {
		return fail("count")
	}
	if out.FirstMs, _, _, err = s.Span(); err != nil {
		return fail("span")
	}
	if out.Totals, err = s.Totals(f); err != nil {
		return fail("totals")
	}
	var before Range
	before, out.Running = p.Compared(q.Now)
	if out.Previous, err = s.Totals(before.Filter()); err != nil {
		return fail("previous totals")
	}
	if out.PreviousArtists, err = s.TopArtists(before.Filter(), ByCount, 1, 0); err != nil {
		return fail("previous artists")
	}
	if out.Firsts, err = s.Firsts(f); err != nil {
		return fail("firsts")
	}
	if out.Artists, err = s.TopArtists(f, ByCount, 1, 0); err != nil {
		return fail("artists")
	}
	if out.Tracks, err = s.TopTracks(f, ByCount, q.Tracks, 0); err != nil {
		return fail("tracks")
	}
	if out.Albums, err = s.TopAlbums(f, ByCount, 1, 0); err != nil {
		return fail("albums")
	}
	if out.New, err = s.NewArtists(f, ByCount, q.New, 0); err != nil {
		return fail("new artists")
	}
	if out.Dates, err = s.DateStats(f, loc); err != nil {
		return fail("dates")
	}
	byDay := map[string]Stat{}
	err = s.each(f, loc, func(at time.Time, ms int64) {
		key := at.Format(time.DateOnly)
		d := byDay[key]
		d.add(ms)
		byDay[key] = d
	})
	if err != nil {
		return fail("days")
	}
	// Step by calendar date from noon: every day has a noon, and a day
	// with a clock change is not 24 hours long.
	y, m, d := p.Start.Date()
	for day := time.Date(y, m, d, 12, 0, 0, 0, loc); day.Before(p.End); day = day.AddDate(0, 0, 1) {
		key := day.Format(time.DateOnly)
		out.Days = append(out.Days, Day{Date: key, Stat: byDay[key]})
	}
	return out, nil
}
