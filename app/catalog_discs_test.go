package app

import (
	"encoding/json"
	"errors"
	"testing"

	"aria.fm/internal/store"
	"aria.fm/pkg/types"
)

// An album is cached whole, tracks and all, and the disc each track is on
// was not always kept (aria.fm-0hrx.16). One cached before then is read
// again, or its discs would never show.

func seedAlbumTracks(t *testing.T, st *store.Store, id, name string, discs ...int) {
	t.Helper()
	al := types.Album{ID: id, Name: name, Tracks: &types.AlbumTracksPage{Total: len(discs)}}
	for i, d := range discs {
		al.Tracks.Items = append(al.Tracks.Items, types.Track{ID: "t", TrackNumber: i + 1, DiscNumber: d})
	}
	data, err := json.Marshal(al)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := st.PutEntity("albums", id, name, string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
}

func discsOf(al *types.Album) []int {
	var out []int
	if al != nil && al.Tracks != nil {
		for _, t := range al.Tracks.Items {
			out = append(out, t.DiscNumber)
		}
	}
	return out
}

func TestGetAlbumReadsAgainAnAlbumCachedWithoutItsDiscs(t *testing.T) {
	fresh := &types.Album{ID: "a1", Name: "Fresh", Tracks: &types.AlbumTracksPage{Total: 2,
		Items: []types.Track{{ID: "t", DiscNumber: 1}, {ID: "t", DiscNumber: 2}}}}
	f := newFakeAPI().returns("GetAlbum", fresh)
	a, st := catApp(t, f)
	seedAlbumTracks(t, st, "a1", "Cached", 0, 0)

	got, err := a.GetAlbum("a1")
	if err != nil || got.Name != "Fresh" || len(discsOf(got)) != 2 || discsOf(got)[1] != 2 {
		t.Fatalf("got (%+v, %v), want the album read again, with its discs", got, err)
	}
	// What was read replaces what was cached: the next read is a hit.
	if _, err := a.GetAlbum("a1"); err != nil || f.count("GetAlbum") != 1 {
		t.Fatalf("second read: err %v, %d calls; want the cache to answer", err, f.count("GetAlbum"))
	}
}

func TestGetAlbumKeepsTheOldCopyWhenItCannotReadAgain(t *testing.T) {
	f := newFakeAPI().fails("GetAlbum", errors.New("offline"))
	a, st := catApp(t, f)
	seedAlbumTracks(t, st, "a1", "Cached", 0, 0)

	got, err := a.GetAlbum("a1")
	if err != nil || got == nil || got.Name != "Cached" {
		t.Fatalf("got (%+v, %v), want the cached album to stand in", got, err)
	}
}

func TestGetAlbumServesACachedAlbumThatHasItsDiscs(t *testing.T) {
	for name, discs := range map[string][]int{
		"every track says its disc":    {1, 1, 2},
		"one track says its disc":      {0, 1},
		"an album cached with no list": nil,
	} {
		f := newFakeAPI()
		a, st := catApp(t, f)
		if discs == nil {
			seedAlbum(t, st, "a1", "Cached")
		} else {
			seedAlbumTracks(t, st, "a1", "Cached", discs...)
		}
		got, err := a.GetAlbum("a1")
		if err != nil || got == nil || got.Name != "Cached" || f.count("GetAlbum") != 0 {
			t.Errorf("%s: got (%+v, %v) after %d calls, want the cache alone", name, got, err, f.count("GetAlbum"))
		}
	}
}
