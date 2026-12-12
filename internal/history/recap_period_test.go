package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-wl67.9. "Now" is tuesdayNoon, 2026-03-10 in New York: the week
// of Monday the 9th is two days old, and the week before it holds the
// night the clocks went forward.

func recapOf(t *testing.T, s *Store, kind PeriodKind, at time.Time) Recap {
	t.Helper()
	r, err := s.Recap(RecapQuery{Period: PeriodAt(kind, at, newYork, time.Monday), Now: tuesdayNoon, Tracks: 1, New: 6})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func dayCounts(days []Day) []int {
	out := make([]int, 0, len(days))
	for _, d := range days {
		out = append(out, d.Count)
	}
	return out
}

func TestAPeriodIsComparedWithAsMuchOfTheOneBefore(t *testing.T) {
	at := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, newYork) }
	for _, c := range []struct {
		name      string
		kind      PeriodKind
		weekStart time.Weekday
		of, now   time.Time
		want      Range
		running   bool
	}{
		{"a week two days old", Week, time.Monday, at(3, 10), at(3, 10), Range{ny(2026, 3, 2, 0, 0), ny(2026, 3, 4, 0, 0)}, true},
		{"the same week on its last day", Week, time.Monday, at(3, 10), at(3, 15), Range{ny(2026, 3, 2, 0, 0), ny(2026, 3, 9, 0, 0)}, true},
		{"a week that begins on Sunday", Week, time.Sunday, at(3, 10), at(3, 10), Range{ny(2026, 3, 1, 0, 0), ny(2026, 3, 4, 0, 0)}, true},
		{"a week that is over", Week, time.Monday, at(3, 3), at(3, 10), Range{ny(2026, 2, 23, 0, 0), ny(2026, 3, 2, 0, 0)}, false},
		{"a month ten days old", Month, time.Monday, at(3, 10), at(3, 10), Range{ny(2026, 2, 1, 0, 0), ny(2026, 2, 11, 0, 0)}, true},
		{"the 31st, after a month of 28 days", Month, time.Monday, at(3, 31), at(3, 31), Range{ny(2026, 2, 1, 0, 0), ny(2026, 3, 1, 0, 0)}, true},
		{"a month that is over", Month, time.Monday, at(1, 15), at(3, 10), Range{ny(2025, 12, 1, 0, 0), ny(2026, 1, 1, 0, 0)}, false},
		{"a year to this date", Year, time.Monday, at(3, 10), at(3, 10), Range{ny(2025, 1, 1, 0, 0), ny(2025, 3, 11, 0, 0)}, true},
		{"a year on its last day", Year, time.Monday, at(3, 10), at(12, 31), Range{ny(2025, 1, 1, 0, 0), ny(2026, 1, 1, 0, 0)}, true},
		// To the same date, not the same number of days: 2024 had a February 29.
		{"a year after a leap year", Year, time.Monday, time.Date(2025, 3, 10, 12, 0, 0, 0, newYork), time.Date(2025, 3, 10, 12, 0, 0, 0, newYork),
			Range{ny(2024, 1, 1, 0, 0), ny(2024, 3, 11, 0, 0)}, true},
	} {
		got, running := PeriodAt(c.kind, c.of, newYork, c.weekStart).Compared(c.now)
		if got != c.want || running != c.running {
			t.Errorf("%s: %v to %v (running %v), want %v to %v (running %v)", c.name,
				time.UnixMilli(got.FromMs).In(newYork), time.UnixMilli(got.ToMs).In(newYork), running,
				time.UnixMilli(c.want.FromMs).In(newYork), time.UnixMilli(c.want.ToMs).In(newYork), c.running)
		}
	}
}

