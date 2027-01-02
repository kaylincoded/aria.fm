package window

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// A ranking as a page (aria.fm-wl67.19).

// statsMany is a history of 130 tracks by 65 artists on 65 albums, two
// tracks to each: more of every ranking than a page holds. Track i has
// 14-i/10 plays, the same track ranks the same by plays and by time, and
// the tracks from the hundredth on were last played more than four weeks
// ago: 100 tracks, 50 artists and 50 albums in the last four weeks.
func statsMany(end time.Time) []history.Play {
	var plays []history.Play
	for i := range 130 {
		old := 0
		if i >= 100 {
			old = 40
		}
		for n := range 14 - i/10 {
			at := time.Date(end.Year(), end.Month(), end.Day()-1-old-n, 9, i%60, i/60, 0, end.Location())
			plays = append(plays, history.Play{
				Source: history.SourceApp, Provider: "fixture", PlayedAtMs: at.UnixMilli(),
				// Longer plays for the tracks played more: the two orders agree.
				MsPlayed: int64(400_000 - i*1000), DurationMs: 400_000,
				TrackRef: fmt.Sprintf("fixture:track:t%03d", i), TrackName: fmt.Sprintf("Track %03d", i),
				AlbumRef: fmt.Sprintf("fixture:album:l%02d", i/2), AlbumName: fmt.Sprintf("Album %02d", i/2),
				Artists: []history.Artist{{Ref: fmt.Sprintf("fixture:artist:a%02d", i/2), Name: fmt.Sprintf("Artist %02d", i/2)}},
			})
		}
	}
	return plays
}

// ranking opens the page of one ranking over statsMany, which the
// Overview's link for it opens, on a window w wide. The link may be below
// what a window this short shows; pressing one is
// TestTheOverviewsListsOpenTheirRankings.
func ranking(t *testing.T, w int, kind string, total int) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 900, false)
	f := s.b.(*fixture)
	f.stats.plays = statsMany
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	if link := "Show all " + itoa(total) + " " + kind; !shows(tt, link) {
		t.Fatalf("no %q on the Overview: %q", link, tt.Texts())
	}
	poke(s, func() { s.navigate(route{kind: "stats-top", id: kind}) })
	arrive(tt)
	return s, tt, f
}

// top is the ranking's own state.
func top(s *Shell) *statsTopState {
	return pageState(s, s.nav.current(), func() *statsTopState { return nil })
}

// The page as it stands, for the eye.
func TestStatsTopShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, _ := newTestShell(t, w, 800, false)
		poke(s, func() { s.nav.reset("stats") })
		arrive(tt)
		shot(t, tt, "top-overview-"+itoa(w))
		for _, kind := range []string{"artists", "tracks", "albums"} {
			poke(s, func() { s.nav.reset("stats") })
			poke(s, func() { s.navigate(route{kind: "stats-top", id: kind}) })
			arrive(tt)
			shot(t, tt, "top-"+kind+"-"+itoa(w))
		}
	}
}

// Each of the Overview's top lists says how long its ranking is and opens
// it, where there is more of it than the list shows.
func TestTheOverviewsListsOpenTheirRankings(t *testing.T) {
	s, tt, _ := statsShell(t, 1600, statsMany)
	// Four weeks hold 100 tracks, by 50 artists on 50 albums.
	for _, link := range []string{"Show all 50 artists", "Show all 100 tracks", "Show all 50 albums"} {
		if !shows(tt, link) {
			t.Fatalf("no %q on the Overview: %q", link, tt.Texts())
		}
	}
	// The link reads "Show all 50"; of what is its place, and its label.
	if !shows(tt, "Show all 50") || !shows(tt, "Show all 100") {
		t.Errorf("the links' words: %q", tt.Texts())
	}
	// It stands at the end of the list's heading, on its line.
	head, link := place(t, tt, "Top artists"), place(t, tt, "Show all 50 artists")
	right := float32(1600) - libraryPadX(1600) - scrollGutter
	if link.X+link.W < right-0.5 || link.X+link.W > right+0.5 || link.Y > head.Y || link.Y+link.H < head.Y+head.H {
		t.Errorf("the link is at %+v, its heading at %+v, the page ends at %v", link, head, right)
	}
	tap(t, tt, "Show all 100 tracks")
	if got := s.nav.current(); got.kind != "stats-top" || got.id != "tracks" || !shows(tt, "Top tracks") || !shows(tt, "Back") {
		t.Fatalf("the tracks' link opened %+v: %q", got, tt.Texts())
	}
	// Back is the Overview again.
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats" || !shows(tt, "Show all 50 albums") {
		t.Errorf("Back went to %+v: %q", got, tt.Texts())
	}
	// A list that shows all there is has nothing more to open: statsWeek
	// has two of each.
	_, tt, _ = statsShell(t, 1600, statsWeek)
	if tt.HasText("Show all") {
		t.Errorf("lists that show everything offer more: %q", tt.Texts())
	}
}

