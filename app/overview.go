package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"time"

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

// overviewCacheEntry is one in-memory overview with its fetch time; see the
// overviewCache field on App. The TTL is minutes-scale: Spotify updates the
// monthly-listener count daily, so "live" survives a short reuse window,
// and the related list is far more static than that.
type overviewCacheEntry struct {
	ov        *artistOverview
	fetchedAt time.Time
}

const overviewCacheTTL = 3 * time.Minute

// overviewCacheCap bounds the per-session map. Past it the whole map is
// dropped rather than LRU-tracked — entries older than the TTL are dead
// weight anyway, and a browse session rarely touches this many artists.
const overviewCacheCap = 512

// fetchArtistOverview fires the pathfinder GraphQL query through the
// librespot session's authed GET (api-partner host — spclient's typed API
// can't be aimed there). Requires a live session. Concurrent calls for the
// same artist share one flight (a.overviewFlight — per-App so separate App
// instances never cross-share results).
func (a *App) fetchArtistOverview(id string) (*artistOverview, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	a.overviewCacheMu.Lock()
	if e, ok := a.overviewCache[id]; ok && time.Since(e.fetchedAt) < overviewCacheTTL {
		a.overviewCacheMu.Unlock()
		return e.ov, nil
	}
	a.overviewCacheMu.Unlock()
	v, err, _ := a.overviewFlight.Do(id, func() (any, error) {
		raw, err := a.librespot.AuthedGet(buildOverviewURL(id))
		if err != nil {
			return nil, err
		}
		ov, err := parseArtistOverview(raw)
		if err != nil {
			return nil, err
		}
		a.overviewCacheMu.Lock()
		if a.overviewCache == nil || len(a.overviewCache) >= overviewCacheCap {
			a.overviewCache = make(map[string]overviewCacheEntry)
		}
		a.overviewCache[id] = overviewCacheEntry{ov: ov, fetchedAt: time.Now()}
		a.overviewCacheMu.Unlock()
		return ov, nil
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
// the pathfinder overview. Requires a live librespot session; returns an
// error otherwise so the caller can fall back to followers. Reuses an
// overview fetched inside the last few minutes (see overviewCacheTTL) —
// Spotify moves the count daily, so "live" survives that window and a warm
// revisit stops paying a solo pathfinder flight for one int64.
func (a *App) GetArtistMonthlyListeners(id string) (int64, error) {
	ov, err := a.fetchArtistOverview(id)
	if err != nil {
		return 0, err
	}
	return ov.MonthlyListeners, nil
}

// GetArtistRelated returns the artist's related ("Fans also like") artists.
// FAST + fail-soft by design (aria.fm-o94.1): served from the local
// metadata cache when warm (instant repeat visits), otherwise from the same
// single overview flight monthly listeners rides — zero extra requests.
// With a live session, a failure (rotated query hash, parse drift) returns
// an empty slice and no error: a missing discovery section is not worth a
// toast. WITHOUT a live session — the launch window, reconnects — the
// fetch cannot have been attempted meaningfully, so an error is returned
// instead; the frontend uses it to retry on session:state → connected
// rather than silently showing no section until a remount (aria.fm-addc).
func (a *App) GetArtistRelated(id string) ([]types.Artist, error) {
	if a.metaStore != nil {
		if data, cachedAt, ok, _ := a.metaStore.GetEntity("artist_related", id); ok {
			var cached []types.Artist
			if json.Unmarshal([]byte(data), &cached) == nil {
				if !entityFresh("artist_related", cachedAt) {
					a.revalidateEntity("artist_related", id, id, "", func() (any, error) {
						ov, err := a.fetchArtistOverview(id)
						if err != nil {
							return nil, err
						}
						// Preserve the never-cache-empty rule below: nil
						// skips the write, keeping the stale row until a
						// non-empty list lands.
						if len(ov.Related) == 0 {
							return nil, nil
						}
						return ov.Related, nil
					})
				}
				return cached, nil
			}
		}
	}
	ov, err := a.fetchArtistOverview(id)
	if err != nil {
		if !a.sessionConnected() {
			return nil, fmt.Errorf("app: artist overview (no session): %w", err)
		}
		return []types.Artist{}, nil
	}
	// NOTE: deliberately NOT warming these into the "artists" entity kind —
	// pathfinder artists are partial (no genres/followers) and GetArtist is
	// cache-first, so that would poison full-artist reads. The frontend's
	// hint path (peekArtistHint) covers instant paint on navigation.
	//
	// Empty results are returned but never cached: a silent pathfinder
	// schema drift (rename without a GraphQL error) or a genuinely-new
	// artist would otherwise poison the row until its TTL lapses — and
	// before entityTTL existed, forever. Skipping the write costs nothing
	// extra: the overview flight fires on every artist visit anyway for
	// listeners.
	if len(ov.Related) > 0 {
		a.cacheEntity("artist_related", id, "", ov.Related)
	}
	return ov.Related, nil
}

// sessionConnected reports whether the librespot session is currently up —
// the gate between "this overview failure is retryable once the session
// lands" and "the session is fine, the pathfinder itself failed".
func (a *App) sessionConnected() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionState == SessionConnected
}
