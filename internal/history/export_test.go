package history

import (
	"bytes"
	"encoding/csv"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// aria.fm-wl67.16.

// everything is every play of s, oldest first, without the row ids, which
// belong to the database and not to the play.
func everything(t *testing.T, s *Store) []Play {
	t.Helper()
	var out []Play
	if err := s.walk(func(p Play) error {
		p.ID = 0
		out = append(out, p)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// exportFixture is statsFixture's eight imported plays, whose shuffle and
// skip are unknown, and one from the app with every field filled and a
// name that needs quoting.
func exportFixture(t *testing.T) *Store {
	t.Helper()
	s := statsFixture(t)
	full := play("nine", ny(2026, 3, 11, 9, 0))
	full.TrackName = `Hello, "World"`
	if _, err := s.Record(full); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnExportImportedElsewhereIsTheSameHistory(t *testing.T) {
	src := exportFixture(t)
	var file bytes.Buffer
	n, err := src.Export(&file)
	if err != nil || n != 9 {
		t.Fatalf("export: %d plays err=%v", n, err)
	}
	text := file.String()

	dst := open(t)
	read, added, err := dst.Import(strings.NewReader(text))
	if err != nil || read != 9 || added != 9 {
		t.Fatalf("import: read %d added %d err=%v", read, added, err)
	}
	if got, want := everything(t, dst), everything(t, src); !reflect.DeepEqual(got, want) {
		t.Errorf("the imported history differs:\n got %+v\nwant %+v", got, want)
	}
	// The same file again adds nothing, there and at home.
	for name, s := range map[string]*Store{"the copy": dst, "the source": src} {
		read, added, err := s.Import(strings.NewReader(text))
		if err != nil || read != 9 || added != 0 {
			t.Errorf("again into %s: read %d added %d err=%v", name, read, added, err)
		}
		if n, _ := s.Count(); n != 9 {
			t.Errorf("%s now holds %d plays", name, n)
		}
	}
}

func TestTheExportIsOldestFirstUnderAHeader(t *testing.T) {
	var file bytes.Buffer
	if _, err := exportFixture(t).Export(&file); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(file.String(), "\n"), "\n")
	if len(lines) != 10 || lines[0] != `{"format":"aria.fm history","version":1}` {
		t.Fatalf("%d lines, first %q", len(lines), lines[0])
	}
	// Play 7 started at 23:00 on New Year's Eve in New York.
	for _, want := range []string{`"played_at":"2026-01-01T04:00:00Z"`, `"track_name":"four"`, `"shuffle":null`, `"skipped":null`} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("the oldest play lacks %s: %s", want, lines[1])
		}
	}
	for _, want := range []string{`"track_name":"Hello, \"World\""`, `"shuffle":true`, `"skipped":false`} {
		if !strings.Contains(lines[9], want) {
			t.Errorf("the newest play lacks %s: %s", want, lines[9])
		}
	}
	if strings.Contains(file.String(), `"id"`) {
		t.Error("the export carries database row ids")
	}
}

func TestAnEmptyHistoryExportsItsHeaderAndImportsAsNothing(t *testing.T) {
	var file bytes.Buffer
	if n, err := open(t).Export(&file); err != nil || n != 0 || file.String() != "{\"format\":\"aria.fm history\",\"version\":1}\n" {
		t.Fatalf("export: %d %q err=%v", n, file.String(), err)
	}
	if read, added, err := open(t).Import(&file); err != nil || read != 0 || added != 0 {
		t.Errorf("import: read %d added %d err=%v", read, added, err)
	}
}

func TestExportCSV(t *testing.T) {
	var file bytes.Buffer
	n, err := exportFixture(t).ExportCSV(&file)
	if err != nil || n != 9 {
		t.Fatalf("export: %d plays err=%v", n, err)
	}
	rows, err := csv.NewReader(&file).ReadAll()
	if err != nil || len(rows) != 10 {
		t.Fatalf("%d rows err=%v", len(rows), err)
	}
	if !reflect.DeepEqual(rows[0], csvHeader) {
		t.Errorf("header %v", rows[0])
	}
	cell := func(row []string, name string) string {
		for i, h := range csvHeader {
			if h == name {
				return row[i]
			}
		}
		t.Fatalf("no column %s", name)
		return ""
	}
	oldest, newest := rows[1], rows[9]
	for name, want := range map[string]string{
		"played_at": "2026-01-01T04:00:00Z", "ms_played": "60000", "track": "four", "artists": "B", "album": "Z",
		"skipped": "", "shuffle": "", "source": "import", "track_ref": "track:four",
	} {
		if got := cell(oldest, name); got != want {
			t.Errorf("oldest %s = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"track": `Hello, "World"`, "artists": "A; B", "skipped": "false", "shuffle": "true",
		"context_kind": "playlist", "duration_ms": "210000", "isrc": "ZZ0000000001",
	} {
		if got := cell(newest, name); got != want {
			t.Errorf("newest %s = %q, want %q", name, got, want)
		}
	}
}

func TestAnExportLargerThanOneChunkIsWhole(t *testing.T) {
	src := crowd(t)
	var file bytes.Buffer
	if n, err := src.Export(&file); err != nil || n != 1200 {
		t.Fatalf("export: %d err=%v", n, err)
	}
	dst := open(t)
	if read, added, err := dst.Import(&file); err != nil || read != 1200 || added != 1200 {
		t.Fatalf("import: read %d added %d err=%v", read, added, err)
	}
	if got, want := everything(t, dst), everything(t, src); !reflect.DeepEqual(got, want) {
		t.Error("the imported crowd differs from the exported one")
	}
}

func TestImportRefusesWhatExportDidNotWriteAndStoresNoneOfIt(t *testing.T) {
	const header = `{"format":"aria.fm history","version":1}` + "\n"
	const good = `{"uuid":"u1","source":"app","provider":"test","played_at_ms":1767000000000,"ms_played":1000,"track_ref":"track:a","track_name":"a","artists":[]}` + "\n"
	for _, c := range []struct {
		name, file string
		not        bool   // want ErrNotAnExport
		mentions   string // or an error that says this
	}{
		{"an empty file", "", true, ""},
		{"some other file", "ts,track\n2026,one\n", true, ""},
		{"some other JSON", `{"format":"something else","version":1}` + "\n" + good, true, ""},
		{"a play with no header", good, true, ""},
		{"a newer version", `{"format":"aria.fm history","version":2}` + "\n" + good, false, "version 2"},
		{"a broken line", header + good + "{not json\n", false, "line 3"},
		{"a play with no track", header + good + `{"source":"app","provider":"test","played_at_ms":5}` + "\n", false, "line 3"},
	} {
		s := open(t)
		read, added, err := s.Import(strings.NewReader(c.file))
		switch {
		case err == nil:
			t.Errorf("%s: imported, read %d added %d", c.name, read, added)
		case c.not && !errors.Is(err, ErrNotAnExport):
			t.Errorf("%s: %v, want ErrNotAnExport", c.name, err)
		case !c.not && !strings.Contains(err.Error(), c.mentions):
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.mentions)
		}
		if n, _ := s.Count(); n != 0 {
			t.Errorf("%s: %d plays were stored", c.name, n)
		}
	}
	// The header and the good line alone are fine; blank lines are skipped.
	if read, added, err := open(t).Import(strings.NewReader(header + "\n" + good + "\n")); err != nil || read != 1 || added != 1 {
		t.Errorf("a good file: read %d added %d err=%v", read, added, err)
	}
}
