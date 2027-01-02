package window

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
	"github.com/egoist/mygo/ui"
)

// The site fixture (aria.fm-0gzu.2): the aria.fm site's demos are drawn
// from this package's own view over a frozen slice of a real library,
// aria.fm-site/tools/fixtures-live.json, which tools/snapshot-live.ts
// wrote for the React app's marketing mock. Everything in it ends up on a
// public page, so the rules snapshot-live.ts kept are checked again here,
// on load, and not trusted to the file.
//
//	ARIA_SITE=../../../aria.fm-site go test -run TestSiteFixture ./cmd/aria.fm
//
// Art loads from imgproxy's disk cache under ARIA_SITE_ART (default
// ~/.cache/aria.fm/site-demo-art); ARIA_SITE_FETCH_ART=1 fills it from the
// CDN once. Without it a render never touches the network: a cover missing
// from the cache is a failure that names it, not a blank tile.

// siteSnapshot is fixtures-live.json.
type siteSnapshot struct {
	Albums    []types.Album                   `json:"albums"`
	Artists   []types.Artist                  `json:"artists"`
	Playlists []types.Playlist                `json:"playlists"`
	Saved     []types.SavedTrack              `json:"saved"`
	Search    map[string]*types.SearchResults `json:"search"`
	Pages     sitePages                       `json:"pages"`
	Stats     *siteStats                      `json:"stats"`
	// Credits are the songs' credits by track id, from a source the
	// snapshot names beside them (aria.fm-i1wl.1).
	Credits map[string]*types.TrackCredits `json:"credits"`
}

// siteStats is what the Stats demo's history is drawn over
// (aria.fm-i1wl.1): saved tracks by id, most played first; their artists
// as the artist page would show them, for the pictures (from the
// service's public oEmbed, which needs no account); and the genres each is filed
// under. The plays themselves are generated (fixturePlaysOf): the history
// is made up, over a real library, and says so nowhere it isn't.
type siteStats struct {
	Tracks  []string            `json:"tracks"`
	Artists []types.Artist      `json:"artists"`
	Genres  map[string][]string `json:"genres"`
}

// statsTracks are the saved tracks the Stats history plays, in order.
func (snap *siteSnapshot) statsTracks() ([]types.Track, error) {
	if snap.Stats == nil {
		return nil, nil
	}
	var out []types.Track
	for _, id := range snap.Stats.Tracks {
		i := slices.IndexFunc(snap.Saved, func(st types.SavedTrack) bool { return st.Track.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("site snapshot: stats track %s is not a saved track", id)
		}
		out = append(out, snap.Saved[i].Track)
	}
	return out, nil
}

// sitePages are the artist and album pages the demos open, each as its page
// asks for it: the Web API's answers, and for an artist the monthly
// listeners and related artists the app reads from the provider's artist
// overview.
type sitePages struct {
	Artists map[string]*siteArtistPage `json:"artists"`
	Albums  map[string]*siteAlbumPage  `json:"albums"`
}

type siteArtistPage struct {
	Artist           types.Artist      `json:"artist"`
	TopTracks        []types.Track     `json:"top_tracks"`
	Albums           *types.AlbumsPage `json:"albums"`
	MonthlyListeners int64             `json:"monthly_listeners"`
	Related          []types.Artist    `json:"related"`
}

type siteAlbumPage struct {
	Album  types.Album   `json:"album"`
	Tracks []types.Track `json:"tracks"`
}

// siteListenerName is what the account owner is called on the site:
// attribution is Cmdly, never a person's name, and a screenshot is
// user-facing.
const siteListenerName = "you"

// parseSiteSnapshot reads a snapshot and holds it to the site's rules:
//
//   - the library's playlists are public and the listener's own, under
//     siteListenerName: a followed playlist carries a stranger's name, and
//     a private one was never meant to be seen;
//   - search results keep no playlist of anyone else's, for the same
//     reason; they are dropped, not refused, as the catalog search found
//     them and nobody chose them;
//   - the playing track (saved[3]) and the queue after it (saved[4:9])
//     are there.
//
// It returns the listener's ID, the owner of every library playlist.
func parseSiteSnapshot(data []byte) (*siteSnapshot, string, error) {
	var snap siteSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, "", fmt.Errorf("site snapshot: %w", err)
	}
	if len(snap.Saved) < 9 {
		return nil, "", fmt.Errorf("site snapshot: %d saved tracks, the bar and queue need 9", len(snap.Saved))
	}
	if len(snap.Playlists) == 0 {
		return nil, "", errors.New("site snapshot: no playlists")
	}
	listener := snap.Playlists[0].Owner.ID
	for _, p := range snap.Playlists {
		switch {
		case !p.Public:
			return nil, "", fmt.Errorf("site snapshot: playlist %q is private", p.Name)
		case p.Owner.ID != listener:
			return nil, "", fmt.Errorf("site snapshot: playlist %q is someone else's", p.Name)
		case p.Owner.DisplayName != siteListenerName:
			return nil, "", fmt.Errorf("site snapshot: playlist %q shows its owner as %q, not %q", p.Name, p.Owner.DisplayName, siteListenerName)
		}
	}
	for q, r := range snap.Search {
		if r == nil || r.Playlists == nil {
			continue
		}
		r.Playlists.Items = slices.DeleteFunc(r.Playlists.Items, func(p types.Playlist) bool {
			return p.Owner.ID != listener
		})
		snap.Search[q] = r
	}
	return &snap, listener, nil
}

