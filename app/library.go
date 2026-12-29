package app

import (
	"cmp"
	"fmt"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The signed-in user's own collection: liked songs, saved albums, followed
// artists, playlists, and the mutations behind every right-click menu, plus
// the cached /v1/me identity those calls resolve against.
//
// Mostly near-identical delegation, which is where a copy-paste sends one
// method's ids to another; library_test.go asserts each call (aria.fm-q2w8).

// GetAccountProfile returns the signed-in user's /v1/me profile for the
// Preferences Account tab (display name, email, plan, avatar).
func (a *App) GetAccountProfile() (*webapi.CurrentUser, error) {
	user, err := a.currentUser()
	if err == nil {
		a.cacheUserProfile(user)
	}
	return user, err
}

// getSpotifyUserID returns the cached user ID, fetching from /v1/me on
// first call. Thread-safe (RWMutex on the App lock).
func (a *App) getSpotifyUserID() (string, error) {
	a.mu.RLock()
	id := a.spotifyUserID
	a.mu.RUnlock()
	if id != "" {
		return id, nil
	}
	if err := a.fetchAndCacheUser(); err != nil {
		return "", err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.spotifyUserID, nil
}

// getSpotifyUserCountry returns the cached ISO 3166-1 alpha-2 market
// code, fetching /v1/me on first call. Required by GetArtistTopTracks.
func (a *App) getSpotifyUserCountry() (string, error) {
	a.mu.RLock()
	c := a.spotifyUserCountry
	a.mu.RUnlock()
	if c != "" {
		return c, nil
	}
	if err := a.fetchAndCacheUser(); err != nil {
		return "", err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.spotifyUserCountry, nil
}

func (a *App) fetchAndCacheUser() error {
	user, err := a.currentUser()
	if err != nil {
		return fmt.Errorf("app: fetch user profile: %w", err)
	}
	a.cacheUserProfile(user)
	return nil
}

// currentUser is the listener's profile, with the plan and country asked for
// separately when the profile leaves them out (webapi.AccountState). They
// stay empty when that has no answer either.
func (a *App) currentUser() (*webapi.CurrentUser, error) {
	user, err := a.api.GetCurrentUser(a.ctx)
	if err != nil || user == nil || user.Product != "" && user.Country != "" {
		return user, err
	}
	if a.askAccount == nil || a.sessionAuth == nil || !a.sessionAuth.IsSignedIn() {
		return user, nil
	}
	token, err := a.sessionAuth.GetAccessToken(a.ctx)
	if err != nil || token == "" {
		sessionLog.Warn("account state: no session token", "err", err)
		return user, nil
	}
	state, err := a.askAccount(a.ctx, token)
	if err != nil {
		// Once more: a wrong guess here shows a listener the wrong screen.
		state, err = a.askAccount(a.ctx, token)
	}
	if err != nil {
		sessionLog.Warn("account state", "err", err)
		return user, nil
	}
	full := *user
	full.Product = cmp.Or(full.Product, state.Product)
	full.Country = cmp.Or(full.Country, state.Country)
	return &full, nil
}

// cacheUserProfile stores the user ID and market off an already-fetched
// /v1/me response, so the first artist-page fetch doesn't pay its own serial
// /v1/me round trip.
func (a *App) cacheUserProfile(user *webapi.CurrentUser) {
	if user == nil || user.ID == "" {
		return
	}
	a.mu.Lock()
	a.spotifyUserID = user.ID
	a.spotifyUserCountry = user.Country
	a.mu.Unlock()
}

// GetSavedTracks returns one page of the user's Liked Songs.
func (a *App) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	return a.api.GetSavedTracks(a.ctx, limit, offset)
}

// GetSavedTracksAll returns the user's entire Liked Songs list in one call,
// fetched concurrently. Backs the Library filter, which matches against the
// whole collection locally.
func (a *App) GetSavedTracksAll() ([]types.SavedTrack, error) {
	return a.api.GetSavedTracksAll(a.ctx)
}

// GetMyPlaylistsAll returns the user's entire playlist list in one call,
// fetched concurrently.
func (a *App) GetMyPlaylistsAll() ([]types.Playlist, error) {
	return a.api.GetMyPlaylistsAll(a.ctx)
}

// GetSavedAlbumsAll returns the user's entire saved-albums library (Library
// Albums tab) in one call, fetched concurrently.
func (a *App) GetSavedAlbumsAll() ([]types.Album, error) {
	return a.api.GetSavedAlbumsAll(a.ctx)
}

// GetFollowedArtistsAll returns the user's entire followed-artists list
// (Library Artists tab) in one call. /v1/me/following is cursor-paginated,
// so it is walked sequentially.
func (a *App) GetFollowedArtistsAll() ([]types.Artist, error) {
	return a.api.GetFollowedArtistsAll(a.ctx)
}

// GetCurrentUserID returns the signed-in user's Spotify ID (cached after
// the first /v1/me fetch). The UI uses it to decide whether a
// playlist is owned by the user — owned playlists get edit/delete and
// hide the save toggle.
func (a *App) GetCurrentUserID() (string, error) {
	return a.getSpotifyUserID()
}

// AddTracksToPlaylist appends track URIs to a playlist. Backs the
// right-click "Add to playlist" submenu.
func (a *App) AddTracksToPlaylist(playlistID string, uris []string) error {
	return a.api.AddTracksToPlaylist(a.ctx, playlistID, uris)
}

// CreatePlaylist creates a private playlist owned by the signed-in user
// and returns it. Used by the "+ New playlist" action in the add-to-
// playlist submenu.
func (a *App) CreatePlaylist(name, description string) (*types.Playlist, error) {
	return a.api.CreatePlaylist(a.ctx, name, description, false)
}

// ChangePlaylistDetails updates name/description/public on a playlist
// the user owns. Backs the Edit details modal.
func (a *App) ChangePlaylistDetails(playlistID, name, description string, public bool) error {
	return a.api.ChangePlaylistDetails(a.ctx, playlistID, name, description, public)
}

// GetPlaylist returns full playlist metadata + the first page of tracks.
// Spotify inlines up to ~100; longer playlists need GetPlaylistTracks
// calls for the rest.
func (a *App) GetPlaylist(id string) (*types.Playlist, error) {
	return a.api.GetPlaylist(a.ctx, id)
}

// GetPlaylistTracksAll returns every playlist track from offset up to total
// in a single call. total is the caller's known Playlist.Tracks.Total.
func (a *App) GetPlaylistTracksAll(id string, offset, total int) ([]types.PlaylistTrack, error) {
	return a.api.GetPlaylistTracksAll(a.ctx, id, offset, total)
}

// === Library / saved-state mutations (right-click context menus) ===
//
// Each CheckSavedX returns a []bool aligned to the input ids. Per-call caps
// (50 tracks/artists, 20 albums, 5 playlist-follow check) are enforced in the
// webapi client; callers chunk.

// CheckSavedTracks reports, for each track id, whether it's in Liked Songs.
func (a *App) CheckSavedTracks(ids []string) ([]bool, error) {
	return a.api.CheckSavedTracks(a.ctx, ids)
}

// SaveTracks adds the given tracks to Liked Songs.
func (a *App) SaveTracks(ids []string) error {
	return a.api.SaveTracks(a.ctx, ids)
}

// RemoveSavedTracks removes the given tracks from Liked Songs.
func (a *App) RemoveSavedTracks(ids []string) error {
	return a.api.RemoveSavedTracks(a.ctx, ids)
}

// CheckSavedAlbums reports, for each album id, whether it's in the
// user's saved albums.
func (a *App) CheckSavedAlbums(ids []string) ([]bool, error) {
	return a.api.CheckSavedAlbums(a.ctx, ids)
}

// SaveAlbums adds the given albums to the user's library.
func (a *App) SaveAlbums(ids []string) error {
	return a.api.SaveAlbums(a.ctx, ids)
}

// RemoveSavedAlbums removes the given albums from the user's library.
func (a *App) RemoveSavedAlbums(ids []string) error {
	return a.api.RemoveSavedAlbums(a.ctx, ids)
}

// CheckFollowingArtists reports whether the signed-in user follows each
// of the given artists.
func (a *App) CheckFollowingArtists(ids []string) ([]bool, error) {
	return a.api.CheckFollowingArtists(a.ctx, ids)
}

// FollowArtists adds the given artists to the user's followed list.
func (a *App) FollowArtists(ids []string) error {
	return a.api.FollowArtists(a.ctx, ids)
}

// UnfollowArtists removes the given artists from the user's followed list.
func (a *App) UnfollowArtists(ids []string) error {
	return a.api.UnfollowArtists(a.ctx, ids)
}

// CheckSavedPlaylist reports whether the signed-in user follows (i.e.
// has saved) the given playlist.
func (a *App) CheckSavedPlaylist(playlistID string) (bool, error) {
	return a.api.CheckSavedPlaylist(a.ctx, playlistID)
}

// FollowPlaylist saves a playlist to the user's library.
func (a *App) FollowPlaylist(playlistID string) error {
	return a.api.FollowPlaylist(a.ctx, playlistID)
}

// UnfollowPlaylist removes a playlist from the user's library. For
// playlists the user owns, this is also Spotify's mechanism for
// deleting the playlist outright.
func (a *App) UnfollowPlaylist(playlistID string) error {
	return a.api.UnfollowPlaylist(a.ctx, playlistID)
}
