package imgproxy

import (
	"os"
	"testing"
)

// A sweep of a REAL accumulated cache, not a fixture. Skipped unless
// ARIA_REAL_IMAGE_CACHE names a directory: this is an observation tool, not a
// gate, and a test that silently depends on one machine's disk is the kind of
// thing this repo has a rule against.
//
// Point it at a COPY. It deletes files.
func TestSweepARealCache(t *testing.T) {
	dir := os.Getenv("ARIA_REAL_IMAGE_CACHE")
	if dir == "" {
		t.Skip("set ARIA_REAL_IMAGE_CACHE to a COPY of a real images dir to run this")
	}
	s := &Service{dir: dir}

	entries, err := scanDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("before: %d files, %d MiB", len(entries), totalOf(entries)>>20)

	removed, before, after := s.Sweep(DefaultMaxBytes)
	t.Logf("removed %d file(s): %d MiB -> %d MiB (cap %d MiB)",
		removed, before>>20, after>>20, DefaultMaxBytes>>20)

	if after > DefaultMaxBytes {
		t.Errorf("still %d MiB after the sweep, over the %d MiB cap", after>>20, DefaultMaxBytes>>20)
	}
	// Re-scan from disk rather than trusting the returned figure: the claim
	// is about the directory, and "after" is the sweep's own arithmetic.
	rest, err := scanDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := totalOf(rest); got != after {
		t.Errorf("disk says %d bytes, the sweep reported %d", got, after)
	}
	t.Logf("verified on disk: %d files, %d MiB", len(rest), totalOf(rest)>>20)

	// A second sweep must be a no-op; one that keeps deleting would grind a
	// cache down to nothing over a few hours of ticks.
	if again, _, _ := s.Sweep(DefaultMaxBytes); again != 0 {
		t.Errorf("a second sweep removed %d more file(s)", again)
	}
}

func totalOf(es []entry) int64 {
	var n int64
	for _, e := range es {
		n += e.size
	}
	return n
}
