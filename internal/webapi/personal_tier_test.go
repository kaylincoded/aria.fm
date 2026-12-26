package webapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"aria.fm/pkg/types"
)

// personalTier answers as the Web API did a client id on the Personal tier on
// 2026-12-26 (docs/verification/aria.fm-gq6v.md): the older calls are 403,
// a search over 10 a page is 400, and /me/library keeps what is put in it.
type personalTier struct {
	mu    sync.Mutex
	saved map[string]bool
	calls []string
	total map[string]int // search results by kind; a page past the first denies there are more
}

func (p *personalTier) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	path, q := r.URL.Path, r.URL.Query()
	p.calls = append(p.calls, r.Method+" "+path)
	reply := func(status int, v any) (*http.Response, error) {
		b, _ := json.Marshal(v)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	}
	fail := func(status int, msg string) (*http.Response, error) {
		return reply(status, map[string]any{"error": map[string]any{"status": status, "message": msg}})
	}
	switch {
	case strings.HasPrefix(path, "/v1/me/library"):
		uris := strings.Split(q.Get("uris"), ",")
		if q.Get("uris") == "" || len(uris) > 40 {
			return fail(400, "Invalid uris")
		}
		has := make([]bool, len(uris))
		for i, u := range uris {
			has[i] = p.saved[u]
			switch r.Method {
			case http.MethodPut:
				p.saved[u] = true
			case http.MethodDelete:
				delete(p.saved, u)
			}
		}
		if r.Method == http.MethodGet {
			return reply(200, has)
		}
		return reply(200, nil)
	case path == "/v1/search":
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		if limit > 10 {
			return fail(400, "Invalid limit")
		}
		out := map[string]any{}
		for kind := range strings.SplitSeq(q.Get("type"), ",") {
			items := []any{}
			for i := offset; i < min(offset+limit, p.total[kind]); i++ {
				items = append(items, map[string]any{"id": fmt.Sprintf("%s%d", kind, i)})
			}
			page := map[string]any{"items": items, "limit": limit, "offset": offset, "total": min(p.total[kind], offset+limit+1)}
			if offset == 0 && limit < p.total[kind] {
				page["next"] = fmt.Sprintf("https://example.test/v1/search?offset=%d&limit=%d", offset+limit, limit)
			}
			out[kind+"s"] = page
		}
		return reply(200, out)
	case r.Method == http.MethodPost && path == "/v1/me/playlists":
		return reply(201, map[string]any{"id": "new"})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/items"):
		return reply(201, map[string]any{"snapshot_id": "s"})
	}
	return fail(403, "Forbidden")
}

