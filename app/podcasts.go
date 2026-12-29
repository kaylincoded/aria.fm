package app

import (
	"slices"

	"aria.fm/pkg/types"
)

// Podcasts and their episodes (aria.fm-4ppe). Nothing here is
// kept in the metadata cache: a podcast's page is where its newest episode
// is looked for.

// GetShow returns a podcast.
func (a *App) GetShow(id string) (*types.Show, error) { return a.api.GetShow(a.ctx, id) }

// GetShowEpisodes returns one page of a podcast's episodes, newest first,
// each with how far the listener got.
func (a *App) GetShowEpisodes(id string, limit, offset int) (*types.EpisodesPage, error) {
	p, err := a.api.GetShowEpisodes(a.ctx, id, limit, offset)
	if err != nil {
		return nil, err
	}
	a.placeEpisodes(p.Items)
	return p, nil
}

// GetEpisode returns an episode, with its podcast and how far the listener
// got.
func (a *App) GetEpisode(id string) (*types.Episode, error) {
	e, err := a.api.GetEpisode(a.ctx, id)
	if err != nil {
		return nil, err
	}
	a.placeEpisode(e)
	return e, nil
}

// GetSavedShowsAll returns every podcast the listener follows. The service
// can list a saved audiobook among them, which the app can't play: those are
// left out, as far as the service says which they are.
func (a *App) GetSavedShowsAll() ([]types.Show, error) {
	shows, err := a.api.GetSavedShowsAll(a.ctx)
	if err != nil || len(shows) == 0 {
		return shows, err
	}
	// Where audiobooks aren't sold it refuses the question, and there are none.
	books, _ := a.api.GetSavedAudiobookIDs(a.ctx)
	return slices.DeleteFunc(shows, func(s types.Show) bool { return slices.Contains(books, s.ID) }), nil
}

// GetSavedEpisodesAll returns every episode the listener saved, each with
// how far they got.
func (a *App) GetSavedEpisodesAll() ([]types.Episode, error) {
	es, err := a.api.GetSavedEpisodesAll(a.ctx)
	if err != nil {
		return nil, err
	}
	a.placeEpisodes(es)
	return es, nil
}

// CheckPodcasts reports whether each podcast ("show") or episode is in the listener's library.
func (a *App) CheckPodcasts(kind string, ids []string) ([]bool, error) {
	return a.api.CheckPodcasts(a.ctx, kind, ids)
}

// SavePodcasts puts podcasts or episodes in the library, which for
// a podcast is following it.
func (a *App) SavePodcasts(kind string, ids []string) error {
	return a.api.SavePodcasts(a.ctx, kind, ids)
}

// RemovePodcasts takes them out of it.
func (a *App) RemovePodcasts(kind string, ids []string) error {
	return a.api.RemovePodcasts(a.ctx, kind, ids)
}

// trackOf is what uri names, a track or an episode, as the player carries
// it.
func (a *App) trackOf(uri string) (*types.Track, error) {
	t := types.Track{URI: uri}
	if !t.IsEpisode() {
		return a.api.GetTrack(a.ctx, trackID(uri))
	}
	e, err := a.api.GetEpisode(a.ctx, trackID(uri))
	if err != nil || e == nil {
		return nil, err
	}
	t = e.Track()
	return &t, nil
}

// GetTrack returns a track, which a pasted link names by its id alone.
func (a *App) GetTrack(id string) (*types.Track, error) { return a.api.GetTrack(a.ctx, id) }
