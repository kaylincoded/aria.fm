package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"time"

	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// Two pathfinder queries serve the artist page, because the public Web API
// has neither monthly listeners nor related artists:
//
//   - queryNpvArtist (the web player's now-playing artist card) for the
//     listener count, and what About says (artist_about.go). It does not
//     fetch the discography.
//   - queryArtistOverview for the related artists. It also fetches the
//     discography, and when that backend fails (discography/
//     popularReleasesAlbums: Server error, often for whole stretches) GraphQL
//     null propagation empties the entire answer. Listeners used to come from
//     here too and went missing with it (aria.fm-dd0e).
//
// The service rotates these hashes; a stale one makes the fetch fail and the
// UI fall back. The current ones are in its web player bundle
// (web-player.*.js: `"queryArtistOverview","query","<hash>"`).
const (
	artistOverviewHash = "eafb1620d783ece118e72fbfede2b0064483e029d3c1aafafa1c2de0e25a89e7"
	npvArtistHash      = "79984b3f170e702f3bcb165fd9a615909969bf765c16d5cbed2a85ee8cc5abfa"
)

// npvPlaceholderTrack fills queryNpvArtist's required track argument. The
// track only feeds the card's credits section, which comes back NotFound;
// the artist half answers the same for any track (probed live, aria.fm-dd0e).
const npvPlaceholderTrack = "spotify:track:0000000000000000000000"

// overviewRetryWaits are the pauses before asking pathfinder again.
var overviewRetryWaits = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// artistOverview is what we take of an artist query's answer: each of the
// queries fills its own part.
type artistOverview struct {
	MonthlyListeners int64
	Related          []types.Artist
	// Top is queryArtistOverview's, and the releases
	// queryArtistDiscographyAll's (artist_catalog.go).
	Top           []types.Track
	Releases      []types.Album
	ReleasesTotal int
	// About is in either query's answer (artist_about.go).
	About *types.ArtistAbout
}

// fetchArtistOverview goes through the librespot session's authed GET
// because spclient's typed API can't target the api-partner host. Requires a
// live session. Concurrent calls for the same artist share one flight.
func (a *App) fetchArtistOverview(id string) (*artistOverview, error) {
	return a.fetchPathfinder("overview:"+id, id, buildOverviewURL(id))
}

// fetchArtistListeners asks the query that answers the listener count
// without the discography (aria.fm-dd0e).
func (a *App) fetchArtistListeners(id string) (*artistOverview, error) {
	return a.fetchPathfinder("npv:"+id, id, buildNpvArtistURL(id))
}

// fetchPathfinder asks u, again after a transient failure. Both queries put
// the count at data.artistUnion.stats, so one parser reads either.
func (a *App) fetchPathfinder(key, id, u string) (*artistOverview, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	v, err, _ := a.overviewFlight.Do(key, func() (any, error) {
		for attempt := 0; ; attempt++ {
			ov, err := a.askArtistOverview(u)
			if err == nil || !overviewTransient(err) || attempt >= len(overviewRetryWaits) {
				return ov, err
			}
			wait := overviewRetryWaits[attempt]
			appLog.Warn("pathfinder failed, asking again", "query", key, "artist", id, "in", wait, "err", err)
			time.Sleep(wait)
		}
	})
	if err != nil {
		return nil, err
	}
	return v.(*artistOverview), nil
}

func (a *App) askArtistOverview(u string) (*artistOverview, error) {
	raw, err := a.librespot.AuthedGet(u)
	if err != nil {
		return nil, err
	}
	return parseArtistOverview(raw)
}

// errOverviewServer marks pathfinder failing on its own side: a backend it
// calls (often discography/popularReleasesAlbums) erred, and GraphQL null
// propagation emptied the whole answer. It comes and goes, sometimes for a
// burst of artists in a row, so it is worth asking again (aria.fm-dd0e).
var errOverviewServer = errors.New("pathfinder server error")

// overviewTransient says whether asking again could get a different answer:
// a server-side GraphQL failure, or a request failure that is not a 4xx
// (a 504 from the gateway, a dropped connection). A stale hash or a refused
// request will answer the same way every time.
func overviewTransient(err error) bool {
	if errors.Is(err, errOverviewServer) {
		return true
	}
	var parse *overviewParseError
	if errors.As(err, &parse) {
		return false
	}
	return !overview4xx.MatchString(err.Error())
}

var overview4xx = regexp.MustCompile(`status code: 4\d\d`)

// overviewParseError is an answer that came back but said no for good.
type overviewParseError struct{ msg string }

func (e *overviewParseError) Error() string { return e.msg }

func buildNpvArtistURL(id string) string {
	return pathfinderURL("queryNpvArtist", npvArtistHash, map[string]any{
		"artistUri":                "spotify:artist:" + id,
		"trackUri":                 npvPlaceholderTrack,
		"contributorsLimit":        0,
		"contributorsOffset":       0,
		"enableRelatedVideos":      false,
		"enableRelatedAudioTracks": false,
		"enableAiDisclosure":       false,
	})
}

