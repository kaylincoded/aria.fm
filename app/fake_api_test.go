package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// fakeAPI is a scripted stand-in for *webapi.Client, covering the whole
// spotifyAPI surface (aria.fm-q2w8).
//
// Most methods here just forward to one client call, so what can go wrong is
// which call and which arguments. The fake records both for tests to assert on.
//
// Returns are keyed by method name: ret[m] is type-asserted to the method's
// return type (a missing or mistyped entry yields the zero value), err[m] is
// returned as-is.
type fakeAPI struct {
	mu    sync.Mutex
	calls []apiCall
	ret   map[string]any
	err   map[string]error
}

// apiCall is one recorded invocation: the method name and its arguments,
// excluding ctx.
type apiCall struct {
	method string
	args   []any
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{ret: map[string]any{}, err: map[string]error{}}
}

// returns scripts m's successful return value.
func (f *fakeAPI) returns(m string, v any) *fakeAPI {
	f.ret[m] = v
	return f
}

// fails scripts m to return err.
func (f *fakeAPI) fails(m string, err error) *fakeAPI {
	f.err[m] = err
	return f
}

// log returns the recorded calls as "Method(arg, arg)" strings, for readable
// assertion diffs.
func (f *fakeAPI) log() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.calls))
	for _, c := range f.calls {
		parts := make([]string, 0, len(c.args))
		for _, a := range c.args {
			parts = append(parts, fmt.Sprintf("%v", a))
		}
		out = append(out, c.method+"("+strings.Join(parts, ", ")+")")
	}
	return out
}

// count returns how many times m was called.
func (f *fakeAPI) count(m string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.method == m {
			n++
		}
	}
	return n
}

func (f *fakeAPI) record(m string, args ...any) {
	f.mu.Lock()
	f.calls = append(f.calls, apiCall{m, args})
	f.mu.Unlock()
}

// fakeRet records the call and returns the scripted (value, error) pair. It is
// a function because Go methods cannot be generic.
func fakeRet[T any](f *fakeAPI, m string, args ...any) (T, error) {
	f.record(m, args...)
	v, _ := f.ret[m].(T)
	return v, f.err[m]
}

func fakeErr(f *fakeAPI, m string, args ...any) error {
	f.record(m, args...)
	return f.err[m]
}

// Compile-time proof the fake still covers the whole interface. When
// spotifyAPI grows a method, this is what fails.
var _ spotifyAPI = (*fakeAPI)(nil)

func (f *fakeAPI) Play(_ context.Context, opts webapi.PlayOptions) error {
	return fakeErr(f, "Play", opts)
}

func (f *fakeAPI) Pause(_ context.Context, deviceID string) error {
	return fakeErr(f, "Pause", deviceID)
}

func (f *fakeAPI) Next(_ context.Context, deviceID string) error {
	return fakeErr(f, "Next", deviceID)
}

func (f *fakeAPI) Previous(_ context.Context, deviceID string) error {
	return fakeErr(f, "Previous", deviceID)
}

func (f *fakeAPI) Seek(_ context.Context, positionMs int, deviceID string) error {
	return fakeErr(f, "Seek", positionMs, deviceID)
}

func (f *fakeAPI) SetVolume(_ context.Context, percent int, deviceID string) error {
	return fakeErr(f, "SetVolume", percent, deviceID)
}

func (f *fakeAPI) SetRepeat(_ context.Context, state string, deviceID string) error {
	return fakeErr(f, "SetRepeat", state, deviceID)
}

func (f *fakeAPI) SetShuffle(_ context.Context, on bool, deviceID string) error {
	return fakeErr(f, "SetShuffle", on, deviceID)
}

func (f *fakeAPI) GetPlaybackState(_ context.Context) (*types.PlaybackState, error) {
	return fakeRet[*types.PlaybackState](f, "GetPlaybackState")
}

func (f *fakeAPI) GetDevices(_ context.Context) ([]types.Device, error) {
	return fakeRet[[]types.Device](f, "GetDevices")
}

func (f *fakeAPI) TransferPlayback(_ context.Context, deviceID string, play bool) error {
	return fakeErr(f, "TransferPlayback", deviceID, play)
}

