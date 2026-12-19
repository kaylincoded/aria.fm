package window

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// The Search page's All tab and the reading on of a kind's tab
// (aria.fm-0hrx.6).

func searchOf(s *Shell) *searchState {
	return pageState(s, route{kind: "search"}, func() *searchState { return nil })
}

// times is how often text is among the window's texts: a heading of All
// shares its word with a tab, whose label is there once already.
func times(tt *ui.Tester, text string) int {
	n := 0
	for _, got := range tt.Texts() {
		if got == text {
			n++
		}
	}
	return n
}

// searchCalls is what the page asked of the backend for the lists of one
// kind, unread until now.
func searchCalls(calls chan string) []string {
	var got []string
	for _, call := range called(calls) {
		if strings.HasPrefix(call, "search:") {
			got = append(got, call)
		}
	}
	return got
}

// A search lands on All, the first tab: the top result with the first
// four tracks beside it, then a line each of artists and albums. "lumen"
// finds no playlist, and All has no Playlists part for it.
func TestSearchLandsOnAll(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	if searchTabs[0][0] != searchAll {
		t.Fatalf("the first tab is %q", searchTabs[0][0])
	}
	typeSearch(tt, "lumen", searchDebounce)
	shot(t, tt, "search-all-1280")
	if p := searchOf(s); p.kind != searchAll {
		t.Fatalf("the search landed on %q", p.kind)
	}
	top, tracks := place(t, tt, "Top result"), place(t, tt, "Show all tracks")
	card := place(t, tt, "Top result: Lumen Choir 01")
	if card.W != searchTopWidth || card.Y <= top.Y {
		t.Errorf("the top result's card is at %+v, under its heading at %+v: want it %d wide", card, top, searchTopWidth)
	}
	// The tracks stand beside the card, four of them and no fifth.
	first := place(t, tt, "Lumen 01")
	if first.X < card.X+card.W || first.Y >= card.Y+card.H || tracks.Y != top.Y {
		t.Errorf("the first track is at %+v, the card at %+v: want the tracks beside it", first, card)
	}
	if !shows(tt, "Lumen 04") || shows(tt, "Lumen 05") {
		t.Errorf("All shows other than four tracks: %q", tt.Texts())
	}
	// Then the kinds that have a match, in order, a line of each.
	artists, albums := place(t, tt, "Show all artists"), place(t, tt, "Show all albums")
	if artists.Y <= card.Y+card.H || albums.Y <= artists.Y {
		t.Errorf("artists at %+v and albums at %+v, the card at %+v: want them under it in that order", artists, albums, card)
	}
	cols := s.cardColumns(24, cardGap)
	if !shows(tt, fmt.Sprintf("Lumen Atlas %02d", cols)) || shows(tt, fmt.Sprintf("Lumen Atlas %02d", cols+1)) {
		t.Errorf("All's albums are not one line of %d: %q", cols, tt.Texts())
	}
	a, b := place(t, tt, "Lumen Atlas 01"), place(t, tt, fmt.Sprintf("Lumen Atlas %02d", cols))
	if a.Y != b.Y {
		t.Errorf("the albums are on two lines: %+v and %+v", a, b)
	}
	// No playlist matched: the word is the tab's alone.
	if n := times(tt, "Playlists"); n != 1 {
		t.Errorf("%d \"Playlists\" with no playlist found, want the tab's one: %q", n, tt.Texts())
	}
	if n := times(tt, "Albums"); n != 2 {
		t.Errorf("%d \"Albums\", want the tab's and the heading's: %q", n, tt.Texts())
	}
}

