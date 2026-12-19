package window

import (
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Two ways to queue a track, as in the TSX: a row's button and the palette
// go through App's handleAddToQueue (runQuiet: nothing said on success),
// the context menu's item through its own handler, which confirms.
func TestQueueingConfirmsOnlyFromTheMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.addToQueue("spotify:track:x") })
	if got := next(t, calls); got != "queue" {
		t.Fatalf("called %q", got)
	}
	settle(tt)
	if len(s.toasts.items) != 0 {
		t.Errorf("the row's queue toasted %q", s.toasts.items[0].msg)
	}
	for _, it := range s.trackMenu(s.st.track) {
		if it.label == "Add to queue" {
			it.onSelect()
		}
	}
	next(t, calls)
	settle(tt)
	if len(s.toasts.items) != 1 || s.toasts.items[0].msg != "Added to queue" {
		t.Errorf("the menu's queue: toasts %+v", s.toasts.items)
	}
}

// AlbumPage's own menu is built without navRadio, so it has no "Go to
// radio"; every other album menu has one.
func TestAlbumPageMenuHasNoGoToRadio(t *testing.T) {
	s, _, _ := newTestShell(t, 1280, 800, false)
	a := &s.st.track.Album
	has := func(items []menuItem) bool {
		for _, it := range items {
			if it.label == "Go to radio" {
				return true
			}
		}
		return false
	}
	if !has(s.albumMenu(a)) {
		t.Error("an album card's menu lacks Go to radio")
	}
	if has(s.albumPageMenu(a)) {
		t.Error("the album page's own menu offers Go to radio")
	}
}

// rowsBackend is the fixture with the answers and failures a test of the
// rows, menus and playlist prompts asks for.
type rowsBackend struct {
	*fixture
	albumsSaved     bool
	artistsFollowed bool
	checkErr        error
	albumChecks     atomic.Int32
	// top replaces the fixture artist's top tracks when set.
	top []types.Track
	// albumTitle renames the first track of every album fetched, and
	// albumArtists replaces its artists.
	albumTitle   string
	albumArtists []types.Artist
	// createErr and addTracksErr fail CreatePlaylist and
	// AddTracksToPlaylist; creates counts the playlists asked for.
	createErr    error
	addTracksErr error
	creates      atomic.Int32
	// playlists replaces the listener's playlists when set.
	playlists []types.Playlist
	// artistAlbums and related replace the fixture artist's discography
	// and related artists when set.
	artistAlbums []types.Album
	related      []types.Artist
}

func (b *rowsBackend) GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error) {
	if b.artistAlbums != nil {
		return &types.AlbumsPage{Items: b.artistAlbums, Total: len(b.artistAlbums)}, nil
	}
	return b.fixture.GetArtistAlbums(id, includeGroups, limit, offset)
}

func (b *rowsBackend) GetArtistRelated(id string) []types.Artist {
	if b.related != nil {
		return b.related
	}
	return b.fixture.GetArtistRelated(id)
}

func (b *rowsBackend) GetMyPlaylistsAll() ([]types.Playlist, error) {
	if b.playlists != nil {
		return slices.Clone(b.playlists), nil
	}
	return b.fixture.GetMyPlaylistsAll()
}

func (b *rowsBackend) CreatePlaylist(name, desc string) (*types.Playlist, error) {
	b.creates.Add(1)
	if b.createErr != nil {
		return nil, b.createErr
	}
	return b.fixture.CreatePlaylist(name, desc)
}

func (b *rowsBackend) AddTracksToPlaylist(id string, uris []string) error {
	if b.addTracksErr != nil {
		return b.addTracksErr
	}
	return b.fixture.AddTracksToPlaylist(id, uris)
}

func (b *rowsBackend) GetAlbum(id string) (*types.Album, error) {
	a, err := b.fixture.GetAlbum(id)
	if err != nil {
		return a, err
	}
	out := *a
	if b.albumArtists != nil {
		out.Artists = b.albumArtists
	}
	if b.albumTitle != "" && a.Tracks != nil && len(a.Tracks.Items) > 0 {
		page := *a.Tracks
		page.Items = slices.Clone(a.Tracks.Items)
		page.Items[0].Name = b.albumTitle
		out.Tracks = &page
	}
	return &out, nil
}

func (b *rowsBackend) GetArtistTopTracks(id string) ([]types.Track, error) {
	if b.top != nil {
		return b.top, nil
	}
	return b.fixture.GetArtistTopTracks(id)
}

func (b *rowsBackend) CheckSavedAlbums(ids []string) ([]bool, error) {
	b.albumChecks.Add(1)
	if b.checkErr != nil {
		return nil, b.checkErr
	}
	out := make([]bool, len(ids))
	for i := range out {
		out[i] = b.albumsSaved
	}
	return out, nil
}

func (b *rowsBackend) CheckFollowingArtists(ids []string) ([]bool, error) {
	out := make([]bool, len(ids))
	for i := range out {
		out[i] = b.artistsFollowed
	}
	return out, nil
}

