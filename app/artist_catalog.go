package app

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// An artist's top tracks and releases for a listener with their own Client
// ID. The Web API refuses such an app the first (403) and gives the second
// ten at a time, and has answered it with a day-long 429 (docs/verification/
// aria.fm-gq6v.md); pathfinder, which has the rest of the artist page
// (overview.go), answers both whole.

// discographyHash is the web player's queryArtistDiscographyAll, which
// rotates as artistOverviewHash does.
const discographyHash = "5e07d323febb57b4a56a42abbf781490e58764aa45feb6e3dc0591564fc56599"

// artistReadRefused says whether err is the Web API turning the app down
// rather than failing, and whether it always will.
func artistReadRefused(err error) (refused, always bool) {
	var e *webapi.APIError
	if !errors.As(err, &e) {
		return false, false
	}
	switch {
	case e.Status == http.StatusForbidden,
		e.Status == http.StatusBadRequest && strings.Contains(e.Message, "Invalid limit"):
		return true, true
	}
	return e.Status == http.StatusTooManyRequests, false
}

// artistRead asks the Web API, and pathfinder once that has refused. A
// refusal that stands is remembered, so the next artist is asked for once.
func artistRead[T any](a *App, web, session func() (T, error)) (T, error) {
	if a.artistReadsRefused.Load() {
		return session()
	}
	v, err := web()
	refused, always := artistReadRefused(err)
	if !refused {
		return v, err
	}
	if always {
		a.artistReadsRefused.Store(true)
	}
	return session()
}

// sessionTopTracks reads the overview's top tracks. It has no album names,
// so the tracks are then read by id, which any Client ID may; without that
// they stand as the overview has them.
func (a *App) sessionTopTracks(id string) ([]types.Track, error) {
	ov, err := a.fetchArtistOverview(id)
	if err != nil || len(ov.Top) == 0 {
		return nil, err
	}
	ids := make([]string, len(ov.Top))
	for i := range ov.Top {
		ids[i] = ov.Top[i].ID
	}
	full, err := a.api.GetTracks(a.ctx, ids)
	if err != nil {
		appLog.Warn("top tracks: albums not named", "artist", id, "err", err)
	}
	out := slices.Clone(ov.Top) // shared by the flight's askers
	for i := range out {
		for j := range full {
			if full[j].ID == out[i].ID {
				out[i] = full[j]
			}
		}
	}
	return out, nil
}

// discographyPages bounds the reading: 300 releases.
const (
	discographyPage  = 50
	discographyPages = 6
)

// sessionAlbums reads the artist's releases from offset on. All of them,
// whatever limit says: they come newest first, not albums first as the Web
// API's do, so an artist with many singles would be short of albums.
func (a *App) sessionAlbums(id, includeGroups string, offset int) (*types.AlbumsPage, error) {
	page := &types.AlbumsPage{Items: []types.Album{}, Offset: offset}
	var all []types.Album
	for range discographyPages {
		ov, err := a.fetchPathfinder(fmt.Sprintf("discography:%s:%d", id, offset), id, pathfinderURL("queryArtistDiscographyAll", discographyHash, map[string]any{
			"uri": "spotify:artist:" + id, "offset": offset, "limit": discographyPage, "order": "DATE_DESC",
		}))
		if err != nil {
			if len(all) > 0 {
				appLog.Warn("releases: some not read", "artist", id, "from", offset, "err", err)
				break
			}
			return nil, err
		}
		all, page.Total = append(all, ov.Releases...), ov.ReleasesTotal
		if offset += discographyPage; offset >= page.Total {
			break
		}
	}
	page.Limit = len(all)
	// The query names no artist. GetArtist is cache-first, and the page
	// asking has just read it.
	var by []types.Artist
	if ar, err := a.GetArtist(id); err == nil && ar != nil {
		by = []types.Artist{{ID: ar.ID, Name: ar.Name, URI: ar.URI}}
	}
	for _, al := range all {
		if includeGroups != "" && !slices.Contains(strings.Split(includeGroups, ","), al.AlbumType) {
			continue
		}
		al.Artists = by
		page.Items = append(page.Items, al)
	}
	return page, nil
}