// "Show all" is the kind's tab, opened at its top, and stands only where
// the tab has more than All shows.
func TestSearchShowAllIsTheKindsTab(t *testing.T) {
	// 1600 wide holds the five albums in a line (aria.fm-0hrx.34).
	_, tt, _ := openSearch(t, 1600, 800)
	// One track, one artist, one playlist and a line of albums answer
	// "night": everything is on All already.
	typeSearch(tt, "night", searchDebounce)
	for _, want := range []string{"Top result", "Night Terror", "Night Shift"} {
		if !shows(tt, want) {
			t.Fatalf("no %q on All: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Show all") {
		t.Errorf("\"Show all\" where All shows everything: %q", tt.Texts())
	}
	if n := times(tt, "Playlists"); n != 2 {
		t.Errorf("%d \"Playlists\" with one found, want the tab's and the heading's", n)
	}

	s, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "lumen", searchDebounce)
	p := searchOf(s)
	// From the bottom of All, where the tabs are out of sight.
	field := place(t, tt, "Clear search")
	p.list.ScrollToEnd()
	settle(tt)
	// Out of view: v0.11 gave a thing scrolled away no area; a 1.0 list
	// keeps a few rows made past its edges, where they stand above the
	// window (aria.fm-gt8g).
	if at := place(t, tt, "Clear search"); at.H != 0 && at.Y+at.H > 0 {
		t.Fatalf("All is not scrolled away from its top: the field is at %+v", at)
	}
	tap(t, tt, "Show all albums")
	if p.kind != "album" {
		t.Fatalf("\"Show all albums\" opened %q", p.kind)
	}
	if at := place(t, tt, "Clear search"); at != field || !shows(tt, "Lumen Atlas 01") || shows(tt, "Top result") {
		t.Errorf("the Albums tab did not open at its top: the field is at %+v, was %+v: %q", at, field, tt.Texts())
	}
	for kind, label := range map[string]string{"track": "Show all tracks", "artist": "Show all artists"} {
		tap(t, tt, "All")
		tap(t, tt, label)
		if p.kind != kind {
			t.Errorf("%q opened %q", label, p.kind)
		}
	}
}

// The provider ranks each kind on its own, so which kind is the top
// result is a rule: the name typed, then the name begun, then the first
// kind that has anything, an artist before a track before an album before
// a playlist.
func TestSearchTopResultRule(t *testing.T) {
	artist := func(n string) []types.Artist { return []types.Artist{{Name: n}} }
	track := func(n string) []types.Track { return []types.Track{{Name: n}} }
	album := func(n string) []types.Album { return []types.Album{{Name: n}} }
	playlist := func(n string) []types.Playlist { return []types.Playlist{{Name: n}} }
	for _, c := range []struct {
		name, query string
		g           groupedResults
		want        string
	}{
		{"nothing found", "night", groupedResults{}, ""},
		{"the name typed, an artist first", "night", groupedResults{artists: artist("Night"), tracks: track("Night"), albums: album("Night"), playlists: playlist("Night")}, "artist"},
		{"the name typed is a track's", "night terror", groupedResults{artists: artist("Night Verses"), tracks: track("Night Terror"), albums: album("Nightjar")}, "track"},
		{"the name typed is an album's", "nightjar", groupedResults{artists: artist("Night Verses"), tracks: track("Night Terror"), albums: album("Nightjar")}, "album"},
		{"the name typed is a playlist's", "night shift", groupedResults{artists: artist("Night Verses"), tracks: track("Night Terror"), playlists: playlist("Night Shift")}, "playlist"},
		{"a track before an album of its name", "eden", groupedResults{tracks: track("Eden"), albums: album("Eden"), playlists: playlist("Eden")}, "track"},
		{"an album before a playlist of its name", "eden", groupedResults{albums: album("Eden"), playlists: playlist("Eden")}, "album"},
		{"case, spaces and accents are not a difference", "  beyonce ", groupedResults{artists: artist("Someone"), albums: album("BEYONCÉ")}, "album"},
		{"only a kind's first result counts", "eden", groupedResults{artists: artist("Someone"), tracks: []types.Track{{Name: "Other"}, {Name: "Eden"}}}, "artist"},
		{"the name begun, an artist first", "nigh", groupedResults{artists: artist("Night Verses"), tracks: track("Night Terror")}, "artist"},
		{"the name begun is a track's alone", "night t", groupedResults{artists: artist("Night Verses"), tracks: track("Night Terror")}, "track"},
		{"a name typed before a name begun", "night", groupedResults{artists: artist("Night Verses"), albums: album("Night")}, "album"},
		{"no name like it: the first artist", "zz", groupedResults{artists: artist("A"), tracks: track("B"), albums: album("C"), playlists: playlist("D")}, "artist"},
		{"no artist: the first track", "zz", groupedResults{tracks: track("B"), albums: album("C"), playlists: playlist("D")}, "track"},
		{"no track either: the first album", "zz", groupedResults{albums: album("C"), playlists: playlist("D")}, "album"},
		{"playlists alone", "zz", groupedResults{playlists: playlist("D")}, "playlist"},
	} {
		if got := searchTopKind(&c.g, c.query); got != c.want {
			t.Errorf("%s: the top result of %q is %q, want %q", c.name, c.query, got, c.want)
		}
	}
}

// The top result opens as its own kind does: an artist's page, and a
// track plays in its album. Its card says what it is and whose.
func TestSearchTopResultOpens(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	if !shows(tt, "ARTIST") {
		t.Errorf("the top result does not say it is an artist: %q", tt.Texts())
	}
	if err := tt.RightClick("Top result: Night Verses"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Copy link to artist") {
		t.Errorf("the top result's menu is not the artist's: %q", tt.Texts())
	}
	asHandler(s, func() { s.closeMenu() })
	settle(tt)
	tap(t, tt, "Top result: Night Verses")
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-nightverses" {
		t.Fatalf("the top result went to %+v", r)
	}

	s, tt, _ = openSearch(t, 1280, 800)
	f := s.b.(*fixture)
	typeSearch(tt, "night terror", searchDebounce)
	shot(t, tt, "search-all-top-track-1280")
	if !shows(tt, "TRACK · VOWWS") {
		t.Errorf("the top result does not say whose track it is: %q", tt.Texts())
	}
	if err := tt.Click("Top result: Night Terror"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	req := f.lastPlay.Load()
	if req == nil || !strings.HasSuffix(req.OffsetURI, ":ct-5") || req.ContextURI == "" {
		t.Fatalf("the top result played %+v, want the track in its album", req)
	}
	if r := s.nav.current(); r.kind != "search" {
		t.Errorf("playing the top result left the page for %+v", r)
	}
}

// Enter in the field is the top result's click, for the answer to what is
// typed: pressed before that answer is in, it waits for it and for
// nothing else.
func TestSearchEnterOpensTheTopResult(t *testing.T) {
	s, tt, _ := openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	press(tt, ui.KeyEnter)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-nightverses" {
		t.Fatalf("Enter went to %+v, want the top result's artist", r)
	}

	// Typed and entered in one motion: nothing is asked inside the
	// debounce, and the top result opens when its answer is in.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	if r := s.nav.current(); r.kind != "search" {
		t.Fatalf("Enter with nothing asked yet went to %+v", r)
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-nightverses" {
		t.Fatalf("Enter before the answer went to %+v once it was in, want the top result's artist", r)
	}

	// With an older answer on screen, Enter is not for that answer's top
	// result: it waits for the one to what is typed now, a track, and
	// plays it.
	s, tt, _ = openSearch(t, 1280, 800)
	f := s.b.(*fixture)
	typeSearch(tt, "night", searchDebounce)
	tt.Type(" terror")
	settle(tt)
	press(tt, ui.KeyEnter)
	if r := s.nav.current(); r.kind != "search" || f.lastPlay.Load() != nil {
		t.Fatalf("Enter opened the answer before: went to %+v, played %+v", r, f.lastPlay.Load())
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if req := f.lastPlay.Load(); req == nil || !strings.HasSuffix(req.OffsetURI, ":ct-5") {
		t.Fatalf("Enter played %+v, want the top result's track", req)
	}
	if r := s.nav.current(); r.kind != "search" {
		t.Errorf("playing the top result left the page for %+v", r)
	}

	// Typing on drops it: what was entered is not what is there now.
	s, tt, _ = openSearch(t, 1280, 800)
	f = s.b.(*fixture)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	tt.Type(" terror")
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || f.lastPlay.Load() != nil || !shows(tt, "Top result: Night Terror") {
		t.Errorf("Enter outlived the typing after it: went to %+v, played %+v", r, f.lastPlay.Load())
	}
	// So does leaving All, though All is back before the answer.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	p := searchOf(s)
	if !p.enter {
		t.Fatal("Enter was not kept for the answer")
	}
	for _, tab := range []string{"ARTISTS", "All"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	asHandler(s, func() { p.refocus = true })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || !shows(tt, "Top result: Night Verses") {
		t.Errorf("Enter outlived the tab picked after it: went to %+v", r)
	}
	// And leaving the field.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyTab)
	p = searchOf(s)
	if p.focused {
		t.Fatal("Tab left the focus in the field")
	}
	asHandler(s, func() { p.refocus = true })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || !shows(tt, "Top result: Night Verses") {
		t.Errorf("Enter outlived the focus leaving the field: went to %+v", r)
	}
	// And leaving the page: coming back to it opens nothing.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	asHandler(s, func() { s.nav.reset("library") })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	asHandler(s, func() { s.nav.reset("search") })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || !shows(tt, "Top result: Night Verses") {
		t.Errorf("Enter outlived the page being left: went to %+v: %q", r, tt.Texts())
	}
	// Or to it from a page opened over it.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	asHandler(s, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "album" {
		t.Errorf("Enter opened %+v from under the album's page", r)
	}
	asHandler(s, func() { s.nav.back() })
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if r := s.nav.current(); r.kind != "search" {
		t.Errorf("Enter outlived a page opened over Search: went to %+v", r)
	}
	// One character is no query, and Enter on it waits for none.
	s, tt, _ = openSearch(t, 1280, 800)
	tt.Type("n")
	settle(tt)
	press(tt, ui.KeyEnter)
	settle(tt)
	if searchOf(s).enter {
		t.Error("Enter on one character is kept")
	}

	// Nothing found, nothing opened, and nothing kept for the next query.
	s, tt, _ = openSearch(t, 1280, 800)
	f = s.b.(*fixture)
	typeSearch(tt, "zzz", searchDebounce)
	press(tt, ui.KeyEnter)
	if r := s.nav.current(); r.kind != "search" || f.lastPlay.Load() != nil || searchOf(s).enter {
		t.Errorf("Enter on no results went to %+v, played %+v, kept %v", r, f.lastPlay.Load(), searchOf(s).enter)
	}
	// On a kind's own tab there is no top result, and Enter opens none.
	s, tt, _ = openSearch(t, 1280, 800)
	typeSearch(tt, "night", searchDebounce)
	tap(t, tt, "ARTISTS")
	p = searchOf(s)
	asHandler(s, func() { p.refocus = true })
	settle(tt)
	if !p.focused {
		t.Fatal("the field did not take the focus back")
	}
	press(tt, ui.KeyEnter)
	if r := s.nav.current(); r.kind != "search" || p.kind != "artist" {
		t.Errorf("Enter on the Artists tab went to %+v, tab %q", r, p.kind)
	}
	// Nor is it kept for All.
	tap(t, tt, "All")
	if r := s.nav.current(); r.kind != "search" {
		t.Errorf("Enter on the Artists tab opened %+v once All was back", r)
	}
}

