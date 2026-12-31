package window

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"aria.fm/app"
	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
	"aria.fm/internal/updater"
	"aria.fm/pkg/types"
)

// fixture is a Backend with canned data: no session, no network, so the UI
// can be looked at and tested without a Spotify account or a running
// aria.fm. It embeds a nil Backend: a method no override covers panics,
// which names what a new page needs added here. calls, when set, records
// what the UI asked for.
type fixture struct {
	Backend
	calls chan string
	// lyricsFails is how many lyrics reads fail before they answer again,
	// as a refused one does (aria.fm-dpa4.14).
	lyricsFails atomic.Int32
	saved       map[string]bool
	// rep is the bug report service the fixture stands in for
	// (fixture_report.go).
	rep fixtureReport
	// conn is the account and connectivity the fixture reports, which a
	// test sets before the shell asks (fixture_states.go).
	conn fixtureConn
	// settings is the file the Preferences panes read and write
	// (fixture_prefs.go), nil until something asks for it.
	settings *settings.Settings
	// solo is Soloist's stage, which a test moves (fixture_soloist.go).
	solo app.SoloistState
	// soloWallErr is how letting the network in goes.
	soloWallErr error
	// integState is the scrobbling services and Discord presence
	// (fixture_integrations.go), made on first use.
	integOnce  sync.Once
	integState *fixtureIntegrations
	// failSet makes the Preferences setters fail, for the rollback path.
	failSet bool
	// crossfadeNote is what CrossfadeNote says (aria.fm-0hrx.12).
	crossfadeNote string
	// noMediaControls stands for a platform with no bridge to the system's
	// media controls (aria.fm-0hrx.22).
	noMediaControls bool
	// holdEQ, when set, keeps SetEQ from answering until it is closed.
	holdEQ chan struct{}
	// holdPages, when set, keeps a podcast's episodes past its first page
	// from answering until it is closed.
	holdPages chan struct{}
	// holdUnderWay, when set, keeps the episodes under way the same way.
	holdUnderWay chan struct{}
	// holdShows, when set, keeps the followed podcasts the same way, and
	// showsErr fails them.
	holdShows chan struct{}
	showsErr  error
	// source is who installed this copy, for the update channel row.
	source updater.InstallSource
	// avatar is the account profile's images, in the provider's order.
	avatar []types.Image
	// transportGate, when set, holds Resume and Pause open until a test
	// sends on it; transportErr fails the transport calls.
	transportGate chan struct{}
	transportErr  error
	// failSave fails SaveTracks and RemoveSavedTracks.
	failSave error
	// likable is a song that is not in Liked Songs until it is saved, and
	// then is first there.
	likable *types.Track
	// savedFetches counts GetSavedTracks pages asked for, which a library
	// that remounts asks for again (e2e/degraded.spec.ts).
	savedFetches atomic.Int32
	// stats is the listening history (fixture_stats.go), and statsErr
	// fails the Stats page's read of it.
	stats    fixtureStats
	statsErr error
	// failRemove fails RemoveFromHistory.
	failRemove error
	// queueErr fails QueueTracks (aria.fm-0hrx.15).
	queueErr error
	// lastPlay is the last request Play was given.
	lastPlay atomic.Pointer[types.PlayRequest]
	// lastVolume is the last volume SetVolume was given.
	lastVolume atomic.Int64
	// albumDiscs is how many tracks the first disc of an album holds, the
	// rest being its second; albumReleased is the day an album came out.
	// A test sets them before the page asks (fixture_albumplaylist.go).
	albumDiscs    map[string]int
	albumReleased map[string]string
	// searchServes, when set, is the most results of a kind Search serves
	// to a page, whatever it was asked for; searchErr fails every page of
	// a search but its first (fixture_search.go).
	searchServes int
	searchErr    error
	// noPodcasts is a listener who follows no podcast and saved no episode
	// (fixture_podcasts.go).
	noPodcasts bool
	// devices is where the fixture's sound can go (fixture_devices.go).
	devices fixtureDevices
}

func newFixture() *fixture {
	f := &fixture{saved: map[string]bool{}}
	for _, t := range fixtureSavedAll() {
		f.saved[t.ID] = true
	}
	return f
}

// transport records a transport call, then waits on transportGate (Resume
// and Pause only) and returns transportErr.
func (f *fixture) transport(name string) error {
	f.record(name)
	if f.transportGate != nil && (name == "play" || name == "pause") {
		fixtureHold(f.transportGate)
	}
	return f.transportErr
}

func (f *fixture) record(s string) {
	if f.calls != nil {
		select {
		case f.calls <- s:
		default:
		}
	}
}

func (f *fixture) Resume() error                     { return f.transport("play") }
func (f *fixture) Pause() error                      { return f.transport("pause") }
func (f *fixture) Next() error                       { return f.transport("next") }
func (f *fixture) Previous() error                   { return f.transport("previous") }
func (f *fixture) Seek(int) error                    { f.record("seek"); return nil }
func (f *fixture) SetShuffle(bool) error             { f.record("shuffle"); return nil }
func (f *fixture) SetRepeat(string) error            { f.record("repeat"); return nil }
func (f *fixture) ShuffleLibrary() error             { f.record("shuffle-library"); return nil }
func (f *fixture) PlayFromLibrary(string) error      { f.record("play-library"); return nil }
func (f *fixture) AddToQueue(string) error           { f.record("queue"); return nil }
func (f *fixture) StartRadio(string) error           { f.record("radio"); return nil }
func (f *fixture) GetCurrentUserID() (string, error) { return "listener", nil }
func (f *fixture) AddTracksToPlaylist(string, []string) error {
	f.record("add-to-playlist")
	return nil
}

