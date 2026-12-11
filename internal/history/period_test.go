package history

import (
	"testing"
	"time"
)

// aria.fm-wl67.15.

func wall(loc *time.Location, year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, loc)
}

func TestAWeekRunsFromItsFirstDayOnTheListenersClock(t *testing.T) {
	at := wall(newYork, 2026, 3, 8, 12) // the Sunday the clocks went forward
	for _, c := range []struct {
		first      time.Weekday
		start, end time.Time
	}{
		{time.Monday, wall(newYork, 2026, 3, 2, 0), wall(newYork, 2026, 3, 9, 0)},
		{time.Sunday, wall(newYork, 2026, 3, 8, 0), wall(newYork, 2026, 3, 15, 0)},
		{time.Saturday, wall(newYork, 2026, 3, 7, 0), wall(newYork, 2026, 3, 14, 0)},
	} {
		p := PeriodAt(Week, at, newYork, c.first)
		if !p.Start.Equal(c.start) || !p.End.Equal(c.end) {
			t.Errorf("week from %v: %v to %v, want %v to %v", c.first, p.Start, p.End, c.start, c.end)
		}
		if got := p.End.Sub(p.Start); got != 167*time.Hour {
			t.Errorf("week from %v lasts %v, want 167h: it lost an hour to the clock change", c.first, got)
		}
	}
}

func TestThePeriodIsTheListenersNotUTCs(t *testing.T) {
	// 03:00 UTC on New Year's Day is still 22:00 on December 31 in New York.
	at := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	if p := PeriodAt(Year, at, newYork, time.Monday); p.Start.Year() != 2025 || !p.End.Equal(wall(newYork, 2026, 1, 1, 0)) {
		t.Errorf("New York year: %v to %v, want 2025", p.Start, p.End)
	}
	if p := PeriodAt(Year, at, nil, time.Monday); !p.Start.Equal(wall(time.UTC, 2026, 1, 1, 0)) {
		t.Errorf("no zone means UTC: got %v", p.Start)
	}
	if p := PeriodAt(Month, at, newYork, time.Monday); !p.Start.Equal(wall(newYork, 2025, 12, 1, 0)) {
		t.Errorf("New York month starts %v, want December 2025", p.Start)
	}
}

func TestSteppingMonthsDoesNotSkipTheShortOnes(t *testing.T) {
	jan := PeriodAt(Month, wall(newYork, 2026, 1, 31, 23), newYork, time.Monday)
	feb := jan.Next()
	if !feb.Start.Equal(wall(newYork, 2026, 2, 1, 0)) || !feb.End.Equal(wall(newYork, 2026, 3, 1, 0)) {
		t.Errorf("after January: %v to %v, want February", feb.Start, feb.End)
	}
	if back := feb.Next().Prev(); back != feb {
		t.Errorf("forward and back from February: %v", back)
	}
	dec := PeriodAt(Month, wall(newYork, 2026, 12, 15, 0), newYork, time.Monday)
	if next := dec.Next(); !next.Start.Equal(wall(newYork, 2027, 1, 1, 0)) {
		t.Errorf("after December 2026: %v", next.Start)
	}
	if prev := PeriodAt(Year, wall(newYork, 2026, 6, 1, 0), newYork, time.Monday).Prev(); !prev.Start.Equal(wall(newYork, 2025, 1, 1, 0)) {
		t.Errorf("before 2026: %v", prev.Start)
	}
}

// Every period ends where the next begins, and stepping back undoes
// stepping forward, through both clock changes and, in Santiago, through a
// Sunday whose midnight does not exist (2026-09-06, clocks go 00:00 to 01:00).
func TestPeriodsTileTheCalendar(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	// The week of that Sunday begins at 01:00, the day's first instant.
	if p := PeriodAt(Week, wall(santiago, 2026, 9, 8, 12), santiago, time.Sunday); p.Start.Day() != 6 || p.Start.Hour() != 1 {
		t.Errorf("Santiago week starts %v, want 2026-09-06 01:00", p.Start)
	}
	for _, loc := range []*time.Location{newYork, santiago, time.UTC} {
		for _, kind := range []PeriodKind{Week, Month, Year} {
			for _, first := range []time.Weekday{time.Sunday, time.Monday} {
				p := PeriodAt(kind, wall(loc, 2026, 1, 1, 12), loc, first)
				for i := 0; i < 60; i++ {
					next := p.Next()
					if !next.Start.Equal(p.End) {
						t.Fatalf("%v kind %d: %v ends %v but the next starts %v", loc, kind, p.Start, p.End, next.Start)
					}
					if back := next.Prev(); !back.Start.Equal(p.Start) || !back.End.Equal(p.End) {
						t.Fatalf("%v kind %d: back from %v gives %v, want %v", loc, kind, next.Start, back.Start, p.Start)
					}
					if !p.Holds(p.Start) || p.Holds(p.End) || !p.Holds(p.End.Add(-time.Millisecond)) {
						t.Fatalf("%v kind %d: %v to %v does not hold exactly its own range", loc, kind, p.Start, p.End)
					}
					p = next
				}
			}
		}
	}
}

func TestAPeriodsFilterIsItsCountedPlays(t *testing.T) {
	s := statsFixture(t)
	// The week of Monday 2026-03-02 in New York holds plays 1 to 4; in UTC
	// play 4 (23:59 on Sunday) is already Monday of the next week.
	week := PeriodAt(Week, wall(newYork, 2026, 3, 8, 12), newYork, time.Monday)
	if f := week.Filter(); f.FromMs != ny(2026, 3, 2, 0, 0) || f.ToMs != ny(2026, 3, 9, 0, 0) || f.MinMsPlayed != CountedMs {
		t.Fatalf("filter %+v", f)
	}
	got, err := s.Totals(week.Filter())
	if err != nil || got.Count != 4 || got.Ms != 900_000 {
		t.Errorf("New York week: %+v err=%v, want 4 plays and 900 s", got, err)
	}
	// The week after has play 5 and play 8; play 6 is too short to count.
	got, err = s.Totals(week.Next().Filter())
	if err != nil || got.Count != 2 || got.Ms != 450_000 {
		t.Errorf("the week after: %+v err=%v, want 2 plays and 450 s", got, err)
	}
}

func TestChange(t *testing.T) {
	for _, c := range []struct {
		now, before int64
		want        float64
		ok          bool
	}{
		{118, 100, 0.18, true},
		{50, 100, -0.5, true},
		{100, 100, 0, true},
		{5, 0, 0, false},
	} {
		got, ok := Change(c.now, c.before)
		if ok != c.ok || got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("Change(%d, %d) = %v, %v; want %v, %v", c.now, c.before, got, ok, c.want, c.ok)
		}
	}
}
