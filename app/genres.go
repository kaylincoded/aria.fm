package app

import (
	"strings"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/tick"
	"aria.fm/pkg/types"
)

// The genres of the artists in the play log (aria.fm-wl67.23). A play has
// no genre of its own; it takes its artists', which the provider gives on
// its artist objects. They are learned a batch at a time, slowly, so that a
// long imported history costs the provider one small request now and then
// and never a burst.
const (
	// genreBatch is how many artists one request asks about, which is the
	// most the provider takes.
	genreBatch = 50
	// genreEvery is the time between batches.
	genreEvery = 30 * time.Second
	// genreStale is how long "this artist has no genres" is taken at its
	// word. New artists are often filed under none at first.
	genreStale = 30 * 24 * time.Hour
	// genreRest is how long learning rests after the provider refuses or
	// cannot be reached.
	genreRest = 10 * time.Minute
)

// genreLoop learns genres for as long as the app runs.
func (a *App) genreLoop() {
	tick.Run(a.ctx, historyLog, tick.Tick{Name: "genreLoop", Every: genreEvery, Run: func() {
		if n, err := a.learnGenres(); err != nil {
			historyLog.Warn("genres were not learned", "err", err)
		} else if n > 0 {
			historyLog.Info("genres learned", "artists", n)
		}
	}})
}

// learnGenres asks the provider about the genres of up to genreBatch
// artists of the play log that have none recorded, the most played first,
// and records the answers, "none" included. It returns how many artists it
// settled. It does nothing with no play log, while signed out or
// disconnected, or while resting after a failure.
func (a *App) learnGenres() (int, error) {
	h, err := a.playLog()
	if err != nil {
		return 0, nil
	}
	a.mu.RLock()
	connected := a.sessionState == SessionConnected
	a.mu.RUnlock()
	now := a.now()
	a.historyMu.Lock()
	resting := now.Before(a.genresRestUntil)
	a.historyMu.Unlock()
	if !connected || resting || !a.auth.IsSignedIn() {
		return 0, nil
	}
	refs, err := h.ArtistsWithoutGenres(now.Add(-genreStale), genreBatch)
	if err != nil || len(refs) == 0 {
		return 0, err
	}
	ids := make([]string, len(refs))
	for i, ref := range refs {
		ids[i] = ref[strings.LastIndex(ref, ":")+1:]
	}
	artists, err := a.GetArtists(ids)
	if err != nil {
		a.historyMu.Lock()
		a.genresRestUntil = now.Add(genreRest)
		a.historyMu.Unlock()
		return 0, err
	}
	byID := make(map[string]*types.Artist, len(artists))
	for i := range artists {
		byID[artists[i].ID] = &artists[i]
	}
	// An artist the provider did not answer for is recorded as having
	// none, or it would be asked about again with every batch.
	for i, ref := range refs {
		var genres []string
		if ar := byID[ids[i]]; ar != nil {
			genres = ar.Genres
		}
		if err := h.SetArtistGenres(ref, genres, now); err != nil {
			return i, err
		}
	}
	return len(refs), nil
}

// StatsGenres ranks the genres among the plays q selects, and says how many
// of those plays have a genre to count for. It reads the database, so it is
// called beside the main thread.
func (a *App) StatsGenres(q history.GenresQuery) (*history.Genres, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	g, err := h.Genres(q)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// StatsGenre is one genre's page (aria.fm-wl67.12): what it came to in a
// range, who and what it was, and its last twelve months. It reads the
// database, so it is called beside the main thread.
func (a *App) StatsGenre(q history.GenreQuery) (*history.GenrePage, error) {
	h, err := a.playLog()
	if err != nil {
		return nil, err
	}
	g, err := h.Genre(q)
	if err != nil {
		return nil, err
	}
	return &g, nil
}
