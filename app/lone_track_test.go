package app

import (
	"context"
	"errors"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The player's refusal of a lone track on a session with no context loaded,
// as the Web API reported it on 2026-11-14 (aria.fm-dcvh).
var refusedLoneTrack = &webapi.APIError{Status: 403, Message: "Player command failed: Restriction violated", Reason: "UNKNOWN"}

// tr, al and ep are the URIs the fixtures use, under a made-up scheme: the
// replay reads only the kind and the id.
func tr(id string) string          { return uriOf("track", id) }
func al(id string) string          { return uriOf("album", id) }
func ep(id string) string          { return uriOf("episode", id) }
func uriOf(kind, id string) string { return "svc:" + kind + ":" + id }

type fakeTrackAPI struct {
	tracks map[string]*types.Track
	err    error
	asked  []string
}

func (f *fakeTrackAPI) GetEpisode(context.Context, string) (*types.Episode, error) {
	return nil, errors.New("no episode")
}

func (f *fakeTrackAPI) GetTrack(_ context.Context, id string) (*types.Track, error) {
	f.asked = append(f.asked, id)
	if f.err != nil {
		return nil, f.err
	}
	return f.tracks[id], nil
}

func TestARefusedLoneTrackIsPlayedInItsAlbum(t *testing.T) {
	api := &fakeTrackAPI{tracks: map[string]*types.Track{
		"bohemian": {ID: "bohemian", URI: tr("bohemian"), Album: types.Album{ID: "opera", URI: al("opera")}},
	}}
	opts := webapi.PlayOptions{URIs: []string{tr("bohemian")}, PositionMs: 1200, DeviceID: "dev"}

	got, ok := refusedTracksInAlbum(context.Background(), api, opts, refusedLoneTrack)
	if !ok {
		t.Fatal("a lone track the player refused was not replayed in its album")
	}
	if got.ContextURI != al("opera") || got.Offset == nil || got.Offset.URI != tr("bohemian") {
		t.Fatalf("replay = context %q offset %+v, want the album with the track as the offset", got.ContextURI, got.Offset)
	}
	if len(got.URIs) != 0 {
		t.Fatalf("replay still carries uris %v; a context play takes none", got.URIs)
	}
	if got.DeviceID != "dev" || got.PositionMs != 1200 {
		t.Fatalf("replay lost the device or position: %+v", got)
	}
}

func TestOnlyALoneTrackRefusedByThePlayerIsReplayedAmongSingleTracks(t *testing.T) {
	api := &fakeTrackAPI{tracks: map[string]*types.Track{
		"a": {ID: "a", URI: tr("a"), Album: types.Album{ID: "x", URI: al("x")}},
	}}
	cases := []struct {
		name string
		opts webapi.PlayOptions
		err  error
	}{
		{"a context play", webapi.PlayOptions{ContextURI: al("x"), Offset: &webapi.PlayOffset{URI: tr("a")}}, refusedLoneTrack},
		// A list of tracks used to be left alone here. Since the player began
		// refusing lists too (aria.fm-4n0l) it is replayed in its starting
		// track's album: list_play_test.go.
		{"an episode", webapi.PlayOptions{URIs: []string{ep("a")}}, refusedLoneTrack},
		{"another 403", webapi.PlayOptions{URIs: []string{tr("a")}}, &webapi.APIError{Status: 403, Message: "Premium required"}},
		{"a 404", webapi.PlayOptions{URIs: []string{tr("a")}}, &webapi.APIError{Status: 404, Message: "Not found."}},
		{"no device", webapi.PlayOptions{URIs: []string{tr("a")}}, webapi.ErrNoActiveDevice},
	}
	for _, c := range cases {
		if _, ok := refusedTracksInAlbum(context.Background(), api, c.opts, c.err); ok {
			t.Errorf("%s: replayed in an album; only a lone track the player refused should be", c.name)
		}
	}
	if len(api.asked) != 0 {
		t.Errorf("looked up %v for plays that are not replayed", api.asked)
	}
}

func TestALoneTrackWhoseAlbumCannotBeFoundIsNotReplayed(t *testing.T) {
	opts := webapi.PlayOptions{URIs: []string{tr("a")}}
	for name, api := range map[string]*fakeTrackAPI{
		"lookup fails": {err: errors.New("network")},
		"no album":     {tracks: map[string]*types.Track{"a": {ID: "a", URI: tr("a")}}},
	} {
		if _, ok := refusedTracksInAlbum(context.Background(), api, opts, refusedLoneTrack); ok {
			t.Errorf("%s: replayed with no album to play it in", name)
		}
	}
}

func TestAnAlbumWithOnlyAnIDStillMakesAContext(t *testing.T) {
	api := &fakeTrackAPI{tracks: map[string]*types.Track{
		"a": {ID: "a", URI: tr("a"), Album: types.Album{ID: "x"}},
	}}
	got, ok := refusedTracksInAlbum(context.Background(), api, webapi.PlayOptions{URIs: []string{tr("a")}}, refusedLoneTrack)
	if !ok || got.ContextURI != al("x") {
		t.Fatalf("got %q, %v; want %q from the album's id", got.ContextURI, ok, al("x"))
	}
}
