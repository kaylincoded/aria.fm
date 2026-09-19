package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"aria.fm/internal/store"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The catalog batch fetchers hold a partition: of the ids asked for, the ones
// already in the local metadata cache must not be fetched, the rest must be
// fetched in one call, and the answer must come back in the CALLER's order
// with both halves in it.
//
// Every part of that is silently degradable. Fetching the hits too still
// returns the right tracks — it just burns rate limit that the frontend's
// eager prefetch is sized against. Returning the union in fetch order instead
// of request order still returns the right artists — the rows just render
// against the wrong tracks. Neither shows up as an error.

func catApp(t *testing.T, f *fakeAPI) (*App, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return &App{ctx: context.Background(), api: f, metaStore: st}, st
}

func seedArtist(t *testing.T, st *store.Store, id, name string) {
	t.Helper()
	data, err := json.Marshal(types.Artist{ID: id, Name: name})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := st.PutEntity("artists", id, name, string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
}

func seedAlbum(t *testing.T, st *store.Store, id, name string) {
	t.Helper()
	data, err := json.Marshal(types.Album{ID: id, Name: name})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := st.PutEntity("albums", id, name, string(data)); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
}

func artistNames(as []types.Artist) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.Name)
	}
	return out
}

func albumNames(as []types.Album) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.Name)
	}
	return out
}

func TestGetArtistsFetchesOnlyTheCacheMisses(t *testing.T) {
	f := newFakeAPI().returns("GetArtists", []types.Artist{{ID: "b", Name: "Bee"}})
	a, st := catApp(t, f)
	seedArtist(t, st, "a", "Ay")

	got, err := a.GetArtists([]string{"a", "b"})
	if err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	// "a" was cached, so the outgoing call carries "b" alone. Sending both
	// works and is wrong: this call exists to stay under the rate limit.
	wantCall(t, f, "GetArtists([b])")
	eqNames(t, artistNames(got), []string{"Ay", "Bee"})
}

func TestGetArtistsReturnsTheCallersOrderNotTheFetchOrder(t *testing.T) {
	// The miss is asked for first and the hit is second, so anything that
	// appends fetched-then-cached comes back reversed.
	f := newFakeAPI().returns("GetArtists", []types.Artist{{ID: "m", Name: "Miss"}})
	a, st := catApp(t, f)
	seedArtist(t, st, "h", "Hit")

	got, err := a.GetArtists([]string{"m", "h"})
	if err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	eqNames(t, artistNames(got), []string{"Miss", "Hit"})
}

func TestGetArtistsSkipsTheCallWhenEverythingIsCached(t *testing.T) {
	f := newFakeAPI()
	a, st := catApp(t, f)
	seedArtist(t, st, "a", "Ay")
	seedArtist(t, st, "b", "Bee")

	got, err := a.GetArtists([]string{"a", "b"})
	if err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	if n := f.count("GetArtists"); n != 0 {
		t.Fatalf("an all-hit batch still called Spotify %d time(s)", n)
	}
	eqNames(t, artistNames(got), []string{"Ay", "Bee"})
}

func TestGetArtistsWritesFetchedEntitiesBackToTheCache(t *testing.T) {
	f := newFakeAPI().returns("GetArtists", []types.Artist{{ID: "b", Name: "Bee"}})
	a, _ := catApp(t, f)

	if _, err := a.GetArtists([]string{"b"}); err != nil {
		t.Fatalf("first GetArtists: %v", err)
	}
	if _, err := a.GetArtists([]string{"b"}); err != nil {
		t.Fatalf("second GetArtists: %v", err)
	}
	if n := f.count("GetArtists"); n != 1 {
		t.Fatalf("GetArtists called %d times; the first result was not cached", n)
	}
}

func TestGetArtistsSurfacesTheFetchError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetArtists", boom)
	a, st := catApp(t, f)
	seedArtist(t, st, "a", "Ay")

	// A partial answer would be worse than an error: the caller cannot tell
	// a missing artist from an artist that does not exist.
	if _, err := a.GetArtists([]string{"a", "b"}); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestGetArtistsWithNoStoreGoesStraightToSpotify(t *testing.T) {
	f := newFakeAPI().returns("GetArtists", []types.Artist{{ID: "a", Name: "Ay"}})
	a := &App{ctx: context.Background(), api: f}
	got, err := a.GetArtists([]string{"a"})
	if err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	wantCall(t, f, "GetArtists([a])")
	eqNames(t, artistNames(got), []string{"Ay"})
}

