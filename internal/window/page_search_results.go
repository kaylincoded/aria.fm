package window

import (
	"strings"

	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// lib/searchResults.ts and the half of lib/legacy.ts a search needs. The
// provider answers in the SDK's types; every page here takes the legacy ones
// (pkg/types), as the 0.8.x app's rows did, so the conversion happens once,
// where the response lands.

// groupedResults is lib/searchResults.ts's GroupedResults: one list in,
// grouped by what each item is, the order within a kind the provider's.
type groupedResults struct {
	tracks    []types.Track
	albums    []types.Album
	artists   []types.Artist
	playlists []types.Playlist
	shows     []types.Show
	episodes  []types.Episode
}

// searchKinds are the kinds the Search page and the palette ask for.
var searchKinds = []string{"track", "album", "artist", "playlist", "show", "episode"}

// groupResults takes the response apart. listenerID is the signed-in
// listener's, which a converted playlist's owner needs so the playlist menu
// can tell theirs from everyone else's; the provider decides it.
func groupResults(r *sdk.SearchResponse, listenerID string) groupedResults {
	var out groupedResults
	for _, it := range r.GetItems() {
		switch v := it.GetItem().(type) {
		case *sdk.MediaItem_Track:
			out.tracks = append(out.tracks, legacyTrack(v.Track))
		case *sdk.MediaItem_Album:
			out.albums = append(out.albums, legacyAlbum(v.Album))
		case *sdk.MediaItem_Artist:
			out.artists = append(out.artists, legacyArtist(v.Artist))
		case *sdk.MediaItem_Playlist:
			out.playlists = append(out.playlists, legacyPlaylist(v.Playlist, listenerID))
		case *sdk.MediaItem_Show:
			out.shows = append(out.shows, legacyShow(v.Show))
		case *sdk.MediaItem_Episode:
			out.episodes = append(out.episodes, legacyEpisode(v.Episode))
		}
	}
	return out
}

// legacyURI is what URI-based calls (play, queue, radio, playlist add) take:
// a Spotify ref's id is its URI. legacyID is the bare id routes, the entity
// cache and the library set take, the last part of that URI.
func legacyURI(refs []*sdk.EntityRef) string {
	if len(refs) == 0 {
		return ""
	}
	return refs[0].GetId()
}

func legacyID(refs []*sdk.EntityRef) string {
	uri := legacyURI(refs)
	if i := strings.LastIndex(uri, ":"); i >= 0 {
		return uri[i+1:]
	}
	return uri
}

func legacyImages(art *sdk.Artwork) []types.Image {
	imgs := art.GetImages()
	if len(imgs) == 0 {
		return nil
	}
	out := make([]types.Image, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, types.Image{URL: i.GetUrl(), Width: int(i.GetWidth()), Height: int(i.GetHeight())})
	}
	return out
}

func legacyArtist(a *sdk.Artist) types.Artist {
	return types.Artist{
		ID:     legacyID(a.GetRefs()),
		Name:   a.GetName(),
		URI:    legacyURI(a.GetRefs()),
		Images: legacyImages(a.GetArtwork()),
		Genres: a.GetGenres(),
	}
}

// legacyCredits are a track's or an album's artists, which the SDK gives as
// credits: a name and a ref, no artwork of their own.
func legacyCredits(cs []*sdk.ArtistCredit) []types.Artist {
	if len(cs) == 0 {
		return nil
	}
	out := make([]types.Artist, 0, len(cs))
	for _, c := range cs {
		out = append(out, types.Artist{ID: legacyID(c.GetRefs()), Name: c.GetName(), URI: legacyURI(c.GetRefs())})
	}
	return out
}

func legacyAlbum(a *sdk.Album) types.Album {
	date, precision := legacyDate(a.GetReleaseDate())
	return types.Album{
		ID:                   legacyID(a.GetRefs()),
		Name:                 a.GetTitle(),
		URI:                  legacyURI(a.GetRefs()),
		Images:               legacyImages(a.GetArtwork()),
		Artists:              legacyCredits(a.GetArtists()),
		ReleaseDate:          date,
		ReleaseDatePrecision: precision,
		AlbumType:            albumTypeNames[a.GetAlbumType()],
		TotalTracks:          int(a.GetTotalTracks()),
		Label:                a.GetRecordLabel(),
	}
}