// siteFixture answers the library, the queue, search and the snapshot's
// pages from the snapshot; the rest (settings, session, EQ, cache) is the
// canned fixture's. An artist or album the snapshot doesn't hold is an
// error, never the canned fixture's own: nothing made up reaches the site.
type siteFixture struct {
	*fixture
	snap     *siteSnapshot
	listener string
	version  string
	// played is what a play request started, as the app's playback events
	// would report it (newSiteShell sets it); nil records the request only.
	played func(types.Track, string)
}

var errSiteMissing = errors.New("site snapshot: not in the snapshot")

func (f *siteFixture) GetArtist(id string) (*types.Artist, error) {
	if p := f.snap.Pages.Artists[id]; p != nil {
		a := p.Artist
		return &a, nil
	}
	if f.snap.Stats != nil {
		if i := slices.IndexFunc(f.snap.Stats.Artists, func(a types.Artist) bool { return a.ID == id }); i >= 0 {
			a := f.snap.Stats.Artists[i]
			return &a, nil
		}
	}
	return nil, fmt.Errorf("artist %s: %w", id, errSiteMissing)
}

func (f *siteFixture) GetArtistTopTracks(id string) ([]types.Track, error) {
	if p := f.snap.Pages.Artists[id]; p != nil {
		return slices.Clone(p.TopTracks), nil
	}
	return nil, fmt.Errorf("artist %s: %w", id, errSiteMissing)
}

func (f *siteFixture) GetArtistAlbums(id, _ string, limit, offset int) (*types.AlbumsPage, error) {
	p := f.snap.Pages.Artists[id]
	if p == nil || p.Albums == nil {
		return nil, fmt.Errorf("artist %s: %w", id, errSiteMissing)
	}
	all := p.Albums.Items
	lo, hi := min(offset, len(all)), min(offset+limit, len(all))
	return &types.AlbumsPage{Items: slices.Clone(all[lo:hi]), Limit: limit, Offset: offset, Total: len(all)}, nil
}

func (f *siteFixture) GetArtistMonthlyListeners(id string) (int64, error) {
	if p := f.snap.Pages.Artists[id]; p != nil && p.MonthlyListeners > 0 {
		return p.MonthlyListeners, nil
	}
	return 0, fmt.Errorf("artist %s: %w", id, errSiteMissing)
}

func (f *siteFixture) GetArtistAbout(id string) (*types.ArtistAbout, error) {
	return nil, fmt.Errorf("artist %s: %w", id, errSiteMissing)
}

func (f *siteFixture) GetArtistRelated(id string) []types.Artist {
	if p := f.snap.Pages.Artists[id]; p != nil {
		return slices.Clone(p.Related)
	}
	return []types.Artist{}
}

// GetAlbum answers an album page the snapshot holds, then a release from an
// artist page's discography (what hovering a card warms).
func (f *siteFixture) GetAlbum(id string) (*types.Album, error) {
	if p := f.snap.Pages.Albums[id]; p != nil {
		a := p.Album
		return &a, nil
	}
	for _, p := range f.snap.Pages.Artists {
		if p.Albums == nil {
			continue
		}
		for _, a := range p.Albums.Items {
			if a.ID == id {
				return &a, nil
			}
		}
	}
	// A saved song's album, as the song carries it: Stats asks for the
	// albums of what was played, which have no page in the snapshot.
	for _, st := range f.snap.Saved {
		if a := st.Track.Album; a.ID == id {
			return &a, nil
		}
	}
	return nil, fmt.Errorf("album %s: %w", id, errSiteMissing)
}

