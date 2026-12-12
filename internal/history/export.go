package history

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// The history is the listener's, so it can leave: as JSON Lines, which
// Import reads back on another machine, and as CSV for a spreadsheet
// (aria.fm-wl67.16).

const (
	exportFormat  = "aria.fm history"
	exportVersion = 1
)

// exportHeader is the first line of a JSON Lines export.
type exportHeader struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
}

// exportRow is one play in an export. It is its own type, and not Play, so
// the file's shape is a decision and not a side effect: an unknown shuffle
// or skip is null, and the start is also written as a date a person can read.
type exportRow struct {
	UUID        string   `json:"uuid"`
	Source      string   `json:"source"`
	Provider    string   `json:"provider"`
	PlayedAt    string   `json:"played_at"`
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
	Shuffle     *bool    `json:"shuffle"`
	Skipped     *bool    `json:"skipped"`
}

func rowOf(p Play) exportRow {
	opt := func(b sql.NullBool) *bool {
		if !b.Valid {
			return nil
		}
		return &b.Bool
	}
	artists := p.Artists
	if artists == nil {
		artists = []Artist{}
	}
	return exportRow{
		UUID: p.UUID, Source: p.Source, Provider: p.Provider,
		PlayedAt:   time.UnixMilli(p.PlayedAtMs).UTC().Format(time.RFC3339),
		PlayedAtMs: p.PlayedAtMs, MsPlayed: p.MsPlayed,
		TrackRef: p.TrackRef, TrackName: p.TrackName, Artists: artists,
		AlbumRef: p.AlbumRef, AlbumName: p.AlbumName, DurationMs: p.DurationMs, ISRC: p.ISRC,
		ContextRef: p.ContextRef, ContextKind: p.ContextKind,
		ReasonStart: p.ReasonStart, ReasonEnd: p.ReasonEnd,
		Shuffle: opt(p.Shuffle), Skipped: opt(p.Skipped),
	}
}

func (r exportRow) play() Play {
	opt := func(b *bool) sql.NullBool {
		if b == nil {
			return sql.NullBool{}
		}
		return Known(*b)
	}
	artists := r.Artists
	if len(artists) == 0 {
		artists = nil
	}
	return Play{
		UUID: r.UUID, Source: r.Source, Provider: r.Provider,
		PlayedAtMs: r.PlayedAtMs, MsPlayed: r.MsPlayed,
		TrackRef: r.TrackRef, TrackName: r.TrackName, Artists: artists,
		AlbumRef: r.AlbumRef, AlbumName: r.AlbumName, DurationMs: r.DurationMs, ISRC: r.ISRC,
		ContextRef: r.ContextRef, ContextKind: r.ContextKind,
		ReasonStart: r.ReasonStart, ReasonEnd: r.ReasonEnd,
		Shuffle: opt(r.Shuffle), Skipped: opt(r.Skipped),
	}
}

// walkChunk is how many plays an export holds in memory at a time.
const walkChunk = 1000

// walk calls fn with every play, oldest first.
func (s *Store) walk(fn func(Play) error) error {
	var atMs, atID int64 = -1, -1
	for {
		rows, err := s.db.Query(
			`SELECT `+playColumns+` FROM plays WHERE (played_at_ms, id) > (?, ?)
			 ORDER BY played_at_ms, id LIMIT ?`, atMs, atID, walkChunk)
		if err != nil {
			return fmt.Errorf("history: export: %w", err)
		}
		page, err := s.scan(rows)
		if err != nil {
			return err
		}
		for _, p := range page {
			if err := fn(p); err != nil {
				return err
			}
		}
		if len(page) < walkChunk {
			return nil
		}
		atMs, atID = page[len(page)-1].PlayedAtMs, page[len(page)-1].ID
	}
}

// Export writes the whole history to w as JSON Lines, oldest play first: a
// header line, then one play a line. It returns how many plays it wrote.
func (s *Store) Export(w io.Writer) (int, error) {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(exportHeader{Format: exportFormat, Version: exportVersion}); err != nil {
		return 0, err
	}
	n := 0
	err := s.walk(func(p Play) error {
		n++
		return enc.Encode(rowOf(p))
	})
	if err != nil {
		return 0, err
	}
	return n, bw.Flush()
}

var csvHeader = []string{
	"played_at", "ms_played", "track", "artists", "album", "duration_ms",
	"skipped", "shuffle", "context_kind", "context_ref", "reason_start", "reason_end",
	"source", "provider", "track_ref", "album_ref", "isrc", "uuid",
}

// ExportCSV writes the whole history to w as CSV with a header row, oldest
// play first, for a spreadsheet. Artists are joined with "; ". An unknown
// skipped or shuffle is an empty cell. It returns how many plays it wrote.
func (s *Store) ExportCSV(w io.Writer) (int, error) {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return 0, err
	}
	cell := func(b sql.NullBool) string {
		if !b.Valid {
			return ""
		}
		return strconv.FormatBool(b.Bool)
	}
	n := 0
	err := s.walk(func(p Play) error {
		n++
		names := make([]string, len(p.Artists))
		for i, a := range p.Artists {
			names[i] = a.Name
		}
		return cw.Write([]string{
			time.UnixMilli(p.PlayedAtMs).UTC().Format(time.RFC3339), strconv.FormatInt(p.MsPlayed, 10),
			p.TrackName, strings.Join(names, "; "), p.AlbumName, strconv.FormatInt(p.DurationMs, 10),
			cell(p.Skipped), cell(p.Shuffle), p.ContextKind, p.ContextRef, p.ReasonStart, p.ReasonEnd,
			p.Source, p.Provider, p.TrackRef, p.AlbumRef, p.ISRC, p.UUID,
		})
	})
	if err != nil {
		return 0, err
	}
	cw.Flush()
	return n, cw.Error()
}

// ErrNotAnExport is returned by Import for a file Export did not write.
var ErrNotAnExport = errors.New("history: not an aria.fm history export")

// importLineMax bounds one line of an import: a play is a few hundred bytes.
const importLineMax = 1 << 20

// Import reads a JSON Lines export and adds the plays this history does not
// have yet. read is how many plays the file held and added how many were
// new, so importing the same file twice adds nothing the second time. The
// file is checked whole before anything is stored: a bad line stores nothing.
func (s *Store) Import(r io.Reader) (read, added int, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), importLineMax)
	var plays []Play
	header := false
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if line == 1 {
			var h exportHeader
			if json.Unmarshal([]byte(text), &h) != nil || h.Format != exportFormat {
				return 0, 0, ErrNotAnExport
			}
			if h.Version != exportVersion {
				return 0, 0, fmt.Errorf("history: export version %d is not one this aria.fm reads (%d)", h.Version, exportVersion)
			}
			header = true
			continue
		}
		if text == "" {
			continue
		}
		var row exportRow
		if err := json.Unmarshal([]byte(text), &row); err != nil {
			return 0, 0, fmt.Errorf("history: import line %d: %w", line, err)
		}
		p := row.play()
		if p.Source == "" || p.Provider == "" || p.TrackRef == "" || p.PlayedAtMs <= 0 {
			return 0, 0, fmt.Errorf("history: import line %d: %w", line, errIncomplete)
		}
		plays = append(plays, p)
	}
	if err := sc.Err(); err != nil {
		return 0, 0, fmt.Errorf("history: import: %w", err)
	}
	if !header {
		return 0, 0, ErrNotAnExport // an empty file
	}
	added, err = s.RecordBatch(plays)
	if err != nil {
		return 0, 0, err
	}
	return len(plays), added, nil
}
