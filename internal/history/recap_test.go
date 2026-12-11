package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-wl67.15. The first three tests read statsFixture's table.

// sunday is the counted plays of Sunday 2026-03-08, New York time.
var sunday = Filter{FromMs: ny(2026, 3, 8, 0, 0), ToMs: ny(2026, 3, 9, 0, 0), MinMsPlayed: CountedMs}

func TestFirstsCountWhatWasNewInTheRange(t *testing.T) {
	s := statsFixture(t)
	for _, c := range []struct {
		name string
		f    Filter
		want Firsts
	}{
		// Track one, artist A and album X were first played the evening
		// before; B goes back to December. Two, three, C and "Why" are new.
		{"sunday", sunday, Firsts{Tracks: 2, Artists: 1, Albums: 1}},
		// One, two, three; A and C; X and "Why". Four, B and Z are older.
		{"march", march, Firsts{Tracks: 3, Artists: 2, Albums: 2}},
		// Everything was new at some point.
		{"all time", counted, Firsts{Tracks: 4, Artists: 3, Albums: 3}},
		// Nothing started in April.
		{"april", Filter{FromMs: ny(2026, 4, 1, 0, 0), ToMs: ny(2026, 5, 1, 0, 0), MinMsPlayed: CountedMs}, Firsts{}},
	} {
		got, err := s.Firsts(c.f)
		if err != nil || got != c.want {
			t.Errorf("%s: %+v err=%v, want %+v", c.name, got, err, c.want)
		}
	}
}

func TestAStreamTooShortToCountIsNotAFirstPlay(t *testing.T) {
	s := open(t)
	short := play("five", ny(2026, 3, 5, 9, 0))
	short.MsPlayed = 10_000
	if _, err := s.RecordBatch([]Play{short, play("five", ny(2026, 3, 9, 9, 0))}); err != nil {
		t.Fatal(err)
	}
	week := Filter{FromMs: ny(2026, 3, 9, 0, 0), ToMs: ny(2026, 3, 16, 0, 0)}
	if got, err := s.Firsts(week); err != nil || got.Tracks != 0 {
		t.Errorf("every stream: %+v err=%v, want none new, it was started on the 5th", got, err)
	}
	week.MinMsPlayed = CountedMs
	if got, err := s.Firsts(week); err != nil || got.Tracks != 1 {
		t.Errorf("counted plays: %+v err=%v, want 1 new, the 10 s on the 5th is not a play", got, err)
	}
}

func TestNewTracksAndArtistsAreRankedByThePlaysInTheRange(t *testing.T) {
	s := statsFixture(t)
	check := func(name string, got []TopItem, err error, want [][3]any) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(names(got), want) {
			t.Errorf("%s: %v err=%v, want %v", name, names(got), err, want)
		}
	}
	got, err := s.NewTracks(march, ByCount, 0, 0)
	check("march tracks by plays", got, err, [][3]any{{"one", 3, int64(450_000)}, {"three", 2, int64(800_000)}, {"two", 1, int64(100_000)}})
	if len(got) == 3 && !reflect.DeepEqual(got[0].Artists, []Artist{artistA, artistB}) {
		t.Errorf("credits of track one: %+v", got[0].Artists)
	}
	got, err = s.NewTracks(march, ByTime, 0, 0)
	check("march tracks by time", got, err, [][3]any{{"three", 2, int64(800_000)}, {"one", 3, int64(450_000)}, {"two", 1, int64(100_000)}})
	got, err = s.NewTracks(march, ByCount, 1, 1)
	check("march tracks, second page of one", got, err, [][3]any{{"three", 2, int64(800_000)}})
	// Sunday's range ends before Tuesday's second play of three.
	got, err = s.NewTracks(sunday, ByCount, 0, 0)
	check("sunday tracks", got, err, [][3]any{{"three", 1, int64(400_000)}, {"two", 1, int64(100_000)}})

	got, err = s.NewArtists(march, ByCount, 0, 0)
	check("march artists by plays", got, err, [][3]any{{"A", 4, int64(550_000)}, {"C", 2, int64(800_000)}})
	got, err = s.NewArtists(march, ByTime, 0, 0)
	check("march artists by time", got, err, [][3]any{{"C", 2, int64(800_000)}, {"A", 4, int64(550_000)}})
	got, err = s.NewArtists(sunday, ByCount, 0, 0)
	check("sunday artists", got, err, [][3]any{{"C", 1, int64(400_000)}})
}