func TestGetAlbumsFetchesOnlyTheCacheMisses(t *testing.T) {
	f := newFakeAPI().returns("GetAlbums", []types.Album{{ID: "b", Name: "Bee"}})
	a, st := catApp(t, f)
	seedAlbum(t, st, "a", "Ay")

	got, err := a.GetAlbums([]string{"a", "b"})
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	wantCall(t, f, "GetAlbums([b])")
	eqNames(t, albumNames(got), []string{"Ay", "Bee"})
}

func TestGetAlbumsReadsTheAlbumsKindNotTheArtistsOne(t *testing.T) {
	// The two batch fetchers are line-for-line identical apart from the
	// cache kind and the element type, which is the one thing a copy-paste
	// would get wrong — and it would look like a cold cache, not a bug.
	f := newFakeAPI().returns("GetAlbums", []types.Album{{ID: "x", Name: "Fetched"}})
	a, st := catApp(t, f)
	seedArtist(t, st, "x", "Artist X")

	got, err := a.GetAlbums([]string{"x"})
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	wantCall(t, f, "GetAlbums([x])")
	eqNames(t, albumNames(got), []string{"Fetched"})
}

func TestGetAlbumsSurfacesTheFetchError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetAlbums", boom)
	a, _ := catApp(t, f)
	if _, err := a.GetAlbums([]string{"a"}); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestGetAlbumsWithNoStoreGoesStraightToSpotify(t *testing.T) {
	f := newFakeAPI().returns("GetAlbums", []types.Album{{ID: "a", Name: "Ay"}})
	a := &App{ctx: context.Background(), api: f}
	if _, err := a.GetAlbums([]string{"a"}); err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	wantCall(t, f, "GetAlbums([a])")
}

// --- the single-entity reads ----------------------------------------------

func TestGetAlbumServesTheCacheWithoutCallingSpotify(t *testing.T) {
	f := newFakeAPI()
	a, st := catApp(t, f)
	seedAlbum(t, st, "a1", "Cached")

	got, err := a.GetAlbum("a1")
	if err != nil || got == nil || got.Name != "Cached" {
		t.Fatalf("got (%v, %v), want the cached album", got, err)
	}
	if n := f.count("GetAlbum"); n != 0 {
		t.Fatalf("a cache hit still called Spotify %d time(s)", n)
	}
}

func TestGetAlbumCachesWhatItFetched(t *testing.T) {
	f := newFakeAPI().returns("GetAlbum", &types.Album{ID: "a1", Name: "Fresh"})
	a, _ := catApp(t, f)

	if _, err := a.GetAlbum("a1"); err != nil {
		t.Fatalf("first GetAlbum: %v", err)
	}
	got, err := a.GetAlbum("a1")
	if err != nil || got.Name != "Fresh" {
		t.Fatalf("second GetAlbum: got (%v, %v)", got, err)
	}
	if n := f.count("GetAlbum"); n != 1 {
		t.Fatalf("GetAlbum called %d times; the fetch was not cached", n)
	}
}

func TestGetAlbumRefetchesPastCorruptCachedJSON(t *testing.T) {
	// A half-written or schema-drifted row must not become a permanently
	// broken album page. The unmarshal failure falls through to the API.
	f := newFakeAPI().returns("GetAlbum", &types.Album{ID: "a1", Name: "Fresh"})
	a, st := catApp(t, f)
	if err := st.PutEntity("albums", "a1", "junk", "{not json"); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	got, err := a.GetAlbum("a1")
	if err != nil || got.Name != "Fresh" {
		t.Fatalf("got (%v, %v), want the refetched album", got, err)
	}
}

func TestGetAlbumSurfacesTheFetchError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetAlbum", boom)
	a, _ := catApp(t, f)
	if _, err := a.GetAlbum("a1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestGetArtistServesTheCacheWithoutCallingSpotify(t *testing.T) {
	f := newFakeAPI()
	a, st := catApp(t, f)
	seedArtist(t, st, "r1", "Cached")

	got, err := a.GetArtist("r1")
	if err != nil || got == nil || got.Name != "Cached" {
		t.Fatalf("got (%v, %v), want the cached artist", got, err)
	}
	if n := f.count("GetArtist"); n != 0 {
		t.Fatalf("a cache hit still called Spotify %d time(s)", n)
	}
}

