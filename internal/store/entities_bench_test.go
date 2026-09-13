package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

// The cost being measured is the write-on-read in GetEntities: every cache HIT
// bumps accessed_at, on a connection capped to one writer with WAL fsync per
// commit. A warm batch of 50 is an ordinary page load — an album grid, a
// playlist's tracks — so this is the common path, not a stress case.
//
// On a file-backed database, not ":memory:": an in-memory database has no
// journal to fsync, which is exactly the cost in question. Benchmarking this
// against ":memory:" would report a number that flatters the current code.
func benchStore(b *testing.B, n int) (*Store, []string) {
	b.Helper()
	s, err := Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%03d", i)
		if err := s.PutEntity("tracks", ids[i], "A Track", `{"name":"A Track"}`); err != nil {
			b.Fatal(err)
		}
	}
	return s, ids
}

func BenchmarkGetEntities50Hits(b *testing.B) {
	s, ids := benchStore(b, 50)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.GetEntities("tracks", ids); err != nil {
			b.Fatal(err)
		}
	}
}

// A read that hits nothing does no bumping at all, so it isolates the query
// itself from the write-on-read. The gap between the two benchmarks IS the
// cost of the bump.
func BenchmarkGetEntities50Misses(b *testing.B) {
	s, _ := benchStore(b, 50)
	miss := make([]string, 50)
	for i := range miss {
		miss[i] = fmt.Sprintf("absent-%03d", i)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.GetEntities("tracks", miss); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetEntitySingleHit(b *testing.B) {
	s, ids := benchStore(b, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok, err := s.GetEntity("tracks", ids[0]); err != nil || !ok {
			b.Fatalf("hit=%v err=%v", ok, err)
		}
	}
}