// The ranking continues the Overview's list: the same cards, the ranks
// running on, a page at a time as the end comes near.
func TestARankingReadsOnAsItIsScrolled(t *testing.T) {
	s, tt, f := ranking(t, 1600, "artists", 50)
	tap(t, tt, "All time")
	st := top(s)
	if len(st.items) != statsTopSize || st.total != 65 || st.pages != 1 {
		t.Fatalf("at the top: %d of %d artists in %d pages, want one page of %d", len(st.items), st.total, st.pages, statsTopSize)
	}
	// As many to a line as on the Overview, the line after under the first.
	per := s.statsColumns()
	for rank, name := range map[string]string{"1": "Artist 00", "7": "Artist 06", "12": "Artist 11"} {
		if !shows(tt, rank) || !shows(tt, name) {
			t.Errorf("no rank %s, %s: %q", rank, name, tt.Texts())
		}
	}
	first, under := place(t, tt, "Artist 00"), place(t, tt, fmt.Sprintf("Artist %02d", per))
	if first.X != under.X || under.Y <= first.Y {
		t.Errorf("artist %d is at %+v, the first at %+v: want it under the first", per+1, under, first)
	}
	// An artist's two tracks have fourteen plays each.
	if !shows(tt, "28 plays") || tt.HasText(" min") {
		t.Errorf("the cards do not count plays: %q", tt.Texts())
	}
	called(f.calls)
	scrollToEnd(tt, st.scroll)
	arrive(tt)
	if len(st.items) != 65 || st.pages != 2 {
		t.Fatalf("at the end of the first page: %d artists in %d pages, want all 65 in 2", len(st.items), st.pages)
	}
	scrollToEnd(tt, st.scroll)
	arrive(tt)
	// The last line keeps its columns, short or not, and the line over it
	// ends at the page's edge.
	last, over := place(t, tt, "Artist 64"), place(t, tt, fmt.Sprintf("Artist %02d", 64-per))
	end := place(t, tt, fmt.Sprintf("Artist %02d", 64/per*per-1))
	if !shows(tt, "65") || !near1(last.W, first.W) || last.X != over.X || last.Y <= over.Y || end.X+end.W < float32(1600)-libraryPadX(1600)-scrollGutter-1 {
		t.Errorf("the last artist is at %+v, the one over it at %+v and the line over it ends at %+v; the first was %+v", last, over, end, first)
	}
	// Each artist is there once, in order, and the log was asked for two
	// pages and no more.
	for i, it := range st.items {
		if want := fmt.Sprintf("Artist %02d", i); it.Name != want {
			t.Fatalf("item %d is %q, want %q", i, it.Name, want)
		}
	}
	scrollToEnd(tt, st.scroll)
	arrive(tt)
	var asked []string
	for _, call := range called(f.calls) {
		if strings.HasPrefix(call, "stats-top:artists:") {
			asked = append(asked, call)
		}
	}
	if !reflect.DeepEqual(asked, []string{"stats-top:artists:60"}) {
		t.Errorf("reading on asked the log for %q, want the second page once", asked)
	}
}

