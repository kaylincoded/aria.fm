package history

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Reading the provider's "extended streaming history" (aria.fm-wl67.5): a
// zip of JSON files, each a list of streams, which the account's owner asks
// the provider for. Import reads aria.fm's own export; this reads theirs.

var (
	// ErrNoStreams is returned for files that hold no streaming history.
	ErrNoStreams = errors.New("no streaming history was found in it")
	// ErrAccountData is returned for the other package the provider sends,
	// which covers one year and does not say which track was played.
	ErrAccountData = errors.New(`this is the "Account data" package, which can't be imported; the one to use is "Extended streaming history"`)
)

const (
	// importLeastMs is the shortest stream an import keeps: what the app
	// itself records from (app.minRecordedMs).
	importLeastMs = 1000
	// importSameMs is how far apart two records of one play may start: the
	// one aria.fm made and the provider's own.
	importSameMs = 30_000
	// importChunk is how many plays one transaction stores. The app reads
	// and writes the log between them.
	importChunk = 2000
	// catalogTrack is what the ref of a catalog track has in it, and that
	// of an episode or of a file of the listener's own has not.
	catalogTrack = ":track:"
)

// Streams is a streaming history read from files, not yet stored.
type Streams struct {
	// Plays are the streams of tracks, a second or longer, oldest first.
	Plays []Play
	// Short is how many streams of tracks were under a second, Other how
	// many were not of a catalog track (podcasts, audiobooks, files of the
	// listener's own), and Unread how many could not be made sense of.
	Short, Other, Unread int
}

// ImportResult is what an import came to.
type ImportResult struct {
	// Read is how many plays the files held, and Added how many of them
	// the history did not have yet.
	Read  int `json:"read"`
	Added int `json:"added"`
	// FirstMs and LastMs are when the oldest and newest play read began.
	FirstMs int64 `json:"first_ms"`
	LastMs  int64 `json:"last_ms"`
	// Unread is how many entries could not be made sense of.
	Unread int `json:"unread"`
}

// stream is one entry of the export. It also holds where each stream was
// played from (address, country, device), which is not read.
type stream struct {
	TS          string  `json:"ts"`
	EndTime     *string `json:"endTime"` // only in the account data package
	MsPlayed    int64   `json:"ms_played"`
	Track       string  `json:"master_metadata_track_name"`
	Artist      string  `json:"master_metadata_album_artist_name"`
	Album       string  `json:"master_metadata_album_album_name"`
	TrackRef    string  `json:"spotify_track_uri"`
	ReasonStart string  `json:"reason_start"`
	ReasonEnd   string  `json:"reason_end"`
	Shuffle     *bool   `json:"shuffle"`
	Skipped     *bool   `json:"skipped"`
}

// streamTime reads the export's ts, whose form has changed over the years.
func streamTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04:05 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// add sorts one entry into what it is.
func (st *Streams) add(e stream, provider string) {
	if e.TS != "" && !strings.Contains(e.TrackRef, catalogTrack) {
		st.Other++
		return
	}
	end, ok := streamTime(e.TS)
	if !ok || end.UnixMilli() <= e.MsPlayed {
		st.Unread++
		return
	}
	if e.MsPlayed < importLeastMs {
		st.Short++
		return
	}
	p := Play{
		Source: SourceImport, Provider: provider,
		// ts is when the stream stopped; a play is dated by its start.
		PlayedAtMs: end.UnixMilli() - e.MsPlayed, MsPlayed: e.MsPlayed,
		TrackRef: e.TrackRef, TrackName: e.Track, AlbumName: e.Album,
		ReasonStart: e.ReasonStart, ReasonEnd: e.ReasonEnd,
	}
	if e.Artist != "" {
		p.Artists = []Artist{{Name: e.Artist}}
	}
	if e.Shuffle != nil {
		p.Shuffle = Known(*e.Shuffle)
	}
	if e.Skipped != nil {
		p.Skipped = Known(*e.Skipped)
	}
	st.Plays = append(st.Plays, p)
}

// readFile reads one JSON file of the export. A file that is not a list of
// objects is ErrNoStreams; one cut short or damaged is its own error.
func (st *Streams) readFile(r io.Reader, provider string) error {
	br := bufio.NewReader(r)
	if b, _ := br.Peek(3); bytes.Equal(b, []byte("\xef\xbb\xbf")) {
		_, _ = br.Discard(3)
	}
	d := json.NewDecoder(br)
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return ErrNoStreams
	}
	for d.More() {
		var e stream
		if err := d.Decode(&e); err != nil {
			var wrong *json.UnmarshalTypeError
			if errors.As(err, &wrong) {
				st.Unread++ // this entry; the decoder has moved past it
				continue
			}
			return err
		}
		if e.TS == "" && e.EndTime != nil {
			return ErrAccountData
		}
		st.add(e, provider)
	}
	_, err := d.Token()
	return err
}

