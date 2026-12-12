package webapi

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"aria.fm/pkg/types"
	"aria.fm/provider/spotify"
	"aria.fm/sdk/host"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

func searchFixture() *types.SearchResults {
	img := []types.Image{{URL: "https://i.scdn.co/image/a", Width: 640, Height: 640}}
	artist := types.Artist{ID: "ar1", Name: "Artist", URI: "svc:artist:ar1", Images: img, Genres: []string{"house"}}
	album := types.Album{ID: "al1", Name: "Album", URI: "svc:album:al1", Images: img, Artists: []types.Artist{artist},
		ReleaseDate: "1981", ReleaseDatePrecision: "year", AlbumType: "single", TotalTracks: 2, Label: "Label"}
	return &types.SearchResults{
		Tracks: &types.TracksPage{Items: []types.Track{{ID: "t1", Name: "Track", URI: "svc:track:t1",
			DurationMs: 1000, Explicit: true, TrackNumber: 3, Artists: []types.Artist{artist}, Album: album}}},
		Albums:  &types.AlbumsPage{Items: []types.Album{album}},
		Artists: &types.ArtistsPage{Items: []types.Artist{artist}},
		Playlists: &types.PlaylistsPage{Items: []types.Playlist{{ID: "p1", Name: "Mix", URI: "svc:playlist:p1", Images: img,
			Owner: types.UserRef{ID: "me-id", DisplayName: "me"}, Tracks: &types.PlaylistTracksPage{Total: 42}}}},
	}
}

func TestSDKSearchMapsEveryKindInOrder(t *testing.T) {
	r := SDKSearch(searchFixture(), "me-id")
	var kinds []string
	for _, it := range r.GetItems() {
		switch it.GetItem().(type) {
		case *sdk.MediaItem_Track:
			kinds = append(kinds, "track")
		case *sdk.MediaItem_Album:
			kinds = append(kinds, "album")
		case *sdk.MediaItem_Artist:
			kinds = append(kinds, "artist")
		case *sdk.MediaItem_Playlist:
			kinds = append(kinds, "playlist")
		}
	}
	if got := len(kinds); got != 4 || kinds[0] != "track" || kinds[1] != "album" || kinds[2] != "artist" || kinds[3] != "playlist" {
		t.Fatalf("kinds = %v", kinds)
	}

	tr := r.GetItems()[0].GetTrack()
	if got := tr.GetRefs()[0]; got.GetProvider() != ProviderID || got.GetId() != "svc:track:t1" || got.GetKind() != sdk.EntityKind_ENTITY_KIND_TRACK {
		t.Errorf("track ref = %v", got)
	}
	if tr.GetTitle() != "Track" || tr.GetDurationMs() != 1000 || !tr.GetExplicit() || tr.GetTrackNumber() != 3 {
		t.Errorf("track fields = %v", tr)
	}
	if tr.GetArtists()[0].GetRefs()[0].GetId() != "svc:artist:ar1" || tr.GetAlbum().GetRefs()[0].GetId() != "svc:album:al1" {
		t.Error("nested refs lost")
	}
	if !strings.HasSuffix(tr.GetShare().GetUrl(), "/track/t1") {
		t.Errorf("share = %q", tr.GetShare().GetUrl())
	}

	al := r.GetItems()[1].GetAlbum()
	if d := al.GetReleaseDate(); d.GetYear() != 1981 || d.GetMonth() != 0 || d.GetDay() != 0 {
		t.Errorf("a year-precision date grew a month or day: %v", d)
	}
	if al.GetAlbumType() != sdk.AlbumType_ALBUM_TYPE_SINGLE || al.GetRecordLabel() != "Label" || al.GetTotalTracks() != 2 {
		t.Errorf("album fields = %v", al)
	}
	if pl := r.GetItems()[3].GetPlaylist(); pl.GetTotalItems() != 42 || pl.GetOwner().GetDisplayName() != "me" || !pl.GetOwnedByListener() {
		t.Errorf("playlist fields = %v", pl)
	}
	if SDKSearch(searchFixture(), "someone-else").GetItems()[3].GetPlaylist().GetOwnedByListener() {
		t.Error("someone else's playlist reads as the listener's")
	}
	if SDKSearch(searchFixture(), "").GetItems()[3].GetPlaylist().GetOwnedByListener() {
		t.Error("an unknown listener owns playlists")
	}
}