func TestLibraryChangesReachAPersonalTierClientID(t *testing.T) {
	ctx := context.Background()
	rt := &personalTier{saved: map[string]bool{}}
	c := newStubClient(rt)
	for _, k := range []struct {
		kind         string
		has          func(context.Context, []string) ([]bool, error)
		save, remove func(context.Context, []string) error
	}{
		{"track", c.CheckSavedTracks, c.SaveTracks, c.RemoveSavedTracks},
		{"album", c.CheckSavedAlbums, c.SaveAlbums, c.RemoveSavedAlbums},
		{"artist", c.CheckFollowingArtists, c.FollowArtists, c.UnfollowArtists},
	} {
		if err := k.save(ctx, []string{"b"}); err != nil {
			t.Fatalf("save %s: %v", k.kind, err)
		}
		if !rt.saved["spotify:"+k.kind+":b"] {
			t.Errorf("save %s left %v", k.kind, rt.saved)
		}
		got, err := k.has(ctx, []string{"a", "b", "c"})
		if err != nil || !slices.Equal(got, []bool{false, true, false}) {
			t.Errorf("check %s = %v, %v", k.kind, got, err)
		}
		if err := k.remove(ctx, []string{"b"}); err != nil || rt.saved["spotify:"+k.kind+":b"] {
			t.Errorf("remove %s: %v, left %v", k.kind, err, rt.saved)
		}
	}

	if err := c.FollowPlaylist(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if saved, err := c.CheckSavedPlaylist(ctx, "p"); err != nil || !saved {
		t.Errorf("a followed playlist reads %v, %v", saved, err)
	}
	if err := c.UnfollowPlaylist(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if saved, err := c.CheckSavedPlaylist(ctx, "p"); err != nil || saved {
		t.Errorf("an unfollowed playlist reads %v, %v", saved, err)
	}
}

// The library takes 40 URIs a call, and the callers here batch by 50.
func TestLibraryBatchesKeepTheirOrder(t *testing.T) {
	ctx := context.Background()
	rt := &personalTier{saved: map[string]bool{"spotify:track:0": true, "spotify:track:39": true, "spotify:track:40": true, "spotify:track:49": true}}
	c := newStubClient(rt)
	ids := make([]string, 50)
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}
	got, err := c.CheckSavedTracks(ctx, ids)
	if err != nil || len(got) != 50 {
		t.Fatalf("got %d answers, %v", len(got), err)
	}
	for i, has := range got {
		if want := i == 0 || i == 39 || i == 40 || i == 49; has != want {
			t.Errorf("track %d reads %v", i, has)
		}
	}
	if len(rt.calls) != 2 {
		t.Errorf("50 tracks took %v", rt.calls)
	}
}

func TestPlaylistWritesReachAPersonalTierClientID(t *testing.T) {
	c := newStubClient(&personalTier{})
	p, err := c.CreatePlaylist(context.Background(), "Mix", "", false)
	if err != nil || p.ID != "new" {
		t.Fatalf("create: %+v, %v", p, err)
	}
	if err := c.AddTracksToPlaylist(context.Background(), "new", []string{"spotify:track:a"}); err != nil {
		t.Fatalf("add: %v", err)
	}
}

func TestSearchReadsPastTheTenAPageLimit(t *testing.T) {
	rt := &personalTier{total: map[string]int{"track": 100, "album": 13, "artist": 0}}
	c := newStubClient(rt)
	sr, err := c.Search(context.Background(), "iris", []string{"track", "album", "artist"}, 25, 20)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(sr.Tracks.Items); n != 25 {
		t.Fatalf("%d tracks, want 25", n)
	}
	for i, tr := range sr.Tracks.Items {
		if want := fmt.Sprintf("track%d", 20+i); tr.ID != want {
			t.Fatalf("track %d is %s, want %s", i, tr.ID, want)
		}
	}
	if sr.Tracks.Offset != 20 || sr.Tracks.Limit != 25 || !strings.Contains(sr.Tracks.Next, "offset=45") {
		t.Errorf("the page reads offset %d limit %d next %q", sr.Tracks.Offset, sr.Tracks.Limit, sr.Tracks.Next)
	}
	if len(rt.calls) != 3 {
		t.Errorf("25 results took %d calls", len(rt.calls))
	}

	// Running out partway ends the page there.
	rt.calls = nil
	sr, err = c.Search(context.Background(), "iris", []string{"album"}, 50, 0)
	if err != nil || len(sr.Albums.Items) != 13 || sr.Albums.Next != "" {
		t.Errorf("13 albums read as %d, next %q, %v", len(sr.Albums.Items), sr.Albums.Next, err)
	}

	// A first page that isn't full is the only one.
	rt.calls = nil
	if _, err = c.Search(context.Background(), "iris", []string{"artist"}, 50, 0); err != nil {
		t.Fatal(err)
	}
	if len(rt.calls) != 1 {
		t.Errorf("no artists took %d calls", len(rt.calls))
	}

	// A search goes no further than 1000 in.
	rt.total["track"], rt.calls = 5000, nil
	sr, err = c.Search(context.Background(), "iris", []string{"track"}, 25, 990)
	if err != nil || len(sr.Tracks.Items) != 10 || sr.Tracks.Next != "" || len(rt.calls) != 1 {
		t.Errorf("the last page has %d tracks, next %q, in %d calls, %v", len(sr.Tracks.Items), sr.Tracks.Next, len(rt.calls), err)
	}
}

// The Web API renamed a playlist's tracks to items and each one's track to
// item. A listener's cached JSON and our own client id still have the older
// names, sometimes beside the new.
func TestPlaylistReadsUnderEitherName(t *testing.T) {
	for name, body := range map[string]string{
		"new":  `{"id":"p","items":{"total":7,"items":[{"item":{"id":"a"}}]}}`,
		"old":  `{"id":"p","tracks":{"total":7,"items":[{"track":{"id":"a"}}]}}`,
		"both": `{"id":"p","tracks":{"total":7,"items":[{"track":{"id":"a"}}]},"items":{"total":7,"items":[{"track":{"id":"a"},"item":{"id":"a"}}]}}`,
	} {
		var p types.Playlist
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p.ID != "p" || p.Tracks == nil || p.Tracks.Total != 7 || len(p.Tracks.Items) != 1 || p.Tracks.Items[0].Track == nil || p.Tracks.Items[0].Track.ID != "a" {
			t.Errorf("%s names read as %+v", name, p)
		}
		again, _ := json.Marshal(p)
		var q types.Playlist
		if err := json.Unmarshal(again, &q); err != nil || q.Tracks == nil || q.Tracks.Items[0].Track.ID != "a" {
			t.Errorf("%s names don't survive our own JSON: %s", name, again)
		}
	}
}
