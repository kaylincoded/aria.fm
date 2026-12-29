package window

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// aria.fm-wl67.8: the listener's own plays on an artist's and an album's
// page.

// ownShell is a shell whose history is statsWeek: Pale Moonlight three
// times over the last three days, Afterlife twice, and Just Pretend once
// that counts. Pale Moonlight is Dayseeker's, on Creature In The Black
// Night (al-1).
func ownShell(t *testing.T, w int, r route) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 900, false)
	s.b.(*fixture).stats.plays = statsWeek
	edit(s, tt, func() { s.navigate(r) })
	restPage(tt)
	return s, tt
}

var (
	dayseeker = route{kind: "artist", id: fixtureArtist.ID}
	creature  = route{kind: "album", id: "al-1"}
)

// weekLine is the line statsWeek puts under Dayseeker's name and under
// Creature In The Black Night's: three plays of a hundred seconds, the
// first three days ago. They are the most played artist and album of the
// year as soon as one of the plays is in it, which yesterday's is on every
// day but the first of January.
func weekLine(now time.Time) string {
	line := "3 plays · 5 min"
	if now.AddDate(0, 0, -1).Year() == now.Year() {
		line += " · your #1 this year"
	}
	return line + " · first played " + now.AddDate(0, 0, -3).Format("Jan 2006")
}

// plays are the texts on the page that count plays.
func playsTexts(tt *ui.Tester) []string {
	var out []string
	for _, text := range tt.Texts() {
		if strings.HasSuffix(text, " play") || strings.HasSuffix(text, " plays") || strings.Contains(text, " plays · ") || strings.Contains(text, " play · ") {
			out = append(out, text)
		}
	}
	return out
}

func TestAnArtistsPageSaysWhatYouHavePlayed(t *testing.T) {
	_, tt := ownShell(t, 1280, dayseeker)
	// The figures are the strip's under the name (aria.fm-0hrx.30).
	stats := weekStats(time.Now())
	if !tt.HasText("your plays") || !tt.HasText("See in Stats") {
		t.Fatalf("Dayseeker's page lacks its plays and its way to Stats: %q", tt.Texts())
	}
	// They stand under what the provider says of the artist, over the
	// tracks.
	if !inOrder(tt.Texts(), append(append([]string{"Dayseeker"}, stats...), "See in Stats", "Popular")) {
		t.Errorf("the figures are out of their place: %q", tt.Texts())
	}
	// None of the five tracks shown was played: none of them says so.
	if got := playsTexts(tt); len(got) != 1 || got[0] != "your plays" {
		t.Errorf("the page counts plays in %q, want the strip's label alone", got)
	}
	// Pale Moonlight is further down the list, with its three.
	tap(t, tt, "Show all 10")
	settle(tt)
	if !tt.HasText("3 plays") {
		t.Errorf("Pale Moonlight's row lacks its 3 plays: %q", playsTexts(tt))
	}
	if got := playsTexts(tt); len(got) != 2 {
		t.Errorf("the page counts plays in %q, want the strip and one row", got)
	}
}

func TestAnAlbumsPageSaysWhatYouHavePlayed(t *testing.T) {
	_, tt := ownShell(t, 1280, creature)
	line := weekLine(time.Now())
	if !tt.HasText(line) || !tt.HasText("See in Stats") {
		t.Fatalf("the album's page lacks %q and its way to Stats: %q", line, playsTexts(tt))
	}
	if !inOrder(tt.Texts(), []string{"Creature In The Black Night", line, "See in Stats", "Play", "Pale Moonlight", "3 plays"}) {
		t.Errorf("the line or the row's count is out of its place: %q", tt.Texts())
	}
	// One track of the fourteen was played.
	if got := playsTexts(tt); len(got) != 2 {
		t.Errorf("the page counts plays in %q, want the line and Pale Moonlight's row", got)
	}
	// The count stands before the length, on the track's own row.
	count, title, length := place(t, tt, "3 plays"), place(t, tt, "Pale Moonlight"), place(t, tt, "3:40")
	if count.Y < title.Y || count.Y+count.H > title.Y+title.H || count.X+count.W > length.X {
		t.Errorf("the count is at %+v, the row at %+v and its length at %+v", count, title, length)
	}
}