// habitsFixture is five streams:
//
//	track  from      ended     shuffle  seconds
//	a      album     finished  off      200
//	b      album     skipped   off        5
//	c      playlist  finished  on       300
//	d      playlist  finished  on       300
//	e      (import: none of it known)   100
func habitsFixture(t *testing.T) *Store {
	t.Helper()
	s := open(t)
	row := func(track, kind string, seconds int64, skipped, shuffle bool, minute int) Play {
		p := play(track, ny(2026, 3, 3, 9, minute))
		p.ContextKind, p.MsPlayed, p.Skipped, p.Shuffle = kind, seconds*1000, Known(skipped), Known(shuffle)
		return p
	}
	e := Play{Source: SourceImport, Provider: testProvider, PlayedAtMs: ny(2026, 3, 3, 10, 0), MsPlayed: 100_000, TrackRef: "track:e", TrackName: "e"}
	if _, err := s.RecordBatch([]Play{
		row("a", "album", 200, false, false, 0),
		row("b", "album", 5, true, false, 10),
		row("c", "playlist", 300, false, true, 20),
		row("d", "playlist", 300, false, true, 30),
		e,
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHabits(t *testing.T) {
	s := habitsFixture(t)
	got, err := s.Habits(Filter{})
	want := Habits{
		Started: 5, Finished: 3, Skipped: 1, Unknown: 1, Shuffled: 2, ShuffleKnown: 4,
		Contexts: []ContextStat{
			{"playlist", Stat{2, 600_000}},
			{"album", Stat{2, 205_000}},
			{"", Stat{1, 100_000}},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("every stream:\n got %+v err=%v\nwant %+v", got, err, want)
	}
	if share, ok := got.FinishedShare(); !ok || share != 0.75 {
		t.Errorf("finished share %v, %v; want 0.75 of the four with a known ending", share, ok)
	}
	// Counting only real plays hides the skip: that is why Habits is asked
	// about every stream.
	got, err = s.Habits(counted)
	if err != nil || got.Started != 4 || got.Skipped != 0 || got.Contexts[1].Stat != (Stat{1, 200_000}) {
		t.Errorf("counted plays: %+v err=%v", got, err)
	}
}

func TestHabitsOfNothing(t *testing.T) {
	got, err := open(t).Habits(Filter{})
	if err != nil || !reflect.DeepEqual(got, Habits{}) {
		t.Errorf("%+v err=%v, want the zero value", got, err)
	}
	if _, ok := got.FinishedShare(); ok {
		t.Error("a finished share of no streams")
	}
}

// Minutes from 09:00, with a ten-minute gap allowed:
//
//	starts  lasts  stops
//	 0      4       4
//	 5      3       8
//	17      2      19     nine minutes after 8: same sitting
//	30      5      35     eleven after 19: a new one
//	31      1      32     a second device, inside the play before it
//	44      1      45     nine after 35 (twelve after 32): same sitting
//	55      1      56     exactly ten after 45: same sitting
func TestSittings(t *testing.T) {
	s := open(t)
	base := ny(2026, 3, 3, 9, 0)
	minute := int64(60_000)
	var plays []Play
	for i, r := range [][2]int64{{0, 4}, {5, 3}, {17, 2}, {30, 5}, {31, 1}, {44, 1}, {55, 1}} {
		p := play(string(rune('a'+i)), base+r[0]*minute)
		p.MsPlayed = r[1] * minute
		plays = append(plays, p)
	}
	if _, err := s.RecordBatch(plays); err != nil {
		t.Fatal(err)
	}
	got, err := s.Sittings(Filter{}, 10*time.Minute)
	want := []Sitting{
		{StartMs: base, EndMs: base + 19*minute, Stat: Stat{3, 9 * minute}},
		{StartMs: base + 30*minute, EndMs: base + 56*minute, Stat: Stat{4, 8 * minute}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got %+v err=%v\nwant %+v", got, err, want)
	}
	// The second spans more of the clock; the first has more music in it.
	if longest, ok := Longest(got); !ok || longest != want[0] {
		t.Errorf("longest %+v, %v; want the first", longest, ok)
	}
	// A filter narrows what is split: from 09:30 on there is one sitting.
	got, err = s.Sittings(Filter{FromMs: base + 30*minute}, 10*time.Minute)
	if err != nil || len(got) != 1 || got[0] != want[1] {
		t.Errorf("from 09:30: %+v err=%v", got, err)
	}
}

func TestLongestOfEqualsIsTheEarliestAndOfNoneIsNone(t *testing.T) {
	a, b := Sitting{StartMs: 1, EndMs: 5, Stat: Stat{1, 4}}, Sitting{StartMs: 9, EndMs: 13, Stat: Stat{2, 4}}
	if got, ok := Longest([]Sitting{a, b}); !ok || got != a {
		t.Errorf("%+v, %v; want the earlier", got, ok)
	}
	if _, ok := Longest(nil); ok {
		t.Error("a longest sitting of none")
	}
}
