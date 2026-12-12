package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-wl67.4. "Now" is noon on Tuesday 2026-03-10 in New York, the day
// of statsFixture's last plays.

var tuesdayNoon = time.Date(2026, 3, 10, 12, 0, 0, 0, newYork)

func TestSpanRangesEndWithTodayOnTheListenersCalendar(t *testing.T) {
	for _, c := range []struct {
		name      string
		span      Span
		cur, prev Range
		hasPrev   bool
	}{
		{"four weeks", SpanFourWeeks,
			Range{ny(2026, 2, 11, 0, 0), ny(2026, 3, 11, 0, 0)}, Range{ny(2026, 1, 14, 0, 0), ny(2026, 2, 11, 0, 0)}, true},
		{"six months", SpanSixMonths,
			Range{ny(2025, 9, 11, 0, 0), ny(2026, 3, 11, 0, 0)}, Range{ny(2025, 3, 11, 0, 0), ny(2025, 9, 11, 0, 0)}, true},
		{"this year", SpanThisYear,
			Range{ny(2026, 1, 1, 0, 0), ny(2026, 3, 11, 0, 0)}, Range{ny(2025, 1, 1, 0, 0), ny(2025, 3, 11, 0, 0)}, true},
		{"all time", SpanAllTime, Range{}, Range{}, false},
	} {
		cur, prev, hasPrev := SpanRange(c.span, tuesdayNoon, newYork)
		if cur != c.cur || prev != c.prev || hasPrev != c.hasPrev {
			t.Errorf("%s: %+v, before %+v (%v); want %+v, before %+v (%v)", c.name, cur, prev, hasPrev, c.cur, c.prev, c.hasPrev)
		}
	}
	// The four weeks hold the night the clocks went forward: 28 days less an hour.
	cur, _, _ := SpanRange(SpanFourWeeks, tuesdayNoon, newYork)
	if got := time.Duration(cur.ToMs-cur.FromMs) * time.Millisecond; got != 28*24*time.Hour-time.Hour {
		t.Errorf("four weeks last %v", got)
	}
	// 03:00 UTC on the 11th is still the 10th in New York, and the 11th in UTC.
	late := time.Date(2026, 3, 11, 3, 0, 0, 0, time.UTC)
	if cur, _, _ := SpanRange(SpanFourWeeks, late, newYork); cur.ToMs != ny(2026, 3, 11, 0, 0) {
		t.Errorf("New York's today ends %v", time.UnixMilli(cur.ToMs).In(newYork))
	}
	if cur, _, _ := SpanRange(SpanFourWeeks, late, nil); cur.ToMs != time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("with no zone, UTC's today ends %v", time.UnixMilli(cur.ToMs).UTC())
	}
}

func TestTheRangeBeforeIsAsLongAndEndsWhereItBegins(t *testing.T) {
	if got, ok := (Range{1000, 1500}).Before(); !ok || got != (Range{500, 1000}) {
		t.Errorf("%+v, %v", got, ok)
	}
	for _, r := range []Range{{}, {0, 5}, {5, 0}, {5, 5}, {9, 5}} {
		if got, ok := r.Before(); ok {
			t.Errorf("%+v has a range before it: %+v", r, got)
		}
	}
	if f := (Range{7, 9}).Filter(); f.FromMs != 7 || f.ToMs != 9 || f.MinMsPlayed != CountedMs {
		t.Errorf("filter %+v", f)
	}
}