// A search that fails has no top result, and Enter does not wait for the
// next one that works.
func TestSearchEnterIsDroppedWhenTheSearchFails(t *testing.T) {
	s, tt, _ := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.fail(true, "Search") })
	asHandler(s, func() { s.nav.reset("search") })
	settle(tt)
	tt.Type("night")
	settle(tt)
	press(tt, ui.KeyEnter)
	p := searchOf(s)
	if !p.enter {
		t.Fatal("Enter was not kept for the answer")
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	settle(tt)
	if p.enter || p.have {
		t.Fatalf("after the failure Enter is kept: %v, results %v", p.enter, p.have)
	}
}

// Narrow, the tracks stand under the top result, and the parts keep their
// order.
func TestSearchAllStacksWhenNarrow(t *testing.T) {
	_, tt, _ := openSearch(t, 640, 800)
	typeSearch(tt, "lumen", searchDebounce)
	shot(t, tt, "search-all-640")
	card, first := place(t, tt, "Top result: Lumen Choir 01"), place(t, tt, "Lumen 01")
	if first.Y < card.Y+card.H {
		t.Errorf("at 640 the first track is at %+v, the card at %+v: want the tracks under it", first, card)
	}
	// Each part is under the one before it, none over another.
	fourth, artists := place(t, tt, "Lumen 04"), place(t, tt, "Show all artists")
	if tracks := place(t, tt, "Show all tracks"); tracks.Y < card.Y+card.H || first.Y < tracks.Y+tracks.H || artists.Y < fourth.Y+fourth.H {
		t.Errorf("at 640 the card ends at %v, Tracks is at %+v, its rows from %+v to %+v, Artists at %+v",
			card.Y+card.H, tracks, first, fourth, artists)
	}
	_, tt, _ = openSearch(t, 1600, 900)
	typeSearch(tt, "lumen", searchDebounce)
	shot(t, tt, "search-all-1600")
	card, first = place(t, tt, "Top result: Lumen Choir 01"), place(t, tt, "Lumen 01")
	if card.W != searchTopWidth || first.X < card.X+card.W {
		t.Errorf("at 1600 the card is at %+v and the first track at %+v", card, first)
	}
}

