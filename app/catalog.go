package app

import (
	"encoding/json"
	"log"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Read-only catalog metadata — albums, artists, search — and the local
// entity cache in front of it.
//
// The batch fetchers are the part with behaviour worth pinning: GetAlbums and
// GetArtists partition the requested ids into cache hits and misses, fetch
// only the misses, write the results back, and return the union in the
// caller's order. catalog_test.go asserts that partition (aria.fm-q2w8).
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// GetAlbum returns full album metadata + the first page of tracks. Spotify
// inlines up to ~50; longer albums need GetAlbumTracks calls for the rest.
func (a *App) GetAlbum(id string) (*types.Album, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("albums", id); ok {
			var al types.Album
			if json.Unmarshal([]byte(data), &al) == nil {
				return &al, nil
			}
		}
	}
	al, err := a.api.GetAlbum(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if al != nil {
		a.cacheEntity("albums", al.ID, al.Name, al)
	}
	return al, nil
}

// GetAlbumTracksAll returns every album track from offset to the end in a
// single call. The backend fetches the parent album once (deduped) and the
// remaining pages concurrently — replacing the old per-page call that
// re-fetched the whole album header on every page.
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

// GetArtistMonthlyListeners and GetArtistRelated live in overview.go —
// both ride the single pathfinder queryArtistOverview flight.

// GetArtists batches up to 50 artists into a single Spotify call —
// what the frontend warm-queue uses to keep eager TrackRow prefetching
// under Spotify's per-app rate limit.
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

// cacheEntity marshals v and upserts it into the local metadata cache
// (best-effort; nil-store-safe). Failures are non-fatal — the live API result
// is still returned to the caller.
func (a *App) cacheEntity(kind, id, name string, v any) {
	if a.metaStore == nil || id == "" {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := a.metaStore.PutEntity(kind, id, name, string(data)); err != nil {
		log.Printf("aria: cache %s %s: %v", kind, id, err)
	}
}

// GetArtistTopTracks returns the artist's top ~10 tracks in the
// signed-in user's market. Country is looked up lazily on first call.
func (a *App) GetArtistTopTracks(id string) ([]types.Track, error) {
	market, err := a.getSpotifyUserCountry()
	if err != nil {
		return nil, err
	}
	return a.api.GetArtistTopTracks(a.ctx, id, market)
}

// GetArtistAlbums returns one page of the artist's releases. includeGroups
// is a comma-separated subset of {album,single,appears_on,compilation};
// empty means all four. The page is scoped to the user's market: without
// it Spotify returns per-market duplicate releases that burn the 50-item
// window and silently truncate real releases past it. Best-effort — an
// unresolvable market still returns a valid (noisier) page.
func (a *App) GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error) {
	market, err := a.getSpotifyUserCountry()
	if err != nil {
		market = ""
	}
	return a.api.GetArtistAlbums(a.ctx, id, includeGroups, limit, offset, market)
}

// Search queries Spotify's catalog. kinds is a subset of
// {"track","album","artist","playlist"}; empty means all four.
func (a *App) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	r, err := a.api.Search(a.ctx, query, kinds, limit, offset)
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
