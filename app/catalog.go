package app

import (
	"encoding/json"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Read-only catalog metadata (albums, artists, search) and the local entity
// cache in front of it. The batch fetchers fetch only cache misses and return
// results in the caller's order (aria.fm-q2w8).

// GetAlbum returns full album metadata + the first page of tracks. Spotify
// inlines up to ~50; longer albums need GetAlbumTracks calls for the rest.
func (a *App) GetAlbum(id string) (*types.Album, error) {
	// stale is an album cached before its tracks' discs were kept: it is
	// fetched again, and stands in if that fails.
	var stale *types.Album
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("albums", id); ok {
			var al types.Album
			if json.Unmarshal([]byte(data), &al) == nil {
				if !predatesDiscs(&al) {
					return &al, nil
				}
				stale = &al
			}
		}
	}
	al, err := a.api.GetAlbum(a.ctx, id)
	if err != nil {
		if stale != nil {
			return stale, nil
		}
		return nil, err
	}
	if al != nil {
		a.cacheEntity("albums", al.ID, al.Name, al)
	}
	return al, nil
}

// predatesDiscs reports an album cached before the disc each track is on
// was kept (aria.fm-0hrx.16). Discs are numbered from 1, so a track list
// with none numbered was written by an older build.
func predatesDiscs(al *types.Album) bool {
	if al.Tracks == nil || len(al.Tracks.Items) == 0 {
		return false
	}
	for i := range al.Tracks.Items {
		if al.Tracks.Items[i].DiscNumber > 0 {
			return false
		}
	}
	return true
}

// GetAlbumTracksAll returns every album track from offset to the end in a
// single call.
func (a *App) GetAlbumTracksAll(id string, offset int) ([]types.Track, error) {
	return a.api.GetAlbumTracksAll(a.ctx, id, offset)
}

// GetArtist returns full artist metadata (images, followers, genres,
// popularity).
func (a *App) GetArtist(id string) (*types.Artist, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artists", id); ok {
			var ar types.Artist
			if json.Unmarshal([]byte(data), &ar) == nil {
				return &ar, nil
			}
		}
	}
	ar, err := a.api.GetArtist(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if ar != nil {
		a.cacheEntity("artists", ar.ID, ar.Name, ar)
	}
	return ar, nil
}

// GetArtistMonthlyListeners and GetArtistRelated live in overview.go; both
// ride the single pathfinder queryArtistOverview flight.

// GetArtists batches up to 50 artists into a single Spotify call, which keeps
// the UI's eager track-row prefetching under the per-app rate limit.
func (a *App) GetArtists(ids []string) ([]types.Artist, error) {
	if a.metaStore == nil {
		return a.api.GetArtists(a.ctx, ids)
	}
	cached, _ := a.metaStore.GetEntities("artists", ids)
	fetched := map[string]types.Artist{}
	var miss []string
	for _, id := range ids {
		if _, ok := cached[id]; !ok {
			miss = append(miss, id)
		}
	}
	if len(miss) > 0 {
		got, err := a.api.GetArtists(a.ctx, miss)
		if err != nil {
			return nil, err
		}
		for i := range got {
			a.cacheEntity("artists", got[i].ID, got[i].Name, got[i])
			fetched[got[i].ID] = got[i]
		}
	}
	out := make([]types.Artist, 0, len(ids))
	for _, id := range ids {
		if data, ok := cached[id]; ok {
			var ar types.Artist
			if json.Unmarshal([]byte(data), &ar) == nil {
				out = append(out, ar)
				continue
			}
		}
		if ar, ok := fetched[id]; ok {
			out = append(out, ar)
		}
	}
	return out, nil
}

// GetAlbums batches up to 20 albums (Spotify's per-call cap on this
// endpoint).
func (a *App) GetAlbums(ids []string) ([]types.Album, error) {
	if a.metaStore == nil {
		return a.api.GetAlbums(a.ctx, ids)
	}
	cached, _ := a.metaStore.GetEntities("albums", ids)
	fetched := map[string]types.Album{}
	var miss []string
	for _, id := range ids {
		if _, ok := cached[id]; !ok {
			miss = append(miss, id)
		}
	}
	if len(miss) > 0 {
		got, err := a.api.GetAlbums(a.ctx, miss)
		if err != nil {
			return nil, err
		}
		for i := range got {
			a.cacheEntity("albums", got[i].ID, got[i].Name, got[i])
			fetched[got[i].ID] = got[i]
		}
	}
	out := make([]types.Album, 0, len(ids))
	for _, id := range ids {
		if data, ok := cached[id]; ok {
			var al types.Album
			if json.Unmarshal([]byte(data), &al) == nil {
				out = append(out, al)
				continue
			}
		}
		if al, ok := fetched[id]; ok {
			out = append(out, al)
		}
	}
	return out, nil
}

// cacheEntity upserts v into the local metadata cache. Best-effort and
// nil-store-safe.
func (a *App) cacheEntity(kind, id, name string, v any) {
	if a.metaStore == nil || id == "" {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := a.metaStore.PutEntity(kind, id, name, string(data)); err != nil {
		cacheLog.Warn("metadata cache write", "kind", kind, "id", id, "err", err)
	}
}

// GetArtistTopTracks returns the artist's top ~10 tracks in the
// signed-in user's market. Country is looked up lazily on first call.
func (a *App) GetArtistTopTracks(id string) ([]types.Track, error) {
	return artistRead(a, func() ([]types.Track, error) {
		market, err := a.getSpotifyUserCountry()
		if err != nil {
			return nil, err
		}
		return a.api.GetArtistTopTracks(a.ctx, id, market)
	}, func() ([]types.Track, error) { return a.sessionTopTracks(id) })
}

// GetArtistAlbums returns one page of the artist's releases. includeGroups
// is a comma-separated subset of {album,single,appears_on,compilation};
// empty means all four. The page is scoped to the user's market: without
// it Spotify returns per-market duplicate releases that burn the 50-item
// window and silently truncate real releases past it. An unresolvable market
// still returns a valid, noisier page.
func (a *App) GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error) {
	return artistRead(a, func() (*types.AlbumsPage, error) {
		market, err := a.getSpotifyUserCountry()
		if err != nil {
			market = ""
		}
		return a.api.GetArtistAlbums(a.ctx, id, includeGroups, limit, offset, market)
	}, func() (*types.AlbumsPage, error) { return a.sessionAlbums(id, includeGroups, offset) })
}

// Search queries the catalog, through the session first and the Web
// API behind it (session_search.go). kinds is a subset of
// {"track","album","artist","playlist","show","episode"}; empty means the
// first four.
func (a *App) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	r, err := a.searchResults(query, kinds, limit, offset)
	if err != nil {
		return nil, err
	}
	// Ownership needs the listener's id. Only the cached one: a search
	// adds no request of its own, and the id is fetched at startup. Until
	// it is known, owned playlists show the public menu.
	a.mu.RLock()
	uid := a.spotifyUserID
	a.mu.RUnlock()
	return webapi.SDKSearch(r, uid), nil
}