// On its own tab a kind's list reads on as it is scrolled, a page at a
// time, each result once and in the provider's order, and stops asking at
// the end.
func TestSearchTabReadsOnAsItIsScrolled(t *testing.T) {
	s, tt, calls := openSearch(t, 1280, 800)
	typeSearch(tt, "lumen", searchDebounce)
	p := searchOf(s)
	called(calls)
	tap(t, tt, "TRACKS")
	if got := searchCalls(calls); !reflect.DeepEqual(got, []string{"search:track:0"}) {
		t.Fatalf("the Tracks tab asked for %q, want its first page", got)
	}
	read := func() groupedResults {
		res, _, _ := s.searchList(p, "lumen", p.kind)
		return res
	}
	if n := len(read().tracks); n != searchPageSize {
		t.Fatalf("%d tracks at the top, want a page of %d", n, searchPageSize)
	}
	p.list.ScrollToEnd()
	arrive(tt)
	shot(t, tt, "search-tracks-second-page-1280")
	if n := len(read().tracks); n != 2*searchPageSize {
		t.Fatalf("%d tracks at the end of the first page, want %d", n, 2*searchPageSize)
	}
	p.list.ScrollToEnd()
	arrive(tt)
	p.list.ScrollToEnd()
	arrive(tt)
	p.list.ScrollToEnd()
	arrive(tt)
	tracks := read().tracks
	if len(tracks) != 45 {
		t.Fatalf("%d tracks at the end, want all 45", len(tracks))
	}
	for i := range tracks {
		if want := fmt.Sprintf("Lumen %02d", i+1); tracks[i].Name != want {
			t.Fatalf("track %d is %q, want %q", i, tracks[i].Name, want)
		}
	}
	if !shows(tt, "Lumen 45") {
		t.Errorf("the last track is not at the end of the list: %q", tt.Texts())
	}
	if got := searchCalls(calls); !reflect.DeepEqual(got, []string{"search:track:20", "search:track:40"}) {
		t.Errorf("reading on asked for %q, want the second and third pages once each", got)
	}

	// The cards read on the same way, a line of them a row of the list.
	p.list.ScrollTo(0, style.Start)
	settle(tt)
	tap(t, tt, "All")
	// A page of albums is four lines, which is no further from its end
	// than the list reads ahead: the second page is asked for at once.
	tap(t, tt, "ALBUMS")
	p.list.ScrollToEnd()
	arrive(tt)
	p.list.ScrollToEnd()
	arrive(tt)
	shot(t, tt, "search-albums-end-1280")
	albums := read().albums
	if len(albums) != 27 || albums[26].Name != "Lumen Atlas 27" {
		t.Fatalf("%d albums at the end, want all 27 in order", len(albums))
	}
	// The last line is short and keeps its columns.
	cols := s.cardColumns(24, cardGap)
	last, over := place(t, tt, "Lumen Atlas 27"), place(t, tt, fmt.Sprintf("Lumen Atlas %02d", 27-cols))
	if last.X != over.X || last.W != over.W || last.Y <= over.Y {
		t.Errorf("the last album is at %+v, the one over it at %+v", last, over)
	}
	if got := searchCalls(calls); !reflect.DeepEqual(got, []string{"search:album:0", "search:album:20"}) {
		t.Errorf("the Albums tab asked for %q, want its two pages once each", got)
	}
}

