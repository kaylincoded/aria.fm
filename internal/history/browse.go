package history

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Cursor is a place in the history, newest first: the play a page ended on.
// The zero Cursor is the top. It names the play's id as well as its start,
// because an import can hold two plays that start in the same millisecond
// and a page boundary between them must lose neither (aria.fm-wl67.16).
type Cursor struct {
	Ms int64 `json:"ms"`
	ID int64 `json:"id"`
}

// CursorAt is the cursor of a play: Find called with it continues after p.
func CursorAt(p Play) Cursor { return Cursor{Ms: p.PlayedAtMs, ID: p.ID} }

// Query asks for one page of the history.
type Query struct {
	Filter
	// Text narrows the page to plays whose track, artists or album hold
	// every word of it. Case and accents do not matter.
	Text string
	// Limit is the page size; <= 0 means 50.
	Limit int
	// After is where the page before ended.
	After Cursor
}

// findChunk is how many rows a text search reads at a time while it looks
// for enough matches to fill a page.
const findChunk = 500

// Find returns one page of the plays q selects, newest first. next is the
// cursor of the last play returned, and more says whether anything follows.
func (s *Store) Find(q Query) (plays []Play, next Cursor, more bool, err error) {
	limit := pageSize(q.Limit)
	words := strings.Fields(fold(q.Text))
	where, args := q.Filter.where()
	at := q.After
	chunk := limit + 1
	if len(words) > 0 {
		chunk = max(chunk, findChunk)
	}
	for {
		cond, cargs := where, args
		if at != (Cursor{}) {
			cond += " AND (p.played_at_ms, p.id) < (?, ?)"
			cargs = append(append([]any{}, args...), at.Ms, at.ID)
		}
		rows, qerr := s.db.Query(
			`SELECT `+playColumnsOf("p")+` FROM plays p WHERE `+cond+`
			 ORDER BY p.played_at_ms DESC, p.id DESC LIMIT ?`, append(cargs, chunk)...)
		if qerr != nil {
			return nil, Cursor{}, false, fmt.Errorf("history: find: %w", qerr)
		}
		page, serr := s.scan(rows)
		if serr != nil {
			return nil, Cursor{}, false, serr
		}
		for _, p := range page {
			if !holdsAll(p, words) {
				continue
			}
			if len(plays) == limit {
				return plays, CursorAt(plays[limit-1]), true, nil
			}
			plays = append(plays, p)
		}
		if len(page) < chunk {
			break
		}
		at = CursorAt(page[len(page)-1])
	}
	if len(plays) > 0 {
		next = CursorAt(plays[len(plays)-1])
	}
	return plays, next, false, nil
}

// playColumnsOf is playColumns with every column read from the given alias.
func playColumnsOf(alias string) string {
	cols := strings.Split(playColumns, ",")
	for i, c := range cols {
		cols[i] = alias + "." + strings.TrimSpace(c)
	}
	return strings.Join(cols, ", ")
}

// holdsAll reports whether every word is somewhere in the play's names.
func holdsAll(p Play, words []string) bool {
	if len(words) == 0 {
		return true
	}
	var b strings.Builder
	b.WriteString(p.TrackName)
	b.WriteByte('\n')
	b.WriteString(p.AlbumName)
	for _, a := range p.Artists {
		b.WriteByte('\n')
		b.WriteString(a.Name)
	}
	hay := fold(b.String())
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// fold lowers s and drops its accents, so "bjork" finds "Björk".
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
