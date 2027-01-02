package window

import "aria.fm/pkg/types"

// Fixture methods more than one fixture file answers: each page's file
// keeps its own data, and these ask each in turn.

func (f *fixture) Play(req types.PlayRequest) error {
	f.lastPlay.Store(&req)
	if req.ContextURI != "" {
		f.record("play-context")
	} else {
		f.record("play-uris")
	}
	return nil
}

// GetAlbum answers from the Album page's albums, then the artist's
// discography.
func (f *fixture) GetAlbum(id string) (*types.Album, error) {
	if _, ok := fixtureAlbumMeta[id]; ok || id == "al-hint" {
		return f.albumTrackAlbum(id)
	}
	if a, err := f.artistTrackAlbum(id); err == nil {
		return a, nil
	}
	if a := fixtureStatsAlbums[id]; a != nil {
		return a, nil
	}
	return f.albumTrackAlbum(id)
}

// GetAlbums answers each of ids as GetAlbum does, and leaves out one it
// does not have, as the service does.
func (f *fixture) GetAlbums(ids []string) ([]types.Album, error) {
	var out []types.Album
	for _, id := range ids {
		if a, err := f.GetAlbum(id); err == nil && a != nil {
			out = append(out, *a)
		}
	}
	return out, nil
}

// ActiveAutoplay: nothing the fixture plays was picked by autoplay.
func (f *fixture) ActiveAutoplay() (on bool, name string) { return false, "" }

// GetArtist answers the artist page's artist and its related ones; an
// unknown id is the 404 the artist page's failure state needs.
func (f *fixture) GetArtist(id string) (*types.Artist, error) {
	a, err := f.artistTrackArtist(id)
	if err != nil && id == fixtureArtist.ID {
		return f.albumTrackArtist(id)
	}
	return a, err
}

func (f *fixture) SetVolume(percent int) error {
	f.lastVolume.Store(int64(percent))
	f.record("volume")
	return nil
}
