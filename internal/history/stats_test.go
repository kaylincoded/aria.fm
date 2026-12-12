package history

import (
	"reflect"
	"testing"
	"time"
	_ "time/tzdata" // the tests name a time zone; the machine may have no zone database
)

// aria.fm-wl67.14. One fixture, every expectation worked out by hand from
// the table in statsFixture.

var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// ny is a wall-clock time in New York as unix milliseconds.
func ny(year int, month time.Month, day, hour, minute int) int64 {
	return time.Date(year, month, day, hour, minute, 0, 0, newYork).UnixMilli()
}

var (
	artistA = Artist{Ref: "artist:a", Name: "A"}
	artistB = Artist{Ref: "artist:b", Name: "B"}
	artistC = Artist{Name: "C"} // an import that only had the name
)

// statsFixture is eight plays around the night the clocks went forward in
// New York (Sunday 2026-03-08, 02:00 became 03:00):
//
//	#  track  artists  album       starts (New York)        seconds
//	1  one    A, B     X           Sat 2026-03-07 23:30     200
//	2  one    A, B     X           Sun 2026-03-08 01:30     200   (before the change)
//	3  two    A        X           Sun 2026-03-08 03:30     100   (after it)
//	4  three  C        "Why"       Sun 2026-03-08 23:59     400   (Monday in UTC)
//	5  three  C        "Why"       Tue 2026-03-10 09:00     400
//	6  two    A        X           Tue 2026-03-10 09:10      20   (too short to count)
//	7  four   B        Z           Wed 2025-12-31 23:00      60   (2026 in UTC)
//	8  one    A, B     X           Tue 2026-03-10 10:00      50
//
// Monday 2026-03-09 has nothing.
func statsFixture(t *testing.T) *Store {
	t.Helper()
	s := open(t)
	row := func(track string, artists []Artist, albumRef, albumName string, at int64, seconds int64) Play {
		return Play{
			Source: SourceImport, Provider: testProvider, PlayedAtMs: at, MsPlayed: seconds * 1000,
			TrackRef: "track:" + track, TrackName: track, Artists: artists,
			AlbumRef: albumRef, AlbumName: albumName,
		}
	}
	ab := []Artist{artistA, artistB}
	n, err := s.RecordBatch([]Play{
		row("one", ab, "album:x", "X", ny(2026, 3, 7, 23, 30), 200),
		row("one", ab, "album:x", "X", ny(2026, 3, 8, 1, 30), 200),
		row("two", []Artist{artistA}, "album:x", "X", ny(2026, 3, 8, 3, 30), 100),
		row("three", []Artist{artistC}, "", "Why", ny(2026, 3, 8, 23, 59), 400),
		row("three", []Artist{artistC}, "", "Why", ny(2026, 3, 10, 9, 0), 400),
		row("two", []Artist{artistA}, "album:x", "X", ny(2026, 3, 10, 9, 10), 20),
		row("four", []Artist{artistB}, "album:z", "Z", ny(2025, 12, 31, 23, 0), 60),
		row("one", ab, "album:x", "X", ny(2026, 3, 10, 10, 0), 50),
	})
	if err != nil || n != 8 {
		t.Fatalf("fixture: %d rows, err=%v", n, err)
	}
	return s
}

var counted = Filter{MinMsPlayed: CountedMs}

// march is the counted plays of March 2026, New York time.
var march = Filter{MinMsPlayed: CountedMs, FromMs: ny(2026, 3, 1, 0, 0), ToMs: ny(2026, 4, 1, 0, 0)}

