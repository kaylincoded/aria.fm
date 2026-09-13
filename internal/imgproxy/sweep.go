package imgproxy

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// The image cache had no cap and no eviction (aria.fm-92k). Measured on this
// developer's machine before the sweep existed, after about two months of
// ordinary use:
//
//	574 MB   10097 image files
//	 40 MB   10097 .ct sidecars holding ~10 bytes each — block overhead, not data
//	688 KB      79 .frost renditions
//	634 MB   total
//
// Nothing ever removed any of it, and nothing reported it: app.GetCacheStats
// walks only the audio directory, so the Preferences panel showed a number
// that excluded the largest thing in the cache root.

// DefaultMaxBytes is the size the sweep trims the image cache down to.
//
// Cover art here averages ~57 KB, so this holds roughly 4,500 images — far
// more than a library's worth of recently-viewed art, and a miss costs one
// CDN fetch that the WebView's own cache usually absorbs anyway.
const DefaultMaxBytes int64 = 256 << 20 // 256 MiB

// sweepInterval is how often the background sweep runs after the first one.
// Cover art accumulates slowly; the measured rate above is about 10 MB a day.
const sweepInterval = 6 * time.Hour

// entry is one cached file considered for eviction.
type entry struct {
	path string
	size int64
	mod  time.Time
}

// planSweep returns the files to delete to bring total size to at most max,
// oldest first, plus the totals before and after.
//
// EVICTION IS BY MODIFICATION TIME, WHICH IS NOT LRU, and the difference is
// worth stating rather than hiding behind the word "cache". True LRU needs a
// write on every read — either touching the file or keeping a side index —
// and a write on the hot render path is the exact cost aria.fm-o6l just
// removed from the metadata cache. Cover art is immutable per URL and a miss
// is one cheap re-fetch, so the cheaper policy loses very little: the thing
// LRU would protect is a months-old image that is still being displayed,
// which for cover art means an album the user still plays — and re-fetching
// that once is not a problem worth a write per hit.
//
// Returns nil when nothing needs to go, so the caller can skip the work
// entirely on the common path.
func planSweep(entries []entry, max int64) (doomed []entry, before, after int64) {
	for _, e := range entries {
		before += e.size
	}
	// Purely an early out to skip the sort on the common path: the eviction
	// loop's own guard below produces the same answer without it, so changing
	// this <= to < is invisible to the tests. Noted rather than left looking
	// load-bearing — it was mutated to check.
	if before <= max {
		return nil, before, before
	}
	// Oldest first. A stable sort keeps the order deterministic for files
	// sharing a timestamp, which matters only for tests but costs nothing.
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
// unreadable entries are skipped rather than failing the sweep: a cache that
// refuses to shrink because one file is odd is worse than one that shrinks
// almost all the way.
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
// Deleting an image its sidecar or frost rendition outlives is harmless: a
// .ct or .frost with no data file is simply never read again, and the next
// sweep collects it as an ordinary old file. Coupling them would mean
// tracking triples for no benefit.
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
			// The plan assumed this file would go; it did not, so the
			// reported "after" would be a lie. Correct it.
			after += e.size
			continue
		}
		removed++
	}
	return removed, before, after
}

// StartSweeper runs a sweep now and every sweepInterval until ctx is done.
// The first sweep is immediate because the interesting case is an install
// that has been accumulating for months and has just been updated.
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
