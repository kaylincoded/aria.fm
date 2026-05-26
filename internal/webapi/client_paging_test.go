package webapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// stubTokens satisfies TokenSource without touching the keyring/network.
type stubTokens struct{}

func (stubTokens) GetAccessToken(context.Context) (string, error) { return "tok", nil }

// pagingRT is an http.RoundTripper that fakes the album + track-page
// endpoints and counts how many times each is hit, so tests can assert the
// concurrent *All paths fetch the parent album exactly once and assemble
// pages in offset order.
type pagingRT struct {
	total     int
	albumHits int32 // GET /v1/albums/{id}
	pageHits  int32 // GET /v1/albums/{id}/tracks and /v1/playlists/{id}/tracks
}

func (rt *pagingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	path := r.URL.Path
	q := r.URL.Query()
	switch {
	case strings.HasSuffix(path, "/tracks") && strings.Contains(path, "/playlists/"):
		atomic.AddInt32(&rt.pageHits, 1)
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		return jsonResp(playlistPageJSON(off, lim, rt.total)), nil
	case strings.HasSuffix(path, "/tracks"):
		atomic.AddInt32(&rt.pageHits, 1)
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		return jsonResp(trackPageJSON(off, lim, rt.total)), nil
	case strings.Contains(path, "/albums/"):
		atomic.AddInt32(&rt.albumHits, 1)
		// Album header with an inline first page of 50 tracks.
		return jsonResp(fmt.Sprintf(
			`{"id":"alb","name":"A","uri":"spotify:album:alb","tracks":{"total":%d,"items":%s}}`,
			rt.total, trackItemsJSON(0, 50, rt.total),
		)), nil
	default:
		return jsonResp(`{}`), nil
	}
}

func jsonResp(body string) *http.Response {
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// trackItemsJSON builds a JSON array of tracks for [off, off+lim), clamped
// to total. Each track's id encodes its absolute index so ordering is
// verifiable.
func trackItemsJSON(off, lim, total int) string {
	end := min(off+lim, total)
	var b strings.Builder
	b.WriteByte('[')
	for i := off; i < end; i++ {
		if i > off {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"t%d","uri":"spotify:track:t%d","name":"n%d","duration_ms":1000}`, i, i, i)
	}
	b.WriteByte(']')
	return b.String()
}

func trackPageJSON(off, lim, total int) string {
	return fmt.Sprintf(`{"total":%d,"items":%s}`, total, trackItemsJSON(off, lim, total))
}

// playlistItemsJSON wraps each track in the PlaylistTrack shape ({"track":…})
// that /v1/playlists/{id}/tracks returns.
func playlistItemsJSON(off, lim, total int) string {
	end := min(off+lim, total)
	var b strings.Builder
	b.WriteByte('[')
	for i := off; i < end; i++ {
		if i > off {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"added_at":"","is_local":false,"track":{"id":"t%d","uri":"spotify:track:t%d","name":"n%d","duration_ms":1000}}`, i, i, i)
	}
	b.WriteByte(']')
	return b.String()
}

func playlistPageJSON(off, lim, total int) string {
	return fmt.Sprintf(`{"total":%d,"items":%s}`, total, playlistItemsJSON(off, lim, total))
}

func newStubClient(rt http.RoundTripper) *Client {
	return &Client{tokens: stubTokens{}, http: &http.Client{Transport: rt}}
}

func TestGetAlbumTracksAll_FetchesParentOnceAndOrders(t *testing.T) {
	rt := &pagingRT{total: 120}
	c := newStubClient(rt)

	// Caller already has the inline first 50 from GetAlbum; ask for the rest.
	got, err := c.GetAlbumTracksAll(context.Background(), "alb", 50)
	if err != nil {
		t.Fatalf("GetAlbumTracksAll: %v", err)
	}
	if len(got) != 70 { // tracks 50..119
		t.Fatalf("len = %d, want 70", len(got))
	}
	for i, tr := range got {
		want := fmt.Sprintf("t%d", 50+i)
		if tr.ID != want {
			t.Fatalf("track[%d].ID = %q, want %q (pages assembled out of order?)", i, tr.ID, want)
		}
	}
	// Parent album must be fetched exactly once across all concurrent pages
	// (the old N+1 fetched it per page).
	if n := atomic.LoadInt32(&rt.albumHits); n != 1 {
		t.Errorf("album header fetched %d times, want 1 (N+1 regression)", n)
	}
	if n := atomic.LoadInt32(&rt.pageHits); n != 2 { // offsets 50 and 100
		t.Errorf("track pages fetched %d times, want 2", n)
	}
	// Album field hydrated on each returned track.
	if got[0].Album.ID != "alb" {
		t.Errorf("track Album not hydrated: %+v", got[0].Album)
	}
}

func TestGetAlbumTracksAll_NothingRemaining(t *testing.T) {
	rt := &pagingRT{total: 30}
	c := newStubClient(rt)
	got, err := c.GetAlbumTracksAll(context.Background(), "alb", 30)
	if err != nil {
		t.Fatalf("GetAlbumTracksAll: %v", err)
	}
	if got != nil {
		t.Fatalf("got %d tracks, want nil when offset >= total", len(got))
	}
}

func TestGetPlaylistTracksAll_Orders(t *testing.T) {
	rt := &pagingRT{total: 250}
	c := newStubClient(rt)

	// Caller has the inline first 100; total is known from GetPlaylist.
	got, err := c.GetPlaylistTracksAll(context.Background(), "pl", 100, 250)
	if err != nil {
		t.Fatalf("GetPlaylistTracksAll: %v", err)
	}
	if len(got) != 150 { // 100..249
		t.Fatalf("len = %d, want 150", len(got))
	}
	for i, it := range got {
		want := fmt.Sprintf("t%d", 100+i)
		if it.Track == nil || it.Track.ID != want {
			t.Fatalf("item[%d] = %+v, want track id %q", i, it.Track, want)
		}
	}
	if n := atomic.LoadInt32(&rt.pageHits); n != 2 { // offsets 100 and 200
		t.Errorf("track pages fetched %d times, want 2", n)
	}
}
