package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"aria.fm/internal/librespot"
	"aria.fm/internal/radio"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Radio driven through the spotifyAPI fakes (aria.fm-q2w8). The cases target
// what fails silently: wrong batch sizes, wrong cache keys, top-ups on every
// poll, repeats. All of those still play music without an error.

// radioPlayer is a fakePlayer that can answer the autoplay-context fetch.
type radioPlayer struct {
	fakePlayer
	ctxJSON  []byte
	ctxErr   error
	ctxCalls []string
	pages    map[string][]byte
}

func (p *radioPlayer) GetAutoplayContext(seedURI string) ([]byte, error) {
	p.ctxCalls = append(p.ctxCalls, seedURI)
	return p.ctxJSON, p.ctxErr
}

func (p *radioPlayer) AuthedGet(url string) ([]byte, error) {
	if b, ok := p.pages[url]; ok {
		return b, nil
	}
	return nil, errors.New("no such page: " + url)
}

// autoplayContext builds the payload librespot's autoplay engine returns:
// one page of track URIs plus an optional continuation URL.
func autoplayContext(next string, uris ...string) []byte {
	type tr struct {
		URI string `json:"uri"`
	}
	ts := make([]tr, len(uris))
	for i, u := range uris {
		ts[i] = tr{URI: u}
	}
	page := map[string]any{"tracks": ts}
	if next != "" {
		page["next_page_url"] = next
	}
	b, _ := json.Marshal(map[string]any{"pages": []any{page}})
	return b
}

func uris(n int, prefix string) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, "spotify:track:"+prefix+string(rune('a'+i%26))+string(rune('0'+i/26)))
	}
	return out
}

// recorder is an Emitter that keeps every event for assertion.
type recorder struct {
	events []string
	data   []any
}

func (r *recorder) Emit(event string, data any) {
	r.events = append(r.events, event)
	r.data = append(r.data, data)
}

// radioApp is a session on a cdylib without lrs_load_tracks, so the
// station's list goes out as a Web API play: the route these tests pin.
// radioHereApp is the same session whose player loads the list itself
// (aria.fm-4n0l.2).
func radioApp(t *testing.T, f *fakeAPI, p *radioPlayer) (*App, *recorder) {
	t.Helper()
	if p != nil {
		p.loadErr = errCannotLoad
	}
	return radioHereApp(t, f, p)
}

func radioHereApp(t *testing.T, f *fakeAPI, p *radioPlayer) (*App, *recorder) {
	t.Helper()
	rec := &recorder{}
	return &App{
		ctx:          context.Background(),
		api:          f,
		librespot:    p,
		auth:         &fakeAuth{},
		emit:         rec,
		stationCache: newStationCache(),
		ariaDeviceID: "aria-device",
	}, rec
}

// playedOptions returns the PlayOptions of the first recorded Play.
func playedOptions(t *testing.T, f *fakeAPI) webapi.PlayOptions {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.method == "Play" {
			return c.args[0].(webapi.PlayOptions)
		}
	}
	t.Fatal("no Play was issued")
	return webapi.PlayOptions{}
}

func TestStartRadioPlaysTheFirstBatchOnAriasDevice(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1", "spotify:track:t2")}
	a, rec := radioApp(t, f, p)

	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	// /play without a device id goes to whatever Spotify last considered
	// active, such as the user's phone.
	if n := f.count("Play"); n != 1 {
		t.Fatalf("Play called %d times, want 1", n)
	}
	opts := playedOptions(t, f)
	if opts.DeviceID != "aria-device" {
		t.Fatalf("played on device %q, want aria-device", opts.DeviceID)
	}
	if len(opts.URIs) != 2 || opts.URIs[0] != "spotify:track:t1" || opts.URIs[1] != "spotify:track:t2" {
		t.Fatalf("played %v, want the station's first batch", opts.URIs)
	}
	if a.ActiveRadioSeed() != "spotify:artist:r1" {
		t.Fatalf("seed = %q, want spotify:artist:r1", a.ActiveRadioSeed())
	}
	if len(rec.events) != 1 || rec.events[0] != "radio:started" {
		t.Fatalf("events = %v, want [radio:started]", rec.events)
	}
	if rec.data[0] != "spotify:artist:r1" {
		t.Fatalf("radio:started carried %v, want the seed", rec.data[0])
	}
}