// Escape with the calendar open closes the calendar, and leaves the page
// under it where it is: a detail page's Escape is Back.
func TestEscapeClosesTheCalendarNotThePage(t *testing.T) {
	s, tt, _ := ranking(t, 1600, "artists", 50)
	tap(t, tt, "Custom")
	if !shows(tt, "Choose the first day.") {
		t.Fatalf("no calendar: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	arrive(tt)
	if got := s.nav.current(); got.kind != "stats-top" || shows(tt, "Choose the first day.") {
		t.Fatalf("Escape with the calendar open: on %+v, the calendar up %v", got, shows(tt, "Choose the first day."))
	}
	// With nothing over the page, Escape is Back.
	tt.Key(0, ui.KeyEscape)
	arrive(tt)
	if got := s.nav.current(); got.kind != "stats" {
		t.Errorf("Escape on the ranking went to %+v", got)
	}
}

// The header's choices are the Overview's: the period and the order as it
// left them, and changed here they are changed there.
func TestARankingSharesThePeriodWithTheOverview(t *testing.T) {
	s, tt, _ := statsShell(t, 1600, statsMany)
	tap(t, tt, "Time")
	tap(t, tt, "All time")
	tap(t, tt, "Show all 130 tracks")
	st := top(s)
	if st.total != 130 || !tt.HasText(" min") || shows(tt, "14 plays") {
		t.Fatalf("opened from all time by time: %d tracks: %q", st.total, tt.Texts())
	}
	tap(t, tt, "4 weeks")
	tap(t, tt, "Plays")
	if st = top(s); st.total != 100 || !shows(tt, "14 plays") {
		t.Fatalf("on four weeks by plays: %d tracks: %q", st.total, tt.Texts())
	}
	tap(t, tt, "Back")
	if !shows(tt, "Show all 100 tracks") || !shows(tt, "14 plays") || shows(tt, "Show all 130 tracks") {
		t.Errorf("the Overview did not follow the ranking: %q", tt.Texts())
	}
	// A period of the listener's own is carried too, and named.
	cal := openCustom(t, tt)
	cal.pick(ago(3))
	cal.pick(ago(1))
	tap(t, tt, "Show")
	name := periodWords(ago(3), ago(1), ago(0))
	tap(t, tt, "Show all 100 tracks")
	if !shows(tt, name) || shows(tt, "Custom") {
		t.Fatalf("the ranking does not name the Overview's period %q: %q", name, tt.Texts())
	}
	// Three days hold three plays of each of the first hundred tracks.
	if !shows(tt, "3 plays") || shows(tt, "14 plays") {
		t.Errorf("the ranking is not of the three days: %q", tt.Texts())
	}
}

// The three rankings are one page: its first group changes which is shown,
// and the title with it.
func TestARankingChangesItsKind(t *testing.T) {
	s, tt, _ := ranking(t, 1600, "artists", 50)
	if !shows(tt, "Top artists") || !shows(tt, "Artist 00") || shows(tt, "Track 000") {
		t.Fatalf("the artists' page: %q", tt.Texts())
	}
	tap(t, tt, "Tracks")
	if !shows(tt, "Top tracks") || shows(tt, "Top artists") || !shows(tt, "Track 000") || top(s).total != 100 {
		t.Fatalf("Tracks: %d: %q", top(s).total, tt.Texts())
	}
	// One to a line, each behind its rank: the ranking is numbered down
	// (aria.fm-p61s; two to a line read across before it).
	one, two, three := place(t, tt, "Track 000"), place(t, tt, "Track 001"), place(t, tt, "Track 002")
	if two.X != one.X || three.X != one.X || two.Y <= one.Y || three.Y <= two.Y {
		t.Errorf("tracks one to three are at %+v, %+v, %+v", one, two, three)
	}
	// The rows stand as far in whichever period is shown: the rank's cell
	// does not follow how long the period's ranking is.
	tap(t, tt, "All time")
	if all := place(t, tt, "Track 000"); all.X != one.X || top(s).total != 130 {
		t.Errorf("the first track is at %+v of %d tracks, and at %+v of 100", all, top(s).total, one)
	}
	tap(t, tt, "4 weeks")
	tap(t, tt, "Albums")
	if !shows(tt, "Top albums") || !shows(tt, "Album 00") || shows(tt, "Track 000") || top(s).total != 50 {
		t.Fatalf("Albums: %d: %q", top(s).total, tt.Texts())
	}
	// An album's card is an album's: it opens the album, and Back is the
	// ranking of albums again.
	tap(t, tt, "Album 03")
	if got := s.nav.current(); got.kind != "album" {
		t.Fatalf("an album's card opened %+v", got)
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats-top" || top(s).kind != history.KindAlbums || !shows(tt, "Album 03") {
		t.Fatalf("Back from the album went to %+v: %q", got, tt.Texts())
	}
	tap(t, tt, "Artists")
	if !shows(tt, "Top artists") || !shows(tt, "Artist 00") {
		t.Fatalf("Artists again: %q", tt.Texts())
	}
	// An artist's opens its page in Stats (aria.fm-zb1b).
	tap(t, tt, "Artist 03")
	if got := s.nav.current(); got.kind != "stats-artist" {
		t.Fatalf("an artist's card opened %+v", got)
	}
	tap(t, tt, "Back")
	// It is still the one page: Back is the Overview.
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats" {
		t.Errorf("Back from a ranking whose kind changed went to %+v", got)
	}
}

// Play plays the period's top fifty tracks in order, whichever ranking is
// shown; a track's row plays the ranking from that track.
func TestARankingPlays(t *testing.T) {
	want := make([]string, 50)
	for i := range want {
		want[i] = fmt.Sprintf("fixture:track:t%03d", i)
	}
	for _, kind := range []string{"artists", "albums"} {
		s, tt, f := ranking(t, 1600, kind, 50)
		_ = s
		tap(t, tt, "Play top 50")
		if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, want) {
			t.Errorf("Play on the ranking of %s asked for %+v", kind, req)
		}
	}
	_, tt, f := ranking(t, 1600, "tracks", 100)
	tap(t, tt, "Play top 50")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, want) {
		t.Errorf("Play on the tracks asked for %+v", req)
	}
	tap(t, tt, "Track 003")
	req := f.lastPlay.Load()
	if req == nil || len(req.URIs) != statsTopSize || req.URIs[0] != want[0] || req.OffsetURI != want[3] {
		t.Errorf("the fourth track's row asked for %+v", req)
	}
}

