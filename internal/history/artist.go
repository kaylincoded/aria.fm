package history

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ArtistQuery asks for one artist's page in Stats (aria.fm-zb1b): what the
// listener's plays of it came to in a range, and which of its tracks and
// albums they were.
type ArtistQuery struct {
	// ArtistRef names the artist. Its plays are all it is credited on,
	// features included.
	ArtistRef string
	Range     Range
	By        Order
	// Tracks and Albums are how many of each to return; <= 0 means 50.
	Tracks, Albums int
	// Now and Loc place the months, as a genre's are, and the year the
	// artist's rank is of. A nil Loc is UTC.
	Now time.Time
	Loc *time.Location
}

// ArtistPage answers it.
type ArtistPage struct {
	// Name is the artist's name as the latest of its plays credits it,
	// whatever the range: a page has a name to stand under even for a
	// period with none of its plays.
	Name string `json:"name"`
	// Totals is the artist's counted plays in the range.
	Totals Totals    `json:"totals"`
	Tracks []TopItem `json:"tracks"`
	Albums []TopItem `json:"albums"`
	// Own is every play of the artist whatever the range: when the first
	// was, and its place among artists this year.
	Own Own `json:"own"`
	// Months is the artist month by month, the oldest first and Now's
	// last, whatever the range.
	Months [GenreMonths]Stat `json:"months"`
}

// Artist answers q.
func (s *Store) Artist(q ArtistQuery) (ArtistPage, error) {
	var out ArtistPage
	var err error
	fail := func(what string) (ArtistPage, error) {
		return ArtistPage{}, fmt.Errorf("history: artist %s: %w", what, err)
	}
	if q.ArtistRef == "" {
		return out, nil
	}
	err = s.db.QueryRow(
		`SELECT pa.artist_name FROM play_artists pa JOIN plays p ON p.id = pa.play_id
		 WHERE pa.artist_ref = ? ORDER BY p.played_at_ms DESC, p.id DESC LIMIT 1`, q.ArtistRef).Scan(&out.Name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fail("name")
	}
	f := q.Range.Filter()
	f.ArtistRef = q.ArtistRef
	if out.Totals, err = s.Totals(f); err != nil {
		return fail("totals")
	}
	if out.Tracks, err = s.TopTracks(f, q.By, q.Tracks, 0); err != nil {
		return fail("tracks")
	}
	if out.Albums, err = s.TopAlbums(f, q.By, q.Albums, 0); err != nil {
		return fail("albums")
	}
	loc := q.Loc
	if loc == nil {
		loc = time.UTC
	}
	now := q.Now.In(loc)
	year := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
	if out.Own, err = s.Own(OwnQuery{ArtistRef: q.ArtistRef, YearFromMs: year.UnixMilli()}); err != nil {
		return fail("own")
	}
	if out.Months, err = s.months(Filter{ArtistRef: q.ArtistRef}, q.Now, loc); err != nil {
		return fail("months")
	}
	return out, nil
}