func TestStartRadioTakesAtMostTheInitialBatch(t *testing.T) {
	// The uris array has an undocumented ceiling. Handing it everything a
	// station can produce fails the whole play, silently, for long stations.
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(120, "t")...)}
	a, _ := radioApp(t, f, p)

	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	opts := playedOptions(t, f)
	if len(opts.URIs) != radioInitialBatch {
		t.Fatalf("played %d uris, want %d", len(opts.URIs), radioInitialBatch)
	}
}

func TestStartRadioDropsCachedStationPages(t *testing.T) {
	// A fresh resolve orders tracks differently from any cached snapshot, so
	// leaving the cache in place makes the station page disagree with what
	// is playing (aria.fm-q5bs).
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, _ := radioApp(t, f, p)
	a.stationCache.put("spotify:artist:r1", &types.StationView{Seed: "stale"})

	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	if v := a.stationCache.get("spotify:artist:r1"); v != nil {
		t.Fatalf("stale snapshot survived StartRadio: %+v", v)
	}
}

func TestStartRadioNeedsADeviceBeforeItPlays(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, _ := radioApp(t, f, p)
	a.ariaDeviceID = ""

	// waitForDevice's 2s timeout is not worth spending here; a canceled
	// context takes the same branch the timeout does.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.ctx = ctx

	if err := a.StartRadio("spotify:artist:r1"); !errors.Is(err, webapi.ErrNoActiveDevice) {
		t.Fatalf("got %v, want ErrNoActiveDevice", err)
	}
	if n := f.count("Play"); n != 0 {
		t.Fatalf("played with no device (%d calls)", n)
	}
}

func TestStartRadioWithoutALocalPlayerIsUnsupported(t *testing.T) {
	f := newFakeAPI()
	a, _ := radioApp(t, f, nil)
	a.librespot = nil
	if err := a.StartRadio("spotify:artist:r1"); !errors.Is(err, librespot.ErrAutoplayUnsupported) {
		t.Fatalf("got %v, want ErrAutoplayUnsupported", err)
	}
}

func TestStartRadioReportsASeedWithNoStation(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxErr: librespot.ErrNoStation}
	a, _ := radioApp(t, f, p)
	if err := a.StartRadio("spotify:album:x"); !errors.Is(err, radio.ErrNoStation) {
		t.Fatalf("got %v, want ErrNoStation", err)
	}
	if a.ActiveRadioSeed() != "" {
		t.Fatalf("a failed start left a seed behind: %q", a.ActiveRadioSeed())
	}
}

func TestStartRadioDoesNotRecordAStationWhenPlayFails(t *testing.T) {
	// A recorded station with nothing playing means the next poll tops up a
	// queue for a session that does not exist.
	boom := errors.New("boom")
	f := newFakeAPI().fails("Play", boom)
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, rec := radioApp(t, f, p)

	if err := a.StartRadio("spotify:artist:r1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if a.ActiveRadioSeed() != "" {
		t.Fatalf("seed recorded after a failed play: %q", a.ActiveRadioSeed())
	}
	if len(rec.events) != 0 {
		t.Fatalf("emitted %v after a failed play", rec.events)
	}
}

// --- the station page -----------------------------------------------------

