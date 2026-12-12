package history

import (
	"reflect"
	"testing"
)

// aria.fm-wl67.8. What the listener has played of an artist or an album,
// from the eight plays of statsFixture: A is on plays 1, 2, 3, 6 and 8, of
// which 6 is too short to count; B on 1, 2, 7 and 8, of which 7 was last
// year; C, known by name alone, on 4 and 5.
func TestOwnPlaysOfAnArtist(t *testing.T) {
	s := statsFixture(t)
	year := ny(2026, 1, 1, 0, 0)
	got, err := s.Own(OwnQuery{ArtistRef: "artist:a", YearFromMs: year})
	want := Own{Stat: Stat{Count: 4, Ms: 550_000}, FirstMs: ny(2026, 3, 7, 23, 30), Rank: 1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("artist A: %+v err=%v, want %+v", got, err, want)
	}
	// B has four plays, the first of them last year, and three this year:
	// second to A's four, ahead of C's two.
	got, err = s.Own(OwnQuery{ArtistRef: "artist:b", YearFromMs: year})
	want = Own{Stat: Stat{Count: 4, Ms: 510_000}, FirstMs: ny(2025, 12, 31, 23, 0), Rank: 2}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("artist B: %+v err=%v, want %+v", got, err, want)
	}
	// Last year B's one play was the only one: first then, and still
	// second when the year is counted from before it.
	if got, err := s.Own(OwnQuery{ArtistRef: "artist:b", YearFromMs: ny(2025, 1, 1, 0, 0)}); err != nil || got.Rank != 1 {
		t.Errorf("artist B over both years: rank %d err=%v, want a shared first with A's four", got.Rank, err)
	}
	// An artist never played has nothing, and no place.
	if got, err := s.Own(OwnQuery{ArtistRef: "artist:nobody", YearFromMs: year}); err != nil || !reflect.DeepEqual(got, Own{}) {
		t.Errorf("an artist never played: %+v err=%v", got, err)
	}
	if got, err := s.Own(OwnQuery{YearFromMs: year}); err != nil || !reflect.DeepEqual(got, Own{}) {
		t.Errorf("neither an artist nor an album: %+v err=%v", got, err)
	}
}

func TestOwnPlaysOfAnAlbum(t *testing.T) {
	s := statsFixture(t)
	year := ny(2026, 1, 1, 0, 0)
	// X has plays 1, 2, 3 and 8 that count: the most of any album this
	// year, ahead of "Why", which has no ref and two plays.
	got, err := s.Own(OwnQuery{AlbumRef: "album:x", YearFromMs: year})
	want := Own{Stat: Stat{Count: 4, Ms: 550_000}, FirstMs: ny(2026, 3, 7, 23, 30), Rank: 1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("album X: %+v err=%v, want %+v", got, err, want)
	}
	// Z was played once, last year: it has no place in this one.
	got, err = s.Own(OwnQuery{AlbumRef: "album:z", YearFromMs: year})
	want = Own{Stat: Stat{Count: 1, Ms: 60_000}, FirstMs: ny(2025, 12, 31, 23, 0)}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("album Z: %+v err=%v, want %+v", got, err, want)
	}
	// Counted from last year it is third: X has four and Why two.
	if got, err := s.Own(OwnQuery{AlbumRef: "album:z", YearFromMs: ny(2025, 1, 1, 0, 0)}); err != nil || got.Rank != 3 {
		t.Errorf("album Z over both years: rank %d err=%v, want 3", got.Rank, err)
	}
}

// Track two was played twice, once for twenty seconds: one play counts.
func TestTrackPlays(t *testing.T) {
	s := statsFixture(t)
	got, err := s.TrackPlays([]string{"track:one", "track:two", "track:four", "track:never"})
	want := map[string]int{"track:one": 3, "track:two": 1, "track:four": 1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plays %v err=%v, want %v", got, err, want)
	}
	// Only the tracks asked for, and of no tracks nothing.
	if got, err := s.TrackPlays([]string{"track:three"}); err != nil || !reflect.DeepEqual(got, map[string]int{"track:three": 2}) {
		t.Errorf("track three alone: %v err=%v", got, err)
	}
	if got, err := s.TrackPlays(nil); err != nil || len(got) != 0 {
		t.Errorf("no tracks: %v err=%v", got, err)
	}
}