func TestTotals(t *testing.T) {
	s := statsFixture(t)
	cases := []struct {
		name string
		f    Filter
		want Totals
	}{
		{"everything that counts", counted, Totals{Stat{7, 1_410_000}, 4, 3, 3}},
		{"every row, short ones too", Filter{}, Totals{Stat{8, 1_430_000}, 4, 3, 3}},
		{"March", march, Totals{Stat{6, 1_350_000}, 3, 3, 2}},
		{"one artist, features included", Filter{MinMsPlayed: CountedMs, ArtistRef: "artist:b"}, Totals{Stat{4, 510_000}, 2, 2, 2}},
		{"one album", Filter{MinMsPlayed: CountedMs, AlbumRef: "album:x"}, Totals{Stat{4, 550_000}, 2, 2, 1}},
		{"one track", Filter{MinMsPlayed: CountedMs, TrackRef: "track:three"}, Totals{Stat{2, 800_000}, 1, 1, 1}},
		// The end of a range is exclusive: play 3 starts exactly at ToMs.
		{"from play 2 up to play 3", Filter{FromMs: ny(2026, 3, 8, 1, 30), ToMs: ny(2026, 3, 8, 3, 30)}, Totals{Stat{1, 200_000}, 1, 2, 1}},
		{"nothing", Filter{FromMs: ny(2030, 1, 1, 0, 0)}, Totals{}},
	}
	for _, c := range cases {
		got, err := s.Totals(c.f)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v err=%v, want %+v", c.name, got, err, c.want)
		}
	}
}

// names is a top list as "name count ms" triples, in order.
func names(items []TopItem) [][3]any {
	out := make([][3]any, 0, len(items))
	for _, it := range items {
		out = append(out, [3]any{it.Name, it.Count, it.Ms})
	}
	return out
}

func TestTopLists(t *testing.T) {
	s := statsFixture(t)
	type top func(Filter, Order, int, int) ([]TopItem, error)
	cases := []struct {
		name   string
		fn     top
		f      Filter
		by     Order
		limit  int
		offset int
		want   [][3]any
	}{
		{"tracks by plays", s.TopTracks, counted, ByCount, 0, 0,
			[][3]any{{"one", 3, int64(450_000)}, {"three", 2, int64(800_000)}, {"two", 1, int64(100_000)}, {"four", 1, int64(60_000)}}},
		{"tracks by time", s.TopTracks, counted, ByTime, 0, 0,
			[][3]any{{"three", 2, int64(800_000)}, {"one", 3, int64(450_000)}, {"two", 1, int64(100_000)}, {"four", 1, int64(60_000)}}},
		{"tracks, second page of two", s.TopTracks, counted, ByCount, 2, 2,
			[][3]any{{"two", 1, int64(100_000)}, {"four", 1, int64(60_000)}}},
		// A and B tie on plays; A has the longer time.
		{"artists by plays", s.TopArtists, counted, ByCount, 0, 0,
			[][3]any{{"A", 4, int64(550_000)}, {"B", 4, int64(510_000)}, {"C", 2, int64(800_000)}}},
		{"artists by time", s.TopArtists, counted, ByTime, 0, 0,
			[][3]any{{"C", 2, int64(800_000)}, {"A", 4, int64(550_000)}, {"B", 4, int64(510_000)}}},
		{"albums by plays", s.TopAlbums, counted, ByCount, 0, 0,
			[][3]any{{"X", 4, int64(550_000)}, {"Why", 2, int64(800_000)}, {"Z", 1, int64(60_000)}}},
		{"one artist's tracks", s.TopTracks, Filter{MinMsPlayed: CountedMs, ArtistRef: "artist:b"}, ByCount, 0, 0,
			[][3]any{{"one", 3, int64(450_000)}, {"four", 1, int64(60_000)}}},
		{"one artist's albums", s.TopAlbums, Filter{MinMsPlayed: CountedMs, ArtistRef: "artist:b"}, ByCount, 0, 0,
			[][3]any{{"X", 3, int64(450_000)}, {"Z", 1, int64(60_000)}}},
		{"one album's tracks", s.TopTracks, Filter{MinMsPlayed: CountedMs, AlbumRef: "album:x"}, ByCount, 0, 0,
			[][3]any{{"one", 3, int64(450_000)}, {"two", 1, int64(100_000)}}},
		// Uncounted, track two has its 20 s play as well.
		{"tracks with short plays kept", s.TopTracks, Filter{AlbumRef: "album:x"}, ByCount, 0, 0,
			[][3]any{{"one", 3, int64(450_000)}, {"two", 2, int64(120_000)}}},
		{"nothing", s.TopArtists, Filter{FromMs: ny(2030, 1, 1, 0, 0)}, ByCount, 0, 0, [][3]any{}},
	}
	for _, c := range cases {
		got, err := c.fn(c.f, c.by, c.limit, c.offset)
		if err != nil || !reflect.DeepEqual(names(got), c.want) {
			t.Errorf("%s:\n got %v err=%v\nwant %v", c.name, names(got), err, c.want)
		}
	}
}

