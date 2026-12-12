package history

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// CountedMs is how long a stream must last to count as a play in the stats:
// thirty seconds, the rule streaming services use themselves. It is applied
// when reading, so the history keeps shorter streams and the rule can change
// without losing anything (aria.fm-wl67.14).
const CountedMs = 30_000

// Filter selects the plays a stats query is about.
type Filter struct {
	// FromMs and ToMs bound the start of the play: [FromMs, ToMs), unix
	// milliseconds. A zero ToMs means no upper bound.
	FromMs, ToMs int64
	// MinMsPlayed drops shorter streams. Pass CountedMs for stats; zero
	// keeps every row.
	MinMsPlayed int64
	// TrackRef, ArtistRef and AlbumRef narrow the query to one item. An
	// artist matches every play it is credited on, features included.
	TrackRef, ArtistRef, AlbumRef string
	// TrackRefs narrows the query to a list of tracks, a playlist's for
	// one. Nil does not narrow; an empty list selects nothing, which is
	// what an empty playlist has been played (aria.fm-wl67.17).
	TrackRefs []string
	// Genre narrows the query to the plays that count for one genre: the
	// plays an artist filed under it is credited on (aria.fm-wl67.12).
	Genre string
}

// where is f as a SQL condition on plays aliased p, and its arguments.
func (f Filter) where() (string, []any) {
	cond := []string{"p.played_at_ms >= ?", "p.ms_played >= ?"}
	args := []any{f.FromMs, f.MinMsPlayed}
	if f.ToMs > 0 {
		cond = append(cond, "p.played_at_ms < ?")
		args = append(args, f.ToMs)
	}
	if f.TrackRef != "" {
		cond = append(cond, "p.track_ref = ?")
		args = append(args, f.TrackRef)
	}
	if f.TrackRefs != nil {
		if len(f.TrackRefs) == 0 {
			cond = append(cond, "0")
		} else {
			cond = append(cond, "p.track_ref IN (?"+strings.Repeat(",?", len(f.TrackRefs)-1)+")")
			for _, ref := range f.TrackRefs {
				args = append(args, ref)
			}
		}
	}
	if f.AlbumRef != "" {
		cond = append(cond, "p.album_ref = ?")
		args = append(args, f.AlbumRef)
	}
	if f.ArtistRef != "" {
		cond = append(cond, "EXISTS (SELECT 1 FROM play_artists x WHERE x.play_id = p.id AND x.artist_ref = ?)")
		args = append(args, f.ArtistRef)
	}
	if f.Genre != "" {
		cond = append(cond, `EXISTS (SELECT 1 FROM play_artists y JOIN artist_genres yg ON yg.artist_ref = y.artist_ref
			WHERE y.play_id = p.id AND y.artist_ref != '' AND yg.genre = ?)`)
		args = append(args, f.Genre)
	}
	return strings.Join(cond, " AND "), args
}

// Stat is a number of plays and the time they lasted.
type Stat struct {
	Count int   `json:"count"`
	Ms    int64 `json:"ms"`
}

func (s *Stat) add(ms int64) {
	s.Count++
	s.Ms += ms
}

// Totals is how much was played, and how many different things.
type Totals struct {
	Stat
	Tracks  int `json:"tracks"`
	Artists int `json:"artists"`
	Albums  int `json:"albums"`
}

// A row whose source gave no ref for an artist or album is grouped by its
// name instead, so an import that only has names still adds up.
const (
	artistKey = `CASE WHEN pa.artist_ref != '' THEN pa.artist_ref ELSE 'name:' || lower(pa.artist_name) END`
	albumKey  = `CASE WHEN p.album_ref != '' THEN p.album_ref ELSE 'name:' || lower(p.album_name) END`
)