// What was never played says nothing, and the page is laid out as it is
// for what was: the line's room is there, and the rows' counts'.
func TestWhatWasNeverPlayedSaysNothingAndMovesNothing(t *testing.T) {
	// The first track each page lists, played twice: Sleeptalk heads the
	// artist's, Crawl Back To My Coffin the album's.
	firsts := func(end time.Time) []history.Play {
		var plays []history.Play
		for i, track := range []types.Track{
			fixtureTrack("Sleeptalk", "Sleeptalk (Deluxe)", 223_000, 0),
			fixtureTrack("Crawl Back To My Coffin", "Creature In The Black Night", 242_000, 1),
		} {
			for back := range 2 {
				plays = append(plays, history.Play{
					Source: history.SourceApp, Provider: "fixture", MsPlayed: 100_000,
					PlayedAtMs: end.Add(-time.Duration(1+back+2*i) * time.Hour).UnixMilli(),
					TrackRef:   track.URI, TrackName: track.Name, AlbumRef: track.Album.URI,
					Artists: []history.Artist{{Ref: fixtureArtist.URI, Name: fixtureArtist.Name}},
				})
			}
		}
		return plays
	}
	open := func(w int, r route, plays func(time.Time) []history.Play) *ui.Tester {
		t.Helper()
		s, tt, _ := newTestShell(t, w, 900, false)
		s.b.(*fixture).stats.plays = plays
		edit(s, tt, func() { s.navigate(r) })
		restPage(tt)
		return tt
	}
	for _, r := range []route{dayseeker, creature} {
		for _, w := range []int{1280, 420} {
			played := open(w, r, firsts)
			never := open(w, r, func(time.Time) []history.Play { return nil })
			// The artist's strip folds its figures behind Your listening
			// at 420 (aria.fm-0hrx.30).
			way := "See in Stats"
			if r.kind == "artist" && w == 420 {
				way = "Your listening"
			}
			if !played.HasText("2 plays") || !played.HasText(way) {
				t.Fatalf("%s at %d: the first row and the line lack their plays: %q", r.kind, w, playsTexts(played))
			}
			if got := playsTexts(never); len(got) != 0 || never.HasText("See in Stats") || never.HasText("Your listening") {
				t.Errorf("%s at %d: nothing was played, and the page says %q", r.kind, w, got)
			}
			// The first row's heart and length, which stand either side of
			// its count, and the heading over the rows of an artist.
			marks := []string{"Remove from Liked Songs", "4:02"}
			if r.kind == "artist" {
				marks = []string{"Remove from Liked Songs", "3:43", "Popular"}
			}
			for _, mark := range marks {
				if a, b := place(t, played, mark), place(t, never, mark); a != b {
					t.Errorf("%s at %d: %q is at %+v with plays and %+v without", r.kind, w, mark, a, b)
				}
			}
		}
	}
}

// A history that cannot be read leaves the pages as they were before they
// had any of this: no line, no counts, and no complaint.
func TestAHistoryThatCannotBeReadLeavesThePagesAlone(t *testing.T) {
	for _, r := range []route{dayseeker, creature} {
		s, tt, _ := newTestShell(t, 1280, 900, false)
		s.b.(*fixture).statsErr = errors.New("disk I/O error")
		edit(s, tt, func() { s.navigate(r) })
		restPage(tt)
		if got := playsTexts(tt); len(got) != 0 || tt.HasText("See in Stats") || tt.HasText("disk I/O error") {
			t.Errorf("%s: %q, see in stats %v, the error shown %v", r.kind, got, tt.HasText("See in Stats"), tt.HasText("disk I/O error"))
		}
		if !tt.HasText("Crawl Back To My Coffin") {
			t.Errorf("%s: the page lost its tracks: %q", r.kind, tt.Texts())
		}
	}
}

