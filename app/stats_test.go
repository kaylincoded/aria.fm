package app

import (
	"errors"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/settings"
)

// aria.fm-wl67.4.

func TestStatsOverviewReadsThePlayLog(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := r.now.UnixMilli()
	for i, ms := range []int64{200_000, 40_000, 5_000} { // the last is too short to count
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at + int64(i)*300_000, MsPlayed: ms,
			TrackRef: "track:a", TrackName: "A",
		}); err != nil {
			t.Fatal(err)
		}
	}
	o, err := r.a.StatsOverview(history.OverviewQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Totals.Count != 2 || o.Totals.Ms != 240_000 || o.Held != 3 || len(o.Tracks) != 1 {
		t.Errorf("overview %+v, want 2 counted plays of 240 s, 3 held, one track", o)
	}
}

// Recording switched off stops new rows, not reading the ones already there.
func TestStatsOverviewStillReadsWithRecordingOff(t *testing.T) {
	r := newHistoryRig(t)
	h, _ := r.a.playLog()
	if _, err := h.Record(history.Play{
		Source: history.SourceApp, Provider: "test", PlayedAtMs: r.now.UnixMilli(), MsPlayed: 60_000,
		TrackRef: "track:a", TrackName: "A",
	}); err != nil {
		t.Fatal(err)
	}
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	if err := st.Update(func(s *settings.Settings) { s.History.Off = true }); err != nil {
		t.Fatal(err)
	}
	if r.a.HistoryEnabled() {
		t.Fatal("recording is still on")
	}
	if o, err := r.a.StatsOverview(history.OverviewQuery{}); err != nil || o.Totals.Count != 1 {
		t.Errorf("overview %+v err=%v, want the one play", o, err)
	}
}

func TestStatsOverviewWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if o, err := a.StatsOverview(history.OverviewQuery{}); !errors.Is(err, ErrNoHistory) || o != nil {
		t.Errorf("%+v, %v; want ErrNoHistory", o, err)
	}
}

// aria.fm-wl67.9.

func TestStatsRecapReadsThePlayLog(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := r.now.UnixMilli()
	for i, ms := range []int64{200_000, 40_000, 5_000} { // the last is too short to count
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at + int64(i)*300_000, MsPlayed: ms,
			TrackRef: "track:a", TrackName: "A",
		}); err != nil {
			t.Fatal(err)
		}
	}
	week := history.PeriodAt(history.Week, r.now, r.now.Location(), time.Monday)
	got, err := r.a.StatsRecap(history.RecapQuery{Period: week, Now: r.now})
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals.Count != 2 || got.Totals.Ms != 240_000 || got.Held != 3 || !got.Running || len(got.Days) != 7 {
		t.Errorf("recap %+v, want 2 counted plays of 240 s in a running week of 7 days, 3 held", got)
	}
	// The week before had none of it.
	got, err = r.a.StatsRecap(history.RecapQuery{Period: week.Prev(), Now: r.now})
	if err != nil || got.Totals.Count != 0 || got.Running || got.Held != 3 {
		t.Errorf("the week before: %+v, %v", got, err)
	}
}

func TestStatsRecapWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if got, err := a.StatsRecap(history.RecapQuery{}); !errors.Is(err, ErrNoHistory) || got != nil {
		t.Errorf("%+v, %v; want ErrNoHistory", got, err)
	}
}

// aria.fm-wl67.7.

