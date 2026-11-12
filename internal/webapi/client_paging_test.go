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
	// Parent album must be fetched exactly once across all concurrent pages.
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

// libraryRT fakes the offset-paged /v1/me/albums and the cursor-paged
// /v1/me/following endpoints for the whole-library *All loaders.
type libraryRT struct {
	albumTotal   int
	nullAlbums   map[int]bool // saved-album rows whose album is null
	trackTotal   int          // /v1/me/tracks collection size
	artistPages  int          // number of /following pages before the cursor empties
	followingHit int32        // count of /v1/me/following requests
}

func (rt *libraryRT) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	switch r.URL.Path {
	case "/v1/me/tracks":
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		return jsonResp(savedTracksPageJSON(off, lim, rt.trackTotal)), nil
	case "/v1/me/albums":
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		return jsonResp(savedAlbumsPageJSON(off, lim, rt.albumTotal, rt.nullAlbums)), nil
	case "/v1/me/following":
		// Cursor walk: page index encoded in `after` ("" -> page 0).
		n := atomic.AddInt32(&rt.followingHit, 1)
		page := int(n) - 1
		last := page >= rt.artistPages-1
		return jsonResp(followingPageJSON(page, last)), nil
	default:
		return jsonResp(`{}`), nil
	}
}

// savedTracksPageJSON wraps each track in the SavedTrack shape ({"track":…})
// that /v1/me/tracks returns.
func savedTracksPageJSON(off, lim, total int) string {
	end := min(off+lim, total)
	var b strings.Builder
	b.WriteByte('[')
	for i := off; i < end; i++ {
		if i > off {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"added_at":"","track":{"id":"t%d","uri":"spotify:track:t%d","name":"n%d","duration_ms":1000}}`, i, i, i)
	}
	b.WriteByte(']')
	return fmt.Sprintf(`{"total":%d,"items":%s}`, total, b.String())
}

func savedAlbumsPageJSON(off, lim, total int, null map[int]bool) string {
	end := min(off+lim, total)
	var b strings.Builder
	b.WriteByte('[')
	for i := off; i < end; i++ {
		if i > off {
			b.WriteByte(',')
		}
		if null[i] {
			b.WriteString(`{"added_at":"","album":null}`)
			continue
		}
		fmt.Fprintf(&b, `{"added_at":"","album":{"id":"alb%d","name":"A%d","uri":"spotify:album:alb%d"}}`, i, i, i)
	}
	b.WriteByte(']')
	return fmt.Sprintf(`{"total":%d,"items":%s}`, total, b.String())
}

// followingPageJSON returns one /v1/me/following page with two artists and a
// non-empty cursor until the last page.
func followingPageJSON(page int, last bool) string {
	after := ""
	if !last {
		after = fmt.Sprintf("cur%d", page+1)
	}
	a0, a1 := page*2, page*2+1
	return fmt.Sprintf(
		`{"artists":{"total":99,"items":[{"id":"ar%d","name":"n%d"},{"id":"ar%d","name":"n%d"}],"cursors":{"after":%q}}}`,
		a0, a0, a1, a1, after,
	)
}

func TestGetSavedTracksAll_Orders(t *testing.T) {
	rt := &libraryRT{trackTotal: 130}
	c := newStubClient(rt)
	got, err := c.GetSavedTracksAll(context.Background())
	if err != nil {
		t.Fatalf("GetSavedTracksAll: %v", err)
	}
	if len(got) != 130 {
		t.Fatalf("len = %d, want 130", len(got))
	}
	for i, it := range got {
		if want := fmt.Sprintf("t%d", i); it.Track.ID != want {
			t.Fatalf("track[%d].ID = %q, want %q (pages assembled out of order?)", i, it.Track.ID, want)
		}
	}
}

func TestGetSavedAlbumsAll_OrdersAndUnwraps(t *testing.T) {
	rt := &libraryRT{albumTotal: 130}
	c := newStubClient(rt)
	got, err := c.GetSavedAlbumsAll(context.Background())
	if err != nil {
		t.Fatalf("GetSavedAlbumsAll: %v", err)
	}
	if len(got) != 130 {
		t.Fatalf("len = %d, want 130", len(got))
	}
	for i, a := range got {
		if want := fmt.Sprintf("alb%d", i); a.ID != want {
			t.Fatalf("album[%d].ID = %q, want %q (out of order or bad unwrap)", i, a.ID, want)
		}
	}
}

// A saved album Spotify no longer has comes back as "album": null. It is
// dropped, not passed on as an empty album the library would show as a
// blank card that can't be opened (GetAlbum("") is "missing ids").
func TestGetSavedAlbumsAll_DropsNullAlbums(t *testing.T) {
	rt := &libraryRT{albumTotal: 130, nullAlbums: map[int]bool{3: true, 75: true}}
	c := newStubClient(rt)
	got, err := c.GetSavedAlbumsAll(context.Background())
	if err != nil {
		t.Fatalf("GetSavedAlbumsAll: %v", err)
	}
	if len(got) != 128 {
		t.Fatalf("len = %d, want 128", len(got))
	}
	for i, a := range got {
		if a.ID == "" {
			t.Fatalf("album[%d] has no id", i)
		}
	}
}

func TestGetFollowedArtistsAll_SequentialCursorWalk(t *testing.T) {
	rt := &libraryRT{artistPages: 3}
	c := newStubClient(rt)
	got, err := c.GetFollowedArtistsAll(context.Background())
	if err != nil {
		t.Fatalf("GetFollowedArtistsAll: %v", err)
	}
	if len(got) != 6 { // 3 pages * 2 artists
		t.Fatalf("len = %d, want 6", len(got))
	}
	for i, a := range got {
		if want := fmt.Sprintf("ar%d", i); a.ID != want {
			t.Fatalf("artist[%d].ID = %q, want %q", i, a.ID, want)
		}
	}
	if n := atomic.LoadInt32(&rt.followingHit); n != 3 {
		t.Errorf("following fetched %d times, want 3 (cursor walk)", n)
	}
}
