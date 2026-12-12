package history

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Where a row came from.
const (
	SourceApp    = "app"    // aria.fm observed the stream itself
	SourceRecent = "recent" // the provider's recently-played feed
	SourceImport = "import" // the provider's exported streaming history
)

// Artist is one credited artist of a play. Ref is empty when the source only
// gave a name.
type Artist struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

// Play is one finished stream.
type Play struct {
	ID     int64  `json:"id"`
	UUID   string `json:"uuid"`
	Source string `json:"source"`
	// Provider is the id of the provider that issued the refs.
	Provider string `json:"provider"`
	// PlayedAtMs is the start of the stream, unix milliseconds, UTC.
	PlayedAtMs  int64    `json:"played_at_ms"`
	MsPlayed    int64    `json:"ms_played"`
	TrackRef    string   `json:"track_ref"`
	TrackName   string   `json:"track_name"`
	Artists     []Artist `json:"artists"`
	AlbumRef    string   `json:"album_ref"`
	AlbumName   string   `json:"album_name"`
	DurationMs  int64    `json:"duration_ms"`
	ISRC        string   `json:"isrc"`
	ContextRef  string   `json:"context_ref"`
	ContextKind string   `json:"context_kind"`
	ReasonStart string   `json:"reason_start"`
	ReasonEnd   string   `json:"reason_end"`
	// Shuffle and Skipped are invalid (NULL) when the source does not say.
	Shuffle sql.NullBool `json:"shuffle"`
	Skipped sql.NullBool `json:"skipped"`
}

// Known wraps a value the source did report.
func Known(b bool) sql.NullBool { return sql.NullBool{Bool: b, Valid: true} }

var errIncomplete = errors.New("history: a play needs a source, a provider, a track ref and a start time")

// Record stores one play. inserted is false, with no error, when the same
// track already has a play starting at the same millisecond: that is the
// same play arriving again.
func (s *Store) Record(p Play) (inserted bool, err error) {
	n, err := s.RecordBatch([]Play{p})
	return n == 1, err
}