func TestTopItemsCarryRefsCreditsAndTheLastPlay(t *testing.T) {
	s := statsFixture(t)
	tracks, _ := s.TopTracks(counted, ByCount, 1, 0)
	want := TopItem{Ref: "track:one", Name: "one", Artists: []Artist{artistA, artistB},
		AlbumRef: "album:x", AlbumName: "X",
		Stat: Stat{3, 450_000}, LastMs: ny(2026, 3, 10, 10, 0)}
	if len(tracks) != 1 || !reflect.DeepEqual(tracks[0], want) {
		t.Errorf("top track\n got %+v\nwant %+v", tracks, want)
	}
	artists, _ := s.TopArtists(counted, ByTime, 1, 0)
	// C came from a source with no ref: grouped by name, and says so.
	if len(artists) != 1 || artists[0].Ref != "" || artists[0].Name != "C" || artists[0].LastMs != ny(2026, 3, 10, 9, 0) {
		t.Errorf("top artist by time = %+v", artists)
	}
	albums, _ := s.TopAlbums(counted, ByCount, 1, 0)
	if len(albums) != 1 || albums[0].Ref != "album:x" {
		t.Errorf("top album = %+v", albums)
	}
}

func TestDateStatsUseTheListenersClock(t *testing.T) {
	s := statsFixture(t)
	got, err := s.DateStats(counted, newYork)
	if err != nil {
		t.Fatal(err)
	}
	var want DateStats
	want.Hours[23] = Stat{3, 660_000} // plays 1, 4, 7
	want.Hours[1] = Stat{1, 200_000}  // play 2
	want.Hours[3] = Stat{1, 100_000}  // play 3
	want.Hours[9] = Stat{1, 400_000}  // play 5
	want.Hours[10] = Stat{1, 50_000}  // play 8
	want.Weekdays[time.Saturday] = Stat{1, 200_000}
	want.Weekdays[time.Sunday] = Stat{3, 700_000}
	want.Weekdays[time.Tuesday] = Stat{2, 450_000}
	want.Weekdays[time.Wednesday] = Stat{1, 60_000}
	want.MonthDays[7-1] = Stat{1, 200_000}
	want.MonthDays[8-1] = Stat{3, 700_000}
	want.MonthDays[10-1] = Stat{2, 450_000}
	want.MonthDays[31-1] = Stat{1, 60_000}
	want.Months[time.March-1] = Stat{6, 1_350_000}
	want.Months[time.December-1] = Stat{1, 60_000}
	want.Years = map[int]Stat{2026: {6, 1_350_000}, 2025: {1, 60_000}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("New York\n got %+v\nwant %+v", got, want)
	}
	if y := got.SortedYears(); !reflect.DeepEqual(y, []int{2025, 2026}) {
		t.Errorf("SortedYears = %v", y)
	}

	// The same plays on a UTC clock land elsewhere: play 4 is Monday, and
	// play 7 is already 2026.
	utc, err := s.DateStats(counted, nil)
	if err != nil {
		t.Fatal(err)
	}
	if utc.Weekdays[time.Monday] != (Stat{1, 400_000}) || utc.Weekdays[time.Sunday] != (Stat{3, 500_000}) {
		t.Errorf("UTC weekdays: monday=%+v sunday=%+v", utc.Weekdays[time.Monday], utc.Weekdays[time.Sunday])
	}
	if !reflect.DeepEqual(utc.Years, map[int]Stat{2026: {7, 1_410_000}}) {
		t.Errorf("UTC years = %+v", utc.Years)
	}
	if utc.Hours[4] != (Stat{2, 260_000}) { // plays 1 and 7, both 23:xx EST
		t.Errorf("UTC hour 4 = %+v", utc.Hours[4])
	}
}