// Totals counts the plays f selects.
func (s *Store) Totals(f Filter) (Totals, error) {
	where, args := f.where()
	var t Totals
	err := s.db.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(p.ms_played), 0), COUNT(DISTINCT p.track_ref),
		        COUNT(DISTINCT CASE WHEN p.album_ref != '' OR p.album_name != '' THEN `+albumKey+` END)
		 FROM plays p WHERE `+where, args...).Scan(&t.Count, &t.Ms, &t.Tracks, &t.Albums)
	if err != nil {
		return Totals{}, fmt.Errorf("history: totals: %w", err)
	}
	err = s.db.QueryRow(
		`SELECT COUNT(DISTINCT `+artistKey+`)
		 FROM plays p JOIN play_artists pa ON pa.play_id = p.id
		 WHERE (pa.artist_ref != '' OR pa.artist_name != '') AND `+where, args...).Scan(&t.Artists)
	if err != nil {
		return Totals{}, fmt.Errorf("history: totals: %w", err)
	}
	return t, nil
}

// Order is what a top list is ranked by.
type Order int

const (
	ByCount Order = iota // most plays first
	ByTime               // most listening time first
)

func (o Order) sql() string {
	if o == ByTime {
		return "ms DESC, n DESC, last DESC"
	}
	return "n DESC, ms DESC, last DESC"
}

// TopItem is one row of a top list.
type TopItem struct {
	// Ref is the item's ref, empty when the history only has its name.
	Ref  string `json:"ref"`
	Name string `json:"name"`
	// Artists is filled for tracks: the credits of the most recent play.
	Artists []Artist `json:"artists,omitempty"`
	// AlbumRef, AlbumName and DurationMs are filled for tracks too, from
	// the same play: enough to draw the track's row and find its cover.
	AlbumRef   string `json:"album_ref,omitempty"`
	AlbumName  string `json:"album_name,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	Stat
	// LastMs is when the item was last played.
	LastMs int64 `json:"last_ms"`
}

// TopTracks ranks the tracks among the plays f selects. limit <= 0 means 50.
func (s *Store) TopTracks(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	where, args := f.where()
	return s.tracks("top tracks",
		`SELECT `+trackColumns+`
		 FROM plays p WHERE `+where+`
		 GROUP BY p.track_ref ORDER BY `+by.sql()+`, p.track_ref LIMIT ? OFFSET ?`,
		append(args, pageSize(limit), max(offset, 0)))
}

// trackColumns is what a query for a list of tracks selects, grouped by
// p.track_ref.
const trackColumns = `p.track_ref, p.track_name, p.id, p.album_ref, p.album_name, p.duration_ms,
		        COUNT(*) AS n, SUM(p.ms_played) AS ms, MAX(p.played_at_ms) AS last`

// tracks runs a query for a list of tracks and adds each one's credits.
// With one MAX() in the list, SQLite takes the bare columns from the row
// that holds the maximum: the name and id of the latest play.
func (s *Store) tracks(what, query string, args []any) ([]TopItem, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("history: %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []TopItem
	var ids []any
	index := map[int64]int{}
	for rows.Next() {
		var it TopItem
		var id int64
		if err := rows.Scan(&it.Ref, &it.Name, &id, &it.AlbumRef, &it.AlbumName, &it.DurationMs, &it.Count, &it.Ms, &it.LastMs); err != nil {
			return nil, err
		}
		index[id] = len(out)
		ids = append(ids, id)
		out = append(out, it)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return nil, err
	}
	arows, err := s.db.Query(
		`SELECT play_id, artist_ref, artist_name FROM play_artists
		 WHERE play_id IN (?`+strings.Repeat(",?", len(ids)-1)+`) ORDER BY play_id, position`, ids...)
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
		out[index[id]].Artists = append(out[index[id]].Artists, a)
	}
	return out, arows.Err()
}

// TopArtists ranks the artists among the plays f selects. A play counts for
// every artist credited on it.
func (s *Store) TopArtists(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	where, args := f.where()
	return s.top("top artists",
		`SELECT `+artistKey+` AS k, pa.artist_ref, pa.artist_name, COUNT(*) AS n, SUM(p.ms_played) AS ms, MAX(p.played_at_ms) AS last
		 FROM plays p JOIN play_artists pa ON pa.play_id = p.id
		 WHERE (pa.artist_ref != '' OR pa.artist_name != '') AND `+where+`
		 GROUP BY k ORDER BY `+by.sql()+`, k LIMIT ? OFFSET ?`,
		append(args, pageSize(limit), max(offset, 0)))
}

// TopAlbums ranks the albums among the plays f selects.
func (s *Store) TopAlbums(f Filter, by Order, limit, offset int) ([]TopItem, error) {
	where, args := f.where()
	return s.top("top albums",
		`SELECT `+albumKey+` AS k, p.album_ref, p.album_name, COUNT(*) AS n, SUM(p.ms_played) AS ms, MAX(p.played_at_ms) AS last
		 FROM plays p
		 WHERE (p.album_ref != '' OR p.album_name != '') AND `+where+`
		 GROUP BY k ORDER BY `+by.sql()+`, k LIMIT ? OFFSET ?`,
		append(args, pageSize(limit), max(offset, 0)))
}

