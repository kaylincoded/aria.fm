package window

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// flaky is the fixture behind switches: any of the calls below can be made
// to fail, and each counts how often it was made. It is what the tests of
// the error paths count requests with (aria.fm-i24e.19.1 to .3).
type flaky struct {
	*fixture
	mu   sync.Mutex
	down map[string]bool
	n    map[string]int
	// with is what a failing call fails with, where it is not errUpstream.
	with map[string]error
	// page answers GetSavedTracks when set, and checks CheckSavedTracks.
	page   func(limit, offset int) (*types.SavedTracksPage, error)
	checks func(ids []string) ([]bool, error)
	// album answers GetAlbum when set, and albums GetSavedAlbumsAll.
	album  func(id string) (*types.Album, error)
	albums []types.Album
}

var errUpstream = errors.New("503: upstream")

// fail turns the named calls' failure on or off.
func (b *flaky) fail(on bool, calls ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range calls {
		b.down[c] = on
	}
}

// count is how often call was made.
func (b *flaky) count(call string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.n[call]
}

func (b *flaky) hit(call string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.n[call]++
	if b.down[call] {
		if err := b.with[call]; err != nil {
			return err
		}
		return errUpstream
	}
	return nil
}

func (b *flaky) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	if err := b.hit("GetSavedTracks"); err != nil {
		return nil, err
	}
	b.mu.Lock()
	page := b.page
	b.mu.Unlock()
	if page != nil {
		return page(limit, offset)
	}
	return b.fixture.GetSavedTracks(limit, offset)
}

func (b *flaky) GetSavedTracksAll() ([]types.SavedTrack, error) {
	if err := b.hit("GetSavedTracksAll"); err != nil {
		return nil, err
	}
	return b.fixture.GetSavedTracksAll()
}

func (b *flaky) GetSavedAlbumsAll() ([]types.Album, error) {
	if err := b.hit("GetSavedAlbumsAll"); err != nil {
		return nil, err
	}
	if b.albums != nil {
		return b.albums, nil
	}
	return b.fixture.GetSavedAlbumsAll()
}

func (b *flaky) GetFollowedArtistsAll() ([]types.Artist, error) {
	if err := b.hit("GetFollowedArtistsAll"); err != nil {
		return nil, err
	}
	return b.fixture.GetFollowedArtistsAll()
}

func (b *flaky) GetMyPlaylistsAll() ([]types.Playlist, error) {
	if err := b.hit("GetMyPlaylistsAll"); err != nil {
		return nil, err
	}
	return b.fixture.GetMyPlaylistsAll()
}

func (b *flaky) GetCurrentUserID() (string, error) {
	if err := b.hit("GetCurrentUserID"); err != nil {
		return "", err
	}
	return b.fixture.GetCurrentUserID()
}

func (b *flaky) GetAccountProfile() (*webapi.CurrentUser, error) {
	if err := b.hit("GetAccountProfile"); err != nil {
		return nil, err
	}
	return b.fixture.GetAccountProfile()
}

func (b *flaky) GetAlbum(id string) (*types.Album, error) {
	if err := b.hit("GetAlbum"); err != nil {
		return nil, err
	}
	if b.album != nil {
		return b.album(id)
	}
	return b.fixture.GetAlbum(id)
}

func (b *flaky) GetAlbumTracksAll(id string, offset int) ([]types.Track, error) {
	if err := b.hit("GetAlbumTracksAll"); err != nil {
		return nil, err
	}
	return b.fixture.GetAlbumTracksAll(id, offset)
}

func (b *flaky) GetArtist(id string) (*types.Artist, error) {
	if err := b.hit("GetArtist"); err != nil {
		return nil, err
	}
	return b.fixture.GetArtist(id)
}

func (b *flaky) GetArtistTopTracks(id string) ([]types.Track, error) {
	if err := b.hit("GetArtistTopTracks"); err != nil {
		return nil, err
	}
	return b.fixture.GetArtistTopTracks(id)
}

