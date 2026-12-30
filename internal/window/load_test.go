package window

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// load() and a fetch that fails (aria.fm-i24e.19.1). lib/entityCache evicts
// a rejection "so subsequent visits retry rather than re-serving the
// failure", lib/userContext leaves a failed list unloaded "so a later
// ensure retries", and SearchPage asks on every debounce. Each test counts
// the calls: a failure is shown to the page that asked without being asked
// for again on every frame, and is asked for again by the next visit.

// The rule itself: whoever asks on every frame gets one fetch and its
// failure; an asker that wasn't asking a frame ago gets a fetch of its own,
// which the first one shares instead of starting another.
func TestFailedLoadIsRefetchedForANewAskerOnly(t *testing.T) {
	RegisterFonts()
	discardUpdates()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	var fetches atomic.Int32
	// mounted are the askers showing, each asking again after every
	// write as a page's binding does (v0.11: on every frame, as a page
	// drawn on every frame did); got is what each was last told. A test
	// write of mounted lands with the next settle's revision
	// (aria.fm-gt8g).
	mounted := map[string]bool{}
	type answer struct {
		done bool
		err  error
	}
	got := map[string]answer{}
	tt, start := newTesterNow(t, func() {
		s.view()
		ui.Effect(func() {
			s.follow()
			for _, who := range []string{"page", "menu"} {
				if !mounted[who] {
					continue
				}
				back := s.asking(who)
				_, done, err := load(s, "probe", func(Backend) (int, error) {
					fetches.Add(1)
					return 0, errUpstream
				})
				back()
				got[who] = answer{done, err}
			}
		})
	}, 1280, 800)
	fixtureOn(s, start, true)
	settle(tt)
	checksReactivity(t, tt)

	mounted["page"] = true
	frames(tt, 10)
	if a := got["page"]; !a.done || a.err == nil {
		t.Fatalf("the page isn't shown its failure: %+v", a)
	}
	if fetches.Load() != 1 {
		t.Fatalf("a page asking on every frame fetched %d times, want 1", fetches.Load())
	}
	// A second asker mounts: one more fetch, and the first asker rides it.
	mounted["menu"] = true
	poke(s, func() {})
	tt.Frame()
	if a := got["menu"]; a.done {
		t.Fatalf("a new asker was served the earlier asker's failure: %+v", a)
	}
	frames(tt, 10)
	if fetches.Load() != 2 {
		t.Fatalf("two askers on every frame fetched %d times, want 2", fetches.Load())
	}
	// The page goes away for a few frames and comes back: a mount.
	mounted["page"] = false
	frames(tt, 3)
	mounted["page"] = true
	poke(s, func() {})
	tt.Frame()
	if a := got["page"]; a.done {
		t.Fatalf("a page that came back was served its old failure: %+v", a)
	}
	frames(tt, 10)
	if fetches.Load() != 3 {
		t.Fatalf("fetched %d times, want 3", fetches.Load())
	}
}

// Album, artist and playlist pages: "This page could not be loaded." for the visit that
// failed, one request however long it is looked at, and a fresh request on
// the next visit.
func TestFailedDetailPageIsRetriedOnTheNextVisit(t *testing.T) {
	for _, tc := range []struct{ kind, id, call, failure string }{
		{"album", "al-0", "GetAlbum", "This page could not be loaded."},
		{"artist", "ar-dayseeker", "GetArtist", "This page could not be loaded."},
		{"playlist", "pl-1", "GetPlaylist", "This page could not be loaded."},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
			b.fail(true, tc.call)
			s.navigate(route{kind: tc.kind, id: tc.id})
			settle(tt)
			if !tt.HasText(tc.failure) {
				t.Fatalf("no failure state: %q", tt.Texts())
			}
			frames(tt, 10)
			if n := b.count(tc.call); n != 1 {
				t.Fatalf("%s was called %d times while the page showed its failure, want 1", tc.call, n)
			}
			b.fail(false, tc.call)
			s.nav.back()
			settle(tt)
			s.navigate(route{kind: tc.kind, id: tc.id})
			settle(tt)
			if tt.HasText(tc.failure) {
				t.Errorf("the second visit re-served the first visit's failure (%s called %d times)", tc.call, b.count(tc.call))
			}
			if n := b.count(tc.call); n != 2 {
				t.Errorf("%s was called %d times over two visits, want 2", tc.call, n)
			}
		})
	}
}