func TestGetStationHydratesTheSnapshotItShows(t *testing.T) {
	f := newFakeAPI().
		returns("GetArtist", &types.Artist{ID: "r1", Name: "Bowie", Images: []types.Image{{URL: "art.jpg"}}}).
		returns("GetTracks", []types.Track{{Name: "Heroes"}})
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1", "spotify:track:t2")}
	a, _ := radioApp(t, f, p)

	v, err := a.GetStation("spotify:artist:r1")
	if err != nil {
		t.Fatalf("GetStation: %v", err)
	}
	if v.Seed != "spotify:artist:r1" || v.Name != "Bowie Radio" || v.ImageURL != "art.jpg" {
		t.Fatalf("view = %+v", v)
	}
	if len(v.Tracks) != 1 || v.Tracks[0].Name != "Heroes" {
		t.Fatalf("tracks = %+v", v.Tracks)
	}
	// The ids handed to /tracks are the bare ids, not the full URIs.
	f.mu.Lock()
	got := f.calls[0]
	f.mu.Unlock()
	if got.method != "GetTracks" {
		t.Fatalf("first call was %s, want GetTracks", got.method)
	}
	ids := got.args[0].([]string)
	if len(ids) != 2 || ids[0] != "t1" || ids[1] != "t2" {
		t.Fatalf("ids = %v, want [t1 t2]", ids)
	}
}

func TestGetStationServesTheCachedSnapshot(t *testing.T) {
	// The page has to look the same every time it is opened — the playing
	// row is highlighted in place, not hoisted — so a second visit must not
	// re-resolve.
	f := newFakeAPI().
		returns("GetArtist", &types.Artist{ID: "r1", Name: "Bowie"}).
		returns("GetTracks", []types.Track{{Name: "Heroes"}})
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, _ := radioApp(t, f, p)

	first, err := a.GetStation("spotify:artist:r1")
	if err != nil {
		t.Fatalf("first GetStation: %v", err)
	}
	second, err := a.GetStation("spotify:artist:r1")
	if err != nil {
		t.Fatalf("second GetStation: %v", err)
	}
	if first != second {
		t.Fatalf("second visit re-resolved the station")
	}
	if len(p.ctxCalls) != 1 {
		t.Fatalf("resolved %d times, want 1", len(p.ctxCalls))
	}
}

func TestGetStationCachesUnderTheSeedThatWasAsked(t *testing.T) {
	// A track seed resolves to its primary artist, so the station's own Seed
	// differs from the requested one. Caching under the resolved seed leaves
	// the track-seed page permanently uncached.
	f := newFakeAPI().
		returns("GetTrack", &types.Track{Name: "Heroes", Artists: []types.Artist{{ID: "r1"}}}).
		returns("GetArtist", &types.Artist{ID: "r1", Name: "Bowie"}).
		returns("GetTracks", []types.Track{{Name: "Heroes"}})
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t9")}
	p.ctxErr = librespot.ErrNoStation
	a, _ := radioApp(t, f, p)

	// First GetAutoplayContext fails with no-station (track seed), the
	// fallback resolves the artist, and the retry succeeds.
	calls := 0
	p2 := &radioPlayer{}
	p2.ctxJSON = autoplayContext("", "spotify:track:t9")
	a.librespot = &scriptedRadioPlayer{radioPlayer: p2, onContext: func(seed string) ([]byte, error) {
		calls++
		if calls == 1 {
			return nil, librespot.ErrNoStation
		}
		return autoplayContext("", "spotify:track:t9"), nil
	}}

	if _, err := a.GetStation("spotify:track:t9"); err != nil {
		t.Fatalf("GetStation: %v", err)
	}
	if v := a.stationCache.get("spotify:track:t9"); v == nil {
		t.Fatal("the requested seed was not cached")
	}
}

// scriptedRadioPlayer lets a test drive GetAutoplayContext per call.
type scriptedRadioPlayer struct {
	*radioPlayer
	onContext func(seed string) ([]byte, error)
}

func (p *scriptedRadioPlayer) GetAutoplayContext(seed string) ([]byte, error) {
	return p.onContext(seed)
}

func TestGetStationWithoutALocalPlayerIsUnsupported(t *testing.T) {
	a, _ := radioApp(t, newFakeAPI(), nil)
	a.librespot = nil
	if _, err := a.GetStation("spotify:artist:r1"); !errors.Is(err, librespot.ErrAutoplayUnsupported) {
		t.Fatalf("got %v, want ErrAutoplayUnsupported", err)
	}
}

func TestGetStationSurfacesTheHydrationError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetTracks", boom)
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, _ := radioApp(t, f, p)
	if _, err := a.GetStation("spotify:artist:r1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if v := a.stationCache.get("spotify:artist:r1"); v != nil {
		t.Fatal("a failed resolve was cached")
	}
}

