package app

import (
	"context"
	"errors"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// library.go is forty methods that each pick one Web API call and hand it
// their arguments. The bug that shape produces is not a logic error, it is a
// copy-paste: RemoveSavedAlbums that calls RemoveSavedTracks, FollowPlaylist
// that passes public=true, CheckSavedAlbums that forwards the wrong slice.
// None of that fails to compile and none of it is visible in a diff review of
// forty near-identical bodies.
//
// So the assertion is the outgoing call, not the returned value. Each row
// below states the exact call the method must make, and the fake records what
// it actually made (aria.fm-q2w8).

func libApp(f *fakeAPI) *App {
	return &App{ctx: context.Background(), api: f}
}

// wantCall fails unless exactly one call was recorded and it reads as want.
func wantCall(t *testing.T, f *fakeAPI, want string) {
	t.Helper()
	got := f.log()
	if len(got) != 1 {
		t.Fatalf("expected exactly one Web API call, got %d: %v", len(got), got)
	}
	if got[0] != want {
		t.Fatalf("wrong call\n got: %s\nwant: %s", got[0], want)
	}
}

func TestLibraryDelegationsCallWhatTheySay(t *testing.T) {
	ids := []string{"a", "b"}
	cases := []struct {
		name string
		run  func(a *App)
		want string
	}{
		{"GetSavedTracks", func(a *App) { a.GetSavedTracks(20, 40) }, "GetSavedTracks(20, 40)"},
		{"GetSavedTracksAll", func(a *App) { a.GetSavedTracksAll() }, "GetSavedTracksAll()"},
		{"GetMyPlaylistsAll", func(a *App) { a.GetMyPlaylistsAll() }, "GetMyPlaylistsAll()"},
		{"GetSavedAlbumsAll", func(a *App) { a.GetSavedAlbumsAll() }, "GetSavedAlbumsAll()"},
		{"GetFollowedArtistsAll", func(a *App) { a.GetFollowedArtistsAll() }, "GetFollowedArtistsAll()"},
		{"AddTracksToPlaylist", func(a *App) { a.AddTracksToPlaylist("p1", ids) }, "AddTracksToPlaylist(p1, [a b])"},
		{"ChangePlaylistDetails", func(a *App) { a.ChangePlaylistDetails("p1", "n", "d", true) }, "ChangePlaylistDetails(p1, n, d, true)"},
		{"GetPlaylist", func(a *App) { a.GetPlaylist("p1") }, "GetPlaylist(p1)"},
		{"GetPlaylistTracksAll", func(a *App) { a.GetPlaylistTracksAll("p1", 50, 300) }, "GetPlaylistTracksAll(p1, 50, 300)"},

		// The saved-state block. Each pair below differs from its neighbour
		// only in the noun, which is exactly why they are enumerated.
		{"CheckSavedTracks", func(a *App) { a.CheckSavedTracks(ids) }, "CheckSavedTracks([a b])"},
		{"SaveTracks", func(a *App) { a.SaveTracks(ids) }, "SaveTracks([a b])"},
		{"RemoveSavedTracks", func(a *App) { a.RemoveSavedTracks(ids) }, "RemoveSavedTracks([a b])"},
		{"CheckSavedAlbums", func(a *App) { a.CheckSavedAlbums(ids) }, "CheckSavedAlbums([a b])"},
		{"SaveAlbums", func(a *App) { a.SaveAlbums(ids) }, "SaveAlbums([a b])"},
		{"RemoveSavedAlbums", func(a *App) { a.RemoveSavedAlbums(ids) }, "RemoveSavedAlbums([a b])"},
		{"CheckFollowingArtists", func(a *App) { a.CheckFollowingArtists(ids) }, "CheckFollowingArtists([a b])"},
		{"FollowArtists", func(a *App) { a.FollowArtists(ids) }, "FollowArtists([a b])"},
		{"UnfollowArtists", func(a *App) { a.UnfollowArtists(ids) }, "UnfollowArtists([a b])"},

		// public=false is the documented behaviour ("matches the desktop
		// client's default Add to library"), and it is a bare literal at the
		// call site with nothing else asserting it.
		{"FollowPlaylist", func(a *App) { a.FollowPlaylist("p1") }, "FollowPlaylist(p1, false)"},
		{"UnfollowPlaylist", func(a *App) { a.UnfollowPlaylist("p1") }, "UnfollowPlaylist(p1)"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeAPI()
			c.run(libApp(f))
			wantCall(t, f, c.want)
		})
	}
}

