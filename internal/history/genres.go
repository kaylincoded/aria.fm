package history

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SetArtistGenres records what the provider says an artist's genres are,
// in its order, in place of what was recorded before. An empty list is an
// answer too: the artist is known to have none as of at.
func (s *Store) SetArtistGenres(artistRef string, genres []string, at time.Time) error {
	if artistRef == "" {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("history: set genres: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM artist_genres WHERE artist_ref = ?`, artistRef); err != nil {
		return fmt.Errorf("history: set genres: %w", err)
	}
	seen, pos := map[string]bool{}, 0
	for _, g := range genres {
		g = strings.ToLower(strings.TrimSpace(g))
		if g == "" || seen[g] {
			continue
		}
		seen[g] = true
		if _, err := tx.Exec(`INSERT INTO artist_genres (artist_ref, position, genre) VALUES (?, ?, ?)`, artistRef, pos, g); err != nil {
			return fmt.Errorf("history: set genres: %w", err)
		}
		pos++
	}
	if _, err := tx.Exec(
		`INSERT INTO artist_genres_learned (artist_ref, learned_at) VALUES (?, ?)
		 ON CONFLICT(artist_ref) DO UPDATE SET learned_at = excluded.learned_at`,
		artistRef, at.UnixMilli()); err != nil {
		return fmt.Errorf("history: set genres: %w", err)
	}
	return tx.Commit()
}

// ArtistGenres is what is recorded of an artist's genres, in the provider's
// order. learned is false for an artist never asked about.
func (s *Store) ArtistGenres(artistRef string) (genres []string, learned bool, err error) {
	var at int64
	switch err := s.db.QueryRow(`SELECT learned_at FROM artist_genres_learned WHERE artist_ref = ?`, artistRef).Scan(&at); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("history: genres: %w", err)
	}
	rows, err := s.db.Query(`SELECT genre FROM artist_genres WHERE artist_ref = ? ORDER BY position`, artistRef)
	if err != nil {
		return nil, false, fmt.Errorf("history: genres: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, false, err
		}
		genres = append(genres, g)
	}
	return genres, true, rows.Err()
}

// ArtistsWithoutGenres lists the artists of the history whose genres are
// worth asking for: those never asked about, and those that had none when
// last asked before staleBefore. The most played come first, since their
// genres weigh the most. limit <= 0 means 50.
func (s *Store) ArtistsWithoutGenres(staleBefore time.Time, limit int) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT pa.artist_ref
		 FROM play_artists pa
		 LEFT JOIN artist_genres_learned l ON l.artist_ref = pa.artist_ref
		 WHERE pa.artist_ref != ''
		   AND (l.artist_ref IS NULL
		        OR (l.learned_at < ? AND NOT EXISTS (SELECT 1 FROM artist_genres g WHERE g.artist_ref = pa.artist_ref)))
		 GROUP BY pa.artist_ref
		 ORDER BY COUNT(*) DESC, pa.artist_ref
		 LIMIT ?`,
		staleBefore.UnixMilli(), pageSize(limit))
	if err != nil {
		return nil, fmt.Errorf("history: artists without genres: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// TopGenres ranks the genres among the plays f selects. A play counts once
// for each genre among the artists credited on it, so two credited artists
// of one genre do not count it twice, and a play of an artist with three
// genres counts for all three. Plays whose artists have no recorded genre
// count for none. Ref is empty; Name is the genre.
func (s *Store) TopGenres(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	where, args := f.where()
	return s.top("top genres",
		`SELECT t.genre AS k, '', t.genre, COUNT(*) AS n, SUM(t.ms_played) AS ms, MAX(t.played_at_ms) AS last
		 FROM (SELECT DISTINCT p.id, p.ms_played, p.played_at_ms, g.genre
		       FROM plays p
		       JOIN play_artists pa ON pa.play_id = p.id AND pa.artist_ref != ''
		       JOIN artist_genres g ON g.artist_ref = pa.artist_ref
		       WHERE `+where+`) t
		 GROUP BY k ORDER BY `+by.sql()+`, k LIMIT ? OFFSET ?`,
		append(args, pageSize(limit), max(offset, 0)))
}

// GenreCoverage is how many of the plays f selects have a genre to count
// for, and how many there are: what a genre ranking can honestly say it
// covers.
func (s *Store) GenreCoverage(f Filter) (known, all int, err error) {
	where, args := f.where()
	err = s.db.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(EXISTS (
		     SELECT 1 FROM play_artists pa JOIN artist_genres g ON g.artist_ref = pa.artist_ref
		     WHERE pa.play_id = p.id AND pa.artist_ref != '')), 0)
		 FROM plays p WHERE `+where, args...).Scan(&all, &known)
	if err != nil {
		return 0, 0, fmt.Errorf("history: genre coverage: %w", err)
	}
	return known, all, nil
}

