package window

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// shelf is the service with one album, artist and playlist that are not in
// the library until they are saved.
type shelf struct {
	*flaky
	failSave error
}

const newOnShelf = "Brand New Thing"

func (b *shelf) GetAlbum(id string) (*types.Album, error) {
	if err := b.hit("GetAlbum"); err != nil || id != "new-one" {
		return nil, errors.Join(err, errUpstream)
	}
	return &types.Album{ID: id, Name: newOnShelf, Tracks: &types.AlbumTracksPage{}}, nil
}

func (b *shelf) GetArtist(id string) (*types.Artist, error) {
	if err := b.hit("GetArtist"); err != nil || id != "new-one" {
		return nil, errors.Join(err, errUpstream)
	}
	return &types.Artist{ID: id, Name: newOnShelf}, nil
}

func (b *shelf) GetPlaylist(id string) (*types.Playlist, error) {
	if err := b.hit("GetPlaylist"); err != nil || id != "new-one" {
		return nil, errors.Join(err, errUpstream)
	}
	return &types.Playlist{ID: id, Name: newOnShelf, Tracks: &types.PlaylistTracksPage{Total: 7, Items: make([]types.PlaylistTrack, 7)}}, nil
}

func (b *shelf) SaveAlbums([]string) error    { return b.failSave }
func (b *shelf) FollowArtists([]string) error { return b.failSave }
func (b *shelf) FollowPlaylist(string) error  { return b.failSave }

var shelves = []struct {
	tab, one, list string
	k              libKind
	n              func(s *Shell) int
}{
	{"albums", "GetAlbum", "GetSavedAlbumsAll", libAlbum, func(s *Shell) int { v, _ := peek[[]types.Album](s, "user:albums"); return len(v) }},
	{"artists", "GetArtist", "GetFollowedArtistsAll", libArtist, func(s *Shell) int { v, _ := peek[[]types.Artist](s, "user:artists"); return len(v) }},
	{"playlists", "GetPlaylist", "GetMyPlaylistsAll", libPlaylist, func(s *Shell) int { v, _ := peek[[]types.Playlist](s, "user:playlists"); return len(v) }},
}

func shelfRig(t *testing.T, tab string) (*Shell, *ui.Tester, *shelf) {
	s, tt, f := newFlakyShell(t, 1280, 800, false, nil)
	b := &shelf{flaky: f}
	onShell(s, tt, func() { s.b = b; s.tab = tab })
	if tt.HasText(newOnShelf) {
		t.Fatal("it is listed before it is saved")
	}
	return s, tt, b
}

func toggleOnShelf(s *Shell, tt *ui.Tester, k libKind, id string) {
	onShell(s, tt, func() { s.saveOrRemove(k, id, newOnShelf) })
	settle(tt)
}

// What is saved or followed shows in the open Library at once, first, and
// goes when it is taken out; it took a restart (aria.fm-6ozv). One item is
// fetched for it, and the whole list is not again.
func TestWhatIsSavedShowsInTheOpenLibrary(t *testing.T) {
	for _, c := range shelves {
		t.Run(c.tab, func(t *testing.T) {
			s, tt, b := shelfRig(t, c.tab)
			n, lists := c.n(s), b.count(c.list)
			toggleOnShelf(s, tt, c.k, "new-one")
			if !tt.HasText(newOnShelf) || c.n(s) != n+1 {
				t.Fatalf("saved: shown %v, %d in the list, want %d", tt.HasText(newOnShelf), c.n(s), n+1)
			}
			if at, tabs := place(t, tt, newOnShelf), place(t, tt, "SONGS"); at.Y < tabs.Y+tabs.H || at.Y > 500 {
				t.Errorf("the new one is at %+v, want it in view in the first row", at)
			}
			shot(t, tt, "library-saved-"+c.tab)
			if got := b.count(c.list); got != lists {
				t.Errorf("the whole list was fetched %d more times", got-lists)
			}
			toggleOnShelf(s, tt, c.k, "new-one")
			if c.n(s) != n {
				t.Errorf("taken out: %d in the list, want %d", c.n(s), n)
			}
			tap(t, tt, "Undo")
			settle(tt)
			if c.n(s) != n+1 {
				t.Errorf("after Undo: %d in the list, want %d", c.n(s), n+1)
			}
		})
	}
}

// The filter reads the lists by place, so it follows them both ways.
func TestWhatIsSavedShowsInTheFilteredLibrary(t *testing.T) {
	for _, c := range shelves {
		t.Run(c.tab, func(t *testing.T) {
			s, tt, _ := shelfRig(t, c.tab)
			onShell(s, tt, func() { s.songs.filter = "brand new" })
			tt.Advance(2 * filterDebounce)
			settle(tt)
			toggleOnShelf(s, tt, c.k, "new-one")
			if got := len(s.songs.picks[c.tab]); got != 1 || !tt.HasText(newOnShelf) {
				t.Errorf("saved: %d matches, shown %v", got, tt.HasText(newOnShelf))
			}
			toggleOnShelf(s, tt, c.k, "new-one")
			if got := len(s.songs.picks[c.tab]); got != 0 {
				t.Errorf("taken out: %d matches", got)
			}
		})
	}
}

func TestASaveThatFailsAddsNothing(t *testing.T) {
	for _, c := range shelves {
		t.Run(c.tab, func(t *testing.T) {
			s, tt, b := shelfRig(t, c.tab)
			b.failSave = errUpstream
			n := c.n(s)
			toggleOnShelf(s, tt, c.k, "new-one")
			if c.n(s) != n || tt.HasText(newOnShelf) {
				t.Errorf("%d in the list, want %d; shown %v", c.n(s), n, tt.HasText(newOnShelf))
			}
		})
	}
}

// Saved, but its details could not be fetched: the whole list is asked for
// again, so it is not left out until a restart.
func TestASavedOneWhoseDetailsFailHasTheListReadAgain(t *testing.T) {
	for _, c := range shelves {
		t.Run(c.tab, func(t *testing.T) {
			s, tt, b := shelfRig(t, c.tab)
			b.fail(true, c.one)
			lists := b.count(c.list)
			toggleOnShelf(s, tt, c.k, "new-one")
			if got := b.count(c.list); got != lists+1 {
				t.Errorf("the list was fetched %d more times, want once", got-lists)
			}
		})
	}
}

// The palette and the filter search a copy of all liked songs, which a like
// and an unlike reach too.
func TestALikeReachesTheSearchedCopy(t *testing.T) {
	s, tt, _, song := likeRig(t)
	onShell(s, tt, func() { s.warmLibrary() })
	settle(tt)
	has := func() bool {
		all, _ := peek[[]types.SavedTrack](s, "user:tracks")
		return len(all) > 0 && all[0].Track.ID == song.ID
	}
	like(s, tt, song.ID)
	if !has() {
		t.Error("liked: not first in the searched copy")
	}
	like(s, tt, song.ID)
	if has() {
		t.Error("unliked: still in the searched copy")
	}
}