// The four weeks to Tuesday hold plays 1 to 6 and 8, of which 6 is too
// short to count; nothing was played in the four weeks before.
func TestOverviewOfFourWeeks(t *testing.T) {
	s := statsFixture(t)
	cur, prev, hasPrev := SpanRange(SpanFourWeeks, tuesdayNoon, newYork)
	q := OverviewQuery{Range: cur, Prev: prev, HasPrev: hasPrev, Loc: newYork, Artists: 2, Tracks: 2, Albums: 1}
	o, err := s.Overview(q)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Totals{Stat: Stat{6, 1_350_000}, Tracks: 3, Artists: 3, Albums: 2}); o.Totals != want {
		t.Errorf("totals %+v, want %+v", o.Totals, want)
	}
	if !o.HasPrevious || o.Previous != (Totals{}) {
		t.Errorf("previous %+v (%v), want a compared range with nothing in it", o.Previous, o.HasPrevious)
	}
	if o.Held != 8 {
		t.Errorf("held %d, want all 8 plays of the log", o.Held)
	}
	top := func(name string, got []TopItem, want [][3]any) {
		t.Helper()
		if !reflect.DeepEqual(names(got), want) {
			t.Errorf("%s: %v, want %v", name, names(got), want)
		}
	}
	top("artists by plays", o.Artists, [][3]any{{"A", 4, int64(550_000)}, {"B", 3, int64(450_000)}})
	top("tracks by plays", o.Tracks, [][3]any{{"one", 3, int64(450_000)}, {"three", 2, int64(800_000)}})
	top("albums by plays", o.Albums, [][3]any{{"X", 4, int64(550_000)}})
	if o.Dates.Hours[23].Count != 2 || o.Dates.Weekdays[time.Saturday].Count != 1 ||
		o.Dates.Weekdays[time.Sunday].Count != 3 || o.Dates.Weekdays[time.Tuesday].Count != 2 {
		t.Errorf("dates: 23h %+v, weekdays %+v", o.Dates.Hours[23], o.Dates.Weekdays)
	}
	var perDay []int
	for _, d := range o.PerDay.Days {
		perDay = append(perDay, d.Count)
	}
	if !reflect.DeepEqual(perDay, []int{1, 3, 0, 2}) {
		t.Errorf("per day %v, want Saturday to Tuesday as 1, 3, 0, 2", perDay)
	}

	q.By = ByTime
	if o, err = s.Overview(q); err != nil {
		t.Fatal(err)
	}
	top("artists by time", o.Artists, [][3]any{{"C", 2, int64(800_000)}, {"A", 4, int64(550_000)}})
	top("tracks by time", o.Tracks, [][3]any{{"three", 2, int64(800_000)}, {"one", 3, int64(450_000)}})
	top("albums by time", o.Albums, [][3]any{{"Why", 2, int64(800_000)}})
}

func TestOverviewComparesWithTheRangeBefore(t *testing.T) {
	s := statsFixture(t)
	// Sunday the 8th, a 23-hour day: plays 2, 3 and 4. The 23 hours before
	// it reach back to 01:00 on Saturday and hold play 1.
	sunday := Range{ny(2026, 3, 8, 0, 0), ny(2026, 3, 9, 0, 0)}
	before, ok := sunday.Before()
	if !ok {
		t.Fatal("Sunday has no range before it")
	}
	o, err := s.Overview(OverviewQuery{Range: sunday, Prev: before, HasPrev: true, Loc: newYork})
	if err != nil || o.Totals.Stat != (Stat{3, 700_000}) || o.Previous.Stat != (Stat{1, 200_000}) {
		t.Fatalf("sunday %+v, before %+v, err=%v", o.Totals, o.Previous, err)
	}
	if change, ok := Change(o.Totals.Ms, o.Previous.Ms); !ok || change != 2.5 {
		t.Errorf("change %v, %v; want 2.5, three and a half times the listening", change, ok)
	}
	// Six months reach back past New Year's Eve and take play 7 in.
	cur, prev, hasPrev := SpanRange(SpanSixMonths, tuesdayNoon, newYork)
	o, err = s.Overview(OverviewQuery{Range: cur, Prev: prev, HasPrev: hasPrev, Loc: newYork})
	if err != nil || o.Totals.Stat != (Stat{7, 1_410_000}) {
		t.Errorf("six months %+v err=%v", o.Totals, err)
	}
	// All time is compared with nothing.
	o, err = s.Overview(OverviewQuery{Loc: newYork})
	if err != nil || o.HasPrevious || o.Totals.Count != 7 {
		t.Errorf("all time %+v (previous %v) err=%v", o.Totals, o.HasPrevious, err)
	}
}

func TestOverviewOfAnEmptyLog(t *testing.T) {
	o, err := open(t).Overview(OverviewQuery{Loc: newYork})
	if err != nil || o.Held != 0 || o.Totals != (Totals{}) || o.Artists != nil || len(o.PerDay.Days) != 0 {
		t.Errorf("%+v err=%v", o, err)
	}
}