// streamsFile reports whether name, inside a zip or a folder, is one of the
// export's: they have gone by several names.
func streamsFile(name string) bool {
	name = strings.ToLower(filepath.Base(filepath.FromSlash(name)))
	if !strings.HasSuffix(name, ".json") {
		return false
	}
	for _, prefix := range []string{"streaming_history", "streaminghistory", "endsong", "endvideo"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// ReadStreams reads the provider's exported history from paths: zips as they
// are sent, folders they were unpacked to, or JSON files out of them.
// Nothing is unpacked to disk.
func ReadStreams(paths []string, provider string) (Streams, error) {
	var st Streams
	files, account := 0, false
	read := func(name string, open func() (io.ReadCloser, error)) error {
		f, err := open()
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		if err := st.readFile(f, provider); err != nil {
			if errors.Is(err, ErrAccountData) {
				// Both packages can be asked for and handed over
				// together; this one matters only if it is all there is.
				account = true
				return nil
			}
			if errors.Is(err, ErrNoStreams) {
				return err
			}
			return fmt.Errorf("%s could not be read: %w", filepath.Base(filepath.FromSlash(name)), err)
		}
		files++
		return nil
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return Streams{}, err
		}
		switch {
		case info.IsDir():
			err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || !streamsFile(p) {
					return err
				}
				return read(p, func() (io.ReadCloser, error) { return os.Open(p) })
			})
		case strings.EqualFold(filepath.Ext(path), ".zip"):
			err = func() error {
				z, err := zip.OpenReader(path)
				if err != nil {
					return fmt.Errorf("%s could not be opened: %w", filepath.Base(path), err)
				}
				defer func() { _ = z.Close() }()
				for _, f := range z.File {
					if streamsFile(f.Name) {
						if err := read(f.Name, f.Open); err != nil {
							return err
						}
					}
				}
				return nil
			}()
		default:
			err = read(path, func() (io.ReadCloser, error) { return os.Open(path) })
		}
		if err != nil {
			return Streams{}, err
		}
	}
	if account && files == 0 {
		return Streams{}, ErrAccountData
	}
	if files == 0 || len(st.Plays)+st.Short+st.Other == 0 {
		return Streams{}, ErrNoStreams
	}
	sort.SliceStable(st.Plays, func(i, j int) bool { return st.Plays[i].PlayedAtMs < st.Plays[j].PlayedAtMs })
	return st, nil
}

// ImportStreams adds the plays of st the history does not have yet. A play
// aria.fm recorded itself, or read from another feed, is the same play as an
// imported one of its track that starts within importSameMs of it, and
// stands: it says more. Each stands for one imported play only. Importing
// the same files again adds nothing, and an import that is interrupted is
// finished by running it again.
func (s *Store) ImportStreams(st Streams) (ImportResult, error) {
	res := ImportResult{Read: len(st.Plays), Unread: st.Unread}
	if len(st.Plays) == 0 {
		return res, nil
	}
	res.FirstMs, res.LastMs = st.Plays[0].PlayedAtMs, st.Plays[len(st.Plays)-1].PlayedAtMs
	own, err := s.startsBetween(res.FirstMs-importSameMs, res.LastMs+importSameMs)
	if err != nil {
		return res, err
	}
	var fresh []Play
	for _, p := range st.Plays {
		key := p.Provider + " " + p.TrackRef
		near := -1
		for i, at := range own[key] {
			if gap := abs(at - p.PlayedAtMs); gap <= importSameMs && (near < 0 || gap < abs(own[key][near]-p.PlayedAtMs)) {
				near = i
			}
		}
		if near >= 0 {
			own[key] = slices.Delete(own[key], near, near+1)
			continue
		}
		fresh = append(fresh, p)
	}
	for chunk := range slices.Chunk(fresh, importChunk) {
		n, err := s.RecordBatch(chunk)
		res.Added += n
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// startsBetween is when the plays that were not imported began, by provider
// and track.
func (s *Store) startsBetween(fromMs, toMs int64) (map[string][]int64, error) {
	rows, err := s.db.Query(
		`SELECT provider, track_ref, played_at_ms FROM plays
		 WHERE source != ? AND played_at_ms BETWEEN ? AND ? ORDER BY played_at_ms`, SourceImport, fromMs, toMs)
	if err != nil {
		return nil, fmt.Errorf("history: import: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string][]int64{}
	for rows.Next() {
		var provider, ref string
		var at int64
		if err := rows.Scan(&provider, &ref, &at); err != nil {
			return nil, err
		}
		out[provider+" "+ref] = append(out[provider+" "+ref], at)
	}
	return out, rows.Err()
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