func (f *fakeAPI) GetQueue(_ context.Context) (*types.Queue, error) {
	return fakeRet[*types.Queue](f, "GetQueue")
}

func (f *fakeAPI) AddToQueue(_ context.Context, uri string, deviceID string) error {
	return fakeErr(f, "AddToQueue", uri, deviceID)
}

func (f *fakeAPI) GetTrack(_ context.Context, id string) (*types.Track, error) {
	return fakeRet[*types.Track](f, "GetTrack", id)
}

func (f *fakeAPI) GetTracks(_ context.Context, ids []string) ([]types.Track, error) {
	return fakeRet[[]types.Track](f, "GetTracks", ids)
}

func (f *fakeAPI) GetAlbum(_ context.Context, id string) (*types.Album, error) {
	return fakeRet[*types.Album](f, "GetAlbum", id)
}

func (f *fakeAPI) GetAlbums(_ context.Context, ids []string) ([]types.Album, error) {
	return fakeRet[[]types.Album](f, "GetAlbums", ids)
}

func (f *fakeAPI) GetAlbumTracksAll(_ context.Context, id string, fromOffset int) ([]types.Track, error) {
	return fakeRet[[]types.Track](f, "GetAlbumTracksAll", id, fromOffset)
}

func (f *fakeAPI) GetArtist(_ context.Context, id string) (*types.Artist, error) {
	return fakeRet[*types.Artist](f, "GetArtist", id)
}

func (f *fakeAPI) GetArtists(_ context.Context, ids []string) ([]types.Artist, error) {
	return fakeRet[[]types.Artist](f, "GetArtists", ids)
}

func (f *fakeAPI) GetArtistTopTracks(_ context.Context, id string, market string) ([]types.Track, error) {
	return fakeRet[[]types.Track](f, "GetArtistTopTracks", id, market)
}

func (f *fakeAPI) GetArtistAlbums(_ context.Context, id string, includeGroups string, limit int, offset int, market string) (*types.AlbumsPage, error) {
	return fakeRet[*types.AlbumsPage](f, "GetArtistAlbums", id, includeGroups, limit, offset, market)
}

func (f *fakeAPI) Search(_ context.Context, query string, kinds []string, limit int, offset int) (*types.SearchResults, error) {
	return fakeRet[*types.SearchResults](f, "Search", query, kinds, limit, offset)
}

func (f *fakeAPI) GetCurrentUser(_ context.Context) (*webapi.CurrentUser, error) {
	return fakeRet[*webapi.CurrentUser](f, "GetCurrentUser")
}

func (f *fakeAPI) GetSavedTracks(_ context.Context, limit int, offset int) (*types.SavedTracksPage, error) {
	return fakeRet[*types.SavedTracksPage](f, "GetSavedTracks", limit, offset)
}

func (f *fakeAPI) GetSavedTracksAll(_ context.Context) ([]types.SavedTrack, error) {
	return fakeRet[[]types.SavedTrack](f, "GetSavedTracksAll")
}

func (f *fakeAPI) GetSavedAlbumsAll(_ context.Context) ([]types.Album, error) {
	return fakeRet[[]types.Album](f, "GetSavedAlbumsAll")
}

func (f *fakeAPI) GetFollowedArtistsAll(_ context.Context) ([]types.Artist, error) {
	return fakeRet[[]types.Artist](f, "GetFollowedArtistsAll")
}

func (f *fakeAPI) CheckSavedTracks(_ context.Context, ids []string) ([]bool, error) {
	return fakeRet[[]bool](f, "CheckSavedTracks", ids)
}

func (f *fakeAPI) SaveTracks(_ context.Context, ids []string) error {
	return fakeErr(f, "SaveTracks", ids)
}

func (f *fakeAPI) RemoveSavedTracks(_ context.Context, ids []string) error {
	return fakeErr(f, "RemoveSavedTracks", ids)
}

func (f *fakeAPI) CheckSavedAlbums(_ context.Context, ids []string) ([]bool, error) {
	return fakeRet[[]bool](f, "CheckSavedAlbums", ids)
}

func (f *fakeAPI) SaveAlbums(_ context.Context, ids []string) error {
	return fakeErr(f, "SaveAlbums", ids)
}

