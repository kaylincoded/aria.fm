package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-wl67.23. The eight plays of statsFixture with genres on their
// artists: A is rock and metal, B metal and pop, and C, known by name
// alone, can have none. Of the seven plays that count, A is on 1, 2, 3 and
// 8, B on 1, 2, 7 and 8, and C on 4 and 5.
func genreFixture(t *testing.T) *Store {
	t.Helper()
	s := statsFixture(t)
	at := time.UnixMilli(ny(2026, 3, 11, 0, 0))
	for ref, genres := range map[string][]string{"artist:a": {"rock", "metal"}, "artist:b": {"metal", "pop"}} {
		if err := s.SetArtistGenres(ref, genres, at); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// ranking is a top list as name, plays and time.
func ranking(items []TopItem) [][3]any {
	out := make([][3]any, len(items))
	for i, it := range items {
		out[i] = [3]any{it.Name, it.Count, it.Ms}
	}
	return out
}

func TestTopGenres(t *testing.T) {
	s := genreFixture(t)
	// A play counts once for each genre among its artists: plays 1, 2 and
	// 8 have two metal artists and count for metal once.
	got, err := s.TopGenres(counted, ByCount, 0, 0)
	want := [][3]any{{"metal", 5, int64(610_000)}, {"rock", 4, int64(550_000)}, {"pop", 4, int64(510_000)}}
	if err != nil || !reflect.DeepEqual(ranking(got), want) {
		t.Errorf("every play that counts: %v err=%v, want %v", ranking(got), err, want)
	}
	if len(got) > 0 && (got[0].Ref != "" || got[0].LastMs != ny(2026, 3, 10, 10, 0)) {
		t.Errorf("metal: ref %q, last played %d", got[0].Ref, got[0].LastMs)
	}
	// March leaves out play 7, B's alone: metal and rock tie on plays and
	// time and when they were last played, and stand in name order.
	got, err = s.TopGenres(march, ByCount, 0, 0)
	want = [][3]any{{"metal", 4, int64(550_000)}, {"rock", 4, int64(550_000)}, {"pop", 3, int64(450_000)}}
	if err != nil || !reflect.DeepEqual(ranking(got), want) {
		t.Errorf("March: %v err=%v, want %v", ranking(got), err, want)
	}
	// One artist's plays count for the genres of everyone credited on
	// them: B's four are metal and pop, and three of them rock with A.
	got, err = s.TopGenres(Filter{MinMsPlayed: CountedMs, ArtistRef: "artist:b"}, ByCount, 0, 0)
	want = [][3]any{{"metal", 4, int64(510_000)}, {"pop", 4, int64(510_000)}, {"rock", 3, int64(450_000)}}
	if err != nil || !reflect.DeepEqual(ranking(got), want) {
		t.Errorf("B's plays: %v err=%v, want %v", ranking(got), err, want)
	}
	// One long play of a fourth artist: last by plays, first by time.
	if _, err := s.Record(Play{
		Source: SourceApp, Provider: testProvider, PlayedAtMs: ny(2026, 3, 12, 9, 0), MsPlayed: 1_000_000,
		TrackRef: "track:five", TrackName: "five", Artists: []Artist{{Ref: "artist:d", Name: "D"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetArtistGenres("artist:d", []string{"drone"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	byCount, err1 := s.TopGenres(counted, ByCount, 0, 0)
	byTime, err2 := s.TopGenres(counted, ByTime, 0, 0)
	if err1 != nil || err2 != nil || len(byCount) != 4 || byCount[3].Name != "drone" || byTime[0].Name != "drone" {
		t.Errorf("by plays %v (%v), by time %v (%v)", ranking(byCount), err1, ranking(byTime), err2)
	}
	// A page of it.
	if got, err := s.TopGenres(counted, ByCount, 2, 1); err != nil || len(got) != 2 || got[0].Name != "rock" || got[1].Name != "pop" {
		t.Errorf("two from the second: %v err=%v", ranking(got), err)
	}
	// Nothing recorded of anyone's genres ranks nothing.
	if got, err := statsFixture(t).TopGenres(counted, ByCount, 0, 0); err != nil || len(got) != 0 {
		t.Errorf("no genres recorded: %v err=%v", ranking(got), err)
	}
}

// How much of the history a genre ranking speaks for: C's two plays have
// no genre to count for.
func TestGenreCoverage(t *testing.T) {
	s := genreFixture(t)
	if known, all, err := s.GenreCoverage(counted); err != nil || known != 5 || all != 7 {
		t.Errorf("every play that counts: %d of %d, err=%v; want 5 of 7", known, all, err)
	}
	if known, all, err := s.GenreCoverage(Filter{MinMsPlayed: CountedMs, FromMs: ny(2030, 1, 1, 0, 0)}); err != nil || known != 0 || all != 0 {
		t.Errorf("a time with no plays: %d of %d, err=%v", known, all, err)
	}
	if known, all, err := statsFixture(t).GenreCoverage(counted); err != nil || known != 0 || all != 7 {
		t.Errorf("no genres recorded: %d of %d, err=%v; want 0 of 7", known, all, err)
	}
}

func TestSetArtistGenres(t *testing.T) {
	s := statsFixture(t)
	if got, learned, err := s.ArtistGenres("artist:a"); err != nil || learned || got != nil {
		t.Errorf("never asked about: %v, learned %v, err=%v", got, learned, err)
	}
	// As the provider orders them, in one spelling, each once.
	at := time.UnixMilli(ny(2026, 3, 11, 0, 0))
	if err := s.SetArtistGenres("artist:a", []string{" Post-Hardcore", "metalcore", "", "METALCORE", "emo"}, at); err != nil {
		t.Fatal(err)
	}
	want := []string{"post-hardcore", "metalcore", "emo"}
	if got, learned, err := s.ArtistGenres("artist:a"); err != nil || !learned || !reflect.DeepEqual(got, want) {
		t.Errorf("set: %v, learned %v, err=%v; want %v", got, learned, err, want)
	}
	// A later answer stands in place of the earlier one, a shorter one too.
	if err := s.SetArtistGenres("artist:a", []string{"emo"}, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.ArtistGenres("artist:a"); err != nil || !reflect.DeepEqual(got, []string{"emo"}) {
		t.Errorf("set again: %v err=%v", got, err)
	}
	// None is an answer: the artist was asked about.
	if err := s.SetArtistGenres("artist:b", nil, at); err != nil {
		t.Fatal(err)
	}
	if got, learned, err := s.ArtistGenres("artist:b"); err != nil || !learned || len(got) != 0 {
		t.Errorf("none: %v, learned %v, err=%v", got, learned, err)
	}
	// An artist with no ref cannot be recorded, and is no error.
	if err := s.SetArtistGenres("", []string{"rock"}, at); err != nil {
		t.Errorf("no ref: %v", err)
	}
	if got, learned, err := s.ArtistGenres(""); err != nil || learned || got != nil {
		t.Errorf("no ref, and still recorded: %v, learned %v, err=%v", got, learned, err)
	}
	if got, err := s.TopGenres(counted, ByCount, 0, 0); err != nil || len(got) != 1 || got[0].Name != "emo" {
		t.Errorf("ranked after all that: %v err=%v", ranking(got), err)
	}
}

// Who to ask about next: A is credited on five plays and B on four; C has
// no ref to ask with.
func TestArtistsWithoutGenres(t *testing.T) {
	s := statsFixture(t)
	at := time.UnixMilli(ny(2026, 3, 11, 0, 0))
	list := func(staleBefore time.Time, limit int) []string {
		t.Helper()
		got, err := s.ArtistsWithoutGenres(staleBefore, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := list(at, 0); !reflect.DeepEqual(got, []string{"artist:a", "artist:b"}) {
		t.Errorf("nobody asked about yet: %v", got)
	}
	if got := list(at, 1); !reflect.DeepEqual(got, []string{"artist:a"}) {
		t.Errorf("one of them: %v", got)
	}
	if err := s.SetArtistGenres("artist:a", []string{"rock"}, at); err != nil {
		t.Fatal(err)
	}
	if got := list(at.Add(time.Hour), 0); !reflect.DeepEqual(got, []string{"artist:b"}) {
		t.Errorf("A has genres, however long ago: %v", got)
	}
	// B had none when asked: not again until that answer is old.
	if err := s.SetArtistGenres("artist:b", nil, at); err != nil {
		t.Fatal(err)
	}
	if got := list(at, 0); len(got) != 0 {
		t.Errorf("B was asked at that very time: %v", got)
	}
	if got := list(at.Add(time.Millisecond), 0); !reflect.DeepEqual(got, []string{"artist:b"}) {
		t.Errorf("B's empty answer is older than asked for: %v", got)
	}
	// Asked again two hours on, with none again: it is that answer's age
	// that counts from then on.
	if err := s.SetArtistGenres("artist:b", nil, at.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := list(at.Add(time.Hour), 0); len(got) != 0 {
		t.Errorf("B was asked again since: %v", got)
	}
}

// Deleting plays removes the genres of the artists that leave with them,
// and of nobody else.
func TestDeletedPlaysTakeTheirGenres(t *testing.T) {
	s := genreFixture(t)
	// Play 7 is B's alone, and B has others.
	if n, err := s.DeleteRange(ny(2025, 12, 31, 0, 0), ny(2026, 1, 1, 0, 0)); err != nil || n != 1 {
		t.Fatalf("delete play 7: %d, %v", n, err)
	}
	if got, learned, err := s.ArtistGenres("artist:b"); err != nil || !learned || len(got) != 2 {
		t.Errorf("B is still played: %v, learned %v, err=%v", got, learned, err)
	}
	// Everything from March 8 on: A and B are left with play 1 alone.
	if _, err := s.DeleteRange(ny(2026, 3, 8, 0, 0), ny(2026, 4, 1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TopGenres(counted, ByCount, 0, 0); err != nil || len(got) != 3 || got[0].Count != 1 {
		t.Errorf("play 1 alone: %v err=%v", ranking(got), err)
	}
	// And then that one.
	if _, err := s.DeleteRange(ny(2026, 3, 7, 0, 0), ny(2026, 3, 8, 0, 0)); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"artist:a", "artist:b"} {
		if got, learned, err := s.ArtistGenres(ref); err != nil || learned || got != nil {
			t.Errorf("%s is gone from the history: %v, learned %v, err=%v", ref, got, learned, err)
		}
	}
	// The whole history at once.
	s = genreFixture(t)
	if err := s.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM artist_genres) + (SELECT COUNT(*) FROM artist_genres_learned)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("after deleting everything %d rows of genres are left, err=%v", left, err)
	}
}