// A second copy of a page pushed over the first, which is still in the
// stack showing its failure, is a mount of its own.
func TestFailedPageStillInTheStackDoesNotHoldItsCopyBack(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
	b.fail(true, "GetAlbum")
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	s.navigate(route{kind: "artist", id: "ar-dayseeker"})
	settle(tt)
	b.fail(false, "GetAlbum")
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	if tt.HasText("This page could not be loaded.") {
		t.Errorf("the album pushed again shows the buried copy's failure (GetAlbum called %d times)", b.count("GetAlbum"))
	}
}

// A hover is a warm, and a warm that fails is nobody's failure: the pointer
// resting on the link asks once, the next hover asks again, and the page
// the link opens fetches for itself.
func TestFailedHoverWarmIsNotServedToThePage(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	al := s.st.track.Album
	s.forget("album:" + al.ID)
	base := b.count("GetAlbum")
	b.fail(true, "GetAlbum")
	link, ok := tt.Find("Go to album " + al.Name)
	if !ok {
		t.Fatal("no album link in the bar")
	}
	tt.MoveTo(ui.Point{X: link.X + link.W/2, Y: link.Y + link.H/2})
	settle(tt)
	frames(tt, 10)
	if n := b.count("GetAlbum") - base; n != 1 {
		t.Fatalf("a pointer resting on the link warmed the album %d times, want 1", n)
	}
	// Away and back: the next mouseenter warms again.
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	frames(tt, 3)
	tt.MoveTo(ui.Point{X: link.X + link.W/2, Y: link.Y + link.H/2})
	settle(tt)
	if n := b.count("GetAlbum") - base; n != 2 {
		t.Fatalf("hovering the link again warmed %d times in all, want 2", n)
	}
	// Still hovering, the backend recovers and the link is clicked.
	b.fail(false, "GetAlbum")
	tt.ClickAt(ui.Point{X: link.X + link.W/2, Y: link.Y + link.H/2})
	settle(tt)
	if got := s.nav.current(); got.kind != "album" || got.id != al.ID {
		t.Fatalf("the link opened %+v", got)
	}
	if tt.HasText("This page could not be loaded.") {
		t.Errorf("an album whose hover-warm failed opened as a page that could not be loaded (GetAlbum called %d times)", b.count("GetAlbum")-base)
	}
	// What a hovered link does, called as the hover calls it.
	s.forget("album:al-0")
	b.fail(true, "GetAlbum")
	s.warmAlbum("al-0")
	settle(tt)
	b.fail(false, "GetAlbum")
	s.nav.reset("library")
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	if tt.HasText("This page could not be loaded.") {
		t.Error("an album whose warm failed can't be opened once the backend is back")
	}
}

// A long album's second fetch and an artist's sections: a failure leaves
// them out for that visit, and the next visit asks again.
func TestFailedSectionsAreRetriedOnTheNextVisit(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
	sections := []string{"GetArtistTopTracks", "GetArtistAlbums", "GetArtistMonthlyListeners"}
	b.fail(true, sections...)
	s.navigate(route{kind: "artist", id: "ar-dayseeker"})
	settle(tt)
	if tt.HasText("Popular") {
		t.Fatalf("Popular drew without top tracks: %q", tt.Texts())
	}
	frames(tt, 10)
	for _, call := range sections {
		if n := b.count(call); n != 1 {
			t.Fatalf("%s was called %d times on one visit, want 1", call, n)
		}
	}
	b.fail(false, sections...)
	s.nav.back()
	settle(tt)
	s.navigate(route{kind: "artist", id: "ar-dayseeker"})
	settle(tt)
	if !tt.HasText("Popular") {
		t.Errorf("the second visit has no Popular section (top tracks asked %d times)", b.count("GetArtistTopTracks"))
	}
	if !strings.Contains(strings.Join(tt.Texts(), "|"), "monthly listeners") {
		t.Errorf("the second visit has no monthly listeners (asked %d times)", b.count("GetArtistMonthlyListeners"))
	}

	// al-1 and pl-1 hold more tracks than their first page.
	for _, tc := range []struct{ kind, id, call, key string }{
		{"album", "al-1", "GetAlbumTracksAll", "album-rest:al-1"},
		{"playlist", "pl-1", "GetPlaylistTracksAll", "playlist-rest:pl-1"},
	} {
		s.nav.reset("library")
		settle(tt)
		b.fail(true, tc.call)
		s.navigate(route{kind: tc.kind, id: tc.id})
		settle(tt)
		frames(tt, 10)
		if n := b.count(tc.call); n != 1 {
			t.Fatalf("%s was called %d times on one visit, want 1", tc.call, n)
		}
		b.fail(false, tc.call)
		s.nav.back()
		settle(tt)
		s.navigate(route{kind: tc.kind, id: tc.id})
		settle(tt)
		if e := s.cache[tc.key]; e == nil || !e.done || e.err != nil {
			t.Errorf("%s: the rest of the tracks never loaded on the second visit (%s called %d times)", tc.kind, tc.call, b.count(tc.call))
		}
	}
}

