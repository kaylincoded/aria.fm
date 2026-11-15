package app

import (
	"context"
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

func listPlayApp(t *testing.T) (*App, *refusingPlayer) {
	t.Helper()
	a, _, _, _ := lifecycleApp(t)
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
	return a, p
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