func (f *siteFixture) GetAlbumTracksAll(id string, offset int) ([]types.Track, error) {
	p := f.snap.Pages.Albums[id]
	if p == nil {
		return nil, fmt.Errorf("album %s: %w", id, errSiteMissing)
	}
	return slices.Clone(p.Tracks[min(offset, len(p.Tracks)):]), nil
}

// Play plays the track the request names, from the snapshot's tracks, and
// ends the radio, as any explicit play does in the app.
func (f *siteFixture) Play(req types.PlayRequest) error {
	_ = f.fixture.Play(req)
	uri := req.OffsetURI
	if uri == "" && len(req.URIs) > 0 {
		uri = req.URIs[min(req.OffsetPosition, len(req.URIs)-1)]
	}
	t, ok := f.track(uri)
	if !ok {
		return fmt.Errorf("track %s: %w", uri, errSiteMissing)
	}
	if f.played != nil {
		f.played(t, req.ContextURI)
	}
	return nil
}

// track finds a track the snapshot holds by URI, with its album, which an
// album page's tracks leave out.
func (f *siteFixture) track(uri string) (types.Track, bool) {
	for _, p := range f.snap.Pages.Albums {
		for _, t := range p.Tracks {
			if t.URI == uri {
				al := p.Album
				al.Tracks = nil
				t.Album = al
				return t, true
			}
		}
	}
	for _, p := range f.snap.Pages.Artists {
		for _, t := range p.TopTracks {
			if t.URI == uri {
				return t, true
			}
		}
	}
	for _, s := range f.snap.Saved {
		if s.Track.URI == uri {
			return s.Track, true
		}
	}
	return types.Track{}, false
}

func (f *siteFixture) GetVersion() string                { return f.version }
func (f *siteFixture) GetCurrentUserID() (string, error) { return f.listener, nil }
func (f *siteFixture) ActiveRadioSeed() string           { return f.snap.Saved[0].Track.URI }

func (f *siteFixture) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	all := f.snap.Saved
	lo, hi := min(offset, len(all)), min(offset+limit, len(all))
	return &types.SavedTracksPage{Items: slices.Clone(all[lo:hi]), Limit: limit, Offset: offset, Total: len(all)}, nil
}

func (f *siteFixture) GetSavedTracksAll() ([]types.SavedTrack, error) {
	return slices.Clone(f.snap.Saved), nil
}
func (f *siteFixture) GetSavedAlbumsAll() ([]types.Album, error) {
	return slices.Clone(f.snap.Albums), nil
}
func (f *siteFixture) GetFollowedArtistsAll() ([]types.Artist, error) {
	return slices.Clone(f.snap.Artists), nil
}
func (f *siteFixture) GetMyPlaylistsAll() ([]types.Playlist, error) {
	return slices.Clone(f.snap.Playlists), nil
}

func (f *siteFixture) CheckSavedTracks(ids []string) ([]bool, error) {
	return siteHas(ids, f.snap.Saved, func(s types.SavedTrack) string { return s.Track.ID }), nil
}
func (f *siteFixture) CheckSavedAlbums(ids []string) ([]bool, error) {
	return siteHas(ids, f.snap.Albums, func(a types.Album) string { return a.ID }), nil
}
func (f *siteFixture) CheckFollowingArtists(ids []string) ([]bool, error) {
	return siteHas(ids, f.snap.Artists, func(a types.Artist) string { return a.ID }), nil
}
func (f *siteFixture) CheckSavedPlaylist(id string) (bool, error) {
	return slices.ContainsFunc(f.snap.Playlists, func(p types.Playlist) bool { return p.ID == id }), nil
}

func siteHas[T any](ids []string, in []T, id func(T) string) []bool {
	out := make([]bool, len(ids))
	for i, want := range ids {
		out[i] = slices.ContainsFunc(in, func(v T) bool { return id(v) == want })
	}
	return out
}

func (f *siteFixture) GetQueue() (*types.Queue, error) {
	q := &types.Queue{CurrentlyPlaying: &f.snap.Saved[3].Track}
	for _, s := range f.snap.Saved[4:9] {
		q.Queue = append(q.Queue, s.Track)
	}
	return q, nil
}