// Library ▸ Albums, Artists and Playlists: LibraryGrids.tsx draws the
// skeleton while its list isn't loaded and ensures on mount, so a tab that
// failed is a skeleton until it is picked again, which asks again. Staying
// on it asks nothing.
func TestFailedLibraryTabIsRetriedWhenItIsPickedAgain(t *testing.T) {
	lists := []string{"GetSavedAlbumsAll", "GetFollowedArtistsAll", "GetMyPlaylistsAll"}
	s, tt, b := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.fail(true, lists...) })
	// The Library warmed its tabs once the songs were in: three failures.
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("No saved albums") {
		t.Fatal("a failed fetch reads as an empty library")
	}
	if !tt.HasText("Saved albums") {
		t.Errorf("the caption isn't the unloaded one: %q", tt.Texts())
	}
	frames(tt, 10)
	// The warm, then the tab's own mount.
	if n := b.count("GetSavedAlbumsAll"); n != 2 {
		t.Fatalf("GetSavedAlbumsAll was called %d times with the tab left open, want 2", n)
	}
	b.fail(false, lists...)
	frames(tt, 5)
	if n := b.count("GetSavedAlbumsAll"); n != 2 {
		t.Fatalf("the tab asked again with nobody touching it (%d calls)", n)
	}
	for _, tab := range []string{"SONGS", "ALBUMS"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	if n := b.count("GetSavedAlbumsAll"); n != 3 {
		t.Errorf("picking the tab again made %d calls in all, want 3", n)
	}
	if !tt.HasText("14 albums") || !tt.HasText("Ohms") {
		t.Errorf("the Albums tab never showed its albums after the backend recovered: %q", tt.Texts())
	}
	// Artists failed at the warm and was never opened: its first mount asks.
	if err := tt.Click("ARTISTS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("12 artists") {
		t.Errorf("the Artists tab didn't load on its first mount: %q", tt.Texts())
	}
	// The palette ensures as it opens, and the track menu as it is built.
	if _, ok := peek[[]types.Playlist](s, "user:playlists"); ok {
		t.Fatal("the playlists loaded with nothing asking")
	}
	s.paletteOpen = true
	settle(tt)
	if _, ok := peek[[]types.Playlist](s, "user:playlists"); !ok {
		t.Errorf("opening the palette didn't ask for the playlists again (%d calls)", b.count("GetMyPlaylistsAll"))
	}
}

// Every track menu is an ensure of the listener's playlists and id: a
// fetch that failed for one menu is made again for the next, so "Add to
// playlist" fills and the listener's own playlists get Edit and Delete.
func TestFailedPlaylistListIsRetriedByTheNextMenu(t *testing.T) {
	calls := []string{"GetMyPlaylistsAll", "GetCurrentUserID"}
	s, tt, b := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.fail(true, calls...) })
	// On an album page, so the Library's own asks aren't in the count.
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	addTo := func() []menuItem {
		for _, it := range s.trackMenu(s.st.track) {
			if it.label == "Add to playlist" {
				return it.submenu
			}
		}
		t.Fatal("no Add to playlist")
		return nil
	}
	if sub := addTo(); len(sub) != 1 {
		t.Fatalf("submenu with the fetch failing: %d items", len(sub))
	}
	settle(tt)
	before := b.count("GetMyPlaylistsAll")
	b.fail(false, calls...)
	addTo() // the next menu asks again
	settle(tt)
	if n := b.count("GetMyPlaylistsAll") - before; n != 1 {
		t.Errorf("the next menu made %d GetMyPlaylistsAll calls, want 1", n)
	}
	if sub := addTo(); len(sub) < 3 {
		t.Errorf("after one failed fetch the Add to playlist submenu never fills: %d items", len(sub))
	}
	if _, ok := peek[string](s, "user:id"); !ok {
		t.Errorf("the listener's id was never asked for again (%d calls)", b.count("GetCurrentUserID"))
	}
}

