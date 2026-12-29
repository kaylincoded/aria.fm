package window

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// typeFilter puts text in the Library's filter and lets the 120ms pause
// run out, as a listener typing does.
func typeFilter(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Click("Filter library"); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
	tt.Advance(filterDebounce * 2)
	settle(tt)
}

// The three tabs past Songs show their cards, and the header's subtitle
// counts what the tab holds.
func TestLibraryTabsShowTheirCards(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	for _, tab := range []struct{ label, caption, card string }{
		{"ALBUMS", "14 albums", "Take Me Back To Eden"},
		{"ARTISTS", "12 artists", "Holding Absence"},
		{"PLAYLISTS", "8 playlists", "Slowcore Sunday"},
	} {
		if err := tt.Click(tab.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.HasText(tab.caption) {
			t.Errorf("%s: no caption %q among %q", tab.label, tab.caption, tt.Texts())
		}
		if !tt.HasText(tab.card) {
			t.Errorf("%s: no card %q among %q", tab.label, tab.card, tt.Texts())
		}
	}
	if s.tab != "playlists" {
		t.Errorf("tab is %q", s.tab)
	}
}

// A card opens its entity, having handed the page a hint to paint with.
func TestAlbumCardNavigates(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1200, false)
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Ohms"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != "al-saved-8" {
		t.Fatalf("the card went to %+v", r)
	}
	if h := s.peekHintAlbum("al-saved-8"); h == nil || h.Name != "Ohms" {
		t.Errorf("no album hint for the page to paint with: %+v", h)
	}
}