// legacyAlbumSummary is the album a track carries: a ref, a title and the
// artwork, with none of the detail fields.
func legacyAlbumSummary(a *sdk.AlbumSummary) types.Album {
	return types.Album{
		ID:     legacyID(a.GetRefs()),
		Name:   a.GetTitle(),
		URI:    legacyURI(a.GetRefs()),
		Images: legacyImages(a.GetArtwork()),
	}
}

func legacyPlaylist(p *sdk.Playlist, listenerID string) types.Playlist {
	pl := types.Playlist{
		ID:          legacyID(p.GetRefs()),
		Name:        p.GetTitle(),
		URI:         legacyURI(p.GetRefs()),
		Description: p.GetDescription(),
		Images:      legacyImages(p.GetArtwork()),
		Owner:       types.UserRef{DisplayName: p.GetOwner().GetDisplayName()},
		Public:      p.GetPublic(),
		Tracks:      &types.PlaylistTracksPage{Total: int(p.GetTotalItems())},
	}
	// ownedByListener is the provider's answer; the legacy menu compares the
	// owner's id with the listener's, so write it that way.
	if p.GetOwnedByListener() {
		pl.Owner.ID = listenerID
	}
	return pl
}

func legacyTrack(t *sdk.Track) types.Track {
	return types.Track{
		ID:          legacyID(t.GetRefs()),
		Name:        t.GetTitle(),
		URI:         legacyURI(t.GetRefs()),
		DurationMs:  int(t.GetDurationMs()),
		Explicit:    t.GetExplicit(),
		Artists:     legacyCredits(t.GetArtists()),
		Album:       legacyAlbumSummary(t.GetAlbum()),
		TrackNumber: int(t.GetTrackNumber()),
	}
}

func legacyShow(p *sdk.Show) types.Show {
	return types.Show{
		ID:          legacyID(p.GetRefs()),
		Name:        p.GetTitle(),
		URI:         legacyURI(p.GetRefs()),
		Publisher:   p.GetPublisher(),
		Description: p.GetDescription(),
		Explicit:    p.GetExplicit(),
		Images:      legacyImages(p.GetArtwork()),
	}
}

func legacyEpisode(e *sdk.Episode) types.Episode {
	out := types.Episode{
		ID:          legacyID(e.GetRefs()),
		Name:        e.GetTitle(),
		URI:         legacyURI(e.GetRefs()),
		Description: e.GetDescription(),
		DurationMs:  int(e.GetDurationMs()),
		Explicit:    e.GetExplicit(),
		Images:      legacyImages(e.GetArtwork()),
	}
	out.ReleaseDate, out.ReleaseDatePrecision = legacyDate(e.GetReleaseDate())
	if p := e.GetShow(); p != nil && legacyID(p.GetRefs()) != "" {
		out.Show = &types.Show{ID: legacyID(p.GetRefs()), Name: p.GetTitle(), URI: legacyURI(p.GetRefs())}
	}
	return out
}

// legacyDate writes an SDK date back as Spotify's string and precision, as
// lib/legacy.ts's dateString does: a year-only date stays year-only
// (aria.fm-px0i).
func legacyDate(d *sdk.Date) (date, precision string) {
	if d.GetYear() == 0 {
		return "", ""
	}
	y := itoa(int(d.GetYear()))
	switch {
	case d.GetDay() > 0:
		return y + "-" + pad2(int(d.GetMonth())) + "-" + pad2(int(d.GetDay())), "day"
	case d.GetMonth() > 0:
		return y + "-" + pad2(int(d.GetMonth())), "month"
	}
	return y, "year"
}

var albumTypeNames = map[sdk.AlbumType]string{
	sdk.AlbumType_ALBUM_TYPE_ALBUM:       "album",
	sdk.AlbumType_ALBUM_TYPE_SINGLE:      "single",
	sdk.AlbumType_ALBUM_TYPE_COMPILATION: "compilation",
}
