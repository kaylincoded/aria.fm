package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// aria.fm-5eld: "Clear cache" removed the audio directory and left the
// metadata database untouched while calling itself a cache clear.

func TestClearRemovesEveryEntityKind(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	kinds := make([]string, 0, len(entityTables))
	for k := range entityTables {
		kinds = append(kinds, k)
	}
	for _, k := range kinds {
		if err := s.PutEntity(k, "id-1", "A Thing", `{"n":1}`); err != nil {
			t.Fatalf("seeding %s: %v", k, err)
		}
	}
	// The test is only meaningful if the rows were really there.
	for _, k := range kinds {
		if _, ok, err := s.GetEntity(k, "id-1"); err != nil || !ok {
			t.Fatalf("%s was not seeded (ok=%v err=%v)", k, ok, err)
		}
	}

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	for _, k := range kinds {
		if _, ok, err := s.GetEntity(k, "id-1"); err != nil || ok {
			t.Errorf("%s still holds its row after Clear (ok=%v err=%v)", k, ok, err)
		}
	}
}

// Clearing must shrink the FILE, not just the row count. Without the VACUUM
// SQLite keeps the freed pages, the user presses Clear, sees the number
// barely move, and is right to distrust it.
func TestClearShrinksTheFileOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	blob := `{"data":"` + string(make([]byte, 4096)) + `"}`
	for i := 0; i < 400; i++ {
		if err := s.PutEntity("albums", fmt.Sprintf("id-%d", i), "An Album", blob); err != nil {
			t.Fatal(err)
		}
	}
	before := sizeOf(t, path)
	if before < 512*1024 {
		t.Fatalf("the seed only produced %d bytes; the shrink would not be measurable", before)
	}

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	after := sizeOf(t, path)
	if after >= before {
		t.Fatalf("file is %d bytes after clearing, was %d — the pages were not released", after, before)
	}
}

// Clearing an already-empty store is a no-op, not an error: the button can be
// pressed twice.
func TestClearIsIdempotent(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Clear(); err != nil {
		t.Fatalf("first Clear: %v", err)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("second Clear: %v", err)
	}
	// And the schema survives, so the next write does not fail.
	if err := s.PutEntity("tracks", "id-1", "A Track", `{}`); err != nil {
		t.Fatalf("the store is unusable after clearing: %v", err)
	}
}

func sizeOf(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}