func TestLibraryDelegationsReturnTheClientsError(t *testing.T) {
	// The other half of a delegation's contract: it must not swallow or
	// rewrite the error. Sampled across the three return shapes.
	boom := errors.New("boom")

	f := newFakeAPI().fails("SaveTracks", boom)
	if err := libApp(f).SaveTracks([]string{"a"}); !errors.Is(err, boom) {
		t.Fatalf("SaveTracks: got %v, want %v", err, boom)
	}

	f = newFakeAPI().fails("CheckSavedTracks", boom)
	if _, err := libApp(f).CheckSavedTracks([]string{"a"}); !errors.Is(err, boom) {
		t.Fatalf("CheckSavedTracks: got %v, want %v", err, boom)
	}

	f = newFakeAPI().fails("GetPlaylist", boom)
	if _, err := libApp(f).GetPlaylist("p1"); !errors.Is(err, boom) {
		t.Fatalf("GetPlaylist: got %v, want %v", err, boom)
	}
}

func TestGetSavedTracksPassesThroughThePage(t *testing.T) {
	page := &types.SavedTracksPage{Total: 7}
	f := newFakeAPI().returns("GetSavedTracks", page)
	got, err := libApp(f).GetSavedTracks(10, 0)
	if err != nil || got != page {
		t.Fatalf("got (%v, %v), want the client's page", got, err)
	}
}

// --- the cached /v1/me identity -------------------------------------------

func TestUserIDFetchesOnceAndMemoises(t *testing.T) {
	// getSpotifyUserID gates GetArtistTopTracks and every playlist write. A
	// regression here is not a wrong answer, it is a /v1/me round trip on
	// every call — invisible in behaviour and expensive in rate limit.
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin", Country: "US"})
	a := libApp(f)

	for i := 0; i < 3; i++ {
		id, err := a.getSpotifyUserID()
		if err != nil || id != "kaylin" {
			t.Fatalf("call %d: got (%q, %v), want kaylin", i, id, err)
		}
	}
	if n := f.count("GetCurrentUser"); n != 1 {
		t.Fatalf("GetCurrentUser called %d times, want 1 (the id is memoised)", n)
	}
}

func TestUserCountryRidesTheSameFetch(t *testing.T) {
	// One /v1/me answers both, which is the whole point of cacheUserProfile.
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin", Country: "GB"})
	a := libApp(f)

	if _, err := a.getSpotifyUserID(); err != nil {
		t.Fatalf("getSpotifyUserID: %v", err)
	}
	c, err := a.getSpotifyUserCountry()
	if err != nil || c != "GB" {
		t.Fatalf("got (%q, %v), want GB", c, err)
	}
	if n := f.count("GetCurrentUser"); n != 1 {
		t.Fatalf("GetCurrentUser called %d times, want 1", n)
	}
}

func TestUserIDFetchFailureIsNotCached(t *testing.T) {
	// A failed sign-in-time fetch must not poison the memo: the next call
	// has to try again, or the artist page stays broken for the process
	// lifetime.
	boom := errors.New("offline")
	f := newFakeAPI().fails("GetCurrentUser", boom)
	a := libApp(f)

	if _, err := a.getSpotifyUserID(); !errors.Is(err, boom) {
		t.Fatalf("first call: got %v, want %v", err, boom)
	}
	f.err["GetCurrentUser"] = nil
	f.returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"})
	id, err := a.getSpotifyUserID()
	if err != nil || id != "kaylin" {
		t.Fatalf("second call: got (%q, %v), want kaylin", id, err)
	}
}

func TestCacheUserProfileIgnoresAnEmptyIdentity(t *testing.T) {
	// A /v1/me that came back without an id would otherwise memoise "" and
	// then never refetch, because the memo check is `id != ""`.
	a := libApp(newFakeAPI())
	a.cacheUserProfile(nil)
	a.cacheUserProfile(&webapi.CurrentUser{ID: "", Country: "US"})
	if a.spotifyUserID != "" || a.spotifyUserCountry != "" {
		t.Fatalf("empty profile was cached: id=%q country=%q", a.spotifyUserID, a.spotifyUserCountry)
	}
}

