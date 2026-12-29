package history

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// aria.fm-wl67.5. The rows here have the shape of a real export; what they
// say is made up.

func streamRow(ts string, ms int, track, name, more string) string {
	if track != "null" {
		track = `"` + track + `"`
	}
	return `{"ts":"` + ts + `","platform":"ios","ms_played":` + strconv.Itoa(ms) + `,"conn_country":"US","ip_addr":"192.0.2.1",` +
		`"master_metadata_track_name":"` + name + `","master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Album",` +
		`"spotify_track_uri":` + track + `,"episode_name":null,"reason_start":"trackdone","reason_end":"fwdbtn","offline":null` + more + `}`
}

func write(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func ms(t *testing.T, at string) int64 {
	t.Helper()
	v, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	return v.UnixMilli()
}

const trackA, trackB = "test:track:a", "test:track:b"

func TestAStreamIsDatedByItsStart(t *testing.T) {
	path := write(t, "Streaming_History_Audio_2024.json", "\xef\xbb\xbf["+
		streamRow("2024-05-01T10:03:00Z", 180_000, trackA, "A", `,"shuffle":true,"skipped":null`)+"]")
	st, err := ReadStreams([]string{path}, "p")
	if err != nil || len(st.Plays) != 1 {
		t.Fatalf("%+v, %v", st, err)
	}
	want := Play{
		Source: SourceImport, Provider: "p", PlayedAtMs: ms(t, "2024-05-01T10:00:00Z"), MsPlayed: 180_000,
		TrackRef: trackA, TrackName: "A", Artists: []Artist{{Name: "Artist"}}, AlbumName: "Album",
		ReasonStart: "trackdone", ReasonEnd: "fwdbtn", Shuffle: Known(true),
	}
	if !reflect.DeepEqual(st.Plays[0], want) {
		t.Errorf("got  %+v\nwant %+v", st.Plays[0], want)
	}
}

func TestWhatIsNotAPlayIsCountedAndLeftOut(t *testing.T) {
	path := write(t, "x.json", "["+strings.Join([]string{
		streamRow("2024-05-01 10:03:00", 1000, trackA, "A", ""), // the older form of ts
		streamRow("2024-05-01T10:04:00Z", 999, trackA, "A", ""),
		streamRow("2024-05-01T10:05:00Z", 60_000, "null", "", ""),
		streamRow("2024-05-01T10:06:00Z", 60_000, "test:local:x", "Mine", ""),
		streamRow("yesterday", 60_000, trackA, "A", ""),
		`{"ts":"2024-05-01T10:07:00Z","ms_played":"long"}`,
		streamRow("2024-05-01T10:09:00Z", 60_000, trackB, "B", ""),
	}, ",")+"]")
	st, err := ReadStreams([]string{path}, "p")
	if err != nil || len(st.Plays) != 2 || st.Short != 1 || st.Other != 2 || st.Unread != 2 {
		t.Errorf("plays %d short %d other %d unread %d, %v; want 2 1 2 2", len(st.Plays), st.Short, st.Other, st.Unread, err)
	}
}

func TestAZipAndItsFolderReadTheSame(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"Extended Streaming History/Streaming_History_Audio_2023.json": "[" + streamRow("2023-05-01T10:00:00Z", 60_000, trackB, "B", "") + "]",
		"Extended Streaming History/endsong_0.json":                    "[" + streamRow("2022-05-01T10:00:00Z", 60_000, trackA, "A", "") + "]",
		"Extended Streaming History/ReadMeFirst.pdf":                   "%PDF",
		"Extended Streaming History/Userdata.json":                     `{"not":"streams"}`,
	}
	zipped := filepath.Join(t.TempDir(), "my_data.ZIP")
	out, err := os.Create(zipped)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(out)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
	a, errA := ReadStreams([]string{zipped}, "p")
	b, errB := ReadStreams([]string{dir}, "p")
	if errA != nil || errB != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("zip %+v %v\nfolder %+v %v", a, errA, b, errB)
	}
	if len(a.Plays) != 2 || a.Plays[0].TrackRef != trackA {
		t.Errorf("want both files' plays, oldest first: %+v", a.Plays)
	}
}

// Both packages can be asked for at once, so both can be handed over at
// once: the one that can't be imported doesn't keep the other out.
func TestAccountDataBesideTheHistoryIsPassedOver(t *testing.T) {
	account := write(t, "StreamingHistory_music_0.json", `[{"endTime":"2024-05-01 10:03","artistName":"X","trackName":"Y","msPlayed":60000}]`)
	history := write(t, "Streaming_History_Audio_2024.json", "["+streamRow("2024-05-01T10:03:00Z", 60_000, trackA, "A", "")+"]")
	for _, paths := range [][]string{{account, history}, {history, account}} {
		if st, err := ReadStreams(paths, "p"); err != nil || len(st.Plays) != 1 || st.Unread != 0 {
			t.Errorf("%v: %+v, %v", paths, st, err)
		}
	}
}