// pathfinderRelease is a release as pathfinder describes one.
type pathfinderRelease struct {
	ID       string           `json:"id"`
	URI      string           `json:"uri"`
	Name     string           `json:"name"`
	Type     string           `json:"type"`
	CoverArt pathfinderImages `json:"coverArt"`
	Date     struct {
		ISO       string `json:"isoString"`
		Precision string `json:"precision"`
	} `json:"date"`
	Tracks struct {
		Total int `json:"totalCount"`
	} `json:"tracks"`
	Playability pathfinderPlayability `json:"playability"`
}

type pathfinderImages struct {
	Sources []types.Image `json:"sources"`
}

// pathfinderPlayability is nil where the answer does not say.
type pathfinderPlayability struct {
	Playable *bool `json:"playable"`
}

func (r *pathfinderRelease) album() types.Album {
	kind := strings.ToLower(r.Type)
	if kind == "ep" {
		kind = "single" // as the Web API files one
	}
	precision := strings.ToLower(r.Date.Precision)
	n := map[string]int{"year": 4, "month": 7}[precision]
	if n == 0 {
		n = 10
	}
	return types.Album{
		ID: r.ID, URI: r.URI, Name: r.Name, AlbumType: kind,
		Images:      largestFirst(r.CoverArt.Sources),
		ReleaseDate: r.Date.ISO[:min(n, len(r.Date.ISO))], ReleaseDatePrecision: precision,
		TotalTracks: r.Tracks.Total,
	}
}

// pathfinderDiscography is artistUnion.discography in either query.
type pathfinderDiscography struct {
	TopTracks struct {
		Items []struct {
			Track struct {
				ID       string `json:"id"`
				URI      string `json:"uri"`
				Name     string `json:"name"`
				Duration struct {
					Ms int `json:"totalMilliseconds"`
				} `json:"duration"`
				ContentRating struct {
					Label string `json:"label"`
				} `json:"contentRating"`
				Playability pathfinderPlayability `json:"playability"`
				Artists     struct {
					Items []struct {
						URI     string `json:"uri"`
						Profile struct {
							Name string `json:"name"`
						} `json:"profile"`
					} `json:"items"`
				} `json:"artists"`
				Album struct {
					URI      string           `json:"uri"`
					CoverArt pathfinderImages `json:"coverArt"`
				} `json:"albumOfTrack"`
			} `json:"track"`
		} `json:"items"`
	} `json:"topTracks"`
	All struct {
		Total int `json:"totalCount"`
		Items []struct {
			// Releases are one release's versions, the first the one shown.
			Releases struct {
				Items []pathfinderRelease `json:"items"`
			} `json:"releases"`
		} `json:"items"`
	} `json:"all"`
}

func (d *pathfinderDiscography) top() []types.Track {
	var out []types.Track
	for i := range d.TopTracks.Items {
		t := &d.TopTracks.Items[i].Track
		if t.ID == "" || t.Name == "" {
			continue
		}
		tr := types.Track{
			ID: t.ID, URI: t.URI, Name: t.Name, DurationMs: t.Duration.Ms,
			Explicit: t.ContentRating.Label == "EXPLICIT", IsPlayable: t.Playability.Playable,
			Album: types.Album{ID: lastPart(t.Album.URI), URI: t.Album.URI, Images: largestFirst(t.Album.CoverArt.Sources)},
		}
		for _, ar := range t.Artists.Items {
			tr.Artists = append(tr.Artists, types.Artist{ID: lastPart(ar.URI), URI: ar.URI, Name: ar.Profile.Name})
		}
		out = append(out, tr)
	}
	return out
}

func (d *pathfinderDiscography) releases() []types.Album {
	var out []types.Album
	for i := range d.All.Items {
		for j := range d.All.Items[i].Releases.Items {
			r := &d.All.Items[i].Releases.Items[j]
			if r.ID == "" || r.Playability.Playable != nil && !*r.Playability.Playable {
				continue // not to be had here, as the Web API's market leaves out
			}
			out = append(out, r.album())
			break
		}
	}
	return out
}

func lastPart(uri string) string { return uri[strings.LastIndexByte(uri, ':')+1:] }