// Search answers a query the snapshot holds results for, and the prefixes
// typed on the way to it ("l", "lo", "lon" on the way to "lone"), with
// that query's results the prefix still matches. Anything else finds
// nothing: the snapshot has no catalog beyond what it froze.
func (f *siteFixture) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	f.record("search")
	q := normQuery(query)
	if q == "" {
		return &sdk.SearchResponse{}, nil
	}
	for key, r := range f.snap.Search {
		if !strings.HasPrefix(normQuery(key), q) {
			continue
		}
		out := webapi.SDKSearch(r, f.listener)
		n := map[string]int{}
		out.Items = slices.DeleteFunc(out.Items, func(it *sdk.MediaItem) bool {
			title, album, artists, kind := mediaItemText(it)
			if !catalogHit(q, title, album, artists) || n[kind] >= limit {
				return true
			}
			n[kind]++
			return false
		})
		return out, nil
	}
	return &sdk.SearchResponse{}, nil
}

func mediaItemText(it *sdk.MediaItem) (title, album string, artists []*sdk.ArtistCredit, kind string) {
	switch {
	case it.GetTrack() != nil:
		t := it.GetTrack()
		return t.GetTitle(), t.GetAlbum().GetTitle(), t.GetArtists(), "track"
	case it.GetAlbum() != nil:
		a := it.GetAlbum()
		return a.GetTitle(), "", a.GetArtists(), "album"
	case it.GetArtist() != nil:
		return it.GetArtist().GetName(), "", nil, "artist"
	case it.GetPlaylist() != nil:
		return it.GetPlaylist().GetTitle(), "", nil, "playlist"
	}
	return "", "", nil, ""
}

// siteImageHosts are the hosts the snapshot's covers are on, read from the
// snapshot itself: every "url" in it that is an http(s) address.
func siteImageHosts(data []byte) []string {
	var hosts []string
	for _, m := range regexp.MustCompile(`"url"\s*:\s*"https?://([^/"]+)`).FindAllSubmatch(data, -1) {
		if h := string(m[1]); !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// siteArt is the artwork's image source for the site: imgproxy's disk
// cache, filled from the CDN only when fetch is set. Without it, a cover
// the cache lacks is a miss, and so is any load that would go around the
// cache (offlineClient).
type siteArt struct {
	inner *imgproxy.Service
	dir   string // inner's images directory
	fetch bool

	mu     sync.Mutex
	misses []string
}

func newSiteArt(root string, fetch bool, hosts []string) *siteArt {
	return &siteArt{inner: imgproxy.New(root, hosts), dir: filepath.Join(root, "images"), fetch: fetch}
}

func (a *siteArt) miss(raw string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !slices.Contains(a.misses, raw) {
		a.misses = append(a.misses, raw)
	}
	return fmt.Errorf("site art: %s is not cached (ARIA_SITE_FETCH_ART=1 fetches it)", raw)
}

// cached reports whether imgproxy has raw on disk, by the name it files it
// under (imgproxy.hashName).
func (a *siteArt) cached(raw string) bool {
	sum := sha256.Sum256([]byte(raw))
	_, err := os.Stat(filepath.Join(a.dir, hex.EncodeToString(sum[:])))
	return err == nil
}

func (a *siteArt) Image(ctx context.Context, raw string) ([]byte, error) {
	if !a.fetch && !a.cached(raw) {
		return nil, a.miss(raw)
	}
	return a.inner.Image(ctx, raw)
}

func (a *siteArt) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	if !a.fetch && !a.cached(raw) {
		return nil, a.miss(raw)
	}
	return a.inner.FrostImage(ctx, raw)
}

// Misses are the covers asked for that the cache didn't have.
func (a *siteArt) Misses() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.misses)
}

// offlineClient is the artwork's direct loader, which a miss would
// otherwise fall back to: it refuses, and counts the load as a miss.
func (a *siteArt) offlineClient() *http.Client {
	return &http.Client{Transport: siteRefuse{a}}
}

type siteRefuse struct{ a *siteArt }

func (r siteRefuse) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, r.a.miss(req.URL.String())
}

