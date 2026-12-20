package window

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"aria.fm/internal/history"
)

// aria.fm-zb1b: an artist's page in Stats.

// statsArtistNow is one artist's page as the log tells it, for the page's
// period and order.
func statsArtistNow(t *testing.T, s *Shell, f *fixture, ref string) history.ArtistPage {
	t.Helper()
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cur, _, _, _ := s.statsView.ranges(now)
	p, err := log.Artist(history.ArtistQuery{
		ArtistRef: ref, Range: cur, By: s.statsView.by, Tracks: statsTopTracks, Albums: statsCards,
		Now: now, Loc: now.Location(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// statsTopArtist is the Overview's first artist as the log tells it.
func statsTopArtist(t *testing.T, s *Shell, f *fixture) history.TopItem {
	t.Helper()
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	cur, _, _, _ := s.statsView.ranges(time.Now())
	top, err := log.TopArtists(cur.Filter(), s.statsView.by, 1, 0)
	if err != nil || len(top) == 0 || top[0].Ref == "" {
		t.Fatalf("the fixture has no first artist with a ref: %+v, %v", top, err)
	}
	return top[0]
}

// The page as it stands, for the eye: of the Overview's first artist,
// and of one with nothing in the period.
func TestStatsArtistShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, _ := newTestShell(t, w, 1700, false)
		f := s.b.(*fixture)
		poke(s, func() { s.nav.reset("stats") })
		arrive(tt)
		first := statsTopArtist(t, s, f)
		poke(s, func() { s.navStatsArtist(first.Ref) })
		arrive(tt)
		shot(t, tt, "stats-artist-"+itoa(w))
		poke(s, func() { s.navStatsArtist("fixture:artist:nobody") })
		arrive(tt)
		shot(t, tt, "stats-artist-quiet-"+itoa(w))
	}
}

// A card of the Overview's top artists opens the artist's page in Stats,
// not the catalog's: what the period's plays of it came to over its name,
// its top tracks, and the way to the catalog's page beside the play
// button. Back is the Overview again.
func TestAStatsArtistCardOpensItsPageInStats(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	first := statsTopArtist(t, s, f)
	tap(t, tt, first.Name)
	if got := s.nav.current(); got.kind != "stats-artist" || got.id != first.Ref || !shows(tt, "Back") {
		t.Fatalf("the first artist's card opened %+v: %q", got, tt.Texts())
	}
	page := statsArtistNow(t, s, f, first.Ref)
	sum := strings.Join(statsArtistSum(&page, time.Now().Location()), " · ")
	if page.Totals.Count != first.Count || !shows(tt, first.Name) || !shows(tt, sum) {
		t.Errorf("%s's page, want %q over the name: %q", first.Name, sum, tt.Texts())
	}
	if !shows(tt, "Top tracks") || !shows(tt, page.Tracks[0].Name) || !shows(tt, "Go to artist") || tt.HasText("Show all") {
		t.Errorf("%s's lists: %q", first.Name, tt.Texts())
	}
	// Its tracks are its own: every one credits it.
	for _, tr := range page.Tracks {
		if !slicesHasRef(tr.Artists, first.Ref) {
			t.Errorf("%s on %s's page does not credit it: %+v", tr.Name, first.Name, tr.Artists)
		}
	}
	// Play plays its tracks in rank order.
	uris := statsTrackURIs(page.Tracks)
	tap(t, tt, "Play top "+itoa(len(uris)))
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, uris) {
		t.Errorf("Play asked for %+v, want %v", req, uris)
	}
	// The catalog's page is a click away, and Back comes back.
	tap(t, tt, "Go to artist")
	if got := s.nav.current(); got.kind != "artist" || got.id != refID(first.Ref) {
		t.Fatalf("Go to artist opened %+v", got)
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats-artist" || got.id != first.Ref {
		t.Fatalf("Back from the catalog's page went to %+v", got)
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats" || !shows(tt, "Top artists") {
		t.Errorf("Back from the artist went to %+v: %q", got, tt.Texts())
	}
}

func slicesHasRef(artists []history.Artist, ref string) bool {
	for _, a := range artists {
		if a.Ref == ref {
			return true
		}
	}
	return false
}

// The card's menu has the catalog's page, which the card no longer opens.
func TestAStatsArtistCardsMenuGoesToTheArtist(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	first := statsTopArtist(t, s, f)
	if err := tt.RightClick(first.Name); err != nil {
		t.Fatal(err)
	}
	arrive(tt)
	if !shows(tt, "Go to artist") || !shows(tt, "Start radio") {
		t.Fatalf("the card's menu: %q", tt.Texts())
	}
	tap(t, tt, "Go to artist")
	if got := s.nav.current(); got.kind != "artist" || got.id != refID(first.Ref) {
		t.Errorf("the menu's Go to artist opened %+v", got)
	}
}

// See in Stats on the catalog's artist page opens the artist's page in
// Stats, and Back returns to the catalog's.
func TestSeeInStatsOpensTheArtistsPageInStats(t *testing.T) {
	s, tt := ownShell(t, 1280, dayseeker)
	tap(t, tt, "See in Stats")
	if got := s.nav.current(); got.kind != "stats-artist" || got.id != fixtureArtist.URI {
		t.Fatalf("See in Stats opened %+v", got)
	}
	page := statsArtistNow(t, s, s.b.(*fixture), fixtureArtist.URI)
	sum := strings.Join(statsArtistSum(&page, time.Now().Location()), " · ")
	// Pale Moonlight, three times in four weeks.
	if page.Totals.Count != 3 || !shows(tt, "Dayseeker") || !shows(tt, sum) || !shows(tt, "Pale Moonlight") || tt.HasText("Afterlife") {
		t.Errorf("Dayseeker in Stats, want %q: %q", sum, tt.Texts())
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got != dayseeker {
		t.Errorf("Back went to %+v, want the artist", got)
	}
}

// A period without the artist's plays says so where its lists were, and
// the header keeps its place: the buttons do not move when the period
// does, and the play button keeps its room empty.
func TestAStatsArtistWithNothingInThePeriod(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	f.stats.plays = statsWeek
	// Just Pretend's artist was last heard through forty days ago.
	ref := fixtureListened[4].Artists[0].URI
	name := fixtureListened[4].Artists[0].Name
	poke(s, func() { s.navStatsArtist(ref) })
	arrive(tt)
	shot(t, tt, "stats-artist-quiet-period")
	at := place(t, tt, "Go to artist")
	if !shows(tt, name) || !strings.HasPrefix(statsArtistSum(ptr(statsArtistNow(t, s, f, ref)), time.Now().Location())[0], "NO PLAYS") ||
		!shows(tt, "Nothing played in these 4 weeks.") || tt.HasText("Play top") || tt.HasText("Top tracks") || !tt.HasText("Each month") {
		t.Errorf("%s in four weeks: %q", name, tt.Texts())
	}
	// Six months has the play, and the page is read again for it: the
	// period is the Overview's.
	tap(t, tt, "6 months")
	if s.statsView.span != history.SpanSixMonths || !shows(tt, "Play top 1") || !shows(tt, "Just Pretend") || tt.HasText("Nothing played") {
		t.Errorf("%s in six months: %+v %q", name, s.statsView, tt.Texts())
	}
	if got := place(t, tt, "Go to artist"); got != at {
		t.Errorf("Go to artist moved from %+v to %+v with the period", at, got)
	}
}

// A page come back to reads the log again: a play since is counted.
func TestAStatsArtistsPageIsReadAgainOnEachVisit(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	f.stats.plays = statsWeek
	ref := fixtureArtist.URI
	poke(s, func() { s.navStatsArtist(ref) })
	arrive(tt)
	before := statsArtistNow(t, s, f, ref)
	tap(t, tt, "Back")
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	pale := &fixtureListened[0]
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 200_000, PlayedAtMs: time.Now().Add(-time.Minute).UnixMilli(),
		TrackRef: pale.URI, TrackName: pale.Name, Artists: []history.Artist{{Ref: ref, Name: pale.Artists[0].Name}},
	}); err != nil || !added {
		t.Fatalf("one more play: %v, %v", added, err)
	}
	poke(s, func() { s.navStatsArtist(ref) })
	arrive(tt)
	after := statsArtistNow(t, s, f, ref)
	sum := strings.Join(statsArtistSum(&after, time.Now().Location()), " · ")
	if after.Totals.Count != before.Totals.Count+1 || !shows(tt, sum) {
		t.Errorf("opened again after a play, want %q: %q", sum, tt.Texts())
	}
}