// A provider may serve fewer to a page than it was asked for. The next
// page begins where its answer says, not a page's worth on: nothing is
// skipped.
func TestSearchTabFollowsTheProvidersPages(t *testing.T) {
	s, tt, calls := openSearch(t, 1280, 800)
	f := s.b.(*fixture)
	f.searchServes = 10
	typeSearch(tt, "lumen", searchDebounce)
	p := searchOf(s)
	called(calls)
	tap(t, tt, "ARTISTS")
	for range 6 {
		p.list.ScrollToEnd()
		arrive(tt)
	}
	res, loading, more := s.searchList(p, "lumen", "artist")
	if loading || more || len(res.artists) != 23 {
		t.Fatalf("%d artists (loading %v, more %v), want all 23", len(res.artists), loading, more)
	}
	for i := range res.artists {
		if want := fmt.Sprintf("Lumen Choir %02d", i+1); res.artists[i].Name != want {
			t.Fatalf("artist %d is %q, want %q", i, res.artists[i].Name, want)
		}
	}
	if got := searchCalls(calls); !reflect.DeepEqual(got, []string{"search:artist:0", "search:artist:10", "search:artist:20"}) {
		t.Errorf("the tab asked for %q, want the pages the provider named", got)
	}
}

// A page that fails leaves what was read, says so once, and is not asked
// for again by the frames that follow.
func TestSearchTabKeepsWhatItHasWhenAPageFails(t *testing.T) {
	s, tt, calls := openSearch(t, 1280, 800)
	f := s.b.(*fixture)
	typeSearch(tt, "lumen", searchDebounce)
	p := searchOf(s)
	tap(t, tt, "TRACKS")
	called(calls)
	f.searchErr = errors.New("503: upstream")
	p.list.ScrollToEnd()
	arrive(tt)
	arrive(tt)
	if !tt.HasText("Could not load more results") {
		t.Errorf("the failure was not said: %q", tt.Texts())
	}
	p.list.ScrollToEnd()
	arrive(tt)
	if !shows(tt, "Lumen 20") || shows(tt, "Lumen 21") {
		t.Errorf("after the failure the list is not its first page: %q", tt.Texts())
	}
	if got := searchCalls(calls); !reflect.DeepEqual(got, []string{"search:track:20"}) {
		t.Errorf("the failed page was asked for %q, want once", got)
	}
	if n := len(s.toasts.items); n != 1 {
		t.Errorf("%d toasts for one failure", n)
	}
	// Said once: the toast goes, and the failure that stands is not said
	// again.
	tt.Advance(2 * toastStickyTTL)
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	if tt.HasText("Could not load more results") || len(s.toasts.items) != 0 {
		t.Errorf("the failure is said again after its toast went: %q", tt.Texts())
	}
	if got := searchCalls(calls); len(got) != 0 {
		t.Errorf("the failed page was asked for again by the frames after it: %q", got)
	}
	// Nor does the list go on asking for a page after the one it could
	// not have: it waits at its end for nothing.
	if p.pages["track"] != 2 {
		t.Errorf("after the failure the tab wants %d pages, not the two it asked for", p.pages["track"])
	}
}