// A ranking that cannot be read says so, and one of a period with nothing
// in it says which period.
func TestARankingWithNothingToShow(t *testing.T) {
	s, tt, f := ranking(t, 1600, "artists", 50)
	f.statsErr = errors.New("disk I/O error")
	tap(t, tt, "6 months")
	if !tt.HasText("Couldn't read your listening history") || !tt.HasText("disk I/O error") {
		t.Errorf("a ranking that cannot be read: %q", tt.Texts())
	}
	f.statsErr = nil
	poke(s, func() { s.statsView.custom, s.statsView.from, s.statsView.to = true, ago(400), ago(390) })
	arrive(tt)
	want := "Nothing played from " + dayWords(ago(400), ago(0)) + " to " + dayWords(ago(390), ago(0)) + "."
	if !tt.HasText(want) || shows(tt, "Artist 00") || tt.HasText("Play top") {
		t.Errorf("a quiet period's ranking, want %q: %q", want, tt.Texts())
	}
}

// The page fits every width: its controls inside it, its ranking at its
// top under the header, the cards as many to a line as the Overview's.
func TestARankingFits(t *testing.T) {
	for _, w := range []int{340, 420, 640, 900, 1280, 1920} {
		s, tt, _ := ranking(t, w, "artists", 50)
		right := float32(w) - libraryPadX(float32(w)) - scrollGutter
		for _, mark := range []string{"Top artists", "Play top 50", "Artists", "Albums", "4 weeks", "Custom", "Time"} {
			if r := place(t, tt, mark); r.X < libraryPadX(float32(w)) || r.X+r.W > right+0.5 {
				t.Errorf("at %d, %q is at %+v; the page ends at %v", w, mark, r, right)
			}
		}
		// The first line of the ranking is whole, under the header.
		first, order := place(t, tt, "Artist 00"), place(t, tt, "Time")
		cols := s.statsColumns()
		last := place(t, tt, fmt.Sprintf("Artist %02d", cols-1))
		if first.Y < order.Y+order.H || last.Y != first.Y || last.X+last.W > right+0.5 || first.H <= 0 {
			t.Errorf("at %d the first line runs from %+v to %+v under controls at %+v", w, first, last, order)
		}
		if _, ok := tt.Find(fmt.Sprintf("Artist %02d", cols)); ok {
			if next := place(t, tt, fmt.Sprintf("Artist %02d", cols)); next.Y <= first.Y || next.X != first.X {
				t.Errorf("at %d the line after begins at %+v, the first at %+v", w, next, first)
			}
		}
		tap(t, tt, "Tracks")
		if r := place(t, tt, "Track 000"); r.X < libraryPadX(float32(w)) || r.X+r.W > right+0.5 || r.Y < order.Y+order.H {
			t.Errorf("at %d the first track is at %+v", w, r)
		}
	}
}