func TestFilesThatAreNotAStreamingHistorySaySo(t *testing.T) {
	row := streamRow("2024-05-01T10:03:00Z", 60_000, trackA, "A", "")
	for name, c := range map[string]struct {
		file, text string
		want       error
	}{
		"account data": {"StreamingHistory_music_0.json", `[{"endTime":"2024-05-01 10:03","artistName":"X","trackName":"Y","msPlayed":60000}]`, ErrAccountData},
		"an object":    {"a.json", `{"a":1}`, ErrNoStreams},
		"other list":   {"a.json", `[{"a":1}]`, ErrNoStreams},
		"empty list":   {"a.json", `[]`, ErrNoStreams},
		"empty":        {"a.json", ``, ErrNoStreams},
		"not a zip":    {"a.zip", `hello`, zip.ErrFormat},
	} {
		if st, err := ReadStreams([]string{write(t, c.file, c.text)}, "p"); !errors.Is(err, c.want) || len(st.Plays) != 0 {
			t.Errorf("%s: %+v, %v; want %v", name, st, err, c.want)
		}
	}
	if _, err := ReadStreams([]string{t.TempDir()}, "p"); !errors.Is(err, ErrNoStreams) {
		t.Errorf("an empty folder: %v", err)
	}
	// Cut short, it names the file and gives no plays of it.
	st, err := ReadStreams([]string{write(t, "cut.json", "["+row+",{\"ts\":")}, "p")
	if err == nil || !strings.Contains(err.Error(), "cut.json") || len(st.Plays) != 0 {
		t.Errorf("a file cut short: %+v, %v", st, err)
	}
}

func TestImportingAddsWhatIsMissing(t *testing.T) {
	s := open(t)
	at := ms(t, "2024-05-01T10:00:00Z")
	own := func(ref string, at int64) Play {
		return Play{Source: SourceApp, Provider: "p", TrackRef: ref, PlayedAtMs: at, MsPlayed: 61_000, AlbumRef: "album:x"}
	}
	in := func(ref string, at int64) Play {
		return Play{Source: SourceImport, Provider: "p", TrackRef: ref, PlayedAtMs: at, MsPlayed: 60_000}
	}
	if _, err := s.RecordBatch([]Play{own(trackA, at), own(trackB, at+1_000_000)}); err != nil {
		t.Fatal(err)
	}
	st := Streams{Unread: 3, Plays: []Play{
		in(trackA, at+importSameMs),             // the play aria.fm recorded
		in(trackB, at+importSameMs),             // another track
		in(trackA, at+importSameMs+1),           // the same track again: the record above is spoken for
		in(trackB, at+1_000_000-20_000),         // one of these two is the record,
		in(trackB, at+1_000_000-10_000),         // and the other was not recorded
		in(trackB, at+1_000_000+importSameMs+1), // too far from its record to be it
	}}
	want := ImportResult{Read: 6, Added: 4, FirstMs: at + importSameMs, LastMs: at + 1_000_000 + importSameMs + 1, Unread: 3}
	if got, err := s.ImportStreams(st); err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	// aria.fm's own record is the one kept.
	if p, ok, err := s.Near("p", trackA, at, 0); err != nil || !ok || p.Source != SourceApp {
		t.Errorf("the recorded play: %+v %v %v", p, ok, err)
	}
	want.Added = 0
	if got, err := s.ImportStreams(st); err != nil || got != want {
		t.Errorf("again: %+v, %v; want %+v", got, err, want)
	}
	im, err := s.Imported()
	if err != nil || im.Plays != 4 || im.FirstMs != at+importSameMs || im.AtMs < time.Now().Add(-time.Minute).UnixMilli() {
		t.Errorf("imported: %+v, %v", im, err)
	}
}

func TestDetailsAreFilledInArtistByArtist(t *testing.T) {
	s := open(t)
	now := time.UnixMilli(1_700_000_000_000)
	var plays []Play
	add := func(ref, artist string, n int) {
		for range n {
			plays = append(plays, Play{Source: SourceImport, Provider: "p", TrackRef: ref, TrackName: ref, AlbumName: "Named",
				Artists: []Artist{{Name: artist}}, PlayedAtMs: int64(len(plays)+1) * 1_000_000, MsPlayed: 60_000})
		}
	}
	add("solo", "One Song", 3)
	add("x1", "Many", 2)
	add("x2", "Many", 2)
	if _, err := s.RecordBatch(plays); err != nil {
		t.Fatal(err)
	}
	queue := func(at time.Time) []string {
		t.Helper()
		refs, err := s.TracksWithoutDetails("p", at, 0)
		if err != nil {
			t.Fatal(err)
		}
		return refs
	}
	if got := queue(now); !reflect.DeepEqual(got, []string{"x1", "x2", "solo"}) {
		t.Errorf("asked in the order %v; want the most played artist's tracks together, first", got)
	}
	if err := s.SetTrackDetails("p", []string{"x1", "solo"}, []TrackDetails{{
		TrackRef: "x1", AlbumRef: "album:1", AlbumName: "Real", DurationMs: 200_000,
		Artists: []Artist{{Ref: "artist:1", Name: "Many"}, {Ref: "artist:2", Name: "Guest"}},
	}}, now); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Near("p", "x1", 4_000_000, 0)
	if err != nil || got.AlbumRef != "album:1" || got.AlbumName != "Real" || got.DurationMs != 200_000 || len(got.Artists) != 2 || got.Artists[1].Ref != "artist:2" {
		t.Errorf("filled in: %+v, %v", got, err)
	}
	if solo, _, _ := s.Near("p", "solo", 1_000_000, 0); solo.AlbumName != "Named" || len(solo.Artists) != 1 {
		t.Errorf("a track with no answer was changed: %+v", solo)
	}
	// It is not asked about again until the note is stale.
	if got := queue(now); !reflect.DeepEqual(got, []string{"x2"}) {
		t.Errorf("left to ask: %v, want x2", got)
	}
	if got := queue(now.Add(time.Second)); len(got) != 2 {
		t.Errorf("once stale: %v, want solo asked about again", got)
	}
	// The notes go with the plays.
	if err := s.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM track_details_asked`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d notes outlive the history, %v", n, err)
	}
}