// GenreCount is how many genres the plays f selects count for: how long
// the whole of TopGenres is.
func (s *Store) GenreCount(f Filter) (int, error) {
	where, args := f.where()
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(DISTINCT g.genre)
		 FROM plays p
		 JOIN play_artists pa ON pa.play_id = p.id AND pa.artist_ref != ''
		 JOIN artist_genres g ON g.artist_ref = pa.artist_ref
		 WHERE `+where, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("history: genre count: %w", err)
	}
	return n, nil
}

// GenrePending is how many of the plays f selects credit an artist nobody
// has asked the genres of yet: while there are any, a genre ranking is
// still being gathered. An artist known by name alone cannot be asked
// about and keeps nothing waiting.
func (s *Store) GenrePending(f Filter) (int, error) {
	where, args := f.where()
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM plays p WHERE `+where+` AND EXISTS (
		     SELECT 1 FROM play_artists pa
		     LEFT JOIN artist_genres_learned l ON l.artist_ref = pa.artist_ref
		     WHERE pa.play_id = p.id AND pa.artist_ref != '' AND l.artist_ref IS NULL)`, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("history: genres pending: %w", err)
	}
	return n, nil
}

// GenresQuery is what a genre ranking is asked for.
type GenresQuery struct {
	Filter
	By            Order
	Limit, Offset int
}

// Genres is a genre ranking and what it covers: Known of the Plays the
// query selects have a genre to count for.
type Genres struct {
	Items []TopItem `json:"items"`
	Known int       `json:"known"`
	Plays int       `json:"plays"`
	// Total is how long the whole ranking is, and Pending how many of the
	// plays credit an artist not asked about yet: zero once the ranking
	// is all it will be.
	Total   int `json:"total"`
	Pending int `json:"pending"`
}

// Genres answers q.
func (s *Store) Genres(q GenresQuery) (Genres, error) {
	var g Genres
	var err error
	if g.Items, err = s.TopGenres(q.Filter, q.By, q.Limit, q.Offset); err != nil {
		return Genres{}, err
	}
	if g.Known, g.Plays, err = s.GenreCoverage(q.Filter); err != nil {
		return Genres{}, err
	}
	if g.Total, err = s.GenreCount(q.Filter); err != nil {
		return Genres{}, err
	}
	if g.Pending, err = s.GenrePending(q.Filter); err != nil {
		return Genres{}, err
	}
	return g, nil
}

// GenreMonths is how many months a genre's page looks back over.
const GenreMonths = 12

// GenreQuery asks for one genre's page: what it came to in a range, and
// who and what it was.
type GenreQuery struct {
	Genre string
	Range Range
	By    Order
	// Artists and Tracks are how many of each to return; <= 0 means 50.
	Artists, Tracks int
	// Now and Loc place the months: the twelve that end with Now's, by
	// Loc's calendar. A nil Loc is UTC.
	Now time.Time
	Loc *time.Location
}

// GenrePage answers it.
type GenrePage struct {
	// Totals is the genre's counted plays in the range, and Plays every
	// counted play of the range: the genre's share is one over the other.
	Totals  Totals    `json:"totals"`
	Plays   int       `json:"plays"`
	Artists []TopItem `json:"artists"`
	Tracks  []TopItem `json:"tracks"`
	// Months is the genre month by month, the oldest first and Now's
	// last, whatever the range.
	Months [GenreMonths]Stat `json:"months"`
}

// Genre answers q.
func (s *Store) Genre(q GenreQuery) (GenrePage, error) {
	var out GenrePage
	var err error
	fail := func(what string) (GenrePage, error) {
		return GenrePage{}, fmt.Errorf("history: genre %s: %w", what, err)
	}
	f := q.Range.Filter()
	all, err := s.Totals(f)
	if err != nil {
		return fail("plays")
	}
	out.Plays = all.Count
	f.Genre = q.Genre
	if out.Totals, err = s.Totals(f); err != nil {
		return fail("totals")
	}
	if out.Artists, err = s.TopArtists(f, q.By, q.Artists, 0); err != nil {
		return fail("artists")
	}
	if out.Tracks, err = s.TopTracks(f, q.By, q.Tracks, 0); err != nil {
		return fail("tracks")
	}
	if out.Months, err = s.months(Filter{Genre: q.Genre}, q.Now, q.Loc); err != nil {
		return fail("months")
	}
	return out, nil
}

// months is the counted plays f narrows to, month by month: the
// GenreMonths that end with now's, by loc's calendar, the oldest first.
// f's own bounds are not read. A nil loc is UTC.
func (s *Store) months(f Filter, now time.Time, loc *time.Location) ([GenreMonths]Stat, error) {
	var out [GenreMonths]Stat
	if loc == nil {
		loc = time.UTC
	}
	now = now.In(loc)
	// The first of the month eleven months before this one, to the first
	// of the next.
	first := time.Date(now.Year(), now.Month()-(GenreMonths-1), 1, 0, 0, 0, 0, loc)
	f.FromMs, f.ToMs, f.MinMsPlayed = first.UnixMilli(), first.AddDate(0, GenreMonths, 0).UnixMilli(), CountedMs
	err := s.each(f, loc, func(at time.Time, ms int64) {
		if i := (at.Year()-first.Year())*12 + int(at.Month()-first.Month()); i >= 0 && i < GenreMonths {
			out[i].add(ms)
		}
	})
	return out, err
}

// forgetGenres removes the genres of artists the history no longer has a
// play of, and the notes on its tracks: what is deleted leaves nothing
// behind that says what it was.
func (s *Store) forgetGenres() error {
	for _, table := range []string{"artist_genres", "artist_genres_learned"} {
		if _, err := s.db.Exec(`DELETE FROM ` + table + ` WHERE artist_ref NOT IN (SELECT artist_ref FROM play_artists)`); err != nil {
			return fmt.Errorf("history: forget genres: %w", err)
		}
	}
	return s.forgetDetails()
}