// A new visit reads the log again: a play recorded since is counted.
func TestARankingIsReadAgainOnEachVisit(t *testing.T) {
	s, tt, f := ranking(t, 1600, "artists", 50)
	if got := top(s).total; got != 50 {
		t.Fatalf("the ranking holds %d artists, want 50", got)
	}
	tap(t, tt, "Back")
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 200_000, PlayedAtMs: testDay().Add(-time.Minute).UnixMilli(),
		TrackRef: "fixture:track:new", TrackName: "New", Artists: []history.Artist{{Ref: "fixture:artist:new", Name: "Newcomer"}},
	}); err != nil || !added {
		t.Fatalf("one more play: %v, %v", added, err)
	}
	poke(s, func() { s.navigate(route{kind: "stats-top", id: "artists"}) })
	arrive(tt)
	if got := top(s).total; got != 51 {
		t.Errorf("opened again after a play by a new artist, the ranking holds %d artists, want 51", got)
	}
}

// The ranking is in the page's order: by time, one long play outranks
// many short ones.
func TestARankingIsInThePagesOrder(t *testing.T) {
	s, tt, f := ranking(t, 1600, "artists", 50)
	tap(t, tt, "Back")
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 20 * 3_600_000, PlayedAtMs: testDay().Add(-time.Minute).UnixMilli(),
		TrackRef: "fixture:track:long", TrackName: "Long", Artists: []history.Artist{{Ref: "fixture:artist:long", Name: "Longplayer"}},
	}); err != nil || !added {
		t.Fatalf("one long play: %v, %v", added, err)
	}
	poke(s, func() { s.navigate(route{kind: "stats-top", id: "artists"}) })
	arrive(tt)
	st := top(s)
	if n := len(st.items); n != 51 || st.items[0].Name != "Artist 00" || st.items[n-1].Name != "Longplayer" {
		t.Fatalf("by plays: %d artists, first %q", n, st.items[0].Name)
	}
	tap(t, tt, "Time")
	if st := top(s); st.items[0].Name != "Longplayer" || st.items[1].Name != "Artist 00" || !tt.HasText("20 h 0 min") {
		t.Errorf("by time the first two are %q and %q: %q", st.items[0].Name, st.items[1].Name, tt.Texts())
	}
}

// A period or an order changed part way down starts the ranking again at
// its top.
func TestARankingChangedIsReadFromItsTop(t *testing.T) {
	s, tt, _ := ranking(t, 900, "tracks", 100)
	st := top(s)
	scrollToEnd(tt, st.scroll)
	arrive(tt)
	if shows(tt, "Track 000") || st.pages < 2 {
		t.Fatalf("scrolled to its end the ranking still shows its first: %d pages", st.pages)
	}
	tap(t, tt, "All time")
	if st = top(s); !shows(tt, "Track 000") || st.pages != 1 || st.total != 130 {
		t.Errorf("after a change of period: %d pages of %d: first shown %v", st.pages, st.total, shows(tt, "Track 000"))
	}
	if !slices.ContainsFunc(st.items, func(it history.TopItem) bool { return it.Name == "Track 059" }) || len(st.items) != statsTopSize {
		t.Errorf("the ranking holds %d tracks after the change, want its first page", len(st.items))
	}
}

