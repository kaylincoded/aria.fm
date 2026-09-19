package app

import (
	"context"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The slice of *webapi.Client this package drives, named so it can be
// faked (aria.fm-q2w8).
//
// The audit's gap was "app.go 3602 LOC @ 12.6%", and the reason that number
// would not move is here: every catalog, library, queue and transport call in
// app.go went through a concrete *webapi.Client, which means every one of them
// needed a live Spotify session to execute. w2-backend-seams narrowed the
// small dependencies — auth to four methods (aria.fm-hxwi), the player, the
// clock (aria.fm-ymmw) — and left the large one concrete, so the four seams it
// added could be tested and the other ~90 methods could not.
//
// Grouped rather than flat. A single 46-method interface would compile
// identically, but the groups are the actual seams: a fake in a radio test
// implements catalogAPI and queueAPI and nothing else, and the compiler says
// so. Helper functions keep taking their own narrower interfaces at the point
// of use (playAPI, devicesLister in play_recovery.go) — this is the field's
// type, not a replacement for those.
//
// *webapi.Client satisfies spotifyAPI structurally; New still takes the
// concrete client, so cmd/aria-server is unchanged.
type spotifyAPI interface {
	transportAPI
	queueAPI
	catalogAPI
	libraryAPI
	playlistAPI
}

// transportAPI is the remote-control surface: what Spotify Connect does to
// whichever device is active.
type transportAPI interface {
	Play(ctx context.Context, opts webapi.PlayOptions) error
	Pause(ctx context.Context, deviceID string) error
	Next(ctx context.Context, deviceID string) error
	Previous(ctx context.Context, deviceID string) error
	Seek(ctx context.Context, positionMs int, deviceID string) error
	SetRepeat(ctx context.Context, state, deviceID string) error
	SetShuffle(ctx context.Context, on bool, deviceID string) error
	GetPlaybackState(ctx context.Context) (*types.PlaybackState, error)
	GetCurrentlyPlaying(ctx context.Context) (*types.Track, error)
	GetDevices(ctx context.Context) ([]types.Device, error)
	TransferPlayback(ctx context.Context, deviceID string, play bool) error
}

// queueAPI is Spotify's up-next queue. Two calls, and both of them lie in
// ways this package has to compensate for — see queue.go.
type queueAPI interface {
	GetQueue(ctx context.Context) (*types.Queue, error)
	AddToQueue(ctx context.Context, uri, deviceID string) error
}

// catalogAPI is read-only metadata: tracks, albums, artists, search.
type catalogAPI interface {
	GetTrack(ctx context.Context, id string) (*types.Track, error)
	GetTracks(ctx context.Context, ids []string) ([]types.Track, error)
	GetAlbum(ctx context.Context, id string) (*types.Album, error)
	GetAlbums(ctx context.Context, ids []string) ([]types.Album, error)
	GetAlbumTracksAll(ctx context.Context, id string, fromOffset int) ([]types.Track, error)
	GetArtist(ctx context.Context, id string) (*types.Artist, error)
	GetArtists(ctx context.Context, ids []string) ([]types.Artist, error)
	GetArtistTopTracks(ctx context.Context, id, market string) ([]types.Track, error)
	GetArtistAlbums(ctx context.Context, id, includeGroups string, limit, offset int, market string) (*types.AlbumsPage, error)
	Search(ctx context.Context, query string, kinds []string, limit, offset int) (*types.SearchResults, error)
	GetCurrentUser(ctx context.Context) (*webapi.CurrentUser, error)
}

// libraryAPI is the signed-in user's own collection and its mutations.
type libraryAPI interface {
	GetSavedTracks(ctx context.Context, limit, offset int) (*types.SavedTracksPage, error)
	GetSavedTracksAll(ctx context.Context) ([]types.SavedTrack, error)
	GetSavedAlbumsAll(ctx context.Context) ([]types.Album, error)
	GetFollowedArtistsAll(ctx context.Context) ([]types.Artist, error)
	CheckSavedTracks(ctx context.Context, ids []string) ([]bool, error)
	SaveTracks(ctx context.Context, ids []string) error
	RemoveSavedTracks(ctx context.Context, ids []string) error
	CheckSavedAlbums(ctx context.Context, ids []string) ([]bool, error)
	SaveAlbums(ctx context.Context, ids []string) error
	RemoveSavedAlbums(ctx context.Context, ids []string) error
	CheckFollowingArtists(ctx context.Context, ids []string) ([]bool, error)
	FollowArtists(ctx context.Context, ids []string) error
	UnfollowArtists(ctx context.Context, ids []string) error
}

// playlistAPI is playlist read, create, edit and follow.
type playlistAPI interface {
	GetMyPlaylistsAll(ctx context.Context) ([]types.Playlist, error)
	GetPlaylist(ctx context.Context, id string) (*types.Playlist, error)
	GetPlaylistTracksAll(ctx context.Context, id string, fromOffset, total int) ([]types.PlaylistTrack, error)
	CreatePlaylist(ctx context.Context, userID, name, description string, public bool) (*types.Playlist, error)
	ChangePlaylistDetails(ctx context.Context, playlistID, name, description string, public bool) error
	AddTracksToPlaylist(ctx context.Context, playlistID string, uris []string) error
	CheckUsersFollowPlaylist(ctx context.Context, playlistID string, userIDs []string) ([]bool, error)
	FollowPlaylist(ctx context.Context, playlistID string, public bool) error
	UnfollowPlaylist(ctx context.Context, playlistID string) error
}

// Compile-time proof the real client still fits. Without this the field's
// type could drift from the client and nothing would say so until
// cmd/aria-server failed to build.
var _ spotifyAPI = (*webapi.Client)(nil)