func (f *fakeAPI) RemoveSavedAlbums(_ context.Context, ids []string) error {
	return fakeErr(f, "RemoveSavedAlbums", ids)
}

func (f *fakeAPI) CheckFollowingArtists(_ context.Context, ids []string) ([]bool, error) {
	return fakeRet[[]bool](f, "CheckFollowingArtists", ids)
}

func (f *fakeAPI) FollowArtists(_ context.Context, ids []string) error {
	return fakeErr(f, "FollowArtists", ids)
}

func (f *fakeAPI) UnfollowArtists(_ context.Context, ids []string) error {
	return fakeErr(f, "UnfollowArtists", ids)
}

func (f *fakeAPI) GetMyPlaylistsAll(_ context.Context) ([]types.Playlist, error) {
	return fakeRet[[]types.Playlist](f, "GetMyPlaylistsAll")
}

func (f *fakeAPI) GetPlaylist(_ context.Context, id string) (*types.Playlist, error) {
	return fakeRet[*types.Playlist](f, "GetPlaylist", id)
}

func (f *fakeAPI) GetPlaylistTracksAll(_ context.Context, id string, fromOffset int, total int) ([]types.PlaylistTrack, error) {
	return fakeRet[[]types.PlaylistTrack](f, "GetPlaylistTracksAll", id, fromOffset, total)
}

func (f *fakeAPI) CreatePlaylist(_ context.Context, name string, description string, public bool) (*types.Playlist, error) {
	return fakeRet[*types.Playlist](f, "CreatePlaylist", name, description, public)
}

func (f *fakeAPI) ChangePlaylistDetails(_ context.Context, playlistID string, name string, description string, public bool) error {
	return fakeErr(f, "ChangePlaylistDetails", playlistID, name, description, public)
}

func (f *fakeAPI) AddTracksToPlaylist(_ context.Context, playlistID string, uris []string) error {
	return fakeErr(f, "AddTracksToPlaylist", playlistID, uris)
}

func (f *fakeAPI) CheckSavedPlaylist(_ context.Context, playlistID string) (bool, error) {
	return fakeRet[bool](f, "CheckSavedPlaylist", playlistID)
}

func (f *fakeAPI) FollowPlaylist(_ context.Context, playlistID string) error {
	return fakeErr(f, "FollowPlaylist", playlistID)
}

func (f *fakeAPI) UnfollowPlaylist(_ context.Context, playlistID string) error {
	return fakeErr(f, "UnfollowPlaylist", playlistID)
}

func (f *fakeAPI) GetShow(_ context.Context, id string) (*types.Show, error) {
	return fakeRet[*types.Show](f, "GetShow", id)
}

func (f *fakeAPI) GetShowEpisodes(_ context.Context, id string, limit, offset int) (*types.EpisodesPage, error) {
	return fakeRet[*types.EpisodesPage](f, "GetShowEpisodes", id, limit, offset)
}

func (f *fakeAPI) GetEpisode(_ context.Context, id string) (*types.Episode, error) {
	return fakeRet[*types.Episode](f, "GetEpisode", id)
}

func (f *fakeAPI) GetSavedShowsAll(_ context.Context) ([]types.Show, error) {
	return fakeRet[[]types.Show](f, "GetSavedShowsAll")
}

func (f *fakeAPI) GetSavedEpisodesAll(_ context.Context) ([]types.Episode, error) {
	return fakeRet[[]types.Episode](f, "GetSavedEpisodesAll")
}

func (f *fakeAPI) GetSavedAudiobookIDs(_ context.Context) ([]string, error) {
	return fakeRet[[]string](f, "GetSavedAudiobookIDs")
}

func (f *fakeAPI) CheckPodcasts(_ context.Context, kind string, ids []string) ([]bool, error) {
	return fakeRet[[]bool](f, "CheckPodcasts", kind, ids)
}

func (f *fakeAPI) SavePodcasts(_ context.Context, kind string, ids []string) error {
	return fakeErr(f, "SavePodcasts", kind, ids)
}

func (f *fakeAPI) RemovePodcasts(_ context.Context, kind string, ids []string) error {
	return fakeErr(f, "RemovePodcasts", kind, ids)
}
