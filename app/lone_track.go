package app

import (
	"context"
	"errors"
	"strings"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// trackGetter is the one Web API call loneTrackInAlbum needs.
type trackGetter interface {
	GetTrack(ctx context.Context, id string) (*types.Track, error)
}

// loneTrackInAlbum turns a lone-track play the player refused into the same
// track played in its album, starting at that track (aria.fm-dcvh).
//
// The player builds a context for every play. Given one track and no context
// on a session that has nothing loaded yet it cannot, and the Web API play
// comes back 403 "Restriction violated". An album context with the track as
// its offset always loads, and it is what the service's own clients send for
// a track picked out of search. ok is false for anything else: a context
// play, a list of tracks, an episode, any other error, or a track whose
// album can't be found.
func loneTrackInAlbum(ctx context.Context, api trackGetter, opts webapi.PlayOptions, err error) (webapi.PlayOptions, bool) {
	if opts.ContextURI != "" || len(opts.URIs) != 1 || !restrictionViolated(err) {
		return opts, false
	}
	// <scheme>:track:<id>; the album is <scheme>:album:<id>.
	uri := opts.URIs[0]
	parts := strings.Split(uri, ":")
	if len(parts) != 3 || parts[1] != "track" || parts[2] == "" {
		return opts, false
	}
	id := parts[2]
	t, gerr := api.GetTrack(ctx, id)
	if gerr != nil || t == nil {
		return opts, false
	}
	album := t.Album.URI
	if album == "" && t.Album.ID != "" {
		album = parts[0] + ":album:" + t.Album.ID
	}
	if album == "" {
		return opts, false
	}
	return webapi.PlayOptions{
		ContextURI: album,
		Offset:     &webapi.PlayOffset{URI: uri},
		PositionMs: opts.PositionMs,
		DeviceID:   opts.DeviceID,
	}, true
}

// restrictionViolated reports the Web API's 403 "Restriction violated": the
// player refused the command as it stands.
func restrictionViolated(err error) bool {
	var api *webapi.APIError
	return errors.As(err, &api) && api.Status == 403 && strings.Contains(api.Message, "Restriction violated")
}
