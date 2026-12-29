package app

import (
	"context"
	"errors"
	"strings"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// trackGetter is the Web API calls refusedTracksInAlbum needs.
type trackGetter interface {
	GetTrack(ctx context.Context, id string) (*types.Track, error)
	GetEpisode(ctx context.Context, id string) (*types.Episode, error)
}

// refusedTracksInAlbum turns a play of tracks the player refused into the
// starting track played in its album, starting at that track.
//
// The player builds a context for every play. Given one track and no context
// on a session that has nothing loaded yet it cannot (aria.fm-dcvh), and
// since 2026-11-14 it cannot for a list of tracks either: the service hands
// it a context it fails to resolve (aria.fm-4n0l). Both come back from the
// Web API as 403 "Restriction violated". An album context with the track as
// its offset always loads, and it is what the service's own clients send for
// a track picked out of search.
//
// The starting track is the offset's URI, else the track at the offset's
// position, else the first. ok is false for anything else: a context play,
// a start that is not a track, any other error, or a track whose album
// can't be found. The rest of a list is not kept: Next continues through
// the album.
func refusedTracksInAlbum(ctx context.Context, api trackGetter, opts webapi.PlayOptions, err error) (webapi.PlayOptions, bool) {
	if opts.ContextURI != "" || len(opts.URIs) == 0 || !restrictionViolated(err) {
		return opts, false
	}
	uri := opts.URIs[0]
	if o := opts.Offset; o != nil {
		switch {
		case o.URI != "":
			uri = o.URI
		case o.Position < 0 || o.Position >= len(opts.URIs):
			return opts, false
		default:
			uri = opts.URIs[o.Position]
		}
	}
	// <scheme>:track:<id>; the album is <scheme>:album:<id>.
	parts := strings.Split(uri, ":")
	if len(parts) != 3 || parts[1] != "track" && parts[1] != "episode" || parts[2] == "" {
		return opts, false
	}
	if parts[1] == "episode" {
		// An episode's list is its podcast.
		e, err := api.GetEpisode(ctx, parts[2])
		if err != nil || e == nil || e.Show == nil || e.Show.URI == "" {
			return opts, false
		}
		return webapi.PlayOptions{ContextURI: e.Show.URI, Offset: &webapi.PlayOffset{URI: uri}, PositionMs: opts.PositionMs, DeviceID: opts.DeviceID}, true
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