func rowsShell(t *testing.T, w, h int, idle bool) (*Shell, *ui.Tester, chan string, *rowsBackend) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, idle)
	rb := &rowsBackend{fixture: s.b.(*fixture)}
	s.b = rb
	return s, tt, calls, rb
}

func rowsLabels(items []menuItem) []string {
	var out []string
	for _, it := range items {
		if it.sep {
			out = append(out, "---")
			continue
		}
		out = append(out, it.label)
	}
	return out
}

func rowsItem(items []menuItem, label string) *menuItem {
	for i := range items {
		if items[i].label == label {
			return &items[i]
		}
	}
	return nil
}

// ContextMenu.tsx re-runs the menu's factory on every librarySet change, so
// "Save to your library" turns into "✓ Remove from your library" as soon as
// the check lands. Nothing but the menu asks about an album, so the first
// menu of the session for any album opens before the answer
// (aria.fm-i24e.19.6).
func TestOpenAlbumMenuFollowsTheSavedCheck(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	rb.albumsSaved = true // the listener HAS this album
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
	settle(tt)
	if err := tt.RightClick("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	settle(tt) // CheckSavedAlbums lands
	if saved, known := s.isSaved(libAlbum, "al-2"); !saved || !known {
		t.Fatalf("the check did not land: saved %v known %v", saved, known)
	}
	shot(t, tt, "album-menu-after-check")
	if !tt.HasText("Remove from your library") {
		t.Errorf("the album is saved and the open menu still offers %q", "Save to your library")
	}
	if it := rowsItem(s.menu.items, "Remove from your library"); it == nil || !it.check {
		t.Errorf("the open menu has no checked Remove row: %q", rowsLabels(s.menu.items))
	}
	if !tt.HasText("Save to your library") {
		return
	}
	if err := tt.Click("Save to your library"); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		got := next(t, calls)
		if got == "unsave-album" {
			t.Errorf("clicking %q REMOVED the album from the library (called %s)", "Save to your library", got)
			return
		}
		if got == "save-album" {
			return
		}
	}
}

// The same for an artist the listener follows: the header's first menu.
func TestOpenArtistMenuFollowsTheFollowCheck(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	rb.artistsFollowed = true
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	settle(tt)
	if err := tt.RightClick("ARTIST"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("Unfollow") {
		return
	}
	t.Errorf("the artist is followed and the open menu still offers Follow: %q", rowsLabels(s.menu.items))
	if err := tt.Click("Follow"); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		got := next(t, calls)
		if got == "unfollow" {
			t.Errorf("clicking Follow UNFOLLOWED the artist")
			return
		}
		if got == "follow" {
			return
		}
	}
}

// track.ts: "The open menu re-renders once the lazy load arrives." The
// session's first track menu opens before the playlists are listed.
func TestOpenTrackMenuFillsItsPlaylists(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.forget("user:playlists") }) // a session whose first menu this is
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt) // GetMyPlaylistsAll lands
	if err := tt.Click("Add to playlist"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "track-menu-playlists-landed")
	if !tt.HasText("Late Night Drive") {
		sub := rowsItem(s.menu.items, "Add to playlist")
		t.Errorf("the playlists landed and the open menu's submenu is still %q", rowsLabels(sub.submenu))
	}
}

// The owned-playlist test follows too: a playlist menu opened before the
// listener's id is known reads as someone else's, and turns into the
// owner's (Edit details, Delete playlist) when the id lands, as
// userContext's notify re-runs the factory.
func TestOpenPlaylistMenuLearnsItIsTheListeners(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.navigate(route{kind: "playlist", id: "pl-1"}) })
	settle(tt)
	onShell(s, tt, func() { s.forget("user:id") }) // a session that hasn't asked who the listener is
	if err := tt.RightClick("Late Night Drive"); err != nil {
		t.Fatal(err)
	}
	if !s.menu.open {
		t.Fatal("no menu")
	}
	if rowsItem(s.menu.items, "Edit details") != nil {
		t.Fatalf("fixture: the menu knew the owner at open: %q", rowsLabels(s.menu.items))
	}
	settle(tt) // GetCurrentUserID lands
	if !tt.HasText("Edit details") || !tt.HasText("Delete playlist") {
		t.Errorf("the listener's id landed and the open menu is still %q", rowsLabels(s.menu.items))
	}
}

// A check that fails changes nothing, and nothing re-runs the factory for
// it (librarySet notifies on a change only): the open menu must not turn
// the failure into a loop of checks.
func TestOpenMenuDoesNotRepeatAFailedCheck(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, false)
	rb.checkErr = errors.New("429: slow down")
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
	settle(tt)
	if err := tt.RightClick("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(time.Second)
pump:
	for {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			tt.Frame()
		case <-deadline:
			break pump
		}
	}
	if !s.menu.open {
		t.Fatal("the menu closed")
	}
	if n := rb.albumChecks.Load(); n > 2 {
		t.Errorf("a failing CheckSavedAlbums was asked %d times in 1s of an open menu", n)
	}
}
