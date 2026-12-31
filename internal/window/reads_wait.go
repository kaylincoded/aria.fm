package window

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// aria.fm-dpa4.14. A run of skips shows each song it passes, loading, and
// the Now playing panel and the lyrics view read lyrics, credits and the
// artist for every one: twenty reads in three seconds, refused by the service
// (429), the settled song's included. They wait for the load to settle,
// and a read that fails is made again rather than taken for none.

// readsWait reports whether the reads about the song shown wait: the player
// is loading it, and a run of skips may still pass it.
func (s *Shell) readsWait() bool { return s.st.loading != "" }

// readRetryAfter is how long after each failure a read is made again; the
// last stands for every one after it, for as long as its song is shown.
var readRetryAfter = []time.Duration{3 * time.Second, 10 * time.Second, 30 * time.Second, 60 * time.Second}

// retryReads is housekeeping's: a failed read of the shown song's lyrics or
// credits is forgotten after a while, so the card asking for it reads it
// again.
func (s *Shell) retryReads(c *ui.Context) {
	t := s.st.track
	if t == nil || s.readsWait() {
		return
	}
	if s.readTries == nil {
		s.readTries, s.retrying = map[string]int{}, map[string]bool{}
	}
	for _, key := range []string{"lyrics:" + t.URI, "credits:" + t.URI} {
		e, ok := s.cache[key]
		if !ok || !e.done || e.err == nil || s.retrying[key] {
			continue
		}
		n := s.readTries[key]
		s.readTries[key] = n + 1
		s.retrying[key] = true
		c.After(readRetryAfter[min(n, len(readRetryAfter)-1)], s.act(func() {
			delete(s.retrying, key)
			if s.cache[key] == e {
				s.forget(key)
			}
		}))
	}
}