// The Library filter's whole-library fetch: ensureAllSavedTracks runs on
// every change of the text, so the next keystroke asks again.
func TestFailedFilterFetchIsRetriedByTheNextKeystroke(t *testing.T) {
	_, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	b.fail(true, "GetSavedTracksAll")
	typeFilter(t, tt, "ze")
	frames(tt, 10)
	if n := b.count("GetSavedTracksAll"); n != 1 {
		t.Fatalf("GetSavedTracksAll was called %d times for one filter text, want 1", n)
	}
	b.fail(false, "GetSavedTracksAll")
	tt.Type("p")
	tt.Advance(filterDebounce * 2)
	settle(tt)
	if n := b.count("GetSavedTracksAll"); n != 2 {
		t.Errorf("the next keystroke made %d calls in all, want 2", n)
	}
}

// Search: a query whose request failed is sent again when it is typed
// again, and its failure is said again.
func TestFailedSearchIsSentAgainWhenRetyped(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	s.nav.reset("search")
	settle(tt)
	b.fail(true, "Search")
	typeSearch(tt, "night", searchDebounce)
	frames(tt, 10)
	if n := b.count("Search"); n != 1 {
		t.Fatalf("a failing search was sent %d times, want 1", n)
	}
	said := func() int {
		n := 0
		for _, it := range s.toasts.items {
			if strings.Contains(it.msg, "upstream") {
				n++
			}
		}
		return n
	}
	if said() != 1 {
		t.Fatalf("the failure was toasted %d times, want 1: %+v", said(), s.toasts.items)
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.toasts.items = nil
	typeSearch(tt, "night", searchDebounce)
	if n := b.count("Search"); n != 2 {
		t.Fatalf("retyping the failed query sent %d searches in all, want 2", n)
	}
	if said() != 1 {
		t.Errorf("the second failure wasn't said: %+v", s.toasts.items)
	}
	b.fail(false, "Search")
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	typeSearch(tt, "night", searchDebounce)
	if !tt.HasText("Night Terror") {
		t.Errorf("no results for the retyped query once the backend recovered: %q", tt.Texts())
	}
}

// The palette's search, the same.
func TestFailedPaletteSearchIsSentAgainWhenRetyped(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	b.fail(true, "Search")
	search := func() {
		s.paletteOpen = true
		settle(tt)
		tt.Type("vowws")
		settle(tt)
		tt.Advance(paletteDebounce + 20*time.Millisecond)
		settle(tt)
	}
	search()
	frames(tt, 10)
	if n := b.count("Search"); n != 1 {
		t.Fatalf("a failing palette search was sent %d times, want 1", n)
	}
	b.fail(false, "Search")
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	search()
	if n := b.count("Search"); n != 2 {
		t.Errorf("the palette sent %d searches in all for a query that failed once, want 2", n)
	}
	if !tt.HasText("VOWWS") {
		t.Errorf("the palette shows no result for the retyped query: %q", tt.Texts())
	}
}

// Preferences ▸ Account: AccountTab's effect asks on every mount without a
// profile, so the tab opened again asks again.
func TestFailedAccountProfileIsRetriedWhenTheTabReopens(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.fail(true, "GetAccountProfile") })
	s.preferencesOpen = true
	s.prefs().tab = "account"
	settle(tt)
	if !tt.HasText("Couldn't load account") {
		t.Fatalf("no error state: %q", tt.Texts())
	}
	frames(tt, 10)
	// The launch warm, then the tab.
	if n := b.count("GetAccountProfile"); n != 2 {
		t.Fatalf("GetAccountProfile was called %d times with the tab left open, want 2", n)
	}
	b.fail(false, "GetAccountProfile")
	s.prefs().tab = "general"
	settle(tt)
	s.prefs().tab = "account"
	settle(tt)
	if tt.HasText("Couldn't load account") || !tt.HasText("Kaylin") {
		t.Errorf("the Account tab still shows the earlier failure (profile asked %d times)", b.count("GetAccountProfile"))
	}
}
