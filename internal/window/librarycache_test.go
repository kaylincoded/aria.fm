package window

import (
	"testing"
)

// One library, fetched once (aria.fm-i24e.19.28). lib/userContext.ts holds
// one cache per kind for the Library's grids, its filter and the palette;
// the palette kept copies of its own under other keys, so opening it after
// the Library had loaded fetched every saved track, album and followed
// artist a second time, and the two could disagree.

var wholeLibrary = []string{"GetSavedTracksAll", "GetSavedAlbumsAll", "GetFollowedArtistsAll", "GetMyPlaylistsAll"}

func TestPaletteAndLibraryShareOneLibraryCache(t *testing.T) {
	t.Run("the Library first", func(t *testing.T) {
		s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
		// The Library warmed its tabs; the filter fetches every saved track.
		typeFilter(t, tt, "zephyr")
		s.clearFilter()
		retouch(s)
		settle(tt)
		s.paletteOpen = true
		retouch(s)
		settle(tt)
		for _, call := range wholeLibrary {
			if n := b.count(call); n != 1 {
				t.Errorf("%s was called %d times once the palette had opened, want 1", call, n)
			}
		}
	})
	t.Run("the palette first", func(t *testing.T) {
		s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
		s.paletteOpen = true
		retouch(s)
		settle(tt)
		s.paletteOpen = false
		retouch(s)
		settle(tt)
		typeFilter(t, tt, "zephyr")
		for _, tab := range []string{"albums", "artists", "playlists"} {
			s.selectTab(tab)
			retouch(s)
			settle(tt)
		}
		for _, call := range wholeLibrary {
			if n := b.count(call); n != 1 {
				t.Errorf("%s was called %d times once the Library had used it, want 1", call, n)
			}
		}
	})
}

// The Library refetches the top of Liked Songs when it comes back into
// view, as LibraryPage's effect on visible={nav.current.kind === "library"}
// does: not on each push and pop above it.
func TestLibraryRefreshesItsTopOnlyWhenItComesBackIntoView(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	base := b.count("GetSavedTracks")
	step := func(what string, want int, do func()) {
		t.Helper()
		do()
		retouch(s)
		settle(tt)
		if got := b.count("GetSavedTracks") - base; got != want {
			t.Errorf("after %s: %d top-page fetches, want %d", what, got, want)
		}
	}
	step("opening an album", 0, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	step("opening another over it", 0, func() { s.navigate(route{kind: "album", id: "al-0"}) })
	step("Back to the first album", 0, func() { s.nav.back() })
	step("Back to the Library", 1, func() { s.nav.back() })
	step("a frame of the Library", 1, func() {})
	step("lyrics over the Library", 1, func() { s.lyricsOpen = true })
	step("lyrics closed", 1, func() { s.lyricsOpen = false })
	step("switching to Search", 1, func() { s.nav.reset("search") })
	step("switching back to the Library", 2, func() { s.nav.reset("library") })
	step("an album from the Library", 2, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	step("the sidebar's Library from the album", 3, func() { s.nav.reset("library") })
}