// --- the seed's display metadata ------------------------------------------

func TestStationMetaNamesEachSeedKind(t *testing.T) {
	cases := []struct {
		seed      string
		id        string
		method    string
		ret       any
		wantName  string
		wantImage string
	}{
		{"spotify:track:t1", "t1", "GetTrack",
			&types.Track{Name: "Heroes", Album: types.Album{Images: []types.Image{{URL: "cover.jpg"}}}},
			"Heroes Radio", "cover.jpg"},
		{"spotify:artist:r1", "r1", "GetArtist",
			&types.Artist{Name: "Bowie", Images: []types.Image{{URL: "portrait.jpg"}}},
			"Bowie Radio", "portrait.jpg"},
		{"spotify:album:al1", "al1", "GetAlbum",
			&types.Album{Name: "Low", Images: []types.Image{{URL: "low.jpg"}}},
			"Low Radio", "low.jpg"},
		{"spotify:playlist:p1", "p1", "GetPlaylist",
			&types.Playlist{Name: "Mix", Images: []types.Image{{URL: "mix.jpg"}}},
			"Mix Radio", "mix.jpg"},
	}
	for _, c := range cases {
		t.Run(c.method, func(t *testing.T) {
			f := newFakeAPI().returns(c.method, c.ret)
			a, _ := radioApp(t, f, nil)
			name, image := a.stationMeta(c.seed)
			if name != c.wantName || image != c.wantImage {
				t.Fatalf("got (%q, %q), want (%q, %q)", name, image, c.wantName, c.wantImage)
			}
			// The seed kind picks the lookup. Asking /albums for an artist
			// id returns 404 and the page falls back to "Radio" — which
			// looks like a Spotify hiccup, not a routing bug.
			wantCall(t, f, c.method+"("+c.id+")")
		})
	}
}

func TestStationMetaFallsBackWhenTheSeedIsUnreadable(t *testing.T) {
	a, _ := radioApp(t, newFakeAPI(), nil)
	for _, seed := range []string{"", "spotify", "spotify:artist", "spotify:podcast:x"} {
		name, image := a.stationMeta(seed)
		if name != "Radio" || image != "" {
			t.Fatalf("stationMeta(%q) = (%q, %q), want (Radio, \"\")", seed, name, image)
		}
	}
}

func TestStationMetaFallsBackWhenTheLookupFails(t *testing.T) {
	f := newFakeAPI().fails("GetArtist", errors.New("boom"))
	a, _ := radioApp(t, f, nil)
	name, image := a.stationMeta("spotify:artist:r1")
	if name != "Radio" || image != "" {
		t.Fatalf("got (%q, %q), want (Radio, \"\")", name, image)
	}
}

func TestFirstImageOnAnEntityWithNoArt(t *testing.T) {
	if got := firstImage(nil); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	if got := firstImage([]types.Image{{URL: "a"}, {URL: "b"}}); got != "a" {
		t.Fatalf("got %q, want the first (largest) image", got)
	}
}

// --- playing a displayed snapshot -----------------------------------------

func TestPlayStationPlaysTheListOnScreen(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:x1")}
	a, rec := radioApp(t, f, p)

	shown := []string{"spotify:track:s1", "spotify:track:s2"}
	if err := a.PlayStation("spotify:artist:r1", shown); err != nil {
		t.Fatalf("PlayStation: %v", err)
	}
	opts := playedOptions(t, f)
	if len(opts.URIs) != 2 || opts.URIs[0] != "spotify:track:s1" || opts.URIs[1] != "spotify:track:s2" {
		t.Fatalf("played %v, want the displayed order", opts.URIs)
	}
	if a.ActiveRadioSeed() != "spotify:artist:r1" {
		t.Fatalf("seed = %q", a.ActiveRadioSeed())
	}
	if len(rec.events) == 0 || rec.events[len(rec.events)-1] != "radio:started" {
		t.Fatalf("events = %v, want radio:started last", rec.events)
	}
}

