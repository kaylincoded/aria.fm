package webapi

import (
	"net/url"
	"strconv"
	"strings"

	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Mapping from the Web API's decoded shapes to the Providers SDK's types
// (aria.fm-lf48.3.2). It moves into the Spotify provider with the Web API
// client (M4).
//
// A ref's id is the Spotify URI ("spotify:track:…"): opaque to the core and
// the UI, and what the URI-based Play takes until playback moves to refs
// (lf48.3.5).

// ProviderID is the provider id stamped on every ref this client issues.
const ProviderID = "spotify"

func ref(kind sdk.EntityKind, uri string) []*sdk.EntityRef {
	if uri == "" {
		return nil
	}
	return []*sdk.EntityRef{{Provider: ProviderID, Kind: kind, Id: uri, Scope: sdk.RefScope_REF_SCOPE_CATALOG}}
}

func artwork(images []types.Image) *sdk.Artwork {
	if len(images) == 0 {
		return nil
	}
	a := &sdk.Artwork{}
	for _, im := range images {
		a.Images = append(a.Images, &sdk.Image{Url: im.URL, Width: uint32(max(im.Width, 0)), Height: uint32(max(im.Height, 0))})
	}
	return a
}

// share is the public link for an entity: its open.spotify.com page.
func share(kind, id string) *sdk.ShareLink {
	if id == "" {
		return nil
	}
	return &sdk.ShareLink{Url: "https://open.spotify.com/" + kind + "/" + id}
}

// ShareURL is a track's public page, from its ref ("<scheme>:track:<id>"),
// or "" for a ref that is not one: what a scrobbling service matches the
// recording by (aria.fm-becq.2).
func ShareURL(ref string) string {
	parts := strings.Split(ref, ":")
	if len(parts) != 3 || parts[1] != "track" {
		return ""
	}
	if l := share(parts[1], parts[2]); l != nil {
		return l.Url
	}
	return ""
}

func artistCredits(as []types.Artist) []*sdk.ArtistCredit {
	out := make([]*sdk.ArtistCredit, 0, len(as))
	for _, a := range as {
		out = append(out, &sdk.ArtistCredit{Refs: ref(sdk.EntityKind_ENTITY_KIND_ARTIST, a.URI), Name: a.Name})
	}
	return out
}

// releaseDate keeps only the parts Spotify vouches for: "1981" with
// precision "year" is a year, not 1 January (aria.fm-px0i).
func releaseDate(s, precision string) *sdk.Date {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "-")
	d := &sdk.Date{}
	n := map[string]int{"year": 1, "month": 2, "day": 3}[precision]
	if n == 0 {
		n = len(parts)
	}
	for i := 0; i < n && i < len(parts); i++ {
		v, err := strconv.Atoi(parts[i])
		if err != nil || v < 0 {
			return d
		}
		switch i {
		case 0:
			d.Year = uint32(v)
		case 1:
			d.Month = uint32(v)
		case 2:
			d.Day = uint32(v)
		}
	}
	return d
}

func albumType(t string) sdk.AlbumType {
	switch t {
	case "album":
		return sdk.AlbumType_ALBUM_TYPE_ALBUM
	case "single":
		return sdk.AlbumType_ALBUM_TYPE_SINGLE
	case "compilation":
		return sdk.AlbumType_ALBUM_TYPE_COMPILATION
	}
	return sdk.AlbumType_ALBUM_TYPE_UNSPECIFIED
}

// SDKTrack maps a track.
func SDKTrack(t *types.Track) *sdk.Track {
	return &sdk.Track{
		Refs:    ref(sdk.EntityKind_ENTITY_KIND_TRACK, t.URI),
		Title:   t.Name,
		Artists: artistCredits(t.Artists),
		Album: &sdk.AlbumSummary{
			Refs:    ref(sdk.EntityKind_ENTITY_KIND_ALBUM, t.Album.URI),
			Title:   t.Album.Name,
			Artwork: artwork(t.Album.Images),
		},
		DurationMs:  uint32(max(t.DurationMs, 0)),
		Explicit:    t.Explicit,
		TrackNumber: uint32(max(t.TrackNumber, 0)),
		Artwork:     artwork(t.Album.Images),
		Share:       share("track", t.ID),
	}
}

// SDKAlbum maps an album.
func SDKAlbum(a *types.Album) *sdk.Album {
	return &sdk.Album{
		Refs:        ref(sdk.EntityKind_ENTITY_KIND_ALBUM, a.URI),
		Title:       a.Name,
		Artists:     artistCredits(a.Artists),
		AlbumType:   albumType(a.AlbumType),
		ReleaseDate: releaseDate(a.ReleaseDate, a.ReleaseDatePrecision),
		TotalTracks: uint32(max(a.TotalTracks, 0)),
		RecordLabel: a.Label,
		Artwork:     artwork(a.Images),
		Share:       share("album", a.ID),
	}
}

// SDKArtist maps an artist.
func SDKArtist(a *types.Artist) *sdk.Artist {
	return &sdk.Artist{
		Refs:    ref(sdk.EntityKind_ENTITY_KIND_ARTIST, a.URI),
		Name:    a.Name,
		Genres:  a.Genres,
		Artwork: artwork(a.Images),
		Share:   share("artist", a.ID),
	}
}

