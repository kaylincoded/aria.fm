package webapi

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"aria.fm/pkg/types"
)

// Podcasts and their episodes (aria.fm-4ppe).

// GetShow returns a podcast.
func (c *Client) GetShow(ctx context.Context, id string) (*types.Show, error) {
	var s types.Show
	if err := c.do(ctx, http.MethodGet, "/v1/shows/"+url.PathEscape(id), nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// GetShowEpisodes returns one page of a podcast's episodes, newest first.
// The page counts every entry it was given, also those with nothing in
// them, which the service lists for episodes the account can't see: Next is
// how to tell that more follow.
func (c *Client) GetShowEpisodes(ctx context.Context, id string, limit, offset int) (*types.EpisodesPage, error) {
	var p types.EpisodesPage
	path := fmt.Sprintf("/v1/shows/%s/episodes?limit=%d&offset=%d", url.PathEscape(id), clampLimit(limit), clampOffset(offset))
	if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
		return nil, err
	}
	p.Items = filterByID(p.Items, func(e types.Episode) string { return e.ID })
	return &p, nil
}

// GetEpisode returns an episode, with its podcast.
func (c *Client) GetEpisode(ctx context.Context, id string) (*types.Episode, error) {
	var e types.Episode
	if err := c.do(ctx, http.MethodGet, "/v1/episodes/"+url.PathEscape(id), nil, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// savedAll reads a whole /v1/me list, each entry through take.
func savedAll[T any](ctx context.Context, c *Client, path string, take func(json.RawMessage) (T, bool)) ([]T, error) {
	total := 0
	page := func(ctx context.Context, off int) ([]T, error) {
		var p struct {
			Items []json.RawMessage `json:"items"`
			Total int               `json:"total"`
		}
		q := url.Values{"limit": {strconv.Itoa(libraryPageSize)}, "offset": {strconv.Itoa(off)}}
		if err := c.do(ctx, http.MethodGet, path+"?"+q.Encode(), nil, &p); err != nil {
			return nil, err
		}
		if off == 0 {
			total = p.Total
		}
		out := make([]T, 0, len(p.Items))
		for _, raw := range p.Items {
			if v, ok := take(raw); ok {
				out = append(out, v)
			}
		}
		return out, nil
	}
	first, err := page(ctx, 0)
	if err != nil {
		return nil, err
	}
	rest, err := collectPaged(ctx, libraryPageSize, total, libraryPageSize, page)
	if err != nil {
		return nil, err
	}
	return append(first, rest...), nil
}

// GetSavedShowsAll returns every podcast the listener follows, the newest
// first.
func (c *Client) GetSavedShowsAll(ctx context.Context) ([]types.Show, error) {
	return savedAll(ctx, c, "/v1/me/shows", func(raw json.RawMessage) (types.Show, bool) {
		var it struct{ Show types.Show }
		ok := json.Unmarshal(raw, &it) == nil && it.Show.ID != ""
		return it.Show, ok
	})
}

// GetSavedEpisodesAll returns every episode the listener saved, the newest
// first.
func (c *Client) GetSavedEpisodesAll(ctx context.Context) ([]types.Episode, error) {
	return savedAll(ctx, c, "/v1/me/episodes", func(raw json.RawMessage) (types.Episode, bool) {
		var it struct{ Episode types.Episode }
		ok := json.Unmarshal(raw, &it) == nil && it.Episode.ID != ""
		return it.Episode, ok
	})
}

// GetSavedAudiobookIDs returns the ids of the audiobooks the listener saved.
// An entry is the audiobook itself, or holds it as the other lists do.
func (c *Client) GetSavedAudiobookIDs(ctx context.Context) ([]string, error) {
	return savedAll(ctx, c, "/v1/me/audiobooks", func(raw json.RawMessage) (string, bool) {
		var it struct {
			ID   string
			Held struct{ ID string } `json:"audiobook"`
		}
		ok := json.Unmarshal(raw, &it) == nil
		id := cmp.Or(it.ID, it.Held.ID)
		return id, ok && id != ""
	})
}

// podcastKinds are the kinds the three calls below take.
var podcastKinds = map[string]bool{"show": true, "episode": true}

func podcastKind(kind string) error {
	if !podcastKinds[kind] {
		return fmt.Errorf("webapi: %q is no kind of show or episode", kind)
	}
	return nil
}

// CheckPodcasts reports whether each show or episode is in the listener's library, in the order of ids.
func (c *Client) CheckPodcasts(ctx context.Context, kind string, ids []string) ([]bool, error) {
	if err := podcastKind(kind); err != nil {
		return nil, err
	}
	return c.libraryContains(ctx, kind, ids)
}

// SavePodcasts puts shows or episodes in the listener's library.
func (c *Client) SavePodcasts(ctx context.Context, kind string, ids []string) error {
	if err := podcastKind(kind); err != nil {
		return err
	}
	return c.libraryChange(ctx, http.MethodPut, kind, ids)
}

// RemovePodcasts takes them out of it.
func (c *Client) RemovePodcasts(ctx context.Context, kind string, ids []string) error {
	if err := podcastKind(kind); err != nil {
		return err
	}
	return c.libraryChange(ctx, http.MethodDelete, kind, ids)
}
