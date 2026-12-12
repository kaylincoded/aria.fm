package history

import (
	"fmt"
	"reflect"
	"testing"
)

// aria.fm-wl67.16. The first tests read statsFixture's table; newest first
// its plays are 8, 6, 5, 4, 3, 2, 1, 7.

// seen is the track and the start of each play, enough to tell them apart.
func seen(plays []Play) [][2]any {
	out := make([][2]any, 0, len(plays))
	for _, p := range plays {
		out = append(out, [2]any{p.TrackName, p.PlayedAtMs})
	}
	return out
}

var (
	play1 = [2]any{"one", ny(2026, 3, 7, 23, 30)}
	play2 = [2]any{"one", ny(2026, 3, 8, 1, 30)}
	play3 = [2]any{"two", ny(2026, 3, 8, 3, 30)}
	play4 = [2]any{"three", ny(2026, 3, 8, 23, 59)}
	play5 = [2]any{"three", ny(2026, 3, 10, 9, 0)}
	play6 = [2]any{"two", ny(2026, 3, 10, 9, 10)}
	play7 = [2]any{"four", ny(2025, 12, 31, 23, 0)}
	play8 = [2]any{"one", ny(2026, 3, 10, 10, 0)}
)

func TestFindPagesTheHistoryNewestFirst(t *testing.T) {
	s := statsFixture(t)
	var at Cursor
	for i, want := range []struct {
		plays [][2]any
		more  bool
	}{
		{[][2]any{play8, play6, play5}, true},
		{[][2]any{play4, play3, play2}, true},
		{[][2]any{play1, play7}, false},
	} {
		got, next, more, err := s.Find(Query{Limit: 3, After: at})
		if err != nil || !reflect.DeepEqual(seen(got), want.plays) || more != want.more {
			t.Fatalf("page %d: %v more=%v err=%v, want %v more=%v", i+1, seen(got), more, err, want.plays, want.more)
		}
		if next != CursorAt(got[len(got)-1]) {
			t.Fatalf("page %d: next is %+v, want the cursor of its last play", i+1, next)
		}
		at = next
	}
	if got, next, more, err := s.Find(Query{Limit: 3, After: at}); err != nil || got != nil || more || next != (Cursor{}) {
		t.Errorf("past the end: %v %+v more=%v err=%v", seen(got), next, more, err)
	}
	// A page exactly as long as what is left says nothing follows.
	if got, _, more, err := s.Find(Query{Limit: 8}); err != nil || len(got) != 8 || more {
		t.Errorf("a page of all eight: %d more=%v err=%v", len(got), more, err)
	}
	if got, _, _, err := s.Find(Query{}); err != nil || len(got) != 8 || len(got[0].Artists) != 2 {
		t.Errorf("no limit means fifty, with credits: %d plays err=%v", len(got), err)
	}
}

func TestFindByText(t *testing.T) {
	s := statsFixture(t)
	bjork := Play{
		Source: SourceApp, Provider: testProvider, PlayedAtMs: ny(2026, 3, 11, 9, 0), MsPlayed: 200_000,
		TrackRef: "track:joga", TrackName: "Jóga", Artists: []Artist{{Ref: "artist:bjork", Name: "Björk"}},
		AlbumRef: "album:h", AlbumName: "Homogenic",
	}
	if _, err := s.Record(bjork); err != nil {
		t.Fatal(err)
	}
	joga := [2]any{"Jóga", bjork.PlayedAtMs}
	for _, c := range []struct {
		name string
		q    Query
		want [][2]any
	}{
		{"a track", Query{Text: "one"}, [][2]any{play8, play2, play1}},
		{"any case", Query{Text: "ONE"}, [][2]any{play8, play2, play1}},
		// "b" is in no track or album here but Björk and artist B.
		{"an artist, features included", Query{Text: "b"}, [][2]any{joga, play8, play2, play1, play7}},
		{"an album", Query{Text: "why"}, [][2]any{play5, play4}},
		{"every word, in any field", Query{Text: "x  one"}, [][2]any{play8, play2, play1}},
		{"every word or nothing", Query{Text: "why one"}, [][2]any{}},
		{"without the accents", Query{Text: "bjork joga"}, [][2]any{joga}},
		{"with them, shouting", Query{Text: "BJÖRK"}, [][2]any{joga}},
		{"a percent sign is a percent sign", Query{Text: "%"}, [][2]any{}},
		{"within a filter", Query{Filter: Filter{ArtistRef: "artist:a"}, Text: "two"}, [][2]any{play6, play3}},
		{"within counted plays", Query{Filter: Filter{ArtistRef: "artist:a", MinMsPlayed: CountedMs}, Text: "two"}, [][2]any{play3}},
		{"paged", Query{Text: "one", Limit: 2}, [][2]any{play8, play2}},
	} {
		got, _, more, err := s.Find(c.q)
		if err != nil || !reflect.DeepEqual(seen(got), c.want) {
			t.Errorf("%s: %v err=%v, want %v", c.name, seen(got), err, c.want)
		}
		if wantMore := c.name == "paged"; more != wantMore {
			t.Errorf("%s: more=%v", c.name, more)
		}
	}
}

// crowd is 1200 plays that share their start in pairs, three of them named
// needle: the newest, one in the middle and the oldest.
func crowd(t *testing.T) *Store {
	t.Helper()
	s := open(t)
	base := ny(2026, 3, 3, 9, 0)
	plays := make([]Play, 0, 1200)
	for i := 0; i < 1200; i++ {
		p := play(fmt.Sprintf("filler %04d", i), base+int64(i/2))
		if i == 0 || i == 599 || i == 1199 {
			p.TrackName = fmt.Sprintf("needle %04d", i)
		}
		plays = append(plays, p)
	}
	if n, err := s.RecordBatch(plays); err != nil || n != 1200 {
		t.Fatalf("crowd: %d err=%v", n, err)
	}
	return s
}

func TestPagingLosesNothingWhenPlaysShareAStart(t *testing.T) {
	s := crowd(t)
	var at Cursor
	var all []string
	for {
		got, next, more, err := s.Find(Query{Limit: 7, After: at})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range got {
			all = append(all, p.TrackRef)
		}
		if !more {
			break
		}
		at = next
	}
	if len(all) != 1200 {
		t.Fatalf("paged through %d plays, want 1200", len(all))
	}
	for i, ref := range all {
		if want := fmt.Sprintf("track:filler %04d", 1199-i); ref != want {
			t.Fatalf("position %d is %s, want %s", i, ref, want)
		}
	}
}

func TestATextSearchReadsPastItsFirstChunk(t *testing.T) {
	s := crowd(t)
	got, next, more, err := s.Find(Query{Text: "needle", Limit: 2})
	if err != nil || len(got) != 2 || !more || got[0].TrackName != "needle 1199" || got[1].TrackName != "needle 0599" {
		t.Fatalf("first page: %v more=%v err=%v", seen(got), more, err)
	}
	got, _, more, err = s.Find(Query{Text: "needle", Limit: 2, After: next})
	if err != nil || len(got) != 1 || more || got[0].TrackName != "needle 0000" {
		t.Fatalf("second page: %v more=%v err=%v", seen(got), more, err)
	}
}