// The words over the name: the period's, then the whole history's, and
// nothing said of what there is not.
func TestStatsArtistSum(t *testing.T) {
	loc := time.UTC
	first := time.Date(2024, 3, 9, 12, 0, 0, 0, loc).UnixMilli()
	cases := []struct {
		p    history.ArtistPage
		want []string
	}{
		{history.ArtistPage{Totals: history.Totals{Stat: history.Stat{Count: 12, Ms: 3_000_000}}, Own: history.Own{Rank: 3, FirstMs: first}},
			[]string{"12 PLAYS · 50 MIN", "YOUR #3 THIS YEAR · FIRST PLAYED MAR 2024"}},
		// Not played this year, or too far down to say.
		{history.ArtistPage{Totals: history.Totals{Stat: history.Stat{Count: 1, Ms: 60_000}}, Own: history.Own{Rank: ownRankShown + 1, FirstMs: first}},
			[]string{"1 PLAY · 1 MIN", "FIRST PLAYED MAR 2024"}},
		{history.ArtistPage{Own: history.Own{FirstMs: first}}, []string{"NO PLAYS", "FIRST PLAYED MAR 2024"}},
		{history.ArtistPage{}, []string{"NO PLAYS"}},
	}
	for _, c := range cases {
		if got := statsArtistSum(&c.p, loc); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.p, got, c.want)
		}
	}
}

// Every width holds the header: the name, the buttons and the choices
// inside the window.
func TestAStatsArtistsHeaderFits(t *testing.T) {
	for _, w := range []int{1280, 900, 640, 420} {
		s, tt, _ := newTestShell(t, w, 900, false)
		f := s.b.(*fixture)
		f.stats.plays = statsWeek
		poke(s, func() { s.navStatsArtist(fixtureArtist.URI) })
		arrive(tt)
		edge := float32(w) - libraryPadX(float32(w)) - scrollGutter + 0.5
		for _, text := range []string{"Dayseeker", "Go to artist", "Play top 1", "Time"} {
			if r := place(t, tt, text); r.X < 0 || r.X+r.W > edge {
				t.Errorf("at %d %q is at %+v, past %v", w, text, r, edge)
			}
		}
		if goTo, play := place(t, tt, "Go to artist"), place(t, tt, "Play top 1"); goTo.Y+goTo.H < play.Y || play.Y+play.H < goTo.Y || goTo.X >= play.X {
			t.Errorf("at %d Go to artist at %+v is not before the play button at %+v", w, goTo, play)
		}
	}
}