func TestDateStatsOfOneTrack(t *testing.T) {
	s := statsFixture(t)
	got, err := s.DateStats(Filter{MinMsPlayed: CountedMs, TrackRef: "track:one"}, newYork)
	if err != nil {
		t.Fatal(err)
	}
	var hours [24]Stat
	hours[23], hours[1], hours[10] = Stat{1, 200_000}, Stat{1, 200_000}, Stat{1, 50_000}
	if got.Hours != hours {
		t.Errorf("hours = %+v", got.Hours)
	}
}

func TestPerDayCountsQuietDaysAndTheShortDay(t *testing.T) {
	s := statsFixture(t)
	got, err := s.PerDay(march, newYork)
	if err != nil {
		t.Fatal(err)
	}
	want := PerDay{
		Days: []Day{
			{"2026-03-07", Stat{1, 200_000}},
			{"2026-03-08", Stat{3, 700_000}}, // 23 hours long; both sides of the change are this day
			{"2026-03-09", Stat{}},
			{"2026-03-10", Stat{2, 450_000}},
		},
		AverageCount: 1.5,
		AverageMs:    337_500,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("New York\n got %+v\nwant %+v", got, want)
	}

	// On a UTC calendar play 1 is already the 8th and play 4 is the 9th.
	utc, err := s.PerDay(march, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantUTC := []Day{
		{"2026-03-08", Stat{3, 500_000}},
		{"2026-03-09", Stat{1, 400_000}},
		{"2026-03-10", Stat{2, 450_000}},
	}
	if !reflect.DeepEqual(utc.Days, wantUTC) || utc.AverageCount != 2 {
		t.Errorf("UTC\n got %+v\nwant %+v", utc, wantUTC)
	}
}

func TestPerDayOfNothing(t *testing.T) {
	got, err := open(t).PerDay(Filter{}, newYork)
	if err != nil || len(got.Days) != 0 || got.AverageCount != 0 {
		t.Errorf("PerDay on an empty history = %+v err=%v", got, err)
	}
}

// aria.fm-wl67.17. A playlist of tracks one, two and one the listener never
// played: counted, that is plays 1, 2, 3 and 8.
func TestStatsOfAListOfTracks(t *testing.T) {
	s := statsFixture(t)
	list := Filter{MinMsPlayed: CountedMs, TrackRefs: []string{"track:one", "track:two", "track:never"}}
	got, err := s.Totals(list)
	if err != nil || got.Count != 4 || got.Ms != 550_000 || got.Tracks != 2 || got.Artists != 2 || got.Albums != 1 {
		t.Errorf("totals %+v err=%v, want 4 plays, 550 s, 2 tracks, 2 artists, 1 album", got, err)
	}
	top, err := s.TopTracks(list, ByCount, 0, 0)
	if want := [][3]any{{"one", 3, int64(450_000)}, {"two", 1, int64(100_000)}}; err != nil || !reflect.DeepEqual(names(top), want) {
		t.Errorf("top tracks %v err=%v, want %v", names(top), err, want)
	}
	// With a range as well: Tuesday has only play 8 of them.
	list.FromMs, list.ToMs = ny(2026, 3, 10, 0, 0), ny(2026, 3, 11, 0, 0)
	if got, err := s.Totals(list); err != nil || got.Count != 1 || got.Ms != 50_000 {
		t.Errorf("tuesday %+v err=%v, want play 8 alone", got, err)
	}
	plays, _, _, err := s.Find(Query{Filter: Filter{TrackRefs: []string{"track:two"}}})
	if err != nil || !reflect.DeepEqual(seen(plays), [][2]any{play6, play3}) {
		t.Errorf("the history of the list: %v err=%v", seen(plays), err)
	}
	// An empty playlist has been played nothing; no list at all is everything.
	if got, err := s.Totals(Filter{TrackRefs: []string{}}); err != nil || got.Count != 0 {
		t.Errorf("an empty list: %+v err=%v, want nothing", got, err)
	}
	if got, err := s.Totals(Filter{}); err != nil || got.Count != 8 {
		t.Errorf("no list: %+v err=%v, want all eight", got, err)
	}
}

// aria.fm-wl67.4. A top track carries the album and the length of its
// latest play, which a row is drawn from: here the track moved to another
// album between two plays.
func TestATopTrackCarriesItsLatestAlbumAndLength(t *testing.T) {
	s := open(t)
	older, newer := play("moved", ny(2026, 3, 3, 9, 0)), play("moved", ny(2026, 3, 4, 9, 0))
	newer.AlbumRef, newer.AlbumName, newer.DurationMs = "album:deluxe", "Deluxe", 215_000
	if _, err := s.RecordBatch([]Play{newer, older}); err != nil {
		t.Fatal(err)
	}
	for name, list := range map[string]func() ([]TopItem, error){
		"top": func() ([]TopItem, error) { return s.TopTracks(counted, ByCount, 0, 0) },
		"new": func() ([]TopItem, error) { return s.NewTracks(counted, ByCount, 0, 0) },
	} {
		got, err := list()
		if err != nil || len(got) != 1 || got[0].AlbumRef != "album:deluxe" || got[0].AlbumName != "Deluxe" || got[0].DurationMs != 215_000 {
			t.Errorf("%s tracks: %+v err=%v, want the album and length of the later play", name, got, err)
		}
	}
}

// aria.fm-wl67.19. A ranking's pages are the Overview's lists read on: the
// counted plays of the range, in the order asked for, with how long the
// whole ranking is.
func TestTopReadsARankingAPageAtATime(t *testing.T) {
	s := statsFixture(t)
	all := Range{}
	inMarch := Range{FromMs: march.FromMs, ToMs: march.ToMs}
	cases := []struct {
		name  string
		q     TopQuery
		total int
		want  [][3]any
	}{
		{"tracks", TopQuery{Kind: KindTracks, Range: all}, 4,
			[][3]any{{"one", 3, int64(450_000)}, {"three", 2, int64(800_000)}, {"two", 1, int64(100_000)}, {"four", 1, int64(60_000)}}},
		{"tracks by time, the second page of one", TopQuery{Kind: KindTracks, Range: all, By: ByTime, Limit: 1, Offset: 1}, 4,
			[][3]any{{"one", 3, int64(450_000)}}},
		{"artists", TopQuery{Kind: KindArtists, Range: all}, 3,
			[][3]any{{"A", 4, int64(550_000)}, {"B", 4, int64(510_000)}, {"C", 2, int64(800_000)}}},
		{"artists past the end", TopQuery{Kind: KindArtists, Range: all, Offset: 3}, 3, [][3]any{}},
		{"albums by time", TopQuery{Kind: KindAlbums, Range: all, By: ByTime}, 3,
			[][3]any{{"Why", 2, int64(800_000)}, {"X", 4, int64(550_000)}, {"Z", 1, int64(60_000)}}},
		// March has no play of track four, nor of its album Z; track
		// two's 20 s play does not count.
		{"March's tracks", TopQuery{Kind: KindTracks, Range: inMarch}, 3,
			[][3]any{{"one", 3, int64(450_000)}, {"three", 2, int64(800_000)}, {"two", 1, int64(100_000)}}},
		{"March's albums, the first", TopQuery{Kind: KindAlbums, Range: inMarch, Limit: 1}, 2,
			[][3]any{{"X", 4, int64(550_000)}}},
		{"a range with nothing", TopQuery{Kind: KindArtists, Range: Range{FromMs: ny(2030, 1, 1, 0, 0)}}, 0, [][3]any{}},
	}
	for _, c := range cases {
		got, err := s.Top(c.q)
		if err != nil || got.Total != c.total || !reflect.DeepEqual(names(got.Items), c.want) {
			t.Errorf("%s:\n got %v of %d, err=%v\nwant %v of %d", c.name, names(got.Items), got.Total, err, c.want, c.total)
		}
	}
	if got, err := s.Top(TopQuery{Kind: "moods"}); err == nil || len(got.Items) != 0 {
		t.Errorf("a ranking nobody keeps: %+v, %v", got, err)
	}
}