// See in Stats on an album opens Recents narrowed to the name, as a page
// of its own: Back returns to where it was opened from, and the Stats page
// proper is left as it was. An artist's opens the artist's page in Stats
// instead (aria.fm-zb1b, page_stats_artist_test.go).
func TestSeeInStatsOpensYourPlaysOfIt(t *testing.T) {
	const album = "Creature In The Black Night"
	s, tt := ownShell(t, 1280, creature)
	tap(t, tt, "See in Stats")
	arrive(tt)
	if cur := s.nav.current(); cur.kind != "stats" || cur.id != album {
		t.Fatalf("See in Stats opened %+v", cur)
	}
	// Pale Moonlight's three plays, each at nine in the evening, and not
	// Holding Absence's Afterlife.
	texts := tt.Texts()
	if n := strings.Count(strings.Join(texts, "\n"), "9:00 PM"); n != 3 || tt.HasText("Afterlife") {
		t.Errorf("Recents shows %d plays at nine and Afterlife %v, want the album's three alone: %q", n, tt.HasText("Afterlife"), texts)
	}
	// The name is in the filter, the reader's to change: cleared, the
	// rest of the history is back.
	if st, _ := s.pageStates[s.nav.current().slot()].(*statsState); st == nil || st.recents.text != album {
		t.Errorf("the filter does not hold the name: %+v", st)
	}
	tap(t, tt, "Clear filter")
	arrive(tt)
	if !tt.HasText("Afterlife") {
		t.Errorf("with the filter cleared the page still lacks Afterlife: %q", tt.Texts())
	}
	tap(t, tt, "Back")
	arrive(tt)
	if cur := s.nav.current(); cur != creature {
		t.Errorf("Back went to %+v, want the album", cur)
	}
	// Stats from the sidebar is its own page: the Overview, unfiltered.
	s.nav.reset("stats")
	arrive(tt)
	if !tt.HasText("Top tracks") {
		t.Errorf("Stats itself was left on %q", tt.Texts())
	}
	tap(t, tt, "Recents")
	arrive(tt)
	if !tt.HasText("Filter history") || !tt.HasText("Afterlife") {
		t.Errorf("Stats' own Recents is narrowed: %q", tt.Texts())
	}
}

// A page come back to reads the plays again. The listener's figures follow
// the followers in the strip (aria.fm-9ry6).
func TestPlaysAreReadAgainWhenAPageIsComeBackTo(t *testing.T) {
	s, tt := ownShell(t, 1280, dayseeker)
	now := time.Now()
	if got := after(t, tt, "followers", 1); got[0] != "3" {
		t.Fatalf("no three plays to begin with: %q", got)
	}
	// Pale Moonlight is played once more, and the listener goes to its
	// album and back.
	log, err := s.b.(*fixture).statsLog()
	if err != nil {
		t.Fatal(err)
	}
	pale := &fixtureListened[0]
	if _, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", PlayedAtMs: now.Add(-time.Minute).UnixMilli(), MsPlayed: 60_000,
		TrackRef: pale.URI, TrackName: pale.Name, AlbumRef: pale.Album.URI, AlbumName: pale.Album.Name,
		Artists: []history.Artist{{Ref: fixtureArtist.URI, Name: fixtureArtist.Name}},
	}); err != nil {
		t.Fatal(err)
	}
	edit(s, tt, func() { s.navigate(creature) })
	restPage(tt)
	if !tt.HasText("4 plays") {
		t.Errorf("the album opened after the play does not count it: %q", playsTexts(tt))
	}
	s.nav.back()
	restPage(tt)
	if got := after(t, tt, "followers", 4); got[0] != "4" || got[2] != "6 min" {
		t.Errorf("back on the artist the strip reads %q, want four plays of six minutes", got)
	}
}

// What is read again stands until the new value lands, and stays if the
// read fails: a page does not blink for it.
func TestRenewKeepsTheValueInHand(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 600, false)
	n := 0
	count := func(Backend) (int, error) { n++; return n, nil }
	get := func() (int, bool) {
		v, done, _ := load(s, "test:renew", count)
		return v, done
	}
	// Nothing in hand: nothing to renew, and nothing fetched for it.
	renew(s, "test:renew", count)
	settle(tt)
	if n != 0 {
		t.Fatalf("renewing a key that was never loaded fetched it %d times", n)
	}
	get()
	settle(tt)
	if v, done := get(); v != 1 || !done {
		t.Fatalf("loaded %v done=%v, want 1", v, done)
	}
	renew(s, "test:renew", count)
	if v, done := get(); v != 1 || !done {
		t.Errorf("while it is read again the value is %v done=%v, want the 1 in hand", v, done)
	}
	settle(tt)
	if v, done := get(); v != 2 || !done {
		t.Errorf("read again, the value is %v done=%v, want 2", v, done)
	}
	renew(s, "test:renew", func(Backend) (int, error) { return 0, errors.New("disk I/O error") })
	settle(tt)
	if v, done := get(); v != 2 || !done {
		t.Errorf("after a read that failed the value is %v done=%v, want the 2 it had", v, done)
	}
}