// A right-click on a card opens that entity's menu.
func TestArtistCardMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 1200, false)
	if err := tt.Click("ARTISTS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.RightClick("Chelsea Wolfe"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Follow", "Start radio", "Go to radio", "Copy link to artist"} {
		if !tt.HasText(want) {
			t.Errorf("the artist menu lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Follow"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if saved, _ := s.isSaved(libArtist, "ar-chelsea-wolfe"); !saved {
		t.Error("Follow didn't mark the artist followed")
	}
	if got := next(t, calls); got != "follow" {
		t.Errorf("Follow called %q", got)
	}
}

// The filter scopes every tab at once: the caption counts the matches, a
// tab it matches nothing in dims, and the Songs pool reaches past the
// pages the list has streamed.
func TestFilterScopesEveryTab(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	typeFilter(t, tt, "eden")
	if s.songs.filterQ != "eden" {
		t.Fatalf("the query settled as %q", s.songs.filterQ)
	}
	if n := s.matchCount("albums"); n != 1 {
		t.Errorf("albums matched %d, want 1", n)
	}
	if n := s.matchCount("artists"); n != 0 {
		t.Errorf("artists matched %d, want 0", n)
	}
	// Songs: the filter matches the whole collection, not just the first
	// page the list streamed.
	if n := s.matchCount("songs"); n != 0 {
		t.Errorf("songs matched %d, want 0", n)
	}
	if !tt.HasText("0 of 412 tracks") {
		t.Errorf("no match caption among %q", tt.Texts())
	}
	// Zero matches is a fork, not a dead end.
	if !tt.HasText("Nothing in your library for “eden”") || !tt.HasText("Search the catalog instead") {
		t.Errorf("no NoMatches among %q", tt.Texts())
	}
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("1 of 14 albums") || !tt.HasText("Take Me Back To Eden") {
		t.Errorf("filtered albums: %q", tt.Texts())
	}
	if tt.HasText("the record") {
		t.Error("an album the filter doesn't match is still on screen")
	}
}

// The filter reaches past the streamed pages, and folds diacritics as the
// 0.8.x app did.
func TestFilterMatchesTheWholeCollectionAndFolds(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// "Zephyr" tracks live past the first page of 50.
	typeFilter(t, tt, "zephyr")
	if n := s.matchCount("songs"); n == 0 {
		t.Fatalf("the filter saw only the streamed page: %d matches of %d held", n, len(s.songs.tracks))
	}
	if !tt.HasText("Zephyr Hymn") {
		t.Errorf("no match row among %q", tt.Texts())
	}
	s.clearFilter()
	retouch(s)
	settle(tt)
	typeFilter(t, tt, "beyonce")
	if n := s.matchCount("artists"); n != 1 {
		t.Errorf("a typed \"beyonce\" matched %d artists, want Beyoncé", n)
	}
	s.clearFilter()
	retouch(s)
	settle(tt)
	typeFilter(t, tt, "lo spirit")
	if n := s.matchCount("artists"); n != 1 {
		t.Errorf("a typed \"lo spirit\" matched %d artists, want Lø Spirit", n)
	}
}

// "/" focuses the filter, and Escape clears it before it gives the focus
// back.
func TestFilterShortcuts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Fatal("\"/\" didn't focus the filter")
	}
	tt.Type("ember")
	settle(tt)
	if s.songs.filter != "ember" {
		t.Fatalf("the field holds %q", s.songs.filter)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.songs.filter != "" {
		t.Errorf("Escape left %q in the field", s.songs.filter)
	}
	if !tt.Focused("Filter library") {
		t.Error("the first Escape gave the focus away as well as clearing")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.Focused("Filter library") {
		t.Error("the second Escape kept the focus in the field")
	}
}

// The list pages as it scrolls: 50 tracks at rest, more once its end
// comes into view, and it stops at the total.
func TestSavedTracksPageAsTheListScrolls(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if got := len(s.songs.tracks); got != savedTracksPageSize {
		t.Fatalf("the Library opened with %d tracks, want %d", got, savedTracksPageSize)
	}
	for range 3 {
		s.libraryLists().songsList.ScrollTo(len(s.songs.tracks)-1, style.End)
		retouch(s)
		settle(tt)
	}
	if got := len(s.songs.tracks); got <= savedTracksPageSize {
		t.Fatalf("scrolling to the end paged nothing: %d tracks", got)
	}
	if s.songs.offset != len(s.songs.tracks) {
		t.Errorf("cursor %d against %d rows", s.songs.offset, len(s.songs.tracks))
	}
	// The windowed list builds the rows in view, not the whole collection.
	if n := len(tt.Texts()); n > 400 {
		t.Errorf("%d texts on screen: the list built more than it shows", n)
	}
}

// A track the listener unlikes leaves the list, and the total with it.
func TestUnlikedTrackLeavesTheList(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	before, total := len(s.songs.tracks), s.songs.total
	if err := tt.Click("Remove from Liked Songs"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := len(s.songs.tracks); got != before-1 {
		t.Errorf("%d rows after unliking, want %d", got, before-1)
	}
	if s.songs.total != total-1 {
		t.Errorf("total %d, want %d", s.songs.total, total-1)
	}
	// "Sleeptalk" is also an album name on the rows below, so the row is
	// gone when its track is, not when its title leaves the screen.
	for i := range s.songs.tracks {
		if s.songs.tracks[i].ID == fixtureSongs[0].ID {
			t.Fatalf("%q is still in the list at %d", fixtureSongs[0].Name, i)
		}
	}
}

// Shuffling a filtered Songs tab plays the matches themselves: the
// filtered set has no context URI.
func TestShuffleMatchesPlaysTheMatches(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	typeFilter(t, tt, "hollow")
	if s.matchCount("songs") == 0 {
		t.Fatal("nothing matched to shuffle")
	}
	if !tt.HasText("Shuffle matches") {
		t.Fatalf("no Shuffle matches button among %q", tt.Texts())
	}
	if err := tt.Click("Shuffle matches"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "play-uris" {
		t.Errorf("Shuffle matches called %q", got)
	}
	settle(tt)
	if s.songs.shuffling {
		t.Error("the button is still spinning after the play landed")
	}
}

// Switching tabs starts the new tab at its top, as all four share one
// scroller, as they did in the 0.8.x app.
func TestTabSwitchScrollsToTop(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.libraryLists().songsList.ScrollTo(40, style.Start)
	retouch(s)
	settle(tt)
	if first, _ := s.libraryLists().songsList.Visible(); first == 0 {
		t.Fatal("the Songs list didn't scroll")
	}
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The grid's rows are not ListState rows in 1.0: its ScrollState is
	// where the tab stands, scrolled down a few rows of cards here
	// (aria.fm-gt8g).
	s.tabList("albums").ScrollTo(0, 600)
	retouch(s)
	settle(tt)
	if s.tabList("albums").Y() == 0 {
		t.Fatal("the Albums grid didn't scroll")
	}
	if err := tt.Click("Songs"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if y := s.tabList("albums").Y(); y != 0 {
		t.Errorf("the Albums tab came back at Y %v, want its top", y)
	}
}

// TestLibraryTabScreenshots writes each tab at the widths the grid changes
// column count at into $ARIA_SHOTS, for looking at.
func TestLibraryTabScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		for _, tab := range []string{"songs", "albums", "artists", "playlists"} {
			s, tt, _ := newTestShell(t, sz.w, sz.h, false)
			s.tab = tab
			retouch(s)
			settle(tt)
			tt.Advance(time.Second)
			shot(t, tt, fmt.Sprintf("library-%s-%d", tab, sz.w))
		}
	}
	// The filter's two ends: matches, and the fork out of zero matches.
	for _, q := range []struct{ name, text string }{{"matches", "ember"}, {"nomatches", "zzzz"}} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		s.songs.filter = q.text
		retouch(s)
		tt.Advance(filterDebounce * 2)
		settle(tt)
		shot(t, tt, "library-filter-"+q.name)
		s.tab = "albums"
		retouch(s)
		settle(tt)
		shot(t, tt, "library-filter-albums-"+q.name)
	}
}

// The empty states each tab shows with nothing in it.
func TestLibraryEmptyStates(t *testing.T) {
	for _, tab := range []struct{ name, title string }{
		{"songs", "No saved tracks yet"},
		{"albums", "No saved albums"},
		{"artists", "Not following anyone yet"},
		{"playlists", "No playlists"},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		emptyLibrary(s)
		retouch(s)
		s.tab = tab.name
		retouch(s)
		settle(tt)
		if !tt.HasText(tab.title) {
			t.Errorf("%s empty: no %q among %q", tab.name, tab.title, tt.Texts())
		}
		shot(t, tt, "library-empty-"+tab.name)
	}
}

// emptyLibrary is a listener who has saved nothing: every whole-library
// cache loaded and empty.
func emptyLibrary(s *Shell) {
	s.songs.tracks, s.songs.total = nil, 0
	s.cache["user:albums"] = &loaded{v: []types.Album{}, done: true}
	retouch(s)
	s.cache["user:artists"] = &loaded{v: []types.Artist{}, done: true}
	retouch(s)
	s.cache["user:playlists"] = &loaded{v: []types.Playlist{}, done: true}
	retouch(s)
}

// A tab keeps its place under a page opened over the Library and comes
// back to it on Back: the Songs list at its row, a grid tab at its offset
// (aria.fm-gt8g: v0.11's ListState held it, 1.0's ScrollState does).
func TestLibraryKeepsItsPlaceUnderAnotherPage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.libraryLists().songsList.ScrollTo(40, style.Start)
	settle(tt)
	y := s.songs.list.Y()
	if y == 0 {
		t.Fatal("the Songs list didn't scroll")
	}
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	restPage(tt)
	s.nav.back()
	retouch(s)
	restPage(tt)
	if got := s.songs.list.Y(); got != y {
		t.Errorf("back on Songs the list is at Y %v, was %v", got, y)
	}
	if first, _ := s.libraryLists().songsList.Visible(); first == 0 {
		t.Error("back on Songs the list is at its top")
	}
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.tabList("albums").ScrollTo(0, 600)
	settle(tt)
	gy := s.tabList("albums").Y()
	if gy == 0 {
		t.Fatal("the Albums grid didn't scroll")
	}
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	restPage(tt)
	s.nav.back()
	retouch(s)
	restPage(tt)
	if got := s.tabList("albums").Y(); got != gy {
		t.Errorf("back on Albums the grid is at Y %v, was %v", got, gy)
	}
}

// A session's end replaces Liked Songs, places and all (resetSession), while
// the Library is the page in front: the Songs list goes on with places of
// its own, and the next revision reads no ScrollState that was never made
// (aria.fm-gt8g).
func TestLibraryOutlivesASessionReset(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.post(func() {
		s.resetSession()
		s.touch()
	})
	settle(tt)
	s.post(func() {
		s.songs.total++ // any write: a revision after the reset
		s.touch()
	})
	settle(tt)
	if s.songs.list == nil || s.libraryLists().songsList == nil {
		t.Fatal("after the reset the Songs tab has no list")
	}
	s.libraryLists().songsList.ScrollTo(3, style.Start)
	settle(tt)
	if s.songs.list.Y() == 0 && len(s.songs.tracks) > 10 {
		t.Error("after the reset the Songs list scrolls a ScrollState it doesn't keep")
	}
}

// A listener's first visit goes from the skeleton to what the tab has to
// say, in the one list, and it has to be somewhere to read: with nothing
// saved it was laid out 0 wide, a letter to a line (aria.fm-gq6v).
func TestSongsTabSaysWhyItIsEmptyAfterLoading(t *testing.T) {
	for _, c := range []struct {
		name, text string
		end        func(p *likedSongs)
	}{
		{"empty", "No saved tracks yet", func(p *likedSongs) { p.loaded = true }},
		{"failed", "Couldn't load your library.", func(p *likedSongs) { p.failed = true }},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		p := &s.songs
		p.tracks, p.total, p.loaded, p.loading = nil, 0, false, true
		retouch(s)
		settle(tt)
		p.loading = false
		c.end(p)
		retouch(s)
		settle(tt)
		shot(t, tt, "library-loading-to-"+c.name)
		r, ok := tt.Find(c.text)
		if !ok || r.W < 100 || r.H > 40 {
			t.Errorf("%s: %q is at %+v, %v", c.name, c.text, r, ok)
		}
	}
}
