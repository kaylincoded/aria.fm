package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"

	"aria.fm/pkg/types"
)

// This file owns the pathfinder queryArtistOverview flow. One GraphQL
// response carries BOTH the monthly-listener count and the related-artists
// list, so GetArtistMonthlyListeners and GetArtistRelated share a single
// HTTP flight (deduped via singleflight) — the artist page fires both
// concurrently and pays for one request.

// artistOverviewHash is the persisted-query hash for Spotify's pathfinder
// `queryArtistOverview` operation — the only source for an artist's monthly
// listeners and related artists (both are absent from the public Web API;
// the related-artists REST endpoint was deprecated Nov 2024). Spotify
// rotates these hashes periodically; when this one goes stale the overview
// fetch returns an error (the frontend falls back — follower count for
// listeners, hidden section for related) and this constant needs
// refreshing. Re-discover with: go run ./cmd/spclient-probe -hash <new> <artist>.
const artistOverviewHash = "79a4a9d7c3a3781d801e62b62ef11c7ee56fce2626772eb26cd20c69f84b3f49"

// artistOverview is the slice of the queryArtistOverview response we consume.
type artistOverview struct {
	MonthlyListeners int64
	Related          []types.Artist
}

// fetchArtistOverview fires the pathfinder GraphQL query through the
// librespot session's authed GET (api-partner host — spclient's typed API
// can't be aimed there). Requires a live session. Concurrent calls for the
// same artist share one flight (a.overviewFlight — per-App so separate App
// instances never cross-share results).
func (a *App) fetchArtistOverview(id string) (*artistOverview, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	v, err, _ := a.overviewFlight.Do(id, func() (any, error) {
		raw, err := a.librespot.AuthedGet(buildOverviewURL(id))
		if err != nil {
			return nil, err
		}
		return parseArtistOverview(raw)
	})
	if err != nil {
		return nil, err
	}
	return v.(*artistOverview), nil
}

// buildOverviewURL assembles the pathfinder queryArtistOverview request URL for
// an artist id. The variables and extensions objects are JSON-marshalled (not
// string-interpolated) so an id can't break out of the JSON structure and
// alter the query (aria.fm-2nn).
func buildOverviewURL(id string) string {
	vars, _ := json.Marshal(map[string]any{
		"uri":               "spotify:artist:" + id,
		"locale":            "",
		"includePrerelease": true,
	})
	ext, _ := json.Marshal(map[string]any{
		"persistedQuery": map[string]any{
			"version":    1,
			"sha256Hash": artistOverviewHash,
		},
	})
	return "https://api-partner.spotify.com/pathfinder/v1/query?operationName=queryArtistOverview" +
		"&variables=" + url.QueryEscape(string(vars)) +
		"&extensions=" + url.QueryEscape(string(ext))
}

