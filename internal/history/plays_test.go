package history

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testProvider = "test"

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func play(track string, atMs int64) Play {
	return Play{
		Source: SourceApp, Provider: testProvider, PlayedAtMs: atMs, MsPlayed: 200_000,
		TrackRef: "track:" + track, TrackName: track,
		Artists:  []Artist{{Ref: "artist:a", Name: "A"}, {Ref: "artist:b", Name: "B"}},
		AlbumRef: "album:x", AlbumName: "X", DurationMs: 210_000, ISRC: "ZZ0000000001",
		ContextRef: "playlist:p", ContextKind: "playlist",
		ReasonStart: "trackdone", ReasonEnd: "trackdone",
		Shuffle: Known(true), Skipped: Known(false),
	}
}

func TestAPlayComesBackAsItWentIn(t *testing.T) {
	s := open(t)
	in := play("one", 1_700_000_000_000)
	ok, err := s.Record(in)
	if err != nil || !ok {
		t.Fatalf("Record: inserted=%v err=%v", ok, err)
	}
	got, err := s.Recent(10, 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("Recent: %d rows, err=%v", len(got), err)
	}
	out := got[0]
	if out.ID == 0 || len(out.UUID) != 36 {
		t.Errorf("row has no id or uuid: id=%d uuid=%q", out.ID, out.UUID)
	}
	out.ID, out.UUID = 0, ""
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip changed the play\n in: %+v\nout: %+v", in, out)
	}
}

// A source that does not report shuffle or skipped must not be read back as
// "not shuffled, not skipped".
func TestUnknownShuffleAndSkippedStayUnknown(t *testing.T) {
	s := open(t)
	p := play("one", 1_700_000_000_000)
	p.Source, p.Shuffle, p.Skipped = SourceRecent, Play{}.Shuffle, Play{}.Skipped
	if _, err := s.Record(p); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Recent(1, 0)
	if got[0].Shuffle.Valid || got[0].Skipped.Valid {
		t.Errorf("unknown came back known: shuffle=%+v skipped=%+v", got[0].Shuffle, got[0].Skipped)
	}
}