func TestStatsRecentsAndRemovingAPlay(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := r.now.UnixMilli()
	for i, name := range []string{"A", "B", "C"} {
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at + int64(i)*300_000, MsPlayed: 60_000,
			TrackRef: "track:" + name, TrackName: name,
		}); err != nil {
			t.Fatal(err)
		}
	}
	names := func(p *history.RecentsPage) string {
		out := ""
		for _, play := range p.Plays {
			out += play.TrackName
		}
		return out
	}
	page, err := r.a.StatsRecents(history.Query{Limit: 2}, r.now.Location())
	if err != nil || names(page) != "CB" || !page.More {
		t.Fatalf("first page %+v err=%v, want C then B and more to come", page, err)
	}
	day := r.now.Format("2006-01-02")
	if got := page.Days[day]; got != (history.Stat{Count: 3, Ms: 180_000}) {
		t.Errorf("the day reads %+v, want all three plays", got)
	}

	// Removing B leaves the two around it; removing it again says it is gone.
	if err := r.a.RemoveFromHistory(page.Plays[1].ID); err != nil {
		t.Fatal(err)
	}
	if page, err = r.a.StatsRecents(history.Query{}, r.now.Location()); err != nil || names(page) != "CA" || page.More {
		t.Errorf("after removing B: %+v err=%v", page, err)
	}
	if err := r.a.RemoveFromHistory(9999); !errors.Is(err, ErrNoSuchPlay) {
		t.Errorf("removing a play that is not there: %v", err)
	}
}

func TestRecentsAndRemovingWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if page, err := a.StatsRecents(history.Query{}, nil); !errors.Is(err, ErrNoHistory) || page != nil {
		t.Errorf("recents with no log: %+v, %v", page, err)
	}
	if err := a.RemoveFromHistory(1); !errors.Is(err, ErrNoHistory) {
		t.Errorf("removing with no log: %v", err)
	}
}

// aria.fm-wl67.8.

