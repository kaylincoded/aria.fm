package store

import "database/sql"

// Play is one finished stream in aria's local listening history (bead
// aria.fm-wl67). Field names mirror the Spotify "endsong" streaming-history
// schema, which keeps both import and export a near-direct mapping.
type Play struct {
	ID          int64  `json:"id"`
	PlayedAt    int64  `json:"played_at"` // unix seconds, stream start
	MsPlayed    int64  `json:"ms_played"`
	TrackURI    string `json:"track_uri"` // spotify:track:<base62>
	TrackName   string `json:"track_name"`
	ArtistName  string `json:"artist_name"`
	AlbumName   string `json:"album_name"`
	DurationMs  int64  `json:"duration_ms"`
	ReasonStart string `json:"reason_start"`
	ReasonEnd   string `json:"reason_end"`
	Shuffle     bool   `json:"shuffle"`
	Skipped     bool   `json:"skipped"`
	// ExportedAt is 0 until the row has been synced outbound.
	ExportedAt int64 `json:"exported_at"`
}

// RecordPlay appends one finished play. created_at is set to now.
func (s *Store) RecordPlay(p Play) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO plays
		   (played_at, ms_played, track_uri, track_name, artist_name, album_name,
		    duration_ms, reason_start, reason_end, shuffle, skipped, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, unixepoch())`,
		p.PlayedAt, p.MsPlayed, p.TrackURI, p.TrackName, p.ArtistName, p.AlbumName,
		p.DurationMs, p.ReasonStart, p.ReasonEnd, boolToInt(p.Shuffle), boolToInt(p.Skipped),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RecentPlays returns the most recent plays, newest first, for the local
// history view.
func (s *Store) RecentPlays(limit int) ([]Play, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, played_at, ms_played, track_uri, track_name, artist_name,
		        album_name, duration_ms, reason_start, reason_end, shuffle, skipped,
		        COALESCE(exported_at, 0)
		 FROM plays ORDER BY played_at DESC, id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPlays(rows)
}

// UnexportedPlays returns plays not yet synced outbound that clear the
// minMsPlayed floor (most consumers of streaming history, ours included,
// discard sub-30s streams), oldest first so a
// push preserves chronological order. This is the incremental-push queue.
func (s *Store) UnexportedPlays(minMsPlayed int64, limit int) ([]Play, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.Query(
		`SELECT id, played_at, ms_played, track_uri, track_name, artist_name,
		        album_name, duration_ms, reason_start, reason_end, shuffle, skipped,
		        COALESCE(exported_at, 0)
		 FROM plays
		 WHERE exported_at IS NULL AND ms_played >= ?
		 ORDER BY played_at ASC, id ASC LIMIT ?`, minMsPlayed, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPlays(rows)
}

// MarkPlaysExported stamps the given play ids as pushed, so the next push
// skips them (the high-water mark that prevents double-counting).
func (s *Store) MarkPlaysExported(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`UPDATE plays SET exported_at = unixepoch() WHERE id = ?`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, id := range ids {
		if _, err := stmt.Exec(id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// PlayCount returns the total number of logged plays.
func (s *Store) PlayCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM plays`).Scan(&n)
	return n, err
}

func scanPlays(rows *sql.Rows) ([]Play, error) {
	var out []Play
	for rows.Next() {
		var p Play
		var shuffle, skipped int
		if err := rows.Scan(
			&p.ID, &p.PlayedAt, &p.MsPlayed, &p.TrackURI, &p.TrackName, &p.ArtistName,
			&p.AlbumName, &p.DurationMs, &p.ReasonStart, &p.ReasonEnd, &shuffle, &skipped,
			&p.ExportedAt,
		); err != nil {
			return nil, err
		}
		p.Shuffle = shuffle != 0
		p.Skipped = skipped != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