func (s *Store) top(what, query string, args []any) ([]TopItem, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("history: %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []TopItem
	for rows.Next() {
		var it TopItem
		var key string
		if err := rows.Scan(&key, &it.Ref, &it.Name, &it.Count, &it.Ms, &it.LastMs); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func pageSize(limit int) int {
	if limit <= 0 {
		return 50
	}
	return limit
}

// DateStats is when the listening happened, by the clock and the calendar of
// one time zone. A play belongs where it started.
type DateStats struct {
	Hours     [24]Stat     `json:"hours"`      // 0 is midnight to 1 am
	Weekdays  [7]Stat      `json:"weekdays"`   // 0 is Sunday
	MonthDays [31]Stat     `json:"month_days"` // 0 is the 1st
	Months    [12]Stat     `json:"months"`     // 0 is January
	Years     map[int]Stat `json:"years"`
}

// Day is one calendar day's listening.
type Day struct {
	Date string `json:"date"` // YYYY-MM-DD in the time zone asked for
	Stat
}

// PerDay is the listening of each day, and the average day.
type PerDay struct {
	// Days has one entry per calendar day from the first day with a play
	// to the last, days with nothing played included.
	Days []Day `json:"days"`
	// AverageCount and AverageMs are over all of Days: a quiet day lowers
	// the average, which is what "per day" means.
	AverageCount float64 `json:"average_count"`
	AverageMs    float64 `json:"average_ms"`
}

// DateStats buckets the plays f selects by hour, weekday, day of the month,
// month and year in loc. A nil loc is UTC.
func (s *Store) DateStats(f Filter, loc *time.Location) (DateStats, error) {
	out := DateStats{Years: map[int]Stat{}}
	err := s.each(f, loc, func(at time.Time, ms int64) {
		out.Hours[at.Hour()].add(ms)
		out.Weekdays[at.Weekday()].add(ms)
		out.MonthDays[at.Day()-1].add(ms)
		out.Months[at.Month()-1].add(ms)
		y := out.Years[at.Year()]
		y.add(ms)
		out.Years[at.Year()] = y
	})
	return out, err
}

// PerDay is the plays f selects, day by day in loc. A nil loc is UTC.
func (s *Store) PerDay(f Filter, loc *time.Location) (PerDay, error) {
	if loc == nil {
		loc = time.UTC
	}
	byDay := map[string]Stat{}
	var first, last time.Time
	err := s.each(f, loc, func(at time.Time, ms int64) {
		if first.IsZero() || at.Before(first) {
			first = at
		}
		if at.After(last) {
			last = at
		}
		key := at.Format(time.DateOnly)
		d := byDay[key]
		d.add(ms)
		byDay[key] = d
	})
	if err != nil || first.IsZero() {
		return PerDay{}, err
	}
	var out PerDay
	var total Stat
	// Step by calendar date, not by 24 hours: a day with a clock change is
	// 23 or 25 hours long.
	end := last.Format(time.DateOnly)
	for d := time.Date(first.Year(), first.Month(), first.Day(), 12, 0, 0, 0, loc); ; d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		st := byDay[key]
		out.Days = append(out.Days, Day{Date: key, Stat: st})
		total.Count += st.Count
		total.Ms += st.Ms
		if key >= end {
			break
		}
	}
	n := float64(len(out.Days))
	out.AverageCount = float64(total.Count) / n
	out.AverageMs = float64(total.Ms) / n
	return out, nil
}

// each calls fn with the start, in loc, and the length of every play f
// selects. Bucketing happens here and not in SQL because SQLite knows one
// time zone, the process's, and has no rules for any other.
func (s *Store) each(f Filter, loc *time.Location, fn func(at time.Time, ms int64)) error {
	if loc == nil {
		loc = time.UTC
	}
	where, args := f.where()
	rows, err := s.db.Query(`SELECT p.played_at_ms, p.ms_played FROM plays p WHERE `+where, args...)
	if err != nil {
		return fmt.Errorf("history: date stats: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var at, ms int64
		if err := rows.Scan(&at, &ms); err != nil {
			return err
		}
		fn(time.UnixMilli(at).In(loc), ms)
	}
	return rows.Err()
}

// SortedYears is the years of d in order, for callers that draw them.
func (d DateStats) SortedYears() []int {
	years := make([]int, 0, len(d.Years))
	for y := range d.Years {
		years = append(years, y)
	}
	sort.Ints(years)
	return years
}
