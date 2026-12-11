package history

import (
	"fmt"
	"time"
)

// The questions a summary of a week, a month or a year asks beyond the
// totals and the top lists: what was new, how the listening went, and how
// long it lasted in one go (aria.fm-wl67.15).

// Firsts is how many items were played for the first time.
type Firsts struct {
	Tracks  int `json:"tracks"`
	Artists int `json:"artists"`
	Albums  int `json:"albums"`
}

// firstCond selects every play up to the end of f's range that is long
// enough to count, and firstHaving keeps the groups with none of them before
// the range began: the items first played inside it. Only f's dates and its
// MinMsPlayed are used; "first" is not narrowed to one item.
func (f Filter) firstCond() (cond string, args []any) {
	cond, args = "p.ms_played >= ?", []any{f.MinMsPlayed}
	if f.ToMs > 0 {
		cond += " AND p.played_at_ms < ?"
		args = append(args, f.ToMs)
	}
	return cond, args
}

const firstHaving = `SUM(CASE WHEN p.played_at_ms < ? THEN 1 ELSE 0 END) = 0`

// Firsts counts the tracks, artists and albums whose first play is in f's
// range. A stream shorter than f.MinMsPlayed is not a first play.
func (s *Store) Firsts(f Filter) (Firsts, error) {
	cond, args := f.firstCond()
	args = append(args, f.FromMs)
	var out Firsts
	for _, q := range []struct {
		into *int
		from string
	}{
		{&out.Tracks, `plays p WHERE ` + cond + ` GROUP BY p.track_ref`},
		{&out.Artists, `plays p JOIN play_artists pa ON pa.play_id = p.id
		 WHERE (pa.artist_ref != '' OR pa.artist_name != '') AND ` + cond + ` GROUP BY ` + artistKey},
		{&out.Albums, `plays p WHERE (p.album_ref != '' OR p.album_name != '') AND ` + cond + ` GROUP BY ` + albumKey},
	} {
		err := s.db.QueryRow(`SELECT COUNT(*) FROM (SELECT 1 FROM `+q.from+` HAVING `+firstHaving+`)`, args...).Scan(q.into)
		if err != nil {
			return Firsts{}, fmt.Errorf("history: firsts: %w", err)
		}
	}
	return out, nil
}

// NewTracks ranks the tracks first played in f's range by how much they
// were played in it. limit <= 0 means 50.
func (s *Store) NewTracks(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	cond, args := f.firstCond()
	return s.tracks("new tracks",
		`SELECT p.track_ref, p.track_name, p.id, COUNT(*) AS n, SUM(p.ms_played) AS ms, MAX(p.played_at_ms) AS last
		 FROM plays p WHERE `+cond+`
		 GROUP BY p.track_ref HAVING `+firstHaving+`
		 ORDER BY `+by.sql()+`, p.track_ref LIMIT ? OFFSET ?`,
		append(args, f.FromMs, pageSize(limit), max(offset, 0)))
}

// NewArtists ranks the artists first played in f's range by how much they
// were played in it. A feature credit counts as a play of the artist.
func (s *Store) NewArtists(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	cond, args := f.firstCond()
	return s.top("new artists",
		`SELECT `+artistKey+` AS k, pa.artist_ref, pa.artist_name, COUNT(*) AS n, SUM(p.ms_played) AS ms, MAX(p.played_at_ms) AS last
		 FROM plays p JOIN play_artists pa ON pa.play_id = p.id
		 WHERE (pa.artist_ref != '' OR pa.artist_name != '') AND `+cond+`
		 GROUP BY k HAVING `+firstHaving+`
		 ORDER BY `+by.sql()+`, k LIMIT ? OFFSET ?`,
		append(args, f.FromMs, pageSize(limit), max(offset, 0)))
}

// ContextStat is the listening started from one kind of place: an album, a
// playlist, an artist page. Kind is empty for plays whose source did not say.
type ContextStat struct {
	Kind string `json:"kind"`
	Stat
}

