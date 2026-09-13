package app

import (
	"os"
	"path/filepath"
	"testing"

	"aria.fm/internal/cache"
	"aria.fm/pkg/types"
)

// aria.fm-5eld: GetCacheStats walked only the audio directory while the
// Preferences panel labelled the figure "used". On this developer's machine
// that hid 634 MB of cover art and a 14.8 MB metadata database behind a
// number that looked complete.

func seedCacheRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel string, size int) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("audio/one", 1000)
	write("audio/two", 1000)
	write("images/cover", 500)
	write("metadata.db", 300)
	write("metadata.db-wal", 200)
	return root
}

func TestGetCacheStatsCountsEveryPart(t *testing.T) {
	a := &App{cacheRoot: seedCacheRoot(t)}
	stats := a.GetCacheStats()

	if !stats.Enabled {
		t.Fatal("stats report the cache as unavailable")
	}
	// 2000 audio + 500 images + 500 metadata.
	if stats.UsedBytes != 3000 {
		t.Errorf("used = %d, want 3000 — the total must include every part", stats.UsedBytes)
	}
	if stats.FileCount != 5 {
		t.Errorf("files = %d, want 5", stats.FileCount)
	}

	want := map[string]uint64{"audio": 2000, "images": 500, "metadata": 500}
	got := map[string]uint64{}
	for _, p := range stats.Parts {
		got[p.Name] = p.UsedBytes
	}
	for name, wantBytes := range want {
		if got[name] != wantBytes {
			t.Errorf("part %q = %d bytes, want %d", name, got[name], wantBytes)
		}
	}
	if len(stats.Parts) != 3 {
		t.Errorf("reported %d parts, want 3", len(stats.Parts))
	}
}

// The headline figure must be the sum of the parts. Two numbers that can
// disagree is how the old report was wrong in the first place.
func TestGetCacheStatsTotalEqualsTheSumOfParts(t *testing.T) {
	a := &App{cacheRoot: seedCacheRoot(t)}
	stats := a.GetCacheStats()

	var sum uint64
	var files int
	for _, p := range stats.Parts {
		sum += p.UsedBytes
		files += p.FileCount
	}
	if sum != stats.UsedBytes {
		t.Errorf("parts sum to %d, total says %d", sum, stats.UsedBytes)
	}
	if files != stats.FileCount {
		t.Errorf("parts count %d files, total says %d", files, stats.FileCount)
	}
}

// The -wal is part of what is on disk. Reporting only the .db would
// understate the metadata cache, which is the exact failure mode of the whole
// ticket at a smaller scale.
func TestMetadataPartIncludesTheWAL(t *testing.T) {
	root := seedCacheRoot(t)
	a := &App{cacheRoot: root}
	before := partBytes(a.GetCacheStats().Parts, "metadata")

	if err := os.Remove(filepath.Join(root, "metadata.db-wal")); err != nil {
		t.Fatal(err)
	}
	after := partBytes(a.GetCacheStats().Parts, "metadata")
	if before-after != 200 {
		t.Errorf("removing the 200-byte wal changed the figure by %d", before-after)
	}
}

// A cache root that exists but is empty reports zeroes rather than failing:
// a fresh install must not show an error where a number belongs.
func TestGetCacheStatsOnAnEmptyRoot(t *testing.T) {
	a := &App{cacheRoot: t.TempDir()}
	stats := a.GetCacheStats()
	if !stats.Enabled || stats.UsedBytes != 0 || stats.FileCount != 0 {
		t.Fatalf("empty root reported enabled=%v used=%d files=%d",
			stats.Enabled, stats.UsedBytes, stats.FileCount)
	}
	if len(stats.Parts) != 3 {
		t.Errorf("reported %d parts, want 3 even when each is empty", len(stats.Parts))
	}
}

func TestCacheLayoutHelpers(t *testing.T) {
	if cache.ImagesDir("") != "" || cache.MetadataFiles("") != nil {
		t.Error("an empty root must produce no paths")
	}
	if got := cache.ImagesDir("/x"); got != filepath.Join("/x", "images") {
		t.Errorf("ImagesDir = %q", got)
	}
	if got := cache.MetadataFiles("/x"); len(got) != 3 {
		t.Errorf("MetadataFiles returned %d paths, want the db plus -wal and -shm", len(got))
	}
}

func partBytes(parts []types.CachePart, name string) uint64 {
	for _, p := range parts {
		if p.Name == name {
			return p.UsedBytes
		}
	}
	return 0
}
