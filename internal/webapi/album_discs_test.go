package webapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// An album's tracks say which disc they are on, in the album itself and in
// the pages read after it, and both are kept (aria.fm-0hrx.16).
func TestAlbumTracksKeepTheirDisc(t *testing.T) {
	c := newStubClient(rtFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/tracks") {
			return jsonResp(`{"total":3,"items":[{"id":"t3","track_number":2,"disc_number":2}]}`), nil
		}
		return jsonResp(`{"id":"alb","name":"A","tracks":{"total":3,"items":[
			{"id":"t1","track_number":1,"disc_number":1},{"id":"t2","track_number":1,"disc_number":2}]}}`), nil
	}))
	al, err := c.GetAlbum(context.Background(), "alb")
	if err != nil || al.Tracks == nil || len(al.Tracks.Items) != 2 {
		t.Fatalf("GetAlbum: %+v, %v", al, err)
	}
	if got := al.Tracks.Items; got[0].DiscNumber != 1 || got[1].DiscNumber != 2 || got[1].TrackNumber != 1 {
		t.Errorf("the album's own tracks are on discs %d and %d, want 1 and 2", got[0].DiscNumber, got[1].DiscNumber)
	}
	page, err := c.GetAlbumTracks(context.Background(), "alb", al, 50, 2)
	if err != nil || len(page.Items) != 1 || page.Items[0].DiscNumber != 2 || page.Items[0].TrackNumber != 2 {
		t.Errorf("the next page: %+v, %v; want one track on disc 2", page, err)
	}
}
