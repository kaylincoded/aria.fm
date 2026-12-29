package app

import (
	"context"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// spotifyAPI is the slice of *webapi.Client this package drives, named so it
// can be faked (aria.fm-q2w8). Grouped so a fake can implement only the
// groups a test needs. Helpers still take their own narrower interfaces
// (playAPI, devicesLister in play_recovery.go).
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
	SetVolume(ctx context.Context, percent int, deviceID string) error
	SetRepeat(ctx context.Context, state, deviceID string) error
	SetShuffle(ctx context.Context, on bool, deviceID string) error
	GetPlaybackState(ctx context.Context) (*types.PlaybackState, error)
	GetDevices(ctx context.Context) ([]types.Device, error)
	TransferPlayback(ctx context.Context, deviceID string, play bool) error
}

// queueAPI is Spotify's up-next queue. Both calls return data this package
// has to compensate for; see queue.go.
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
	GetShow(ctx context.Context, id string) (*types.Show, error)
	GetShowEpisodes(ctx context.Context, id string, limit, offset int) (*types.EpisodesPage, error)
	GetEpisode(ctx context.Context, id string) (*types.Episode, error)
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
	GetSavedShowsAll(ctx context.Context) ([]types.Show, error)
	GetSavedEpisodesAll(ctx context.Context) ([]types.Episode, error)
	GetSavedAudiobookIDs(ctx context.Context) ([]string, error)
	CheckPodcasts(ctx context.Context, kind string, ids []string) ([]bool, error)
	SavePodcasts(ctx context.Context, kind string, ids []string) error
	RemovePodcasts(ctx context.Context, kind string, ids []string) error
}

// playlistAPI is playlist read, create, edit and follow.
type playlistAPI interface {
	GetMyPlaylistsAll(ctx context.Context) ([]types.Playlist, error)
	GetPlaylist(ctx context.Context, id string) (*types.Playlist, error)
	GetPlaylistTracksAll(ctx context.Context, id string, fromOffset, total int) ([]types.PlaylistTrack, error)
	CreatePlaylist(ctx context.Context, name, description string, public bool) (*types.Playlist, error)
	ChangePlaylistDetails(ctx context.Context, playlistID, name, description string, public bool) error
	AddTracksToPlaylist(ctx context.Context, playlistID string, uris []string) error
	CheckSavedPlaylist(ctx context.Context, playlistID string) (bool, error)
	FollowPlaylist(ctx context.Context, playlistID string) error
	UnfollowPlaylist(ctx context.Context, playlistID string) error
}

// Compile-time proof the real client still fits.
var _ spotifyAPI = (*webapi.Client)(nil)