// GetMyPlaylistsAll hands out a copy, as a response would: the UI edits
// what it holds in place (an optimistic rename), and that must not leak
// into the next test's fixture.
func (f *fixture) GetMyPlaylistsAll() ([]types.Playlist, error) {
	return slices.Clone(fixturePlaylists), nil
}
func (f *fixture) SaveTracks(ids []string) error {
	f.record("like")
	if f.failSave != nil {
		return f.failSave
	}
	for _, id := range ids {
		f.saved[id] = true
	}
	return nil
}
func (f *fixture) RemoveSavedTracks(ids []string) error {
	f.record("unlike")
	if f.failSave != nil {
		return f.failSave
	}
	for _, id := range ids {
		delete(f.saved, id)
	}
	return nil
}
func (f *fixture) CheckSavedTracks(ids []string) ([]bool, error) {
	out := make([]bool, len(ids))
	for i, id := range ids {
		out[i] = f.saved[id]
	}
	return out, nil
}
func (f *fixture) CheckSavedAlbums(ids []string) ([]bool, error) { return make([]bool, len(ids)), nil }
func (f *fixture) CheckFollowingArtists(ids []string) ([]bool, error) {
	return make([]bool, len(ids)), nil
}
func (f *fixture) CheckSavedPlaylist(string) (bool, error) { return false, nil }
func (f *fixture) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	f.savedFetches.Add(1)
	page := fixtureSavedTracks(limit, offset)
	if t := f.likable; t != nil && f.saved[t.ID] {
		page.Total++
		if offset == 0 {
			page.Items = append([]types.SavedTrack{{Track: *t}}, page.Items...)
		}
	}
	return page, nil
}

// fixtureSongs are the named tracks the fixture's Liked Songs opens with;
// fixtureSavedAll (fixture_librarytabs.go) carries the rest.
var fixtureSongs = []types.Track{
	fixtureTrack("Sleeptalk", "Sleeptalk (Deluxe)", 223_000, 0),
	fixtureTrack("Crawl Back To My Coffin", "Creature In The Black Night", 242_000, 1),
	fixtureTrack("Without Me", "Dark Sun", 224_000, 2),
	fixtureTrack("Pale Moonlight", "Creature In The Black Night", 220_000, 1),
	fixtureTrack("Neon Grave", "Dark Sun", 240_000, 2),
	fixtureTrack("Dreamstate", "Dark Sun", 218_000, 2),
	fixtureTrack("Burial Plot", "Sleeptalk (Deluxe)", 205_000, 0),
	fixtureTrack("Midnight Lucidity", "Creature In The Black Night", 231_000, 1),
}

// fixtureArt is the artwork a page's fixture file registers past the album
// covers, appended in its init.
var fixtureArt []func(*artwork)

// fixtureHues tint each fixture cover: the first three are the Liked
// Songs albums', the rest the library tabs' cards (aria.fm-epux.5).
var fixtureHues = []float64{215, 345, 25, 190, 285, 55, 160, 320, 95, 240}

func fixtureTrack(name, album string, ms, cover int) types.Track {
	id := fmt.Sprintf("fx-%d-%s", cover, name)
	return types.Track{
		ID:         id,
		URI:        "spotify:track:" + id,
		Name:       name,
		DurationMs: ms,
		Artists:    []types.Artist{{ID: "ar-dayseeker", URI: "spotify:artist:ar-dayseeker", Name: "Dayseeker"}},
		Album: types.Album{
			ID: fmt.Sprintf("al-%d", cover), URI: fmt.Sprintf("spotify:album:al-%d", cover), Name: album,
			Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
		},
	}
}

// fixtureCoverImage is a stand-in cover: a gradient in hue with a pale disc.
func fixtureCoverImage(hue float64) image.Image {
	const n = 160
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			t := float64(y) / n
			c := theme.HSL(hue+40*t, 55, 18+30*t)
			r, g, b := float64(c.R), float64(c.G), float64(c.B)
			if d := math.Hypot(float64(x-n/2), float64(y)-n*0.4); d < 26 {
				k := 1 - d/26
				r, g, b = r+(255-r)*k, g+(240-g)*k, b+(230-b)*k
			}
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
	return img
}

// loadFixture fills s as a signed-in session would: the library loaded and
// Pale Moonlight 2:30 in and playing, unless idle.
func loadFixture(s *Shell, now time.Time, idle bool) {
	for i, h := range fixtureHues {
		s.art.putImage(fmt.Sprintf("fixture:cover:%d", i), fixtureCoverImage(h))
	}
	for _, put := range fixtureArt {
		put(s.art)
	}
	s.acct = account{signedIn: true, session: "connected", version: "0.5.0"}
	if f, ok := s.b.(*fixture); ok {
		f.stats.end = now
	}
	s.acct.setCache(s.b.GetCacheStats())
	// The session has been settled since before the window opened, and the
	// reachability axis reads whatever the fixture holds (aria.fm-epux.8).
	s.conn.stateSince, s.conn.reach = now, s.b.GetReachState()
	page, _ := s.b.GetSavedTracks(50, 0)
	s.setLikedSongs(page)
	s.st.volume = 70
	if idle {
		return
	}
	s.st.apply(&types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ProgressMs: 150_000, RepeatState: "off"}, now)
}

// fixtureHold waits for a held call's gate to close (holdEQ). A variable
// so the tests' settle knows the call is held and not still working
// (holdOn, aria.fm-lbce).
var fixtureHold = func(gate chan struct{}) { <-gate }