func TestTheSamePlayArrivingAgainIsNotStoredTwice(t *testing.T) {
	s := open(t)
	p := play("one", 1_700_000_000_000)
	if ok, err := s.Record(p); err != nil || !ok {
		t.Fatalf("first: inserted=%v err=%v", ok, err)
	}
	if ok, err := s.Record(p); err != nil || ok {
		t.Fatalf("second: inserted=%v err=%v, want false and no error", ok, err)
	}
	// One millisecond later is a different play; so is another track.
	later := p
	later.PlayedAtMs++
	other := play("two", p.PlayedAtMs)
	n, err := s.RecordBatch([]Play{p, later, other})
	if err != nil || n != 2 {
		t.Fatalf("batch: inserted=%d err=%v, want 2", n, err)
	}
	if c, _ := s.Count(); c != 3 {
		t.Errorf("Count = %d, want 3", c)
	}
	// The ignored duplicate must not have left artist rows behind.
	var artists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM play_artists`).Scan(&artists); err != nil {
		t.Fatal(err)
	}
	if artists != 6 {
		t.Errorf("artist rows = %d, want 6 (two per stored play)", artists)
	}
}

func TestAnIncompletePlayIsRefusedAndNothingOfItsBatchLands(t *testing.T) {
	s := open(t)
	bad := play("two", 1_700_000_000_500)
	bad.TrackRef = ""
	if n, err := s.RecordBatch([]Play{play("one", 1_700_000_000_000), bad}); err == nil || n != 0 {
		t.Fatalf("batch with an incomplete play: inserted=%d err=%v", n, err)
	}
	if c, _ := s.Count(); c != 0 {
		t.Errorf("Count = %d after a refused batch, want 0", c)
	}
}

func TestNearFindsTheClosestStartWithinTolerance(t *testing.T) {
	s := open(t)
	base := int64(1_700_000_000_000)
	for _, at := range []int64{base, base + 40_000, base + 600_000} {
		if _, err := s.Record(play("one", at)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Record(play("two", base+30_000)); err != nil {
		t.Fatal(err)
	}

	got, ok, err := s.Near(testProvider, "track:one", base+30_000, 60_000)
	if err != nil || !ok || got.PlayedAtMs != base+40_000 {
		t.Errorf("Near = %d ok=%v err=%v, want the play at +40s", got.PlayedAtMs-base, ok, err)
	}
	if _, ok, _ := s.Near(testProvider, "track:one", base+300_000, 60_000); ok {
		t.Error("Near matched a play outside the tolerance")
	}
	if _, ok, _ := s.Near("other", "track:one", base, 60_000); ok {
		t.Error("Near matched another provider's play")
	}
}

func TestRecentPagesBackwards(t *testing.T) {
	s := open(t)
	base := int64(1_700_000_000_000)
	for i := int64(0); i < 5; i++ {
		if _, err := s.Record(play("one", base+i*1000)); err != nil {
			t.Fatal(err)
		}
	}
	page1, _ := s.Recent(2, 0)
	if len(page1) != 2 || page1[0].PlayedAtMs != base+4000 || page1[1].PlayedAtMs != base+3000 {
		t.Fatalf("first page = %v", starts(page1, base))
	}
	page2, _ := s.Recent(2, page1[1].PlayedAtMs)
	if len(page2) != 2 || page2[0].PlayedAtMs != base+2000 {
		t.Fatalf("second page = %v", starts(page2, base))
	}
	if lo, hi, ok, err := s.Span(); err != nil || !ok || lo != base || hi != base+4000 {
		t.Errorf("Span = %d..%d ok=%v err=%v", lo-base, hi-base, ok, err)
	}
}

func TestSpanOfAnEmptyHistory(t *testing.T) {
	if _, _, ok, err := open(t).Span(); ok || err != nil {
		t.Errorf("Span on empty: ok=%v err=%v", ok, err)
	}
}

func TestDeleteRangeTakesOnlyItsRangeAndItsArtists(t *testing.T) {
	s := open(t)
	base := int64(1_700_000_000_000)
	for i := int64(0); i < 4; i++ {
		if _, err := s.Record(play("one", base+i*1000)); err != nil {
			t.Fatal(err)
		}
	}
	// What a delete would take is counted first, over the same bounds.
	if n, err := s.CountRange(base+1000, base+3000); err != nil || n != 2 {
		t.Fatalf("CountRange: %d, err=%v; want the 2 DeleteRange takes", n, err)
	}
	if n, err := s.CountRange(base, base+4000); err != nil || n != 4 {
		t.Fatalf("CountRange of everything: %d, err=%v", n, err)
	}
	n, err := s.DeleteRange(base+1000, base+3000) // the end is exclusive
	if err != nil || n != 2 {
		t.Fatalf("DeleteRange: %d rows, err=%v", n, err)
	}
	left, _ := s.Recent(10, 0)
	if got := starts(left, base); !reflect.DeepEqual(got, []int64{3000, 0}) {
		t.Errorf("left = %v, want [3000 0]", got)
	}
	var artists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM play_artists`).Scan(&artists); err != nil {
		t.Fatal(err)
	}
	if artists != 4 {
		t.Errorf("artist rows = %d after deleting two plays, want 4", artists)
	}
}

// Deleting the history must take it off the disk, not only out of the table.
func TestDeleteAllShrinksTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	batch := make([]Play, 0, 3000)
	for i := int64(0); i < 3000; i++ {
		batch = append(batch, play("a track with a reasonably long name", 1_700_000_000_000+i*1000))
	}
	if n, err := s.RecordBatch(batch); err != nil || n != 3000 {
		t.Fatalf("seed: %d err=%v", n, err)
	}
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	before := size(t, path)
	if err := s.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	after := size(t, path)
	if c, _ := s.Count(); c != 0 {
		t.Errorf("Count = %d after DeleteAll", c)
	}
	if after*4 > before {
		t.Errorf("file went from %d to %d bytes; the deleted rows are still on disk", before, after)
	}
}

func TestTheHistorySurvivesReopenAndIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "h.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Record(play("one", 1_700_000_000_000)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path) // migrations must not run twice
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if c, _ := s.Count(); c != 1 {
		t.Errorf("Count = %d after reopen, want 1", c)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("history file mode is %o; others can read it", perm)
	}
}

func TestDefaultPathIsNotUnderTheCache(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/data/home")
	p, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	cache, _ := os.UserCacheDir()
	if rel, err := filepath.Rel(cache, p); err == nil && len(rel) > 1 && rel[:2] != ".." {
		t.Errorf("history path %q is inside the cache directory %q", p, cache)
	}
	if filepath.Base(p) != "history.db" {
		t.Errorf("path = %q", p)
	}
}

func starts(plays []Play, base int64) []int64 {
	out := make([]int64, 0, len(plays))
	for _, p := range plays {
		out = append(out, p.PlayedAtMs-base)
	}
	return out
}

func size(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}
