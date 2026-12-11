package history

import "time"

// PeriodKind is the length of a Period.
type PeriodKind int

const (
	Week PeriodKind = iota
	Month
	Year
)

// Period is one calendar week, month or year on the listener's clock: the
// unit the summaries are made of (aria.fm-wl67.15).
type Period struct {
	Kind PeriodKind
	// Start is the first instant of the period's first day and End the
	// first instant of the day after its last, both in the listener's time
	// zone. A week or a month that holds a clock change is an hour shorter
	// or longer than the others.
	Start, End time.Time
	// WeekStart is the day weeks begin on. It only matters to a Week.
	WeekStart time.Weekday
}

// PeriodAt is the period of the given kind that holds t on loc's clock.
func PeriodAt(kind PeriodKind, t time.Time, loc *time.Location, weekStart time.Weekday) Period {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := t.In(loc).Date()
	day := func(y int, m time.Month, d int) time.Time { return startOfDay(y, m, d, loc) }
	p := Period{Kind: kind, WeekStart: weekStart}
	switch kind {
	case Month:
		p.Start, p.End = day(y, m, 1), day(y, m+1, 1)
	case Year:
		p.Start, p.End = day(y, 1, 1), day(y+1, 1, 1)
	default:
		back := (int(t.In(loc).Weekday()) - int(weekStart) + 7) % 7
		p.Start, p.End = day(y, m, d-back), day(y, m, d-back+7)
	}
	return p
}

// startOfDay is the first instant of a calendar day in loc. That is not
// always midnight: where the clocks go forward at 00:00 the day begins at
// 01:00, and time.Date, asked for the midnight that does not exist, may
// answer with 23:00 of the day before.
func startOfDay(y int, m time.Month, d int, loc *time.Location) time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	noon := time.Date(y, m, d, 12, 0, 0, 0, loc)
	if t.Day() != noon.Day() {
		_, before := t.Zone()
		_, after := noon.Zone()
		t = t.Add(time.Duration(after-before) * time.Second)
	}
	return t
}

// Prev is the period before p.
func (p Period) Prev() Period {
	// Noon of the day before: every day has a noon, not every day has a
	// midnight.
	y, m, d := p.Start.Date()
	return PeriodAt(p.Kind, time.Date(y, m, d-1, 12, 0, 0, 0, p.Start.Location()), p.Start.Location(), p.WeekStart)
}

// Next is the period after p.
func (p Period) Next() Period {
	y, m, d := p.End.Date()
	return PeriodAt(p.Kind, time.Date(y, m, d, 12, 0, 0, 0, p.End.Location()), p.End.Location(), p.WeekStart)
}

// Holds reports whether t falls in p.
func (p Period) Holds(t time.Time) bool {
	return !t.Before(p.Start) && t.Before(p.End)
}

// Filter selects the plays of p that count toward the stats.
func (p Period) Filter() Filter {
	return Filter{FromMs: p.Start.UnixMilli(), ToMs: p.End.UnixMilli(), MinMsPlayed: CountedMs}
}

// Change is how much now differs from before, as a fraction of before: 0.18
// is 18% more. ok is false when there is nothing to compare with.
func Change(now, before int64) (fraction float64, ok bool) {
	if before <= 0 {
		return 0, false
	}
	return float64(now-before) / float64(before), true
}