// SDKPlaylist maps a playlist. listenerID is the signed-in user's id, which
// decides owned_by_listener; empty when it isn't known.
func SDKPlaylist(p *types.Playlist, listenerID string) *sdk.Playlist {
	out := &sdk.Playlist{
		Refs:            ref(sdk.EntityKind_ENTITY_KIND_PLAYLIST, p.URI),
		Title:           p.Name,
		Description:     p.Description,
		Owner:           &sdk.Owner{DisplayName: p.Owner.DisplayName},
		Public:          p.Public,
		OwnedByListener: listenerID != "" && p.Owner.ID == listenerID,
		Artwork:         artwork(p.Images),
		Share:           share("playlist", p.ID),
	}
	if p.Tracks != nil {
		out.TotalItems = uint32(max(p.Tracks.Total, 0))
	}
	return out
}

// SDKSearch maps search results: tracks, then albums, artists and
// playlists, each in the service's order. listenerID is as for SDKPlaylist.
//
// A search of one kind is one list, and the answer says how to read on in
// it (searchPage). A search of several kinds is several lists, which one
// PageInfo cannot speak for: it carries none (aria.fm-0hrx.6).
func SDKSearch(r *types.SearchResults, listenerID string) *sdk.SearchResponse {
	out := &sdk.SearchResponse{}
	if r == nil {
		return out
	}
	if r.Tracks != nil {
		for i := range r.Tracks.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Track{Track: SDKTrack(&r.Tracks.Items[i])}})
		}
	}
	if r.Albums != nil {
		for i := range r.Albums.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Album{Album: SDKAlbum(&r.Albums.Items[i])}})
		}
	}
	if r.Artists != nil {
		for i := range r.Artists.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Artist{Artist: SDKArtist(&r.Artists.Items[i])}})
		}
	}
	if r.Playlists != nil {
		for i := range r.Playlists.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Playlist{Playlist: SDKPlaylist(&r.Playlists.Items[i], listenerID)}})
		}
	}
	if r.Shows != nil {
		for i := range r.Shows.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Show{Show: SDKShow(&r.Shows.Items[i])}})
		}
	}
	if r.Episodes != nil {
		for i := range r.Episodes.Items {
			out.Items = append(out.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Episode{Episode: SDKEpisode(&r.Episodes.Items[i])}})
		}
	}
	out.Page = searchPage(r)
	return out
}

// SDKShow maps a podcast.
func SDKShow(s *types.Show) *sdk.Show {
	return &sdk.Show{
		Refs:        ref(sdk.EntityKind_ENTITY_KIND_SHOW, s.URI),
		Title:       s.Name,
		Publisher:   s.Publisher,
		Description: s.Description,
		Explicit:    s.Explicit,
		Artwork:     artwork(s.Images),
		Share:       share("show", s.ID),
	}
}

// SDKEpisode maps an episode. A search's has no podcast named.
func SDKEpisode(e *types.Episode) *sdk.Episode {
	out := &sdk.Episode{
		Refs:        ref(sdk.EntityKind_ENTITY_KIND_EPISODE, e.URI),
		Title:       e.Name,
		Description: e.Description,
		DurationMs:  uint32(max(e.DurationMs, 0)),
		Explicit:    e.Explicit,
		ReleaseDate: releaseDate(e.ReleaseDate, e.ReleaseDatePrecision),
		Artwork:     artwork(e.Images),
		Share:       share("episode", e.ID),
	}
	if s := e.Show; s != nil {
		out.Show = &sdk.ShowSummary{Refs: ref(sdk.EntityKind_ENTITY_KIND_SHOW, s.URI), Title: s.Name}
	}
	return out
}

// searchPage is where a search of one kind goes on, and how long its list
// is: the cursor is the offset of the next page as the service names it,
// not this page's offset plus what was asked for, since the service may
// serve fewer to a page than it was asked for and drops the entries it has
// nothing for. Empty is the last page. nil for a search of several kinds.
func searchPage(r *types.SearchResults) *sdk.PageInfo {
	var (
		lists int
		next  string
		total int
	)
	if r.Tracks != nil {
		lists, next, total = lists+1, r.Tracks.Next, r.Tracks.Total
	}
	if r.Albums != nil {
		lists, next, total = lists+1, r.Albums.Next, r.Albums.Total
	}
	if r.Artists != nil {
		lists, next, total = lists+1, r.Artists.Next, r.Artists.Total
	}
	if r.Playlists != nil {
		lists, next, total = lists+1, r.Playlists.Next, r.Playlists.Total
	}
	if r.Shows != nil {
		lists, next, total = lists+1, r.Shows.Next, r.Shows.Total
	}
	if r.Episodes != nil {
		lists, next, total = lists+1, r.Episodes.Next, r.Episodes.Total
	}
	if lists != 1 {
		return nil
	}
	n := uint32(max(total, 0))
	page := &sdk.PageInfo{Total: &n}
	if u, err := url.Parse(next); err == nil && next != "" {
		if offset, err := strconv.Atoi(u.Query().Get("offset")); err == nil && offset > 0 {
			page.NextCursor = strconv.Itoa(offset)
		}
	}
	return page
}
