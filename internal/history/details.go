package history

import (
	"fmt"
	"time"
)

// What an import leaves out (aria.fm-wl67.5): an imported play names its
// album and one artist, and has no ref for either. Plays group by ref where
// there is one and by name where there is not, so until the refs are filled
// in, an artist played both here and in an import is counted as two.

// TrackDetails is what the provider says of a track.
type TrackDetails struct {
	TrackRef   string
	Artists    []Artist
	AlbumRef   string
	AlbumName  string
	DurationMs int64
}

// undetailed selects the plays of a provider whose track has no album ref
// and has not been asked about since a time.
const undetailed = `p.provider = ? AND p.album_ref = ''
	AND NOT EXISTS (SELECT 1 FROM track_details_asked a
	                WHERE a.provider = p.provider AND a.track_ref = p.track_ref AND a.asked_at >= ?)`

// TracksWithoutDetails lists the tracks whose album and artists are worth
// asking for: those never asked about, and those there was no answer for
// before staleBefore. They come artist by artist, the most played first, so
// that an artist is counted in two parts for as short a time as can be.
// limit <= 0 means 50.
func (s *Store) TracksWithoutDetails(provider string, staleBefore time.Time, limit int) ([]string, error) {
	rows, err := s.db.Query(
		`WITH t AS (
		   SELECT p.track_ref AS ref, MIN(COALESCE(pa.artist_name, '')) AS artist, COUNT(DISTINCT p.id) AS n
		   FROM plays p LEFT JOIN play_artists pa ON pa.play_id = p.id AND pa.position = 0
		   WHERE `+undetailed+`
		   GROUP BY p.track_ref)
		 SELECT ref FROM t
		 ORDER BY SUM(n) OVER (PARTITION BY artist) DESC, artist, n DESC, ref
		 LIMIT ?`, provider, staleBefore.UnixMilli(), pageSize(limit))
	if err != nil {
		return nil, fmt.Errorf("history: tracks without details: %w", err)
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

// SetTrackDetails fills in the plays of the asked tracks that have no album
// ref with what the provider said of them. A track asked about and not
// among found is noted as having no answer as of at. Either all of it is
// stored or none.
func (s *Store) SetTrackDetails(provider string, asked []string, found []TrackDetails, at time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("history: set track details: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	fail := func(err error) error { return fmt.Errorf("history: set track details: %w", err) }
	for _, ref := range asked {
		if _, err := tx.Exec(
			`INSERT INTO track_details_asked (provider, track_ref, asked_at) VALUES (?, ?, ?)
			 ON CONFLICT(provider, track_ref) DO UPDATE SET asked_at = excluded.asked_at`,
			provider, ref, at.UnixMilli()); err != nil {
			return fail(err)
		}
	}
	for _, d := range found {
		if d.TrackRef == "" || d.AlbumRef == "" {
			continue // no answer: the note above stands
		}
		const those = `SELECT id FROM plays WHERE provider = ? AND track_ref = ? AND album_ref = ''`
		if len(d.Artists) > 0 {
			if _, err := tx.Exec(`DELETE FROM play_artists WHERE play_id IN (`+those+`)`, provider, d.TrackRef); err != nil {
				return fail(err)
			}
			for i, a := range d.Artists {
				if _, err := tx.Exec(
					`INSERT INTO play_artists (play_id, position, artist_ref, artist_name)
					 SELECT id, ?, ?, ? FROM (`+those+`)`, i, a.Ref, a.Name, provider, d.TrackRef); err != nil {
					return fail(err)
				}
			}
		}
		// Last, since it is what the others find the plays by.
		if _, err := tx.Exec(
			`UPDATE plays SET album_ref = ?, album_name = CASE WHEN ? != '' THEN ? ELSE album_name END,
			        duration_ms = CASE WHEN ? > 0 THEN ? ELSE duration_ms END
			 WHERE provider = ? AND track_ref = ? AND album_ref = ''`,
			d.AlbumRef, d.AlbumName, d.AlbumName, d.DurationMs, d.DurationMs, provider, d.TrackRef); err != nil {
			return fail(err)
		}
	}
	return tx.Commit()
}

// forgetDetails removes the notes about tracks the history no longer has a
// play of.
func (s *Store) forgetDetails() error {
	if _, err := s.db.Exec(
		`DELETE FROM track_details_asked WHERE track_ref NOT IN (SELECT track_ref FROM plays)`); err != nil {
		return fmt.Errorf("history: forget track details: %w", err)
	}
	return nil
}

// Imported is what the log holds of the provider's exported history.
type Imported struct {
	Plays int `json:"plays"`
	// FirstMs is when the oldest of them began, and AtMs when the newest
	// of them was imported.
	FirstMs int64 `json:"first_ms"`
	AtMs    int64 `json:"at_ms"`
}

// Imported describes the plays that came from an import.
func (s *Store) Imported() (Imported, error) {
	var out Imported
	err := s.db.QueryRow(
		`SELECT COUNT(*), COALESCE(MIN(played_at_ms), 0), COALESCE(MAX(created_at), 0) * 1000
		 FROM plays WHERE source = ?`, SourceImport).Scan(&out.Plays, &out.FirstMs, &out.AtMs)
	if err != nil {
		return Imported{}, fmt.Errorf("history: imported: %w", err)
	}
	return out, nil
}