// siteVersion is the newest release tag reachable from HEAD, without its
// v, as the sidebar shows the version: a demo drawn from a branch says the
// release it would ship as, never a dev build's.
func siteVersion(t testing.TB) string {
	t.Helper()
	out, err := exec.Command("git", "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*").Output()
	if err != nil {
		t.Fatalf("site version: git describe: %v", err)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
}

// newSiteShell is newTestShell over the site fixture: the library loaded,
// saved[3] 1:30 in and playing, the radio badge on for saved[0]'s station.
func newSiteShell(t *testing.T, w, h int, snap *siteSnapshot, listener string, art *siteArt) (*Shell, *ui.Tester, *siteFixture) {
	t.Helper()
	RegisterFonts()
	newFlight()
	f := &siteFixture{fixture: newFixture(), snap: snap, listener: listener, version: siteVersion(t)}
	// The canned fixture's podcasts are made up, and nothing made up goes on
	// the site: the snapshot has none, so the Library has no Podcasts tab
	// (aria.fm-i1wl.5).
	f.noPodcasts = true
	quietCover(f.fixture, false)
	if tracks, err := snap.statsTracks(); err != nil {
		t.Fatal(err)
	} else if tracks != nil {
		f.stats.plays = func(end time.Time) []history.Play { return fixturePlaysOf(end, tracks, snap.Playlists[0].URI) }
		f.stats.genres = snap.Stats.Genres
	}
	s := newShell(f, func(fn func()) { testUpdates <- fn })
	var tt *ui.Tester
	// A play lands as the app's events land it (live.go): playback:state
	// with the track from its start, and radio:stopped, on the tester's
	// clock where the emitter reads the wall's.
	f.played = func(t types.Track, contextURI string) {
		s.update(func() {
			at := testNow(tt)
			ps := &types.PlaybackState{Item: &t, IsPlaying: true, RepeatState: "off"}
			// A context is scheme:kind:id; its type is the kind.
			if parts := strings.Split(contextURI, ":"); len(parts) == 3 {
				kind := parts[1]
				ps.Context = &types.PlaybackContext{Type: kind, URI: contextURI}
			}
			s.st.apply(ps, at)
			s.syncGlide(at)
			s.settlePendingPlay()
			s.radioOn, s.radioSeed = false, ""
		})
	}
	s.art.images = art
	s.art.client = art.offlineClient()
	testShell = s
	settlesFor(t)
	// The tester's clock starts at the next whole second of the time of
	// day, and the playing row's bars bounce in phase with the clock's
	// whole seconds (eqBounce): anchored there, every run draws the same
	// bars at the same point in the song.
	tt = newTesterAt(t, s.view, w, h, time.Now().Truncate(time.Second).Add(time.Second))
	checksReactivity(t, tt)
	s.post(func() {
		now := testNow(tt)
		s.acct = account{signedIn: true, session: "connected", version: f.version}
		s.acct.setCache(f.GetCacheStats())
		s.conn.stateSince, s.conn.reach = now, f.GetReachState()
		page, _ := f.GetSavedTracks(50, 0)
		s.setLikedSongs(page)
		s.st.volume = 70
		playing := snap.Saved[3].Track
		s.st.apply(&types.PlaybackState{Item: &playing, IsPlaying: true, ProgressMs: 90_000, RepeatState: "off"}, now)
		s.radioOn, s.radioSeed = true, f.ActiveRadioSeed()
		s.touch()
	})
	settle(tt)
	return s, tt, f
}

// siteSnapshotFile is the site's snapshot, or skips the test where the
// site repo isn't beside this one.
func siteSnapshotFile(t *testing.T) []byte {
	t.Helper()
	site := os.Getenv("ARIA_SITE")
	if site == "" {
		t.Skip("ARIA_SITE is not set: the path to the aria.fm-site checkout")
	}
	data, err := os.ReadFile(filepath.Join(site, "tools", "fixtures-live.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func siteArtRoot(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("ARIA_SITE_ART"); dir != "" {
		return dir
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cache, "aria.fm", "site-demo-art")
}

// --- tests that run everywhere: the rules, on a snapshot made here ---

func siteTestSnapshot() siteSnapshot {
	me := types.UserRef{ID: "me", DisplayName: siteListenerName, URI: "fixture:user:me"}
	var snap siteSnapshot
	for i := range 9 {
		snap.Saved = append(snap.Saved, types.SavedTrack{Track: types.Track{
			ID: fmt.Sprintf("t%d", i), URI: fmt.Sprintf("fixture:track:t%d", i), Name: fmt.Sprintf("Track %d", i),
		}})
	}
	snap.Playlists = []types.Playlist{{ID: "p1", Name: "Office Stereo", Public: true, Owner: me}}
	snap.Search = map[string]*types.SearchResults{"lone": {
		Tracks: &types.TracksPage{Items: []types.Track{{ID: "c1", Name: "Lonely Day"}, {ID: "c2", Name: "Lonerism"}, {ID: "c3", Name: "Long Road"}}},
		Playlists: &types.PlaylistsPage{Items: []types.Playlist{
			{ID: "p2", Name: "Lone Mix", Owner: me},
			{ID: "p3", Name: "Are you lonely?", Owner: types.UserRef{ID: "stranger", DisplayName: "A Stranger"}},
		}},
	}}
	return snap
}

func TestSiteFixtureRefusesWhatShouldNotBePublic(t *testing.T) {
	cases := map[string]func(*siteSnapshot){
		"private playlist": func(s *siteSnapshot) { s.Playlists[0].Public = false },
		"someone else's": func(s *siteSnapshot) {
			s.Playlists = append(s.Playlists, types.Playlist{Name: "Theirs", Public: true, Owner: types.UserRef{ID: "x", DisplayName: siteListenerName}})
		},
		"owner's real name":    func(s *siteSnapshot) { s.Playlists[0].Owner.DisplayName = "Real Name" },
		"too few saved tracks": func(s *siteSnapshot) { s.Saved = s.Saved[:8] },
		"no playlists":         func(s *siteSnapshot) { s.Playlists = nil },
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			snap := siteTestSnapshot()
			spoil(&snap)
			data, _ := json.Marshal(snap)
			if _, _, err := parseSiteSnapshot(data); err == nil {
				t.Fatal("loaded a snapshot the site must not show")
			}
		})
	}
	snap := siteTestSnapshot()
	data, _ := json.Marshal(snap)
	got, listener, err := parseSiteSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	if listener != "me" {
		t.Errorf("listener %q, want the playlists' owner", listener)
	}
	var names []string
	for _, p := range got.Search["lone"].Playlists.Items {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"Lone Mix"}) {
		t.Errorf("search playlists %q: a stranger's playlist must be dropped, the listener's kept", names)
	}
}

