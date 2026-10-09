package imgproxy

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// The sweep caps the image cache, which otherwise grows without bound
// (aria.fm-92k).

// DefaultMaxBytes is the size the sweep trims the image cache down to. At
// ~57 KB per cover that is roughly 4,500 images, and a miss costs one CDN
// fetch.
const DefaultMaxBytes int64 = 256 << 20 // 256 MiB

// sweepInterval is how often the background sweep runs after the first one.
// Cover art accumulates slowly, about 10 MB a day.
const sweepInterval = 6 * time.Hour

// entry is one cached file considered for eviction.
type entry struct {
	path string
	size int64
	mod  time.Time
}

// planSweep returns the files to delete to bring total size to at most max,
// oldest first, plus the totals before and after. Returns nil when nothing
// needs to go.
//
// Eviction is by modification time, NOT LRU: LRU needs a write on every read,
// the hot-path cost aria.fm-o6l removed from the metadata cache. Cover art is
// immutable per URL and a miss is one cheap re-fetch.
func planSweep(entries []entry, max int64) (doomed []entry, before, after int64) {
	for _, e := range entries {
		before += e.size
	}
	// Only an early out to skip the sort; the loop's guard below gives the
	// same answer without it.
	if before <= max {
		return nil, before, before
	}
	// Oldest first; stable so ties are deterministic for tests.
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].mod.Before(entries[j].mod)
	})
	after = before
	for _, e := range entries {
		if after <= max {
			break
		}
		doomed = append(doomed, e)
		after -= e.size
	}
	return doomed, before, after
}

// scanDir lists the cache directory as sweep entries. Directories and
// unreadable entries are skipped rather than failing the sweep.
func scanDir(dir string) ([]entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]entry, 0, len(des))
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, entry{
			path: filepath.Join(dir, de.Name()),
			size: info.Size(),
			mod:  info.ModTime(),
		})
	}
	return out, nil
}

// Sweep trims the disk cache to max bytes, deleting oldest-first. Safe to
// call when the disk cache is disabled; reports what it removed.
//
// An orphaned .frost (or legacy .ct) is never read again and is collected by
// a later sweep as an ordinary old file.
func (s *Service) Sweep(max int64) (removed int, before, after int64) {
	if s.dir == "" {
		return 0, 0, 0
	}
	entries, err := scanDir(s.dir)
	if err != nil {
		log.Printf("imgproxy: sweep: read %q: %v", s.dir, err)
		return 0, 0, 0
	}
	doomed, before, after := planSweep(entries, max)
	for _, e := range doomed {
		if err := os.Remove(e.path); err != nil {
			log.Printf("imgproxy: sweep: remove %q: %v", e.path, err)
			// Keep the reported "after" honest.
			after += e.size
			continue
		}
		removed++
	}
	return removed, before, after
}

// StartSweeper runs a sweep now and every sweepInterval until done is closed.
func (s *Service) StartSweeper(done <-chan struct{}, max int64) {
	if s.dir == "" {
		return
	}
	go func() {
		t := time.NewTicker(sweepInterval)
		defer t.Stop()
		for {
			if removed, before, after := s.Sweep(max); removed > 0 {
				log.Printf("imgproxy: sweep removed %d file(s), %d MiB -> %d MiB",
					removed, before>>20, after>>20)
			}
			select {
			case <-done:
				return
			case <-t.C:
			}
		}
	}()
}
