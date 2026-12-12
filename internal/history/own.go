package history

import (
	"database/sql"
	"fmt"
)

// OwnQuery asks what the listener has played of one artist or one album:
// what a page about it says beside what the provider says (aria.fm-wl67.8).
type OwnQuery struct {
	// ArtistRef or AlbumRef names it. An artist's plays are all it is
	// credited on, features included.
	ArtistRef, AlbumRef string
	// YearFromMs is when this year began on the listener's clock, unix
	// milliseconds: Rank is among what has been played since.
	YearFromMs int64
}

// Own is the listener's own plays of an artist or an album. Only plays
// that count are in it, CountedMs or longer.
type Own struct {
	// Stat is every play of it, and the time they lasted.
	Stat
	// FirstMs is when the first of them began; zero when there is none.
	FirstMs int64 `json:"first_ms"`
	// Rank is its place this year among artists, or among albums, by
	// plays: 1 is the most played, and equals share a place. Zero when it
	// has not been played this year.
	Rank int `json:"rank"`
}

// Own answers q. Neither ref gives the zero Own.
func (s *Store) Own(q OwnQuery) (Own, error) {
	var out Own
	f := Filter{MinMsPlayed: CountedMs, ArtistRef: q.ArtistRef, AlbumRef: q.AlbumRef}
	if q.ArtistRef == "" && q.AlbumRef == "" {
		return out, nil
	}
	where, args := f.where()
	var first sql.NullInt64
	err := s.db.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(p.ms_played), 0), MIN(p.played_at_ms) FROM plays p WHERE `+where, args...).
		Scan(&out.Count, &out.Ms, &first)
	if err != nil {
		return Own{}, fmt.Errorf("history: own: %w", err)
	}
	out.FirstMs = first.Int64

	// Its place this year: how many were played more, and one.
	f.FromMs = q.YearFromMs
	where, args = f.where()
	var mine int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM plays p WHERE `+where, args...).Scan(&mine); err != nil {
		return Own{}, fmt.Errorf("history: own: this year: %w", err)
	}
	if mine > 0 {
		groups := `SELECT COUNT(*) AS n FROM plays p
		           WHERE (p.album_ref != '' OR p.album_name != '') AND p.played_at_ms >= ? AND p.ms_played >= ?
		           GROUP BY ` + albumKey
		if q.ArtistRef != "" {
			groups = `SELECT COUNT(*) AS n FROM plays p JOIN play_artists pa ON pa.play_id = p.id
			          WHERE (pa.artist_ref != '' OR pa.artist_name != '') AND p.played_at_ms >= ? AND p.ms_played >= ?
			          GROUP BY ` + artistKey
		}
		var above int
		err := s.db.QueryRow(`SELECT COUNT(*) FROM (`+groups+`) WHERE n > ?`, q.YearFromMs, CountedMs, mine).Scan(&above)
		if err != nil {
			return Own{}, fmt.Errorf("history: own: rank: %w", err)
		}
		out.Rank = above + 1
	}

	return out, nil
}

// TrackPlays is how many times each of refs has been played, counting only
// plays that count: what a page shows beside the tracks it lists. A track
// never played is not in it.
func (s *Store) TrackPlays(refs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(refs) == 0 {
		return out, nil
	}
	where, args := Filter{MinMsPlayed: CountedMs, TrackRefs: refs}.where()
	rows, err := s.db.Query(`SELECT p.track_ref, COUNT(*) FROM plays p WHERE `+where+` GROUP BY p.track_ref`, args...)
	if err != nil {
		return nil, fmt.Errorf("history: track plays: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var ref string
		var n int
		if err := rows.Scan(&ref, &n); err != nil {
			return nil, fmt.Errorf("history: track plays: %w", err)
		}
		out[ref] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("history: track plays: %w", err)
	}
	return out, nil
}
