package app

import (
	"context"
	"errors"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// aria.fm-4n0l. Since 2026-11-14 the player refuses a play of a bare list of
// tracks: the service hands it a context it cannot resolve (400 from the
// context resolver), and the Web API answers 403 "Restriction violated". The
// same play had been answered 204 on 2026-10-31, with the same player. A play
// with an album context still loads. The artist page's Popular rows send
// such a list, so clicking one did nothing at all.

// refusingPlayer is the player as it answers now: a play without a context
// is refused, a play with one loads.
type refusingPlayer struct {
	*fakeAPI
	tracks map[string]*types.Track
}

func (p *refusingPlayer) Play(ctx context.Context, opts webapi.PlayOptions) error {
	_ = p.fakeAPI.Play(ctx, opts) // recorded
	if opts.ContextURI == "" {
		return refusedLoneTrack
	}
	return nil
}

func (p *refusingPlayer) GetTrack(_ context.Context, id string) (*types.Track, error) {
	return p.tracks[id], nil
}

// The player's refusals, by kind: the routing treats them alike.
var (
	errCannotLoad   = errors.New("this player cannot load a list")
	errNoSessionYet = errors.New("no session yet")
)

// listPlayApp is a session that cannot load a list locally (a cdylib
// without lrs_load_tracks): the Web API route and its album replay.
func listPlayApp(t *testing.T) (*App, *refusingPlayer) {
	t.Helper()
	a, p, lrs := localListApp(t)
	lrs.loadErr = errCannotLoad
	return a, p
}

// localListApp is the same session with a player that loads lists itself.
func localListApp(t *testing.T) (*App, *refusingPlayer, *fakePlayer) {
	t.Helper()
	a, _, _, lrs := lifecycleApp(t)
	p := &refusingPlayer{fakeAPI: newFakeAPI(), tracks: map[string]*types.Track{
		"one":   {ID: "one", URI: tr("one"), Album: types.Album{ID: "first", URI: al("first")}},
		"two":   {ID: "two", URI: tr("two"), Album: types.Album{ID: "second", URI: al("second")}},
		"three": {ID: "three", URI: tr("three"), Album: types.Album{ID: "third", URI: al("third")}},
	}}
	a.api = p
	a.mu.Lock()
	a.sessionState = SessionConnected
	a.ariaDeviceID = "dev"
	a.mu.Unlock()
	return a, p, lrs
}

// The last play sent, after any replay.
func lastPlay(t *testing.T, p *refusingPlayer) webapi.PlayOptions {
	t.Helper()
	plays := playsAfter(p.fakeAPI, 0)
	if len(plays) == 0 {
		t.Fatal("nothing was played")
	}
	return plays[len(plays)-1]
}

// Clicking a Popular row: the list, starting at the clicked track.
func TestARefusedTrackListPlaysTheClickedTrackInItsAlbum(t *testing.T) {
	a, p := listPlayApp(t)
	err := a.Play(types.PlayRequest{URIs: []string{tr("one"), tr("two"), tr("three")}, OffsetURI: tr("two")})
	if err != nil {
		t.Fatalf("Play: %v (the refusal reached the click: nothing plays)", err)
	}
	got := lastPlay(t, p)
	if got.ContextURI != al("second") || got.Offset == nil || got.Offset.URI != tr("two") {
		t.Fatalf("replayed %+v (offset %+v); want the clicked track's album, starting at it", got, got.Offset)
	}
	if len(got.URIs) != 0 {
		t.Errorf("the replay still carries the list %v; a context play takes none", got.URIs)
	}
}

// A list with no offset (a shuffled library) starts at its first track.
func TestARefusedTrackListWithNoOffsetPlaysItsFirstTrackInItsAlbum(t *testing.T) {
	a, p := listPlayApp(t)
	if err := a.Play(types.PlayRequest{URIs: []string{tr("three"), tr("one")}}); err != nil {
		t.Fatalf("Play: %v", err)
	}
	got := lastPlay(t, p)
	if got.ContextURI != al("third") || got.Offset == nil || got.Offset.URI != tr("three") {
		t.Fatalf("replayed %+v (offset %+v); want the first track's album, starting at it", got, got.Offset)
	}
}

// Only the player's refusal is replayed, and only a play that names a track
// to start at.
func TestOnlyARefusedPlayOfTracksIsReplayedInAnAlbum(t *testing.T) {
	api := &fakeTrackAPI{tracks: map[string]*types.Track{
		"a": {ID: "a", URI: tr("a"), Album: types.Album{ID: "x", URI: al("x")}},
	}}
	cases := []struct {
		name string
		opts webapi.PlayOptions
		err  error
	}{
		{"a context play", webapi.PlayOptions{ContextURI: al("x"), Offset: &webapi.PlayOffset{URI: tr("a")}}, refusedLoneTrack},
		{"a list starting at an episode", webapi.PlayOptions{URIs: []string{tr("a"), ep("b")}, Offset: &webapi.PlayOffset{URI: ep("b")}}, refusedLoneTrack},
		{"a list starting past its end", webapi.PlayOptions{URIs: []string{tr("a"), tr("b")}, Offset: &webapi.PlayOffset{Position: 5}}, refusedLoneTrack},
		{"a list, another 403", webapi.PlayOptions{URIs: []string{tr("a"), tr("b")}}, &webapi.APIError{Status: 403, Message: "Premium required"}},
		{"a list, no device", webapi.PlayOptions{URIs: []string{tr("a"), tr("b")}}, webapi.ErrNoActiveDevice},
	}
	for _, c := range cases {
		if _, ok := refusedTracksInAlbum(context.Background(), api, c.opts, c.err); ok {
			t.Errorf("%s: replayed in an album; only a refused play of tracks should be", c.name)
		}
	}
	if len(api.asked) != 0 {
		t.Errorf("looked up %v for plays that are not replayed", api.asked)
	}
}

// A list that starts by position starts at the track in that position.
func TestARefusedTrackListStartingByPositionPlaysThatTrackInItsAlbum(t *testing.T) {
	api := &fakeTrackAPI{tracks: map[string]*types.Track{
		"b": {ID: "b", URI: tr("b"), Album: types.Album{ID: "y", URI: al("y")}},
	}}
	opts := webapi.PlayOptions{URIs: []string{tr("a"), tr("b")}, Offset: &webapi.PlayOffset{Position: 1}, DeviceID: "dev"}
	got, ok := refusedTracksInAlbum(context.Background(), api, opts, refusedLoneTrack)
	if !ok || got.ContextURI != al("y") || got.Offset == nil || got.Offset.URI != tr("b") {
		t.Fatalf("got %+v (offset %+v), %v; want the second track's album, starting at it", got, got.Offset, ok)
	}
}

// aria.fm-4n0l.2. A list played on this device is loaded by the player
// itself (lrs_load_tracks), which builds the list's context here and asks
// the service to resolve nothing: the whole list plays, from the clicked
// track, and the Web API is not asked at all.
func TestAListOnThisDeviceIsLoadedByThePlayer(t *testing.T) {
	a, p, lrs := localListApp(t)
	list := []string{tr("one"), tr("two"), tr("three")}
	if err := a.Play(types.PlayRequest{URIs: list, OffsetURI: tr("two"), PositionMs: 4000}); err != nil {
		t.Fatalf("Play: %v", err)
	}
	loads := lrs.trackLoads()
	if len(loads) != 1 {
		t.Fatalf("%d local load(s), want the list loaded once", len(loads))
	}
	got := loads[0]
	if len(got.uris) != 3 || got.uris[0] != tr("one") || got.uris[2] != tr("three") || got.start != 1 || got.positionMs != 4000 {
		t.Errorf("loaded %+v; want the whole list, starting at the clicked track (1), at 4000ms", got)
	}
	if plays := playsAfter(p.fakeAPI, 0); len(plays) != 0 {
		t.Errorf("the Web API was asked to play %+v as well", plays)
	}
}

// The start is the offset's URI, the offset's position, or none (-1).
func TestTheLocalLoadStartsWhereThePlayAsked(t *testing.T) {
	list := []string{tr("one"), tr("two"), tr("three")}
	for _, c := range []struct {
		name  string
		opts  webapi.PlayOptions
		start int
	}{
		{"no offset", webapi.PlayOptions{URIs: list}, -1},
		{"by uri", webapi.PlayOptions{URIs: list, Offset: &webapi.PlayOffset{URI: tr("three")}}, 2},
		{"by position", webapi.PlayOptions{URIs: list, Offset: &webapi.PlayOffset{Position: 1}}, 1},
	} {
		a, _, lrs := localListApp(t)
		c.opts.DeviceID = "dev"
		if err := a.playWithRetry(c.opts); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if loads := lrs.trackLoads(); len(loads) != 1 || loads[0].start != c.start {
			t.Errorf("%s: loads %+v, want one starting at %d", c.name, loads, c.start)
		}
	}
}

// Radio and autoplay play their lists through playWithRetry, not App.Play:
// the same route has to cover them.
func TestARadioListOnThisDeviceIsLoadedByThePlayer(t *testing.T) {
	a, p, lrs := localListApp(t)
	if err := a.playWithRetry(webapi.PlayOptions{URIs: []string{tr("one"), tr("two")}, DeviceID: "dev"}); err != nil {
		t.Fatalf("playWithRetry: %v", err)
	}
	if len(lrs.trackLoads()) != 1 {
		t.Fatalf("a radio list was not loaded by the player; Web API plays %v", playsAfter(p.fakeAPI, 0))
	}
}

// What the player cannot load goes the Web API way, as before.
func TestWhatThePlayerCannotLoadGoesTheWebAPIWay(t *testing.T) {
	list := []string{tr("one"), tr("two")}
	for _, c := range []struct {
		name    string
		opts    webapi.PlayOptions
		loadErr error
		loads   int
	}{
		{"a context play", webapi.PlayOptions{ContextURI: al("first"), DeviceID: "dev"}, nil, 0},
		{"another device", webapi.PlayOptions{URIs: list, DeviceID: "phone"}, nil, 0},
		{"a start not in the list", webapi.PlayOptions{URIs: list, Offset: &webapi.PlayOffset{URI: tr("three")}, DeviceID: "dev"}, nil, 0},
		{"no session yet", webapi.PlayOptions{URIs: list, DeviceID: "dev"}, errNoSessionYet, 1},
		{"an older player", webapi.PlayOptions{URIs: list, DeviceID: "dev"}, errCannotLoad, 1},
	} {
		a, p, lrs := localListApp(t)
		lrs.loadErr = c.loadErr
		_ = a.playWithRetry(c.opts)
		if got := len(lrs.trackLoads()); got != c.loads {
			t.Errorf("%s: %d local load(s), want %d", c.name, got, c.loads)
		}
		if plays := playsAfter(p.fakeAPI, 0); len(plays) != 1 {
			t.Errorf("%s: %d Web API play(s), want the play sent the Web API way", c.name, len(plays))
		}
	}
}