// Habits is how the listening went. Pass a Filter without MinMsPlayed: a
// song skipped after five seconds is exactly what this counts.
type Habits struct {
	// Started is every stream. Finished and Skipped are the ones whose
	// source said how they ended; the rest are Unknown.
	Started  int `json:"started"`
	Finished int `json:"finished"`
	Skipped  int `json:"skipped"`
	Unknown  int `json:"unknown"`
	// Shuffled of the ShuffleKnown streams were played on shuffle.
	Shuffled     int `json:"shuffled"`
	ShuffleKnown int `json:"shuffle_known"`
	// Contexts is where the streams were started from, most time first.
	Contexts []ContextStat `json:"contexts"`
}

// FinishedShare is the part of the streams with a known ending that ran to
// their end. ok is false when no ending is known.
func (h Habits) FinishedShare() (share float64, ok bool) {
	if known := h.Finished + h.Skipped; known > 0 {
		return float64(h.Finished) / float64(known), true
	}
	return 0, false
}

// Habits counts how the plays f selects ended and where they came from.
func (s *Store) Habits(f Filter) (Habits, error) {
	where, args := f.where()
	var h Habits
	err := s.db.QueryRow(
		`SELECT COUNT(*),
		        COALESCE(SUM(p.skipped = 0), 0), COALESCE(SUM(p.skipped = 1), 0),
		        COALESCE(SUM(p.shuffle = 1), 0), COUNT(p.shuffle)
		 FROM plays p WHERE `+where, args...).Scan(&h.Started, &h.Finished, &h.Skipped, &h.Shuffled, &h.ShuffleKnown)
	if err != nil {
		return Habits{}, fmt.Errorf("history: habits: %w", err)
	}
	h.Unknown = h.Started - h.Finished - h.Skipped
	rows, err := s.db.Query(
		`SELECT p.context_kind, COUNT(*) AS n, SUM(p.ms_played) AS ms
		 FROM plays p WHERE `+where+`
		 GROUP BY p.context_kind ORDER BY ms DESC, n DESC, p.context_kind`, args...)
	if err != nil {
		return Habits{}, fmt.Errorf("history: habits: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c ContextStat
		if err := rows.Scan(&c.Kind, &c.Count, &c.Ms); err != nil {
			return Habits{}, err
		}
		h.Contexts = append(h.Contexts, c)
	}
	return h, rows.Err()
}

// Sitting is a run of plays with no long silence between them.
type Sitting struct {
	// StartMs is when the first play began and EndMs when the last stopped.
	StartMs int64 `json:"start_ms"`
	EndMs   int64 `json:"end_ms"`
	// Stat is the plays in it and the time they lasted, which is less than
	// EndMs - StartMs by the silences.
	Stat
}

// Sittings splits the plays f selects into sittings, oldest first: a play
// joins the sitting before it when it starts no more than gap after the last
// one stopped. A play that overlaps another, from a second device, extends
// the sitting without ending it.
func (s *Store) Sittings(f Filter, gap time.Duration) ([]Sitting, error) {
	where, args := f.where()
	rows, err := s.db.Query(
		`SELECT p.played_at_ms, p.ms_played FROM plays p WHERE `+where+` ORDER BY p.played_at_ms, p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("history: sittings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Sitting
	for rows.Next() {
		var at, ms int64
		if err := rows.Scan(&at, &ms); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || at-out[n-1].EndMs > gap.Milliseconds() {
			out = append(out, Sitting{StartMs: at, EndMs: at})
		}
		cur := &out[len(out)-1]
		cur.EndMs = max(cur.EndMs, at+ms)
		cur.add(ms)
	}
	return out, rows.Err()
}

// Longest is the sitting with the most listening in it, the earliest of
// equals. ok is false when there are none.
func Longest(sittings []Sitting) (longest Sitting, ok bool) {
	for _, s := range sittings {
		if !ok || s.Ms > longest.Ms {
			longest, ok = s, true
		}
	}
	return longest, ok
}