func TestStatsOwnAndTrackPlaysReadThePlayLog(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := r.now.UnixMilli()
	for i, ms := range []int64{200_000, 40_000, 5_000} { // the last is too short to count
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at + int64(i)*300_000, MsPlayed: ms,
			TrackRef: "track:a", TrackName: "A", AlbumRef: "album:x", AlbumName: "X",
			Artists: []history.Artist{{Ref: "artist:a", Name: "Ay"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []history.OwnQuery{{ArtistRef: "artist:a"}, {AlbumRef: "album:x"}} {
		got, err := r.a.StatsOwn(q)
		if err != nil || got == nil || got.Count != 2 || got.Ms != 240_000 || got.FirstMs != at || got.Rank != 1 {
			t.Errorf("%+v: %+v, %v; want 2 counted plays of 240 s from the first, ranked first", q, got, err)
		}
	}
	plays, err := r.a.StatsTrackPlays([]string{"track:a", "track:b"})
	if err != nil || len(plays) != 1 || plays["track:a"] != 2 {
		t.Errorf("track plays %v, %v; want track a twice and nothing else", plays, err)
	}
}

func TestStatsOwnWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if got, err := a.StatsOwn(history.OwnQuery{ArtistRef: "artist:a"}); !errors.Is(err, ErrNoHistory) || got != nil {
		t.Errorf("%+v, %v; want ErrNoHistory", got, err)
	}
	if got, err := a.StatsTrackPlays([]string{"track:a"}); !errors.Is(err, ErrNoHistory) || got != nil {
		t.Errorf("%v, %v; want ErrNoHistory", got, err)
	}
}

// aria.fm-wl67.18. The first play's time bounds what a calendar offers; an
// empty log has none.
func TestStatsFirstPlay(t *testing.T) {
	r := newHistoryRig(t)
	if got, err := r.a.StatsFirstPlay(); err != nil || got != 0 {
		t.Errorf("an empty log: %d, %v; want 0", got, err)
	}
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int64{1_700_000_300_000, 1_700_000_000_000, 1_700_000_600_000} {
		if _, err := h.Record(history.Play{Source: history.SourceApp, Provider: "test", PlayedAtMs: at, MsPlayed: 5_000, TrackRef: "track:a"}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := r.a.StatsFirstPlay(); err != nil || got != 1_700_000_000_000 {
		t.Errorf("three plays: %d, %v; want the oldest, 1700000000000", got, err)
	}
	a, _, _, _ := lifecycleApp(t)
	if got, err := a.StatsFirstPlay(); !errors.Is(err, ErrNoHistory) || got != 0 {
		t.Errorf("no play log: %d, %v; want ErrNoHistory", got, err)
	}
}

// aria.fm-wl67.19. A ranking is read from the play log a page at a time.
func TestStatsTop(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	for i, track := range []string{"a", "b", "a", "c", "a", "b"} {
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: 1_700_000_000_000 + int64(i)*300_000, MsPlayed: 200_000,
			TrackRef: "track:" + track, TrackName: track,
		}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := r.a.StatsTop(history.TopQuery{Kind: history.KindTracks, Limit: 2})
	if err != nil || page == nil || page.Total != 3 || len(page.Items) != 2 || page.Items[0].Name != "a" || page.Items[1].Name != "b" {
		t.Fatalf("the first page: %+v, %v; want a then b of 3", page, err)
	}
	page, err = r.a.StatsTop(history.TopQuery{Kind: history.KindTracks, Limit: 2, Offset: 2})
	if err != nil || page == nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].Name != "c" {
		t.Fatalf("the second page: %+v, %v; want c of 3", page, err)
	}
	if page, err := r.a.StatsTop(history.TopQuery{Kind: "moods"}); err == nil || page != nil {
		t.Errorf("a ranking nobody keeps: %+v, %v", page, err)
	}
	a, _, _, _ := lifecycleApp(t)
	if page, err := a.StatsTop(history.TopQuery{Kind: history.KindTracks}); !errors.Is(err, ErrNoHistory) || page != nil {
		t.Errorf("no play log: %+v, %v; want ErrNoHistory", page, err)
	}
}

// aria.fm-wl67.12. A genre's page is asked of the play log, with the
// query as given.
func TestStatsGenre(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	for i, artist := range []string{"a", "b", "a"} {
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at.UnixMilli() + int64(i)*300_000, MsPlayed: 200_000,
			TrackRef: "track:" + artist, TrackName: artist, Artists: []history.Artist{{Ref: "artist:" + artist, Name: artist}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.SetArtistGenres("artist:a", []string{"drone"}, at); err != nil {
		t.Fatal(err)
	}
	g, err := r.a.StatsGenre(history.GenreQuery{Genre: "drone", Now: at.AddDate(0, 1, 0), Loc: time.UTC})
	if err != nil || g == nil || g.Totals.Count != 2 || g.Plays != 3 || len(g.Artists) != 1 || g.Artists[0].Name != "a" ||
		len(g.Tracks) != 1 || g.Months[history.GenreMonths-2].Count != 2 {
		t.Fatalf("drone: %+v, %v; want a's two plays of three, in the month before this one", g, err)
	}
	a, _, _, _ := lifecycleApp(t)
	if g, err := a.StatsGenre(history.GenreQuery{Genre: "drone"}); !errors.Is(err, ErrNoHistory) || g != nil {
		t.Errorf("no play log: %+v, %v; want ErrNoHistory", g, err)
	}
}

// aria.fm-zb1b. An artist's page is asked of the play log, with the query
// as given.
func TestStatsArtist(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	for i, artist := range []string{"a", "b", "a"} {
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at.UnixMilli() + int64(i)*300_000, MsPlayed: 200_000,
			TrackRef: "track:" + artist, TrackName: artist, Artists: []history.Artist{{Ref: "artist:" + artist, Name: artist}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := r.a.StatsArtist(history.ArtistQuery{ArtistRef: "artist:a", Now: at.AddDate(0, 1, 0), Loc: time.UTC})
	if err != nil || p == nil || p.Name != "a" || p.Totals.Count != 2 || len(p.Tracks) != 1 || p.Own.Rank != 1 ||
		p.Months[history.GenreMonths-2].Count != 2 {
		t.Fatalf("a: %+v, %v; want its two plays, in the month before this one", p, err)
	}
	a, _, _, _ := lifecycleApp(t)
	if p, err := a.StatsArtist(history.ArtistQuery{ArtistRef: "artist:a"}); !errors.Is(err, ErrNoHistory) || p != nil {
		t.Errorf("no play log: %+v, %v; want ErrNoHistory", p, err)
	}
}