func TestReleaseDatePrecision(t *testing.T) {
	cases := []struct {
		in, prec string
		y, m, d  uint32
	}{
		{"1981", "year", 1981, 0, 0},
		{"1981-04", "month", 1981, 4, 0},
		{"1981-04-12", "day", 1981, 4, 12},
		{"1981-04-12", "year", 1981, 0, 0},
		{"1981-04-12", "", 1981, 4, 12},
	}
	for _, c := range cases {
		d := releaseDate(c.in, c.prec)
		if d.GetYear() != c.y || d.GetMonth() != c.m || d.GetDay() != c.d {
			t.Errorf("releaseDate(%q, %q) = %v", c.in, c.prec, d)
		}
	}
	if releaseDate("", "day") != nil {
		t.Error("an absent date became a date")
	}
}

// What this produces survives the host's checks as the provider's own
// response would: refs stamped as the provider, artwork on declared domains,
// share links clean. Nothing is cleared.
func TestSDKSearchPassesTheHostChecks(t *testing.T) {
	r := SDKSearch(searchFixture(), "me-id")
	if err := host.AcceptResponse(spotify.ID, r); err != nil {
		t.Fatalf("AcceptResponse: %v", err)
	}
	if cleared := host.SanitizeResponse(spotify.Manifest(), r); len(cleared) != 0 {
		t.Errorf("sanitizing cleared %v", cleared)
	}
}

// The wire form of a search result: protojson, camelCase, enums by name.
func TestSDKSearchProtoJSON(t *testing.T) {
	r := SDKSearch(searchFixture(), "me-id")
	b, err := protojson.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	back := &sdk.SearchResponse{}
	if err := protojson.Unmarshal(b, back); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(r, back) {
		t.Error("protojson round trip changed the response")
	}
	for _, want := range []string{`"durationMs"`, `"ALBUM_TYPE_SINGLE"`, `"ENTITY_KIND_TRACK"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("wire form lacks %s", want)
		}
	}
}

// A search of one kind says how to read on: where the service puts the
// next page, and how long the list is. One of several kinds says nothing,
// having several lists (aria.fm-0hrx.6).
func TestSDKSearchSaysHowToReadOn(t *testing.T) {
	if page := SDKSearch(searchFixture(), "").GetPage(); page != nil {
		t.Errorf("a search of four kinds has one page of its own: %v", page)
	}
	if page := SDKSearch(nil, "").GetPage(); page != nil {
		t.Errorf("no answer has a page: %v", page)
	}
	item := types.Album{ID: "al1", Name: "Album", URI: "svc:album:al1"}
	for _, c := range []struct {
		name, next string
		total      int
		cursor     string
	}{
		// The service names the next page; its offset is the cursor even
		// when it is not this page's plus what was asked for.
		{"more", "https://example.test/v1/search?query=a&type=album&offset=10&limit=10", 431, "10"},
		{"more, further on", "https://example.test/v1/search?offset=40&limit=20&type=album", 431, "40"},
		{"the last page", "", 7, ""},
		{"a next that says nothing", "https://example.test/v1/search?type=album", 7, ""},
		{"a next that is no address", "%zz", 7, ""},
		{"a next back at the start", "https://example.test/v1/search?offset=0", 7, ""},
	} {
		r := SDKSearch(&types.SearchResults{Albums: &types.AlbumsPage{Items: []types.Album{item}, Next: c.next, Total: c.total}}, "")
		page := r.GetPage()
		if page == nil || page.GetNextCursor() != c.cursor || page.Total == nil || int(page.GetTotal()) != c.total {
			t.Errorf("%s: page %v, want cursor %q of %d", c.name, page, c.cursor, c.total)
		}
	}
	// Each kind's own list is read, whichever the one kind is.
	next := "https://example.test/v1/search?offset=20"
	for name, r := range map[string]*types.SearchResults{
		"tracks":    {Tracks: &types.TracksPage{Next: next, Total: 3}},
		"artists":   {Artists: &types.ArtistsPage{Next: next, Total: 3}},
		"playlists": {Playlists: &types.PlaylistsPage{Next: next, Total: 3}},
	} {
		if page := SDKSearch(r, "").GetPage(); page.GetNextCursor() != "20" || page.GetTotal() != 3 {
			t.Errorf("%s: page %v, want cursor 20 of 3", name, page)
		}
	}
	// A total the service got wrong below zero is none.
	r := SDKSearch(&types.SearchResults{Tracks: &types.TracksPage{Total: -4}}, "")
	if r.GetPage().GetTotal() != 0 {
		t.Errorf("a negative total reads as %d", r.GetPage().GetTotal())
	}
}