func TestGetAccountProfileCachesWhatItFetched(t *testing.T) {
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin", Country: "SE"})
	a := libApp(f)

	if _, err := a.GetAccountProfile(); err != nil {
		t.Fatalf("GetAccountProfile: %v", err)
	}
	// The Preferences tab's fetch is meant to prime the memo so the first
	// artist page of the session doesn't pay for its own /v1/me.
	if _, err := a.getSpotifyUserCountry(); err != nil {
		t.Fatalf("getSpotifyUserCountry: %v", err)
	}
	if n := f.count("GetCurrentUser"); n != 1 {
		t.Fatalf("GetCurrentUser called %d times, want 1", n)
	}
}

func TestGetAccountProfileDoesNotCacheAFailure(t *testing.T) {
	boom := errors.New("offline")
	f := newFakeAPI().fails("GetCurrentUser", boom)
	a := libApp(f)
	if _, err := a.GetAccountProfile(); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if a.spotifyUserID != "" {
		t.Fatalf("a failed fetch cached an id: %q", a.spotifyUserID)
	}
}

func TestGetCurrentUserIDIsTheMemoisedID(t *testing.T) {
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"})
	id, err := libApp(f).GetCurrentUserID()
	if err != nil || id != "kaylin" {
		t.Fatalf("got (%q, %v), want kaylin", id, err)
	}
}

// --- the two that resolve the user id before calling ----------------------

func TestCreatePlaylistIsOwnedByTheUserAndPrivate(t *testing.T) {
	// Both of the literals here are load-bearing and neither is checked
	// anywhere else: the playlist must be created under the signed-in user's
	// id, and public=false.
	f := newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"})
	if _, err := libApp(f).CreatePlaylist("Mix", "notes"); err != nil {
		t.Fatalf("CreatePlaylist: %v", err)
	}
	got := f.log()
	want := "CreatePlaylist(kaylin, Mix, notes, false)"
	if len(got) != 2 || got[1] != want {
		t.Fatalf("wrong call\n got: %v\nwant: [GetCurrentUser() %s]", got, want)
	}
}

func TestCreatePlaylistStopsWhenTheUserIsUnknown(t *testing.T) {
	boom := errors.New("offline")
	f := newFakeAPI().fails("GetCurrentUser", boom)
	if _, err := libApp(f).CreatePlaylist("Mix", ""); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if n := f.count("CreatePlaylist"); n != 0 {
		t.Fatalf("created a playlist with no owner (%d calls)", n)
	}
}

func TestCheckSavedPlaylistAsksAboutTheSignedInUser(t *testing.T) {
	f := newFakeAPI().
		returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"}).
		returns("CheckUsersFollowPlaylist", []bool{true})
	saved, err := libApp(f).CheckSavedPlaylist("p1")
	if err != nil || !saved {
		t.Fatalf("got (%v, %v), want true", saved, err)
	}
	got := f.log()
	want := "CheckUsersFollowPlaylist(p1, [kaylin])"
	if len(got) != 2 || got[1] != want {
		t.Fatalf("wrong call\n got: %v\nwant: [GetCurrentUser() %s]", got, want)
	}
}

func TestCheckSavedPlaylistReadsFalseFromAnEmptyAnswer(t *testing.T) {
	// Spotify answers with a parallel array; an empty one is not "saved".
	// Indexing it without this check panics on the bridge goroutine.
	f := newFakeAPI().
		returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"}).
		returns("CheckUsersFollowPlaylist", []bool{})
	saved, err := libApp(f).CheckSavedPlaylist("p1")
	if err != nil || saved {
		t.Fatalf("got (%v, %v), want (false, nil)", saved, err)
	}
}

func TestCheckSavedPlaylistSurfacesTheCheckError(t *testing.T) {
	boom := errors.New("boom")
	f := newFakeAPI().
		returns("GetCurrentUser", &webapi.CurrentUser{ID: "kaylin"}).
		fails("CheckUsersFollowPlaylist", boom)
	if _, err := libApp(f).CheckSavedPlaylist("p1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}