func TestSiteFixtureSearchAnswersTheWayToItsQuery(t *testing.T) {
	snap := siteTestSnapshot()
	data, _ := json.Marshal(snap)
	got, listener, err := parseSiteSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	f := &siteFixture{fixture: newFixture(), snap: got, listener: listener}
	titles := func(q string, limit int) []string {
		r, err := f.Search(q, nil, limit, 0)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range r.GetItems() {
			title, _, _, _ := mediaItemText(it)
			out = append(out, title)
		}
		return out
	}
	for _, c := range []struct {
		q     string
		limit int
		want  []string
	}{
		{"lone", 10, []string{"Lonely Day", "Lonerism", "Lone Mix"}},
		{"LON", 10, []string{"Lonely Day", "Lonerism", "Long Road", "Lone Mix"}},
		{"lo", 1, []string{"Lonely Day", "Lone Mix"}},
		{"lonely", 10, nil},
		{"x", 10, nil},
		{"", 10, nil},
	} {
		if got := titles(c.q, c.limit); !slices.Equal(got, c.want) {
			t.Errorf("Search(%q, limit %d) = %q, want %q", c.q, c.limit, got, c.want)
		}
	}
}

func TestSiteFixtureArtNeverLoadsOverTheNetwork(t *testing.T) {
	// Each way in is checked on a source of its own, so one recording the
	// miss can't cover for another that went to the network.
	const cover = "https://images.example.com/abc"
	for name, load := range map[string]func(*siteArt) error{
		"Image": func(a *siteArt) error { _, err := a.Image(context.Background(), cover); return err },
		"FrostImage": func(a *siteArt) error {
			_, err := a.FrostImage(context.Background(), cover)
			return err
		},
		"direct": func(a *siteArt) error {
			resp, err := a.offlineClient().Get(cover)
			if err == nil {
				_ = resp.Body.Close()
			}
			return err
		},
	} {
		art := newSiteArt(t.TempDir(), false, []string{"images.example.com"})
		if err := load(art); err == nil {
			t.Errorf("%s: an uncached cover loaded", name)
		}
		if got := art.Misses(); !slices.Equal(got, []string{cover}) {
			t.Errorf("%s: misses %q, want the cover counted before any fetch", name, got)
		}
	}

	// A cover in the cache serves from it, with no fetch.
	art := newSiteArt(t.TempDir(), false, []string{"images.example.com"})
	sum := sha256.Sum256([]byte(cover))
	if err := os.WriteFile(filepath.Join(art.dir, hex.EncodeToString(sum[:])), []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := art.Image(context.Background(), cover); err != nil || string(b) != "cached" {
		t.Errorf("cached cover: %q, %v", b, err)
	}
}

// --- the real snapshot, where ARIA_SITE names the site checkout ---

// TestSiteFixtureLibrary draws the Library over the site's snapshot at the
// site's capture size, each tab and the palette, and fails on any cover
// the cache lacks. ARIA_SHOTS keeps the frames.
func TestSiteFixtureLibrary(t *testing.T) {
	snap, listener, err := parseSiteSnapshot(siteSnapshotFile(t))
	if err != nil {
		t.Fatal(err)
	}
	art := newSiteArt(siteArtRoot(t), os.Getenv("ARIA_SITE_FETCH_ART") == "1", siteImageHosts(siteSnapshotFile(t)))
	s, tt, f := newSiteShell(t, 1360, 850, snap, listener, art)
	tt.SetScale(2)
	settle(tt)
	// Covers fade in as they land (FadeImg), on the tester's clock.
	tt.Advance(time.Second)
	settle(tt)

	if !tt.HasText("v" + f.version) {
		t.Errorf("the sidebar doesn't show v%s", f.version)
	}
	if !tt.HasText(snap.Saved[3].Track.Name) {
		t.Errorf("the bar doesn't show %q playing", snap.Saved[3].Track.Name)
	}
	if tt.HasText("PODCASTS") {
		t.Error("the Library has a Podcasts tab, over podcasts the snapshot doesn't hold")
	}
	shot(t, tt, "site-songs")
	for _, tab := range []struct{ label, want string }{
		{"ALBUMS", snap.Albums[0].Name},
		{"ARTISTS", snap.Artists[0].Name},
		{"PLAYLISTS", snap.Playlists[0].Name},
	} {
		if err := tt.Click(tab.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		tt.Advance(time.Second)
		settle(tt)
		if !tt.HasText(tab.want) {
			t.Errorf("%s: %q not shown", tab.label, tab.want)
		}
		shot(t, tt, "site-"+strings.ToLower(tab.label))
	}

	s.openPalette()
	settle(tt)
	tt.Type("lone")
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	for _, want := range []string{"Lonely Day", "Lonerism"} {
		if !tt.HasText(want) {
			t.Errorf("palette: %q not found for \"lone\"", want)
		}
	}
	for _, stranger := range []string{"Are you lonely?", "Malakxi"} {
		if tt.HasText(stranger) {
			t.Errorf("palette shows %q, a stranger's playlist", stranger)
		}
	}
	shot(t, tt, "site-palette")

	if m := art.Misses(); len(m) > 0 {
		t.Errorf("%d covers not in %s; run once with ARIA_SITE_FETCH_ART=1:\n  %s", len(m), siteArtRoot(t), strings.Join(m, "\n  "))
	}
}

// GetLyrics serves the fixture's synced lines for any song. They are not
// the real song's words, so the demos blur the lyric lines (aria.fm-i1wl.1).
func (f *siteFixture) GetLyrics(string) (*types.Lyrics, error) {
	return &types.Lyrics{Provider: "musixmatch", SyncType: "LINE_SYNCED", Lines: fixtureSyncedLines}, nil
}

// GetTrackCredits is the snapshot's credits for the song. For a song it
// has none for, the credits are its performers alone, who are the artists
// the song is by: true of any song, and all that is known of these without
// their liner notes. The canned fixture's credits are another song's, and
// a public page showing them would be a false record (aria.fm-i1wl.1).
func (f *siteFixture) GetTrackCredits(uri string) (*types.TrackCredits, error) {
	if c := f.snap.Credits[uri[strings.LastIndexByte(uri, ':')+1:]]; c != nil {
		return c, nil
	}
	t, ok := f.track(uri)
	if !ok || len(t.Artists) == 0 {
		return nil, nil
	}
	by := types.CreditRole{Title: "Performers"}
	for _, a := range t.Artists {
		by.Artists = append(by.Artists, types.CreditArtist{Name: a.Name, URI: a.URI})
	}
	return &types.TrackCredits{TrackTitle: t.Name, TrackURI: t.URI, Roles: []types.CreditRole{by}}, nil
}