func TestOwnWords(t *testing.T) {
	loc := time.UTC
	first := time.Date(2021, 3, 14, 12, 0, 0, 0, loc).UnixMilli()
	for _, c := range []struct {
		own  *history.Own
		want string
	}{
		{nil, ""},
		{&history.Own{}, ""},
		{&history.Own{Stat: history.Stat{Count: 1, Ms: 200_000}, FirstMs: first}, "1 play|3 min|first played Mar 2021"},
		{&history.Own{Stat: history.Stat{Count: 1204, Ms: 73 * 3_600_000}, FirstMs: first, Rank: 1}, "1,204 plays|73 h 0 min|your #1 this year|first played Mar 2021"},
		{&history.Own{Stat: history.Stat{Count: 12, Ms: 3_000_000}, FirstMs: first, Rank: 100}, "12 plays|50 min|your #100 this year|first played Mar 2021"},
		// Past the hundredth place is no place worth a word.
		{&history.Own{Stat: history.Stat{Count: 12, Ms: 3_000_000}, FirstMs: first, Rank: 101}, "12 plays|50 min|first played Mar 2021"},
	} {
		if got := strings.Join(ownWords(c.own, loc), "|"); got != c.want {
			t.Errorf("%+v: %q, want %q", c.own, got, c.want)
		}
	}
}

// A line that does not fit loses its last parts whole, never its end to an
// ellipsis, and keeps the plays whatever the room.
func TestALineThatDoesNotFitLosesItsLastParts(t *testing.T) {
	words := []string{"3 plays", "5 min", "your #1 this year", "first played Dec 2026"}
	wide := func(text string) float32 { return float32(len(text)) }
	full := strings.Join(words, " · ")
	for _, c := range []struct {
		room float32
		want string
	}{
		{float32(len(full)), full},
		{float32(len(full)) - 1, "3 plays · 5 min · your #1 this year"},
		{float32(len("3 plays · 5 min · your #1 this year")), "3 plays · 5 min · your #1 this year"},
		{20, "3 plays · 5 min"},
		{float32(len("3 plays · 5 min")) - 1, "3 plays"},
		{0, "3 plays"},
	} {
		if got := ownFit(words, c.room, wide); got != c.want {
			t.Errorf("room %v: %q, want %q", c.room, got, c.want)
		}
	}
	if got := ownFit(nil, 100, wide); got != "" {
		t.Errorf("no words: %q", got)
	}
	// On narrow windows an album page's line is cut to the room it has
	// beside its way to Stats: whichever parts it keeps are as wide there
	// as they are anywhere, never squeezed, and the link is beside them,
	// inside the page. The artist's page has its strip instead
	// (aria.fm-0hrx.30, TestLongFiguresAreNeverCut).
	for _, r := range []route{creature} {
		natural := map[string]float32{}
		for w := 340; w <= 620; w += 20 {
			_, tt := ownShell(t, w, r)
			got := playsTexts(tt)
			if len(got) == 0 || !strings.HasPrefix(weekLine(time.Now()), got[0]) {
				t.Fatalf("%s at %d: the line reads %q, want the first parts of %q", r.kind, w, got, weekLine(time.Now()))
			}
			line, link := place(t, tt, got[0]), place(t, tt, "See in Stats")
			if link.X < line.X+line.W || link.X+link.W > float32(w)-libraryPadX(float32(w)) || link.Y+link.H < line.Y || link.Y > line.Y+line.H {
				t.Errorf("%s at %d: the line is at %+v and See in Stats at %+v", r.kind, w, line, link)
			}
			if was, seen := natural[got[0]]; seen && was != line.W {
				t.Errorf("%s at %d: %q is %v wide, and %v on another window: it was squeezed", r.kind, w, got[0], line.W, was)
			}
			natural[got[0]] = line.W
		}
		if len(natural) < 2 {
			t.Errorf("%s: from 340 to 620 wide the line never changed: %v", r.kind, natural)
		}
	}
}

// The pages as they stand, for the eye.
func TestOwnPlaysShots(t *testing.T) {
	for _, w := range []int{1600, 1100, 800, 420} {
		for _, r := range []route{dayseeker, creature, {kind: "artist", id: "ar-wage-war"}} {
			s, tt, _ := newTestShell(t, w, 900, false)
			edit(s, tt, func() { s.navigate(r) })
			restPage(tt)
			shot(t, tt, "own-"+r.kind+"-"+r.id+"-"+strconv.Itoa(w))
		}
	}
}