func TestPlayStationCapsThePlayedBatch(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:x1")}
	a, _ := radioApp(t, f, p)

	if err := a.PlayStation("spotify:artist:r1", uris(90, "s")); err != nil {
		t.Fatalf("PlayStation: %v", err)
	}
	opts := playedOptions(t, f)
	if len(opts.URIs) != radioInitialBatch {
		t.Fatalf("played %d uris, want %d", len(opts.URIs), radioInitialBatch)
	}
}

func TestPlayStationRejectsAnEmptyList(t *testing.T) {
	f := newFakeAPI()
	a, _ := radioApp(t, f, &radioPlayer{})
	if err := a.PlayStation("spotify:artist:r1", nil); !errors.Is(err, radio.ErrNoStation) {
		t.Fatalf("got %v, want ErrNoStation", err)
	}
	if n := f.count("Play"); n != 0 {
		t.Fatalf("played an empty list (%d calls)", n)
	}
}

func TestPlayStationStillPlaysWhenTheContinuationCannotOpen(t *testing.T) {
	// Best-effort continuation: the snapshot plays through, it just will not
	// auto-extend. Failing the call instead would break the button.
	f := newFakeAPI()
	p := &radioPlayer{ctxErr: errors.New("hermes down")}
	a, _ := radioApp(t, f, p)

	if err := a.PlayStation("spotify:artist:r1", []string{"spotify:track:s1"}); err != nil {
		t.Fatalf("PlayStation: %v", err)
	}
	if n := f.count("Play"); n != 1 {
		t.Fatalf("Play called %d times, want 1", n)
	}
}

// --- topping the queue up -------------------------------------------------

func TestMaybeExtendRadioIsSilentWithNoStation(t *testing.T) {
	f := newFakeAPI()
	a, _ := radioApp(t, f, nil)
	a.maybeExtendRadio()
	if len(f.log()) != 0 {
		t.Fatalf("called %v with no station active", f.log())
	}
}

func TestMaybeExtendRadioWaitsForTheLowWaterMark(t *testing.T) {
	// This runs on every poll. Topping up above the mark turns a 2-second
	// loop into a stream of AddToQueue writes.
	full := make([]types.Track, radioLowWater)
	f := newFakeAPI().returns("GetQueue", &types.Queue{Queue: full})
	// The station must have plenty left after StartRadio's first batch;
	// with an exhausted one, an early return and an empty top-up look the
	// same from here.
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(120, "t")...)}
	a, _ := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	if a.ActiveRadioSeed() == "" {
		t.Fatal("no station active; the case under test cannot arise")
	}

	a.maybeExtendRadio()
	if n := f.count("AddToQueue"); n != 0 {
		t.Fatalf("topped up at the low-water mark (%d adds)", n)
	}
	if a.ActiveRadioSeed() == "" {
		t.Fatal("the station was cleared; it still had tracks")
	}
}

func TestMaybeExtendRadioRefillsToTheTarget(t *testing.T) {
	f := newFakeAPI().returns("GetQueue", &types.Queue{Queue: make([]types.Track, 3)})
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(100, "t")...)}
	a, _ := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}

	a.maybeExtendRadio()
	if n := f.count("AddToQueue"); n != radioRefillTo-3 {
		t.Fatalf("queued %d, want %d (refill to %d from 3)", n, radioRefillTo-3, radioRefillTo)
	}
}

func TestMaybeExtendRadioEndsTheStationWhenItRunsOut(t *testing.T) {
	// An exhausted station that stays recorded keeps the RADIO badge lit
	// over a queue that will never refill.
	f := newFakeAPI().returns("GetQueue", &types.Queue{Queue: make([]types.Track, 1)})
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, rec := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}

	a.maybeExtendRadio()
	if a.ActiveRadioSeed() != "" {
		t.Fatalf("exhausted station still active: %q", a.ActiveRadioSeed())
	}
	if rec.events[len(rec.events)-1] != "radio:stopped" {
		t.Fatalf("events = %v, want radio:stopped last", rec.events)
	}
}