func TestGetArtistCachesWhatItFetched(t *testing.T) {
	f := newFakeAPI().returns("GetArtist", &types.Artist{ID: "r1", Name: "Fresh"})
	a, _ := catApp(t, f)

	if _, err := a.GetArtist("r1"); err != nil {
		t.Fatalf("first GetArtist: %v", err)
	}
	if _, err := a.GetArtist("r1"); err != nil {
		t.Fatalf("second GetArtist: %v", err)
	}
	if n := f.count("GetArtist"); n != 1 {
		t.Fatalf("GetArtist called %d times; the fetch was not cached", n)
	}
}

func TestGetArtistSurfacesTheFetchError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().fails("GetArtist", boom)
	a, _ := catApp(t, f)
	if _, err := a.GetArtist("r1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestCacheEntityIsSafeWithoutAStoreOrAnID(t *testing.T) {
	(&App{ctx: context.Background()}).cacheEntity("albums", "a1", "n", types.Album{})

	_, st := catApp(t, newFakeAPI())
	a := &App{ctx: context.Background(), metaStore: st}
	a.cacheEntity("albums", "", "n", types.Album{})
	if _, ok, _ := st.GetEntity("albums", ""); ok {
		t.Fatal("an empty id was written to the cache")
	}
}

func TestCacheEntitySurvivesAnUnmarshalableValue(t *testing.T) {
	// Best-effort is the contract: the live result is still returned to the
	// caller, so a marshal failure must not panic or propagate.
	_, st := catApp(t, newFakeAPI())
	a := &App{ctx: context.Background(), metaStore: st}
	a.cacheEntity("albums", "a1", "n", make(chan int))
	if _, ok, _ := st.GetEntity("albums", "a1"); ok {
		t.Fatal("an unmarshalable value was written to the cache")
	}
}

// --- the market-scoped reads ----------------------------------------------

func TestGetArtistTopTracksIsScopedToTheUsersMarket(t *testing.T) {
	// Without the market Spotify answers with an empty list, which reads as
	// "this artist has no top tracks" rather than as a bug.
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "k", Country: "NZ"})
	a := &App{ctx: context.Background(), api: f}
	if _, err := a.GetArtistTopTracks("r1"); err != nil {
		t.Fatalf("GetArtistTopTracks: %v", err)
	}
	got := f.log()
	want := "GetArtistTopTracks(r1, NZ)"
	if len(got) != 2 || got[1] != want {
		t.Fatalf("wrong call\n got: %v\nwant: [GetCurrentUser() %s]", got, want)
	}
}

func TestGetArtistTopTracksFailsWhenTheMarketIsUnknown(t *testing.T) {
	boom := errors.New("offline")
	f := newFakeAPI().fails("GetCurrentUser", boom)
	a := &App{ctx: context.Background(), api: f}
	if _, err := a.GetArtistTopTracks("r1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if n := f.count("GetArtistTopTracks"); n != 0 {
		t.Fatalf("called top-tracks with no market (%d times)", n)
	}
}

func TestGetArtistAlbumsFallsBackToNoMarket(t *testing.T) {
	// Deliberately asymmetric with top-tracks: an unresolvable market still
	// returns a valid (noisier) page rather than an error.
	boom := errors.New("offline")
	f := newFakeAPI().fails("GetCurrentUser", boom)
	a := &App{ctx: context.Background(), api: f}
	if _, err := a.GetArtistAlbums("r1", "album,single", 50, 0); err != nil {
		t.Fatalf("GetArtistAlbums: %v", err)
	}
	got := f.log()
	want := "GetArtistAlbums(r1, album,single, 50, 0, )"
	if len(got) != 2 || got[1] != want {
		t.Fatalf("wrong call\n got: %v\nwant: [GetCurrentUser() %s]", got, want)
	}
}

func TestSearchAndAlbumTracksDelegateVerbatim(t *testing.T) {
	f := newFakeAPI()
	a := &App{ctx: context.Background(), api: f}
	a.Search("beatles", []string{"track", "album"}, 20, 40)
	wantCall(t, f, "Search(beatles, [track album], 20, 40)")

	f = newFakeAPI()
	a = &App{ctx: context.Background(), api: f}
	a.GetAlbumTracksAll("a1", 50)
	wantCall(t, f, "GetAlbumTracksAll(a1, 50)")
}
