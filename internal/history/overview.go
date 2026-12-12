package history

import (
	"fmt"
	"time"
)

// The Stats page's Overview in one call: the totals of a range beside the
// range before it, the top of each list, and when the listening happened
// (aria.fm-wl67.4).

// Span is one of the Overview's preset ranges.
type Span int

const (
	SpanFourWeeks Span = iota
	SpanSixMonths
	SpanThisYear
	SpanAllTime
)

// Range is the plays that started in [FromMs, ToMs), unix milliseconds. A
// zero ToMs has no end and a zero FromMs no beginning.
type Range struct {
	FromMs, ToMs int64
}

// Filter selects the plays of r that count toward the stats.
func (r Range) Filter() Filter {
	return Filter{FromMs: r.FromMs, ToMs: r.ToMs, MinMsPlayed: CountedMs}
}

// Before is the range of the same length that ends where r begins, which a
// range chosen by hand is compared with. ok is false for a range with no
// beginning or no end.
func (r Range) Before() (before Range, ok bool) {
	if r.FromMs <= 0 || r.ToMs <= r.FromMs {
		return Range{}, false
	}
	return Range{FromMs: r.FromMs - (r.ToMs - r.FromMs), ToMs: r.FromMs}, true
}

// SpanRange is a preset on the listener's calendar as of now, and the range
// it is compared with. Every preset ends with today, whole days:
//
//	four weeks   today and the 27 days before it; before: the 28 days before those
//	six months   back to the day after this date six months ago; before: the six months before that
//	this year    from January 1; before: January 1 to this date last year
//	all time     everything, compared with nothing
func SpanRange(span Span, now time.Time, loc *time.Location) (cur, prev Range, hasPrev bool) {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	at := func(y int, m time.Month, d int) int64 { return startOfDay(y, m, d, loc).UnixMilli() }
	end := at(y, m, d+1)
	switch span {
	case SpanFourWeeks:
		from := at(y, m, d-27)
		return Range{from, end}, Range{at(y, m, d-55), from}, true
	case SpanSixMonths:
		from := at(y, m-6, d+1)
		return Range{from, end}, Range{at(y, m-12, d+1), from}, true
	case SpanThisYear:
		return Range{at(y, 1, 1), end}, Range{at(y-1, 1, 1), at(y-1, m, d+1)}, true
	default:
		return Range{}, Range{}, false
	}
}

// OverviewQuery asks for the Overview of one range.
type OverviewQuery struct {
	Range Range
	// Prev is the range the totals are compared with, when HasPrev.
	Prev    Range
	HasPrev bool
	// By ranks the top lists.
	By Order
	// Loc is the listener's time zone; nil is UTC.
	Loc *time.Location
	// Artists, Tracks and Albums are how many of each list to return;
	// <= 0 means 50.
	Artists, Tracks, Albums int
}

// Overview is what the Stats page's first tab shows.
type Overview struct {
	// Totals is the range's counted plays. Its Tracks, Artists and Albums
	// are also how long the full top lists are.
	Totals Totals `json:"totals"`
	// Previous is the same for the range before, when HasPrevious.
	Previous    Totals `json:"previous"`
	HasPrevious bool   `json:"has_previous"`

	Artists []TopItem `json:"artists"`
	Tracks  []TopItem `json:"tracks"`
	Albums  []TopItem `json:"albums"`

	// Dates is the range's plays by hour, weekday and so on, and PerDay
	// its days from the first with a play to the last.
	Dates  DateStats `json:"dates"`
	PerDay PerDay    `json:"per_day"`

	// Held is every play in the log, of any length and any date: zero
	// means nothing has been recorded or imported yet, which is not the
	// same as a quiet range.
	Held int `json:"held"`
}

// Overview answers q.
func (s *Store) Overview(q OverviewQuery) (Overview, error) {
	f := q.Range.Filter()
	var out Overview
	var err error
	fail := func(what string) (Overview, error) {
		return Overview{}, fmt.Errorf("history: overview %s: %w", what, err)
	}
	if out.Held, err = s.Count(); err != nil {
		return fail("count")
	}
	if out.Totals, err = s.Totals(f); err != nil {
		return fail("totals")
	}
	if q.HasPrev {
		out.HasPrevious = true
		if out.Previous, err = s.Totals(q.Prev.Filter()); err != nil {
			return fail("previous totals")
		}
	}
	if out.Artists, err = s.TopArtists(f, q.By, q.Artists, 0); err != nil {
		return fail("artists")
	}
	if out.Tracks, err = s.TopTracks(f, q.By, q.Tracks, 0); err != nil {
		return fail("tracks")
	}
	if out.Albums, err = s.TopAlbums(f, q.By, q.Albums, 0); err != nil {
		return fail("albums")
	}
	if out.Dates, err = s.DateStats(f, q.Loc); err != nil {
		return fail("dates")
	}
	if out.PerDay, err = s.PerDay(f, q.Loc); err != nil {
		return fail("days")
	}
	return out, nil
}
