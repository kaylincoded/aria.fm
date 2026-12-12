package history

import "fmt"

// A whole ranking, a page at a time (aria.fm-wl67.19): what the Overview
// shows the head of, read on for as long as there is more.

// TopKind names a ranking.
type TopKind string

const (
	KindArtists TopKind = "artists"
	KindTracks  TopKind = "tracks"
	KindAlbums  TopKind = "albums"
	// KindGenres ranks the genres of the artists credited on the plays
	// (aria.fm-wl67.12): its items have a name and no ref.
	KindGenres TopKind = "genres"
)

// TopQuery asks for one page of one ranking of a range's counted plays.
type TopQuery struct {
	Kind  TopKind
	Range Range
	By    Order
	// Limit <= 0 means 50.
	Limit, Offset int
}

// TopPage is that page, and how long the whole ranking is.
type TopPage struct {
	Items []TopItem `json:"items"`
	Total int       `json:"total"`
}

// Top answers q. The ranking is the Overview's: the same plays, in the
// same order, so a page that begins where the Overview's list ends
// continues it.
func (s *Store) Top(q TopQuery) (TopPage, error) {
	f := q.Range.Filter()
	var (
		out TopPage
		err error
	)
	totals, err := s.Totals(f)
	if err != nil {
		return TopPage{}, fmt.Errorf("history: top %s totals: %w", q.Kind, err)
	}
	switch q.Kind {
	case KindArtists:
		out.Total = totals.Artists
		out.Items, err = s.TopArtists(f, q.By, q.Limit, q.Offset)
	case KindTracks:
		out.Total = totals.Tracks
		out.Items, err = s.TopTracks(f, q.By, q.Limit, q.Offset)
	case KindAlbums:
		out.Total = totals.Albums
		out.Items, err = s.TopAlbums(f, q.By, q.Limit, q.Offset)
	case KindGenres:
		if out.Total, err = s.GenreCount(f); err != nil {
			return TopPage{}, err
		}
		out.Items, err = s.TopGenres(f, q.By, q.Limit, q.Offset)
	default:
		return TopPage{}, fmt.Errorf("history: no ranking of %q", q.Kind)
	}
	if err != nil {
		return TopPage{}, err
	}
	return out, nil
}