func (b *flaky) GetArtistAlbums(id, groups string, limit, offset int) (*types.AlbumsPage, error) {
	if err := b.hit("GetArtistAlbums"); err != nil {
		return nil, err
	}
	return b.fixture.GetArtistAlbums(id, groups, limit, offset)
}

func (b *flaky) GetArtistMonthlyListeners(id string) (int64, error) {
	if err := b.hit("GetArtistMonthlyListeners"); err != nil {
		return 0, err
	}
	return b.fixture.GetArtistMonthlyListeners(id)
}

func (b *flaky) GetArtistAbout(id string) (*types.ArtistAbout, error) {
	if err := b.hit("GetArtistAbout"); err != nil {
		return nil, err
	}
	return b.fixture.GetArtistAbout(id)
}

func (b *flaky) GetPlaylist(id string) (*types.Playlist, error) {
	if err := b.hit("GetPlaylist"); err != nil {
		return nil, err
	}
	return b.fixture.GetPlaylist(id)
}

func (b *flaky) GetPlaylistTracksAll(id string, offset, total int) ([]types.PlaylistTrack, error) {
	if err := b.hit("GetPlaylistTracksAll"); err != nil {
		return nil, err
	}
	return b.fixture.GetPlaylistTracksAll(id, offset, total)
}

func (b *flaky) Search(q string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	if err := b.hit("Search"); err != nil {
		return nil, err
	}
	return b.fixture.Search(q, kinds, limit, offset)
}

func (b *flaky) CheckSavedTracks(ids []string) ([]bool, error) {
	if err := b.hit("CheckSavedTracks"); err != nil {
		return nil, err
	}
	b.mu.Lock()
	checks := b.checks
	b.mu.Unlock()
	if checks != nil {
		return checks(ids)
	}
	return b.fixture.CheckSavedTracks(ids)
}

func (b *flaky) CheckSavedAlbums(ids []string) ([]bool, error) {
	if err := b.hit("CheckSavedAlbums"); err != nil {
		return nil, err
	}
	return b.fixture.CheckSavedAlbums(ids)
}

// newFlakyShell is newTestShell over a flaky backend. arm runs before the
// shell is made, for what must already be failing at launch.
func newFlakyShell(t *testing.T, w, h int, idle bool, arm func(b *flaky)) (*Shell, *ui.Tester, *flaky) {
	t.Helper()
	RegisterFonts()
	discardUpdates()
	b := &flaky{fixture: newFixture(), down: map[string]bool{}, n: map[string]int{}}
	if arm != nil {
		arm(b)
	}
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, w, h)
	fixtureOn(s, start, idle)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, b
}

// discardUpdates drops what an earlier test left in flight, so it lands on
// nobody rather than on the next test's shell.
func discardUpdates() {
	for {
		select {
		case <-testUpdates:
		case <-time.After(30 * time.Millisecond):
			return
		}
	}
}

// alive runs the window for d of wall clock as it runs in the app: finished
// background work lands and a frame follows each piece, with no frame
// otherwise. Unlike settle it ends when the time is up, so it measures work
// that re-arms itself instead of waiting for it to stop.
func alive(tt *ui.Tester, d time.Duration) {
	tt.Frame()
	deadline := time.After(d)
	for {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			tt.Frame()
		case <-deadline:
			tt.Frame()
			return
		}
	}
}

// frames draws n frames with the landed work between them: a page that asks
// on every frame, asking n times.
func frames(tt *ui.Tester, n int) {
	for range n {
		settle(tt)
	}
}

// newAskingTester is a window on s that also runs ask once its view is
// made: in v0.11 it ran ask on every frame, what a page, a row or an open
// menu did by being drawn. In 1.0 a view is made once; ask is wrapped in a
// binding on the Shell's revision, so it runs again after every write, as
// a page's loads do (PORTING.md, aria.fm-gt8g).
func newAskingTester(t testing.TB, s *Shell, ask func()) *ui.Tester {
	tt, start := newTesterNow(t, func() {
		s.view()
		ui.Effect(func() {
			s.follow()
			ask()
		})
	}, 1280, 800)
	fixtureOn(s, start, true)
	return tt
}