// A new query reads every kind from its start: the pages of the one before
// are not its pages.
func TestSearchNewQueryStartsItsListsOver(t *testing.T) {
	s, tt, calls := openSearch(t, 1280, 800)
	typeSearch(tt, "lumen", searchDebounce)
	p := searchOf(s)
	tap(t, tt, "TRACKS")
	p.list.ScrollToEnd()
	arrive(tt)
	if p.pages["track"] < 2 {
		t.Fatalf("the Tracks tab did not read on: pages %v", p.pages)
	}
	p.list.ScrollTo(0, style.Start)
	settle(tt)
	asHandler(s, func() { p.refocus = true })
	settle(tt)
	called(calls)
	// What is typed is not asked for until the typing stops, of the
	// tab's own list either.
	tt.Type(" atlas")
	settle(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("inside the debounce the page asked for %q", got)
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	if p.sent != "lumen atlas" || p.of != "lumen atlas" {
		t.Fatalf("sent %q, showing the answer to %q", p.sent, p.of)
	}
	if p.pages["track"] > 1 {
		t.Errorf("the new query kept the old one's pages: %v", p.pages)
	}
	if got := called(calls); !reflect.DeepEqual(got, []string{"search", "search:track:0"}) {
		t.Errorf("the new query asked for %q, want its search and then the tab's first page", got)
	}
}

// A kind the search found nothing of has no list of its own to ask for.
func TestSearchTabWithNothingAsksNothing(t *testing.T) {
	_, tt, calls := openSearch(t, 1280, 800)
	typeSearch(tt, "lumen", searchDebounce)
	called(calls)
	tap(t, tt, "PLAYLISTS")
	if !shows(tt, "No playlists for “lumen”") {
		t.Errorf("the Playlists tab: %q", tt.Texts())
	}
	if got := searchCalls(calls); len(got) != 0 {
		t.Errorf("a tab with nothing asked for %q", got)
	}
}

// Whose a playlist is goes by the listener, who may not be known when a
// tab's page is put together: once they are, the pages in hand are the
// listener's too.
func TestSearchTabLearnsWhoseThePlaylistsAre(t *testing.T) {
	own := fixtureCatalogPlaylists[0]
	own.OwnedByListener = true
	t.Cleanup(func() { own.OwnedByListener = false })
	s, tt, b := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.fail(true, "GetCurrentUserID") })
	asHandler(s, func() { s.nav.reset("search") })
	settle(tt)
	typeSearch(tt, "night", searchDebounce)
	tap(t, tt, "PLAYLISTS")
	p := searchOf(s)
	if rd := p.read["playlist"]; rd == nil || rd.pages != 1 || len(rd.res.playlists) != 1 || rd.res.playlists[0].Owner.ID != "" {
		t.Fatalf("with no listener known the tab read %+v", rd)
	}
	b.fail(false, "GetCurrentUserID")
	asHandler(s, func() { s.forget("user:id") })
	arrive(tt)
	rd := p.read["playlist"]
	if rd == nil || rd.pages != 1 || len(rd.res.playlists) != 1 || rd.res.playlists[0].Owner.ID != "listener" {
		t.Fatalf("with the listener known the tab reads %+v, want their playlist theirs", rd)
	}
	if n := b.count("Search"); n != 2 {
		t.Errorf("%d searches, want the query's and the tab's first page, neither asked again", n)
	}
}