// buildOverviewURL marshals the variables (not string-interpolated) so an id
// can't break out of the JSON and alter the query (aria.fm-2nn).
func buildOverviewURL(id string) string {
	return pathfinderURL("queryArtistOverview", artistOverviewHash, map[string]any{
		"uri":               "spotify:artist:" + id,
		"locale":            "",
		"includePrerelease": true,
	})
}

// pathfinderBase is the GraphQL service the artist page and search ask.
const pathfinderBase = "https://api-partner.spotify.com/pathfinder"

func pathfinderURL(op, hash string, variables map[string]any) string {
	vars, _ := json.Marshal(variables)
	ext, _ := json.Marshal(map[string]any{
		"persistedQuery": map[string]any{
			"version":    1,
			"sha256Hash": hash,
		},
	})
	return pathfinderBase + "/v1/query?operationName=" + url.QueryEscape(op) +
		"&variables=" + url.QueryEscape(string(vars)) +
		"&extensions=" + url.QueryEscape(string(ext))
}

// parseArtistOverview reports a GraphQL error as an error: a stale hash
// returns HTTP 200 with "PersistedQueryNotFound" and null data, and callers
// must fall back rather than see zero values.
func parseArtistOverview(raw []byte) (*artistOverview, error) {
	var resp struct {
		Data struct {
			ArtistUnion struct {
				pathfinderAbout
				Discography    pathfinderDiscography `json:"discography"`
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
			Message    string `json:"message"`
			Extensions struct {
				Classification string `json:"classification"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, &overviewParseError{fmt.Sprintf("app: parse artist overview: %v", err)}
	}
	if len(resp.Errors) > 0 {
		if resp.Errors[0].Extensions.Classification == "DataFetchingException" {
			return nil, fmt.Errorf("app: pathfinder: %s: %w", resp.Errors[0].Message, errOverviewServer)
		}
		return nil, &overviewParseError{"app: pathfinder: " + resp.Errors[0].Message}
	}

	items := resp.Data.ArtistUnion.RelatedContent.RelatedArtists.Items
	related := make([]types.Artist, 0, len(items))
	for _, it := range items {
		if it.ID == "" || it.Profile.Name == "" {
			continue
		}
		related = append(related, types.Artist{
			ID:     it.ID,
			Name:   it.Profile.Name,
			URI:    it.URI,
			Images: largestFirst(it.Visuals.AvatarImage.Sources),
		})
	}
	return &artistOverview{
		MonthlyListeners: resp.Data.ArtistUnion.Stats.MonthlyListeners,
		About:            resp.Data.ArtistUnion.about(),
		Related:          related,
		Top:              resp.Data.ArtistUnion.Discography.top(),
		Releases:         resp.Data.ArtistUnion.Discography.releases(),
		ReleasesTotal:    resp.Data.ArtistUnion.Discography.All.Total,
	}, nil
}

// largestFirst is imgs in the order the Web API lists them, which the whole
// UI expects (images[1] thumb, images[0] hero): pathfinder has its own.
func largestFirst(imgs []types.Image) []types.Image {
	out := append([]types.Image(nil), imgs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Width > out[j].Width })
	return out
}

// GetArtistMonthlyListeners returns the artist's monthly-listener count,
// served stale-while-revalidate from the metadata cache (aria.fm-2ew3)
// because the pathfinder call is the slowest on the artist page. A cold miss
// needs a live session and returns an error otherwise, so the caller can fall
// back to followers.
func (a *App) GetArtistMonthlyListeners(id string) (int64, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artist_listeners", id); ok {
			var cached int64
			if json.Unmarshal([]byte(data), &cached) == nil && cached > 0 {
				work.Go(appLog, "refreshArtistListeners", func() { _, _ = a.refreshArtistListeners(id) })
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
	ov, err := a.fetchArtistListeners(id)
	if err != nil {
		return 0, err
	}
	if ov.MonthlyListeners > 0 {
		a.cacheEntity("artist_listeners", id, "", ov.MonthlyListeners)
	}
	return ov.MonthlyListeners, nil
}

// GetArtistRelated returns the artist's related ("Fans also like") artists,
// cache-first (aria.fm-o94.1). On any failure it returns an empty slice and
// no error: a missing discovery section is not worth a toast.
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
	// Not warmed into the "artists" kind: pathfinder artists are partial and
	// GetArtist is cache-first, so that would poison full-artist reads.
	//
	// Empty results are never cached: the cache has no TTL, so a silent
	// schema drift or a new artist would pin an empty row forever.
	if len(ov.Related) > 0 {
		a.cacheEntity("artist_related", id, "", ov.Related)
	}
	return ov.Related
}