// The week of Monday the 2nd is over: plays 1 to 4, on its Saturday and
// its 23-hour Sunday.
func TestRecapOfAWeekThatIsOver(t *testing.T) {
	r := recapOf(t, statsFixture(t), Week, time.Date(2026, 3, 4, 12, 0, 0, 0, newYork))
	if want := (Totals{Stat: Stat{4, 900_000}, Tracks: 3, Artists: 3, Albums: 2}); r.Totals != want {
		t.Errorf("totals %+v, want %+v", r.Totals, want)
	}
	if r.Running || r.Previous != (Totals{}) || len(r.PreviousArtists) != 0 {
		t.Errorf("running %v, previous %+v %v; want a finished week after a week of nothing", r.Running, r.Previous, r.PreviousArtists)
	}
	// B was first played on New Year's Eve: the week's new artists are A
	// and C, A the more played.
	if want := (Firsts{Tracks: 3, Artists: 2, Albums: 2}); r.Firsts != want {
		t.Errorf("firsts %+v, want %+v", r.Firsts, want)
	}
	if got, want := names(r.New), [][3]any{{"A", 3, int64(500_000)}, {"C", 1, int64(400_000)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("new artists %v, want %v", got, want)
	}
	for what, got := range map[string][]TopItem{"artist": r.Artists, "track": r.Tracks, "album": r.Albums} {
		want := map[string][3]any{
			"artist": {"A", 3, int64(500_000)}, "track": {"one", 2, int64(400_000)}, "album": {"X", 3, int64(500_000)},
		}[what]
		if !reflect.DeepEqual(names(got), [][3]any{want}) {
			t.Errorf("top %s %v, want %v", what, names(got), want)
		}
	}
	if got := dayCounts(r.Days); !reflect.DeepEqual(got, []int{0, 0, 0, 0, 0, 1, 3}) ||
		r.Days[0].Date != "2026-03-02" || r.Days[6].Date != "2026-03-08" {
		t.Errorf("days %v from %s to %s, want Monday the 2nd to Sunday the 8th as 0 0 0 0 0 1 3", got, r.Days[0].Date, r.Days[6].Date)
	}
	if r.Dates.Weekdays[time.Sunday].Count != 3 || r.Dates.Hours[23].Count != 2 {
		t.Errorf("dates %+v", r.Dates.Weekdays)
	}
	if r.Held != 8 || r.FirstMs != ny(2025, 12, 31, 23, 0) {
		t.Errorf("held %d, first %v", r.Held, time.UnixMilli(r.FirstMs).In(newYork))
	}
}

// The week of Monday the 9th is two days old: plays 5 and 8 count, 6 is
// too short. The Monday and Tuesday of the week before had nothing, though
// its weekend had four plays.
func TestRecapOfTheWeekThatIsRunning(t *testing.T) {
	r := recapOf(t, statsFixture(t), Week, tuesdayNoon)
	if want := (Totals{Stat: Stat{2, 450_000}, Tracks: 2, Artists: 3, Albums: 2}); r.Totals != want {
		t.Errorf("totals %+v, want %+v", r.Totals, want)
	}
	if !r.Running || r.Previous != (Totals{}) {
		t.Errorf("running %v, previous %+v; want two days set against two days of nothing", r.Running, r.Previous)
	}
	if r.Firsts != (Firsts{}) || len(r.New) != 0 {
		t.Errorf("firsts %+v, new %v; want nothing new", r.Firsts, r.New)
	}
	if got := dayCounts(r.Days); !reflect.DeepEqual(got, []int{0, 2, 0, 0, 0, 0, 0}) {
		t.Errorf("days %v, want the Tuesday's two", got)
	}
}

func TestRecapOfAMonthAndAYear(t *testing.T) {
	s := statsFixture(t)
	// January had nothing; December, before it, play 7 by B.
	jan := recapOf(t, s, Month, time.Date(2026, 1, 15, 12, 0, 0, 0, newYork))
	if jan.Totals != (Totals{}) || jan.Running || jan.Previous.Stat != (Stat{1, 60_000}) || len(jan.Days) != 31 ||
		!reflect.DeepEqual(names(jan.PreviousArtists), [][3]any{{"B", 1, int64(60_000)}}) {
		t.Errorf("january %+v, previous %+v %v, %d days", jan.Totals, jan.Previous, names(jan.PreviousArtists), len(jan.Days))
	}
	// 2026 to March 10 is set against 2025 to March 10, which had nothing:
	// play 7 came on New Year's Eve.
	year := recapOf(t, s, Year, tuesdayNoon)
	if year.Totals.Stat != (Stat{6, 1_350_000}) || !year.Running || year.Previous != (Totals{}) ||
		len(year.Days) != 365 || year.Dates.Months[time.March-1].Count != 6 {
		t.Errorf("2026: %+v, previous %+v, %d days, months %+v", year.Totals, year.Previous, len(year.Days), year.Dates.Months)
	}
	// The tops are by plays, as the Overview first shows them: in March A
	// has four plays and C two longer ones, track one three and track
	// three two longer ones, album X four and "Why" two.
	march := recapOf(t, s, Month, tuesdayNoon)
	for what, got := range map[string][]TopItem{"artist": march.Artists, "track": march.Tracks, "album": march.Albums} {
		want := map[string][3]any{
			"artist": {"A", 4, int64(550_000)}, "track": {"one", 3, int64(450_000)}, "album": {"X", 4, int64(550_000)},
		}[what]
		if !reflect.DeepEqual(names(got), [][3]any{want}) {
			t.Errorf("March's top %s %v, want %v", what, names(got), want)
		}
	}
	// 2025 is over, and had nothing before it.
	last := recapOf(t, s, Year, time.Date(2025, 6, 1, 12, 0, 0, 0, newYork))
	if last.Totals.Stat != (Stat{1, 60_000}) || last.Running || last.Firsts != (Firsts{Tracks: 1, Artists: 1, Albums: 1}) {
		t.Errorf("2025: %+v running %v firsts %+v", last.Totals, last.Running, last.Firsts)
	}
}

func TestRecapOfAnEmptyLog(t *testing.T) {
	r := recapOf(t, open(t), Week, tuesdayNoon)
	if r.Held != 0 || r.FirstMs != 0 || r.Totals != (Totals{}) || r.Artists != nil || len(r.Days) != 7 {
		t.Errorf("%+v", r)
	}
}
