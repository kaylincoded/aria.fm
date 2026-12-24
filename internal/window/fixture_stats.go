package window

import (
	"os"
	"strings"
	"sync"
	"time"

	"aria.fm/app"
	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// The fixture's listening history (aria.fm-wl67.4): fourteen months of
// plays in a real play log held in memory, so the Stats page asks the
// queries the live app asks and every period has its own answer.

// fixtureStats is that log, filled the first time it is asked for.
type fixtureStats struct {
	once  sync.Once
	store *history.Store
	err   error
	// end is the day the history runs to: the fixture's "now".
	end time.Time
	// plays, when set, are the log's plays in place of fixturePlays: none
	// at all is the first day's state.
	plays func(end time.Time) []history.Play
	// genres, when set, are the genres learned in place of fixtureGenres,
	// by artist name: an artist left out has not been asked about yet.
	genres map[string][]string
}

// fixtureGenres are the genres the history's artists are filed under
// (aria.fm-wl67.12), by name.
var fixtureGenres = map[string][]string{
	"Dayseeker":        {"post-hardcore", "metalcore", "alternative metal", "emo"},
	"Holding Absence":  {"post-hardcore", "emo", "melodic hardcore", "post-rock"},
	"Bad Omens":        {"metalcore", "alternative metal", "nu metal"},
	"ERRA":             {"progressive metalcore", "metalcore", "djent"},
	"Currents":         {"metalcore", "melodic hardcore"},
	"Invent Animate":   {"progressive metalcore", "djent", "ambient"},
	"Make Them Suffer": {"metalcore", "symphonic deathcore"},
	"Silent Planet":    {"metalcore", "progressive metalcore", "shoegaze"},
}

// fixtureListened is what the history plays, most played first. Each
// artist beyond the fixture's own has an album of theirs.
var fixtureListened = func() []types.Track {
	by := func(artist int, t types.Track) types.Track {
		a := fixtureRelatedOrder[artist]
		t.Artists = []types.Artist{{ID: a.ID, URI: a.URI, Name: a.Name}}
		return t
	}
	return []types.Track{
		fixtureTrack("Pale Moonlight", "Creature In The Black Night", 220_000, 1),
		fixtureTrack("Sleeptalk", "Sleeptalk (Deluxe)", 223_000, 0),
		by(0, fixtureTrack("Afterlife", "The Greatest Mistake of My Life", 247_000, 3)),
		fixtureTrack("Without Me", "Dark Sun", 224_000, 2),
		by(1, fixtureTrack("Just Pretend", "The Death of Peace of Mind", 205_000, 4)),
		by(2, fixtureTrack("Snowblood", "ERRA", 236_000, 5)),
		fixtureTrack("Neon Grave", "Dark Sun", 240_000, 2),
		by(3, fixtureTrack("Remember Me", "The Death We Seek", 231_000, 6)),
		by(0, fixtureTrack("Coffin", "The Greatest Mistake of My Life", 262_000, 3)),
		by(4, fixtureTrack("Shade Astray", "Heavener", 244_000, 7)),
		fixtureTrack("Burial Plot", "Sleeptalk (Deluxe)", 205_000, 0),
		by(5, fixtureTrack("Doomswitch", "Make Them Suffer", 215_000, 8)),
		by(1, fixtureTrack("Like a Villain", "The Death of Peace of Mind", 209_000, 4)),
		fixtureTrack("Midnight Lucidity", "Creature In The Black Night", 231_000, 1),
		by(2, fixtureTrack("Gungrave", "ERRA", 251_000, 5)),
		by(6, fixtureTrack("Trilogy", "Iridescent", 228_000, 9)),
	}
}()

// fixtureStatsAlbums are the albums of fixtureListened the Album page's
// fixture does not already have, for their covers.
var fixtureStatsAlbums = func() map[string]*types.Album {
	m := map[string]*types.Album{}
	for _, t := range fixtureListened {
		if _, known := fixtureAlbumMeta[t.Album.ID]; known || m[t.Album.ID] != nil {
			continue
		}
		a := t.Album
		a.Artists = t.Artists
		m[a.ID] = &a
	}
	return m
}()

// statsLog is the fixture's play log, filled on first use.
func (f *fixture) statsLog() (*history.Store, error) {
	st := &f.stats
	st.once.Do(func() {
		if st.store, st.err = history.Open(":memory:"); st.err != nil {
			return
		}
		plays := fixturePlays
		if st.plays != nil {
			plays = st.plays
		}
		played := plays(st.end)
		if _, st.err = st.store.RecordBatch(played); st.err != nil {
			return
		}
		genres := fixtureGenres
		if st.genres != nil {
			genres = st.genres
		}
		// The genres of the artists the history played, once each.
		filedFor := map[string]bool{}
		for _, p := range played {
			for _, a := range p.Artists {
				if filed, asked := genres[a.Name]; asked && !filedFor[a.Ref] && st.err == nil {
					filedFor[a.Ref] = true
					st.err = st.store.SetArtistGenres(a.Ref, filed, time.Now())
				}
			}
		}
	})
	return st.store, st.err
}

// fixturePlays are the history's plays, up to end: more in the evening
// than the morning and on a Saturday than a Monday, a day off now and
// then, and one play in eight skipped before it counts. The same end gives
// the same plays.
func fixturePlays(end time.Time) []history.Play {
	return fixturePlaysOf(end, fixtureListened, fixturePlaylists[0].URI)
}

// fixturePlaysOf is fixturePlays over tracks, most played first, with
// the playlist plays coming from playlist: the site's demos draw the
// same shape of history over their own library (aria.fm-i1wl.1).
func fixturePlaysOf(end time.Time, tracks []types.Track, playlist string) []history.Play {
	if end.IsZero() {
		end = time.Now()
	}
	loc := end.Location()
	// A small generator of its own, so the plays do not move with the
	// standard library's.
	seed := uint32(20261211)
	next := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	hours := []int{7, 8, 9, 9, 12, 13, 16, 17, 18, 18, 19, 19, 20, 20, 20, 21, 21, 21, 21, 22, 22, 23}
	byWeekday := [7]int{9, 5, 6, 6, 7, 8, 12} // Sunday first
	// The catalog's head is drawn more often than its tail.
	pick := func() *types.Track {
		i := min(next(len(tracks)), next(len(tracks)))
		return &tracks[i]
	}
	var plays []history.Play
	for back := range 425 {
		day := end.AddDate(0, 0, -back)
		if next(9) == 0 {
			continue
		}
		n := byWeekday[day.Weekday()] + next(5) - 2
		for range n {
			at := time.Date(day.Year(), day.Month(), day.Day(), hours[next(len(hours))], next(60), next(60), 0, loc)
			if at.After(end) {
				continue
			}
			t := pick()
			p := history.Play{
				Source: history.SourceApp, Provider: "fixture",
				PlayedAtMs: at.UnixMilli(), MsPlayed: int64(t.DurationMs),
				TrackRef: t.URI, TrackName: t.Name,
				AlbumRef: t.Album.URI, AlbumName: t.Album.Name, DurationMs: int64(t.DurationMs),
				ContextKind: "album", ContextRef: t.Album.URI,
				ReasonStart: history.ReasonTrackDone, ReasonEnd: history.ReasonTrackDone,
				Skipped: history.Known(false),
			}
			// One play in three came from a playlist, one in eight was
			// skipped early, and one in eleven was stopped partway.
			if next(3) == 0 {
				p.ContextKind, p.ContextRef = "playlist", playlist
			}
			switch {
			case next(8) == 0:
				p.MsPlayed, p.ReasonEnd, p.Skipped = 12_000, history.ReasonFwdBtn, history.Known(true)
			case next(11) == 0:
				p.MsPlayed, p.ReasonEnd, p.Skipped = int64(t.DurationMs)*2/3, history.ReasonEndPlay, history.Known(true)
			}
			for _, a := range t.Artists {
				p.Artists = append(p.Artists, history.Artist{Ref: a.URI, Name: a.Name})
			}
			plays = append(plays, p)
		}
	}
	return plays
}

// StatsOverview answers from the fixture's play log.
func (f *fixture) StatsOverview(q history.OverviewQuery) (*history.Overview, error) {
	f.record("stats-overview")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	o, err := log.Overview(q)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// StatsRecap answers from the fixture's play log.
func (f *fixture) StatsRecap(q history.RecapQuery) (*history.Recap, error) {
	f.record("stats-recap")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	r, err := log.Recap(q)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// StatsOwn answers from the fixture's play log.
func (f *fixture) StatsOwn(q history.OwnQuery) (*history.Own, error) {
	f.record("stats-own")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	own, err := log.Own(q)
	if err != nil {
		return nil, err
	}
	return &own, nil
}

// StatsTrackPlays answers from the fixture's play log.
func (f *fixture) StatsTrackPlays(refs []string) (map[string]int, error) {
	f.record("stats-track-plays")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	return log.TrackPlays(refs)
}

// SetKeepHistory turns the fixture's recording on or off.
func (f *fixture) SetKeepHistory(on bool) error {
	f.record("set-keep-history")
	if f.failSet {
		return errFixtureSet
	}
	f.GetSettings()
	f.settings.History.Off = !on
	return nil
}

// StatsTop answers from the fixture's play log.
func (f *fixture) StatsTop(q history.TopQuery) (*history.TopPage, error) {
	f.record("stats-top:" + string(q.Kind) + ":" + itoa(q.Offset))
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	page, err := log.Top(q)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

// StatsGenres answers from the fixture's play log.
func (f *fixture) StatsGenres(q history.GenresQuery) (*history.Genres, error) {
	f.record("stats-genres")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	g, err := log.Genres(q)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// StatsGenre answers from the fixture's play log.
func (f *fixture) StatsGenre(q history.GenreQuery) (*history.GenrePage, error) {
	f.record("stats-genre:" + q.Genre)
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	g, err := log.Genre(q)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// StatsArtist answers from the fixture's play log.
func (f *fixture) StatsArtist(q history.ArtistQuery) (*history.ArtistPage, error) {
	f.record("stats-artist:" + q.ArtistRef)
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	p, err := log.Artist(q)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// StatsFirstPlay is when the fixture's oldest play started.
func (f *fixture) StatsFirstPlay() (int64, error) {
	f.record("stats-first-play")
	if f.statsErr != nil {
		return 0, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return 0, err
	}
	first, _, ok, err := log.Span()
	if err != nil || !ok {
		return 0, err
	}
	return first, nil
}

// HistoryCount counts the fixture's play log.
func (f *fixture) HistoryCount() (int, error) {
	f.record("history-count")
	if f.statsErr != nil {
		return 0, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return 0, err
	}
	return log.Count()
}

// ExportHistory writes the fixture's play log to path as CSV.
func (f *fixture) ExportHistory(path string) (int, error) {
	f.record("export-history:" + path)
	if f.statsErr != nil {
		return 0, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return 0, err
	}
	out, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	n, err := log.ExportCSV(out)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// ImportHistory adds the plays of a streaming history to the fixture's log.
func (f *fixture) ImportHistory(paths []string) (history.ImportResult, error) {
	f.record("import-history:" + strings.Join(paths, ","))
	if f.statsErr != nil {
		return history.ImportResult{}, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return history.ImportResult{}, err
	}
	st, err := history.ReadStreams(paths, "fixture")
	if err != nil {
		return history.ImportResult{}, err
	}
	return log.ImportStreams(st)
}

// HistoryImported describes the imported plays of the fixture's log.
func (f *fixture) HistoryImported() (history.Imported, error) {
	if f.statsErr != nil {
		return history.Imported{}, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return history.Imported{}, err
	}
	return log.Imported()
}

// DeleteHistory empties the fixture's play log.
func (f *fixture) DeleteHistory() error {
	f.record("delete-history")
	if f.statsErr != nil {
		return f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return err
	}
	return log.DeleteAll()
}

// HistoryCountBetween counts the fixture's plays that started in
// [fromMs, toMs).
func (f *fixture) HistoryCountBetween(fromMs, toMs int64) (int, error) {
	f.record("history-count-between")
	if f.statsErr != nil {
		return 0, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return 0, err
	}
	return log.CountRange(fromMs, toMs)
}

// DeleteHistoryBetween removes the fixture's plays that started in
// [fromMs, toMs).
func (f *fixture) DeleteHistoryBetween(fromMs, toMs int64) (int, error) {
	f.record("delete-history-between")
	if f.statsErr != nil {
		return 0, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return 0, err
	}
	n, err := log.DeleteRange(fromMs, toMs)
	return int(n), err
}

// StatsRecents answers from the fixture's play log.
func (f *fixture) StatsRecents(q history.Query, loc *time.Location) (*history.RecentsPage, error) {
	f.record("stats-recents")
	if f.statsErr != nil {
		return nil, f.statsErr
	}
	log, err := f.statsLog()
	if err != nil {
		return nil, err
	}
	page, err := log.Recents(q, loc)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

// RemoveFromHistory removes a play from the fixture's play log.
func (f *fixture) RemoveFromHistory(id int64) error {
	f.record("history-remove")
	if f.failRemove != nil {
		return f.failRemove
	}
	log, err := f.statsLog()
	if err != nil {
		return err
	}
	ok, err := log.Delete(id)
	if err == nil && !ok {
		err = app.ErrNoSuchPlay
	}
	return err
}