// parseArtistOverview decodes the queryArtistOverview payload into the
// fields we care about. A stale persisted-query hash returns HTTP 200 with
// a GraphQL error (e.g. "PersistedQueryNotFound") and null data — surfaced
// as an error so callers fall back rather than seeing zero values.
func parseArtistOverview(raw []byte) (*artistOverview, error) {
	var resp struct {
		Data struct {
			ArtistUnion struct {
				Stats struct {
					MonthlyListeners int64 `json:"monthlyListeners"`
				} `json:"stats"`
				RelatedContent struct {
					RelatedArtists struct {
						Items []struct {
							ID      string `json:"id"`
							URI     string `json:"uri"`
							Profile struct {
								Name string `json:"name"`
							} `json:"profile"`
							Visuals struct {
								AvatarImage struct {
									Sources []types.Image `json:"sources"`
								} `json:"avatarImage"`
							} `json:"visuals"`
						} `json:"items"`
					} `json:"relatedArtists"`
				} `json:"relatedContent"`
			} `json:"artistUnion"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("app: parse artist overview: %w", err)
	}
	if len(resp.Errors) > 0 {
		return nil, fmt.Errorf("app: pathfinder: %s", resp.Errors[0].Message)
	}

	items := resp.Data.ArtistUnion.RelatedContent.RelatedArtists.Items
	related := make([]types.Artist, 0, len(items))
	for _, it := range items {
		if it.ID == "" || it.Profile.Name == "" {
			continue
		}
		imgs := append([]types.Image(nil), it.Visuals.AvatarImage.Sources...)
		// Pathfinder lists avatar sources smallest-first; the Web API (and
		// therefore the whole frontend: images[1] thumb, images[0] hero)
		// expects largest-first.
		sort.Slice(imgs, func(i, j int) bool { return imgs[i].Width > imgs[j].Width })
		related = append(related, types.Artist{
			ID:     it.ID,
			Name:   it.Profile.Name,
			URI:    it.URI,
			Images: imgs,
		})
	}
	return &artistOverview{
		MonthlyListeners: resp.Data.ArtistUnion.Stats.MonthlyListeners,
		Related:          related,
	}, nil
}

// GetArtistMonthlyListeners returns the artist's monthly-listener count via
// the pathfinder overview. Served stale-while-revalidate from the local
// metadata cache (aria.fm-2ew3): the pathfinder round trip is the slowest
// call on the artist page, and gating the header's listener line on it
// made that line land after everything else. A warm row is returned at
// once and refreshed in the background, so revisits paint the line with
// the header and the count is never more than one visit behind. On a cold
// miss it needs a live librespot session; returns an error otherwise so
// the caller can fall back to followers.
func (a *App) GetArtistMonthlyListeners(id string) (int64, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artist_listeners", id); ok {
			var cached int64
			if json.Unmarshal([]byte(data), &cached) == nil && cached > 0 {
				go a.refreshArtistListeners(id)
				return cached, nil
			}
		}
	}
	return a.refreshArtistListeners(id)
}

// refreshArtistListeners fetches the live count and caches it. Zero is
// returned but never cached, for the same reason GetArtistRelated skips
// empty results: a silent schema drift must not pin a bad value forever.
func (a *App) refreshArtistListeners(id string) (int64, error) {
	ov, err := a.fetchArtistOverview(id)
	if err != nil {
		return 0, err
	}
	if ov.MonthlyListeners > 0 {
		a.cacheEntity("artist_listeners", id, "", ov.MonthlyListeners)
	}
	return ov.MonthlyListeners, nil
}

// GetArtistRelated returns the artist's related ("Fans also like") artists.
// FAST + fail-soft by design (aria.fm-o94.1): served from the local
// metadata cache when warm (instant repeat visits), otherwise from the same
// single overview flight monthly listeners rides — zero extra requests. On
// ANY failure (no session, rotated query hash) it returns an empty slice
// and no error: a missing discovery section is not worth a toast, the UI
// simply doesn't render it.
func (a *App) GetArtistRelated(id string) []types.Artist {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artist_related", id); ok {
			var cached []types.Artist
			if json.Unmarshal([]byte(data), &cached) == nil {
				return cached
			}
		}
	}
	ov, err := a.fetchArtistOverview(id)
	if err != nil {
		return []types.Artist{}
	}
	// NOTE: deliberately NOT warming these into the "artists" entity kind —
	// pathfinder artists are partial (no genres/followers) and GetArtist is
	// cache-first, so that would poison full-artist reads. The frontend's
	// hint path (peekArtistHint) covers instant paint on navigation.
	//
	// Empty results are returned but never cached: a silent pathfinder
	// schema drift (rename without a GraphQL error) or a genuinely-new
	// artist would otherwise poison the row forever — the cache is
	// read-first with no TTL, so a fixed parser or a later-populated list
	// could never surface. Skipping the write costs nothing extra: the
	// overview flight fires on every artist visit anyway for listeners.
	if len(ov.Related) > 0 {
		a.cacheEntity("artist_related", id, "", ov.Related)
	}
	return ov.Related
}