// RecordBatch stores many plays in one transaction and returns how many were
// new. Either every new row lands or none does.
func (s *Store) RecordBatch(plays []Play) (inserted int, err error) {
	if len(plays) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	insPlay, err := tx.Prepare(
		`INSERT INTO plays
		   (uuid, source, provider, played_at_ms, ms_played, track_ref, track_name,
		    album_ref, album_name, duration_ms, isrc, context_ref, context_kind,
		    reason_start, reason_end, shuffle, skipped, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, unixepoch())
		 ON CONFLICT(provider, track_ref, played_at_ms) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = insPlay.Close() }()
	insArtist, err := tx.Prepare(
		`INSERT INTO play_artists (play_id, position, artist_ref, artist_name) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = insArtist.Close() }()

	for _, p := range plays {
		if p.Source == "" || p.Provider == "" || p.TrackRef == "" || p.PlayedAtMs <= 0 {
			return 0, errIncomplete
		}
		id := p.UUID
		if id == "" {
			if id, err = newUUID(); err != nil {
				return 0, err
			}
		}
		res, err := insPlay.Exec(id, p.Source, p.Provider, p.PlayedAtMs, p.MsPlayed, p.TrackRef, p.TrackName,
			p.AlbumRef, p.AlbumName, p.DurationMs, p.ISRC, p.ContextRef, p.ContextKind,
			p.ReasonStart, p.ReasonEnd, p.Shuffle, p.Skipped)
		if err != nil {
			return 0, fmt.Errorf("history: record play: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		if n == 0 {
			continue
		}
		playID, err := res.LastInsertId()
		if err != nil {
			return 0, err
		}
		for i, a := range p.Artists {
			if _, err := insArtist.Exec(playID, i, a.Ref, a.Name); err != nil {
				return 0, fmt.Errorf("history: record artist: %w", err)
			}
		}
		inserted++
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

const playColumns = `id, uuid, source, provider, played_at_ms, ms_played, track_ref, track_name,
	album_ref, album_name, duration_ms, isrc, context_ref, context_kind,
	reason_start, reason_end, shuffle, skipped`

// Near returns the play of trackRef whose start is closest to atMs, if one
// starts within toleranceMs of it. Feeds that report a play a second time,
// with a slightly different clock, are matched with this before they are
// recorded.
func (s *Store) Near(provider, trackRef string, atMs, toleranceMs int64) (Play, bool, error) {
	rows, err := s.db.Query(
		`SELECT `+playColumns+` FROM plays
		 WHERE provider = ? AND track_ref = ? AND played_at_ms BETWEEN ? AND ?
		 ORDER BY ABS(played_at_ms - ?) ASC, id ASC LIMIT 1`,
		provider, trackRef, atMs-toleranceMs, atMs+toleranceMs, atMs)
	if err != nil {
		return Play{}, false, err
	}
	plays, err := s.scan(rows)
	if err != nil || len(plays) == 0 {
		return Play{}, false, err
	}
	return plays[0], true, nil
}

// Recent returns up to limit plays, newest first. beforeMs pages backwards:
// pass 0 for the newest page, then the PlayedAtMs of the last row returned.
func (s *Store) Recent(limit int, beforeMs int64) ([]Play, error) {
	if limit <= 0 {
		limit = 50
	}
	if beforeMs <= 0 {
		beforeMs = 1<<62 - 1
	}
	rows, err := s.db.Query(
		`SELECT `+playColumns+` FROM plays WHERE played_at_ms < ?
		 ORDER BY played_at_ms DESC, id DESC LIMIT ?`, beforeMs, limit)
	if err != nil {
		return nil, err
	}
	return s.scan(rows)
}

// Count is how many plays are stored.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM plays`).Scan(&n)
	return n, err
}

// Span is the start time of the oldest and the newest play. ok is false when
// the history is empty.
func (s *Store) Span() (firstMs, lastMs int64, ok bool, err error) {
	var lo, hi sql.NullInt64
	if err := s.db.QueryRow(`SELECT MIN(played_at_ms), MAX(played_at_ms) FROM plays`).Scan(&lo, &hi); err != nil {
		return 0, 0, false, err
	}
	return lo.Int64, hi.Int64, lo.Valid, nil
}

// CountRange is how many plays started in [fromMs, toMs), counted or not:
// what DeleteRange over the same bounds would remove.
func (s *Store) CountRange(fromMs, toMs int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM plays WHERE played_at_ms >= ? AND played_at_ms < ?`, fromMs, toMs).Scan(&n)
	return n, err
}

// DeleteRange removes the plays that started in [fromMs, toMs) and returns
// how many went.
func (s *Store) DeleteRange(fromMs, toMs int64) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM plays WHERE played_at_ms >= ? AND played_at_ms < ?`, fromMs, toMs)
	if err != nil {
		return 0, fmt.Errorf("history: delete range: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := s.forgetGenres(); err != nil {
		return n, err
	}
	return n, s.compact()
}

// DeleteAll removes the whole history.
func (s *Store) DeleteAll() error {
	if _, err := s.db.Exec(`DELETE FROM plays`); err != nil {
		return fmt.Errorf("history: delete all: %w", err)
	}
	if err := s.forgetGenres(); err != nil {
		return err
	}
	return s.compact()
}

// compact makes deleted rows leave the file, not only the table: someone
// who deletes their history expects it gone from disk. VACUUM rewrites the
// pages, and in WAL mode they reach the file at the checkpoint.
func (s *Store) compact() error {
	if _, err := s.db.Exec("VACUUM"); err != nil {
		return fmt.Errorf("history: vacuum: %w", err)
	}
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("history: checkpoint: %w", err)
	}
	return nil
}

// scan reads plays and then their artists. It closes rows.
func (s *Store) scan(rows *sql.Rows) ([]Play, error) {
	var out []Play
	index := map[int64]int{}
	for rows.Next() {
		var p Play
		if err := rows.Scan(&p.ID, &p.UUID, &p.Source, &p.Provider, &p.PlayedAtMs, &p.MsPlayed,
			&p.TrackRef, &p.TrackName, &p.AlbumRef, &p.AlbumName, &p.DurationMs, &p.ISRC,
			&p.ContextRef, &p.ContextKind, &p.ReasonStart, &p.ReasonEnd, &p.Shuffle, &p.Skipped,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}

	ids := make([]any, 0, len(out))
	for _, p := range out {
		ids = append(ids, p.ID)
	}
	arows, err := s.db.Query(
		`SELECT play_id, artist_ref, artist_name FROM play_artists
		 WHERE play_id IN (?`+strings.Repeat(",?", len(ids)-1)+`)
		 ORDER BY play_id, position`, ids...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = arows.Close() }()
	for arows.Next() {
		var id int64
		var a Artist
		if err := arows.Scan(&id, &a.Ref, &a.Name); err != nil {
			return nil, err
		}
		i := index[id]
		out[i].Artists = append(out[i].Artists, a)
	}
	return out, arows.Err()
}

// newUUID returns a random (version 4) UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("history: uuid: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