func TestMaybeExtendRadioBacksOffOnAQueueWriteFailure(t *testing.T) {
	// Retrying the rest of the batch against a failing endpoint is how a
	// transient 502 becomes twenty of them.
	f := newFakeAPI().
		returns("GetQueue", &types.Queue{Queue: make([]types.Track, 1)}).
		fails("AddToQueue", errors.New("502"))
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(60, "t")...)}
	a, _ := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}

	a.maybeExtendRadio()
	if n := f.count("AddToQueue"); n != 1 {
		t.Fatalf("kept writing after a failure (%d adds)", n)
	}
}

func TestMaybeExtendRadioIgnoresAnUnreadableQueue(t *testing.T) {
	f := newFakeAPI().fails("GetQueue", errors.New("boom"))
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(60, "t")...)}
	a, _ := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}

	a.maybeExtendRadio()
	if n := f.count("AddToQueue"); n != 0 {
		t.Fatalf("topped up against an unknown queue (%d adds)", n)
	}
}

func TestClearRadioEmitsOnceAndIsIdempotent(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", "spotify:track:t1")}
	a, rec := radioApp(t, f, p)
	if err := a.StartRadio("spotify:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	before := len(rec.events)

	a.clearRadio()
	a.clearRadio()
	if got := rec.events[before:]; len(got) != 1 || got[0] != "radio:stopped" {
		t.Fatalf("events after two clears = %v, want one radio:stopped", got)
	}
	if a.ActiveRadioSeed() != "" {
		t.Fatalf("seed survived clearRadio: %q", a.ActiveRadioSeed())
	}
}

// --- the radio.Backend adapter --------------------------------------------

func TestRadioBackendMapsTheNoStationError(t *testing.T) {
	// radio.Open's track→artist fallback is keyed on radio.ErrNoStation.
	// Passing librespot's own error through means a bare track seed reports
	// "no station" instead of falling back to the artist.
	p := &radioPlayer{ctxErr: librespot.ErrNoStation}
	a, _ := radioApp(t, newFakeAPI(), p)
	if _, err := a.radioBackend().GetAutoplayContext("spotify:track:t1"); !errors.Is(err, radio.ErrNoStation) {
		t.Fatalf("got %v, want radio.ErrNoStation", err)
	}
}

func TestRadioBackendResolvesAPrimaryArtist(t *testing.T) {
	f := newFakeAPI().returns("GetTrack", &types.Track{Artists: []types.Artist{{ID: "r1"}, {ID: "r2"}}})
	a, _ := radioApp(t, f, &radioPlayer{})
	got, err := a.radioBackend().PrimaryArtistURI("spotify:track:t1")
	if err != nil || got != "spotify:artist:r1" {
		t.Fatalf("got (%q, %v), want spotify:artist:r1", got, err)
	}
	wantCall(t, f, "GetTrack(t1)")
}

func TestRadioBackendReportsATrackWithNoArtist(t *testing.T) {
	f := newFakeAPI().returns("GetTrack", &types.Track{})
	a, _ := radioApp(t, f, &radioPlayer{})
	if _, err := a.radioBackend().PrimaryArtistURI("spotify:track:t1"); !errors.Is(err, radio.ErrNoStation) {
		t.Fatalf("got %v, want radio.ErrNoStation", err)
	}
}

func TestRadioBackendSurfacesTheTrackLookupError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetTrack", boom)
	a, _ := radioApp(t, f, &radioPlayer{})
	if _, err := a.radioBackend().PrimaryArtistURI("spotify:track:t1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestRadioBackendPassesAuthedGetThrough(t *testing.T) {
	p := &radioPlayer{pages: map[string][]byte{"https://example/page": []byte("body")}}
	a, _ := radioApp(t, newFakeAPI(), p)
	got, err := a.radioBackend().AuthedGet("https://example/page")
	if err != nil || string(got) != "body" {
		t.Fatalf("got (%q, %v), want body", got, err)
	}
}

// aria.fm-4n0l.2. On a player that loads lists itself, the station's first
// batch is loaded here: the Web API play of a list is refused since
// 2026-11-14, which left Start radio failing with a sign-in toast.
func TestStartRadioLoadsTheFirstBatchOnThisDevice(t *testing.T) {
	f := newFakeAPI()
	p := &radioPlayer{ctxJSON: autoplayContext("", uris(120, "t")...)}
	a, rec := radioHereApp(t, f, p)

	if err := a.StartRadio("svc:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	loads := p.trackLoads()
	if len(loads) != 1 {
		t.Fatalf("%d local load(s), want the first batch loaded once; Web API calls %v", len(loads), f.log())
	}
	if got := loads[0]; len(got.uris) != radioInitialBatch || got.uris[0] != uris(1, "t")[0] || got.start != -1 {
		t.Fatalf("loaded %d uris from %v at %d, want the first %d from the top", len(got.uris), got.uris[:1], got.start, radioInitialBatch)
	}
	if n := f.count("Play"); n != 0 {
		t.Fatalf("the Web API was asked to play as well (%d)", n)
	}
	if a.ActiveRadioSeed() != "svc:artist:r1" || len(rec.events) != 1 || rec.events[0] != "radio:started" {
		t.Fatalf("seed %q, events %v; want the station recorded and announced", a.ActiveRadioSeed(), rec.events)
	}
}

// A load the player refuses falls back to the Web API, and a failure there
// still records no station.
func TestStartRadioRecordsNoStationWhenNeitherRoutePlays(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("Play", boom)
	p := &radioPlayer{ctxJSON: autoplayContext("", "svc:track:t1")}
	a, _ := radioHereApp(t, f, p)
	p.loadErr = errNoSessionYet

	if err := a.StartRadio("svc:artist:r1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if a.ActiveRadioSeed() != "" {
		t.Fatalf("seed recorded after neither route played: %q", a.ActiveRadioSeed())
	}
}

// aria.fm-4n0l.4. Start radio played one resolve of the station and the
// radio page showed another: each resolve is ordered differently, and
// StartRadio cleared the cache the page reads. Next then seemed to skip
// rows (live, 2026-11-15: #2 to #5, then #2 to #10). The page must show
// what was played, in the order played.
func TestTheStationPageShowsWhatStartRadioPlayed(t *testing.T) {
	f := newFakeAPI()
	played := []string{"svc:track:t1", "svc:track:t2", "svc:track:t3"}
	tracks := make([]types.Track, 0, len(played))
	for _, u := range played {
		tracks = append(tracks, types.Track{ID: u[len("svc:track:"):], URI: u})
	}
	f.returns("GetArtist", &types.Artist{Name: "R1"})
	p := &radioPlayer{ctxJSON: autoplayContext("", played...)}
	a, _ := radioHereApp(t, f, p)
	a.api = &tracksInOrder{fakeAPI: f, tracks: tracks}

	if err := a.StartRadio("svc:artist:r1"); err != nil {
		t.Fatalf("StartRadio: %v", err)
	}
	// A second resolve would come back in another order.
	p.ctxJSON = autoplayContext("", "svc:track:t3", "svc:track:t1", "svc:track:t2")

	view, err := a.GetStation("svc:artist:r1")
	if err != nil {
		t.Fatalf("GetStation: %v", err)
	}
	loads := p.trackLoads()
	if len(loads) != 1 {
		t.Fatalf("%d loads", len(loads))
	}
	if len(view.Tracks) != len(loads[0].uris) {
		t.Fatalf("the page shows %d tracks, %d were played", len(view.Tracks), len(loads[0].uris))
	}
	for i := range view.Tracks {
		if view.Tracks[i].URI != loads[0].uris[i] {
			t.Fatalf("row %d is %s, the player's %d is %s: the page and the playback disagree", i+1, view.Tracks[i].URI, i+1, loads[0].uris[i])
		}
	}
}

// tracksInOrder answers GetTracks in the order asked, as the Web API does.
type tracksInOrder struct {
	*fakeAPI
	tracks []types.Track
}

func (f *tracksInOrder) GetTracks(_ context.Context, ids []string) ([]types.Track, error) {
	out := make([]types.Track, 0, len(ids))
	for _, id := range ids {
		for _, t := range f.tracks {
			if t.ID == id {
				out = append(out, t)
			}
		}
	}
	return out, nil
}