// A rank's cell holds the longest rank of its ranking on one line: past
// 999 a rank broke over two (aria.fm-p61s).
func TestARanksCellHoldsTheLongestRank(t *testing.T) {
	RegisterFonts()
	for _, n := range []int{9, 99, 100, 999, 1000, 9999, 16175, 99999} {
		wide := ui.ShapeText(itoa(n), style.Of(style.Font(fontMono), style.FontSize(text11.px)), 0).Width
		if got := statsRankWidth(n); wide > got {
			t.Errorf("rank %d is %.1f wide in a cell of %.0f", n, wide, got)
		}
	}
	// On the ranking's page the cell is the same for a period of forty
	// tracks and one of sixteen thousand: the rows do not move across
	// with the period.
	if few, many := statsRankWidth(statsTopRanked(40)), statsRankWidth(statsTopRanked(16175)); few != many {
		t.Errorf("the page's rank cell is %.0f for 40 tracks and %.0f for 16175", few, many)
	}
	if statsRankWidth(99) != 18 || statsRankWidth(100) != 24 {
		t.Errorf("the cells of two and three figures are %.0f and %.0f, want 18 and 24", statsRankWidth(99), statsRankWidth(100))
	}
}

// covers is the fixture counting how albums are asked for, whose albums
// of statsMany have covers, and which refuses the first refuse reads of
// several albums as the service refuses a burst.
type covers struct {
	*fixture
	mu      sync.Mutex
	alone   []string
	several [][]string
	refuse  int
}

func (b *covers) GetAlbum(id string) (*types.Album, error) {
	b.mu.Lock()
	b.alone = append(b.alone, id)
	b.mu.Unlock()
	return b.fixture.GetAlbum(id)
}

func (b *covers) GetAlbums(ids []string) ([]types.Album, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.several = append(b.several, ids)
	if b.refuse > 0 {
		b.refuse--
		return nil, errors.New("spotify 429: API rate limit exceeded")
	}
	var out []types.Album
	for _, id := range ids {
		out = append(out, types.Album{ID: id, Images: []types.Image{{URL: "https://covers.test/" + id, Width: 640, Height: 640}}})
	}
	return out, nil
}

// A ranking of tracks reads its rows' covers a chunk at a time, not an
// album a row, which the service refused a few hundred rows down; and a
// chunk it refuses is asked for again (aria.fm-p61s).
func TestARankingOfTracksReadsItsCoversTogether(t *testing.T) {
	was := statsCoverRetry
	statsCoverRetry = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { statsCoverRetry = was })
	RegisterFonts()
	discardUpdates()
	f := newFixture()
	b := &covers{fixture: f, refuse: 1}
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, 1600, 900)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	f.stats.plays, f.stats.end = statsMany, start
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	b.mu.Lock()
	b.alone = nil
	b.mu.Unlock()
	poke(s, func() { s.navigate(route{kind: "stats-top", id: "tracks"}) })
	arrive(tt)
	if !shows(tt, "Track 000") {
		t.Fatalf("no ranking of tracks: %q", tt.Texts())
	}
	shot(t, tt, "top-tracks-covers")
	b.mu.Lock()
	if len(b.alone) > 0 {
		t.Errorf("the ranking asked for %d albums alone: %v", len(b.alone), b.alone)
	}
	if len(b.several) < 2 {
		b.mu.Unlock()
		t.Fatalf("the ranking asked for its covers %d times, want the refused read made again", len(b.several))
	}
	for _, ids := range b.several {
		if len(ids) > statsCoverChunk {
			t.Errorf("one read asked for %d albums, more than the %d the service takes", len(ids), statsCoverChunk)
		}
	}
	b.mu.Unlock()
	// The first chunk is the first twenty tracks, two to an album.
	var first map[string][]types.Image
	poke(s, func() { first = s.statsCoversAt(top(s).items, 0) })
	settle(tt)
	if len(first) != 10 || len(first["l00"]) == 0 || len(first["l09"]) == 0 {
		t.Errorf("the first chunk's covers after a refusal: %v", first)
	}
}
