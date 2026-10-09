package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

// GetEntities bumps accessed_at for its hits in one statement (aria.fm-o6l).
// accessed_at has no reader in the tree, so these tests read the column
// directly.
func readAccessed(t *testing.T, s *Store, kind, id string) int64 {
	t.Helper()
	var at int64
	if err := s.db.QueryRow("SELECT accessed_at FROM "+kind+" WHERE id = ?", id).Scan(&at); err != nil {
		t.Fatalf("reading accessed_at for %s: %v", id, err)
	}
	return at
}

func seedEntities(t *testing.T, n int) (*Store, []string) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%02d", i)
		if err := s.PutEntity("tracks", ids[i], "A Track", `{"n":1}`); err != nil {
			t.Fatal(err)
		}
	}
	// unixepoch() has one-second resolution, so backdate the seed rows
	// instead of sleeping to make a bump visible.
	if _, err := s.db.Exec("UPDATE tracks SET accessed_at = accessed_at - 600"); err != nil {
		t.Fatal(err)
	}
	return s, ids
}

func TestGetEntitiesBumpsEveryHit(t *testing.T) {
	s, ids := seedEntities(t, 10)
	before := make(map[string]int64, len(ids))
	for _, id := range ids {
		before[id] = readAccessed(t, s, "tracks", id)
	}

	out, err := s.GetEntities("tracks", ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(ids) {
		t.Fatalf("got %d rows, want %d", len(out), len(ids))
	}
	for _, id := range ids {
		if got := readAccessed(t, s, "tracks", id); got <= before[id] {
			t.Errorf("%s: accessed_at %d did not advance past %d", id, got, before[id])
		}
	}
}

// Bumping rows nobody read is worse than not bumping: an eviction pass would
// keep cold entries and evict warm ones.
func TestGetEntitiesLeavesUnreadRowsAlone(t *testing.T) {
	s, ids := seedEntities(t, 10)
	read, untouched := ids[:3], ids[3:]
	before := make(map[string]int64, len(untouched))
	for _, id := range untouched {
		before[id] = readAccessed(t, s, "tracks", id)
	}

	if _, err := s.GetEntities("tracks", read); err != nil {
		t.Fatal(err)
	}
	for _, id := range untouched {
		if got := readAccessed(t, s, "tracks", id); got != before[id] {
			t.Errorf("%s: accessed_at moved to %d (was %d) without being read", id, got, before[id])
		}
	}
}

func TestGetEntityBumpsTheRowItReturns(t *testing.T) {
	s, ids := seedEntities(t, 2)
	before := readAccessed(t, s, "tracks", ids[0])
	other := readAccessed(t, s, "tracks", ids[1])

	if _, ok, err := s.GetEntity("tracks", ids[0]); err != nil || !ok {
		t.Fatalf("hit=%v err=%v", ok, err)
	}
	if got := readAccessed(t, s, "tracks", ids[0]); got <= before {
		t.Errorf("accessed_at %d did not advance past %d", got, before)
	}
	if got := readAccessed(t, s, "tracks", ids[1]); got != other {
		t.Errorf("an unread row moved to %d (was %d)", got, other)
	}
}

// A miss must not write anything. This sees rows, not statements: passing the
// requested ids to bumpAccessed instead of the hits would still pass, since
// the UPDATE matches nothing.
func TestGetEntitiesWithNoHitsWritesNothing(t *testing.T) {
	s, _ := seedEntities(t, 3)
	var beforeChanges int64
	if err := s.db.QueryRow("SELECT total_changes()").Scan(&beforeChanges); err != nil {
		t.Skipf("total_changes() unavailable on this driver: %v", err)
	}

	out, err := s.GetEntities("tracks", []string{"absent-1", "absent-2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("got %d rows for ids that are not cached", len(out))
	}
	var afterChanges int64
	if err := s.db.QueryRow("SELECT total_changes()").Scan(&afterChanges); err != nil {
		t.Fatal(err)
	}
	if afterChanges != beforeChanges {
		t.Errorf("a read that hit nothing wrote %d row(s)", afterChanges-beforeChanges)
	}
}
