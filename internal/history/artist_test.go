package history

import (
	"reflect"
	"testing"
	"time"
)

// aria.fm-zb1b: one artist's page in Stats.

func TestAnArtistsPage(t *testing.T) {
	s := statsFixture(t)
	inMarch := Range{FromMs: march.FromMs, ToMs: march.ToMs}
	now := time.UnixMilli(ny(2026, 3, 15, 12, 0))
	got, err := s.Artist(ArtistQuery{ArtistRef: "artist:b", Range: inMarch, Now: now, Loc: newYork})
	if err != nil {
		t.Fatal(err)
	}
	// March has three of B's four plays, all of them "one" on X, which A
	// is credited on too.
	if got.Name != "B" || got.Totals != (Totals{Stat{3, 450_000}, 1, 2, 1}) {
		t.Errorf("B in March: %q, %+v; want B with 3 plays of one track on one album", got.Name, got.Totals)
	}
	if want := [][3]any{{"one", 3, int64(450_000)}}; !reflect.DeepEqual(names(got.Tracks), want) {
		t.Errorf("B's tracks in March: %v, want %v", names(got.Tracks), want)
	}
	if want := [][3]any{{"X", 3, int64(450_000)}}; !reflect.DeepEqual(names(got.Albums), want) {
		t.Errorf("B's albums in March: %v, want %v", names(got.Albums), want)
	}
	// Whatever the range: the first play on New Year's Eve, and second
	// this year behind A's four.
	if want := (Own{Stat: Stat{4, 510_000}, FirstMs: ny(2025, 12, 31, 23, 0), Rank: 2}); got.Own != want {
		t.Errorf("B's own plays: %+v, want %+v", got.Own, want)
	}
	// April 2025 to March 2026: December has the play March's range leaves
	// out, and March the three.
	var months [GenreMonths]Stat
	months[8], months[11] = Stat{1, 60_000}, Stat{3, 450_000}
	if got.Months != months {
		t.Errorf("B month by month: %+v, want %+v", got.Months, months)
	}
	// By another calendar the play late on New Year's Eve is January's.
	utc, err := s.Artist(ArtistQuery{ArtistRef: "artist:b", Range: inMarch, Now: now})
	months[8], months[9] = Stat{}, Stat{1, 60_000}
	if err != nil || utc.Months != months {
		t.Errorf("B month by month in UTC: %+v err=%v, want %+v", utc.Months, err, months)
	}

	// Of all time, by time: both albums, the most listened first, and as
	// many as asked for.
	all, err := s.Artist(ArtistQuery{ArtistRef: "artist:b", By: ByTime, Albums: 1, Now: now, Loc: newYork})
	if err != nil || all.Totals.Stat != (Stat{4, 510_000}) || len(all.Albums) != 1 || all.Albums[0].Name != "X" {
		t.Errorf("B of all time: %+v err=%v", all, err)
	}
	if want := [][3]any{{"one", 3, int64(450_000)}, {"four", 1, int64(60_000)}}; !reflect.DeepEqual(names(all.Tracks), want) {
		t.Errorf("B's tracks of all time: %v, want %v", names(all.Tracks), want)
	}
	// A counts what the totals count: the twenty seconds of its sixth play
	// are in neither, and it is first this year.
	a, err := s.Artist(ArtistQuery{ArtistRef: "artist:a", Range: inMarch, Now: now, Loc: newYork})
	if err != nil || a.Totals.Stat != (Stat{4, 550_000}) || a.Months[11] != (Stat{4, 550_000}) || a.Own.Rank != 1 {
		t.Errorf("A in March: totals %+v, the month %+v, rank %d, err=%v; want 4 plays of 550 s, first", a.Totals.Stat, a.Months[11], a.Own.Rank, err)
	}

	// A period with none of its plays still has its name, and the rest
	// is the whole of what it has.
	quiet, err := s.Artist(ArtistQuery{ArtistRef: "artist:b", Range: Range{FromMs: ny(2030, 1, 1, 0, 0)}, Now: now, Loc: newYork})
	if err != nil || quiet.Name != "B" || quiet.Totals != (Totals{}) || len(quiet.Tracks) != 0 || len(quiet.Albums) != 0 || quiet.Own.Count != 4 {
		t.Errorf("B in a period without it: %+v err=%v", quiet, err)
	}
	// An artist never played has a page with nothing on it, and no ref
	// asks for nothing.
	for _, ref := range []string{"artist:nobody", ""} {
		none, err := s.Artist(ArtistQuery{ArtistRef: ref, Now: now, Loc: newYork})
		if err != nil || !reflect.DeepEqual(none, ArtistPage{}) {
			t.Errorf("%q: %+v err=%v, want nothing", ref, none, err)
		}
	}

	// The name is the latest play's: an artist renamed is shown as it is
	// called now.
	if _, err := s.Record(Play{
		Source: SourceApp, Provider: testProvider, PlayedAtMs: ny(2026, 3, 12, 9, 0), MsPlayed: 100_000,
		TrackRef: "track:five", TrackName: "five", Artists: []Artist{{Ref: "artist:b", Name: "B Renamed"}},
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Artist(ArtistQuery{ArtistRef: "artist:b", Now: now, Loc: newYork}); err != nil || got.Name != "B Renamed" {
		t.Errorf("B after a play under a new name: %q err=%v", got.Name, err)
	}
}
