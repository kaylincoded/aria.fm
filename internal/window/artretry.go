package window

import (
	"strings"
	"time"

	"aria.fm/internal/work"
)

// A cover that fails to load (aria.fm-i24e.19.29).
//
// In the 0.8.x app FadeImg.tsx owned failure for every cover: a load error
// swapped in the neutral block and retried behind it after 400ms, 1.2s and
// 3s, "most failures are transient", and a new mount started over with the
// full budget. useImgRetry gave the hero photo and the frost the same
// backoff, and lib/palette.ts cached no failed extraction. This file does
// the same for every cover. The native
// cache left a failed URL mapped to nil: every cover asked for during a
// blip was a gray block until the app restarted, on every page showing it.

// artRetry is FadeImg's RETRY_MS: the wait before each further attempt.
var artRetry = [...]time.Duration{400 * time.Millisecond, 1200 * time.Millisecond, 3 * time.Second}

// artAfter is the timer a new artwork waits its backoff on.
var artAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() {
		defer work.Recover(artworkLog, "an artwork retry")
		fn()
	})
}

// artJob loads one thing beside the main thread. ok false is a failure,
// to be tried again; otherwise keep, when there is something to keep, runs
// on the main thread.
type artJob func() (keep func(), ok bool)

// artFail is a load that failed: how many retries it has had, and the job
// to run for the next.
type artFail struct {
	attempt int
	job     artJob
}

// start runs job for key, a few at a time, and takes its failure.
func (a *artwork) start(key string, job artJob) {
	a.asked[key] = a.frame
	a.log.load(key)
	background(func() {
		a.slots <- struct{}{}
		keep, ok := job()
		<-a.slots
		if ok && keep == nil {
			return // nothing to be had, as before: the key stays as it is
		}
		a.update(func() {
			if !ok {
				a.fail(key, job)
				return
			}
			delete(a.failed, key)
			delete(a.asked, key)
			keep()
		})
	})
}

// fail books key's failure and its next attempt, if FadeImg's budget has
// one left. The attempt is made only if an element that draws key is still
// mounted when the wait is over, as an unmounted FadeImg's timer is
// cleared; either way the next mount starts over (take).
func (a *artwork) fail(key string, job artJob) {
	f := a.failed[key]
	if f == nil {
		f = &artFail{job: job}
		a.failed[key] = f
	}
	if f.attempt >= len(artRetry) {
		return // budget spent: the block is final, for this mount
	}
	wait := artRetry[f.attempt]
	f.attempt++
	a.after(wait, func() {
		a.update(func() {
			if a.failed[key] != f || !a.drawn(key) {
				return
			}
			a.start(key, job)
		})
	})
}

// drawn reports whether a mounted element draws what key loads: the
// cover itself for a larger decode of it (grow:) or its palette
// (palette:), else key as it was taken (frost:, floor:, a cover).
func (a *artwork) drawn(key string) bool {
	if a.mounted(key) {
		return true
	}
	for _, p := range [...]string{"grow:", "palette:"} {
		if url, ok := strings.CutPrefix(key, p); ok {
			return a.mounted(url)
		}
	}
	return false
}

// asking notes that key, which isn't in hand, was asked for. A new mount
// starts a spent failure over with the full budget, which take does as the
// element mounts (art.go); asking only keeps the key's place in the books.
func (a *artwork) asking(key string) {
	a.asked[key] = a.frame
}

// forget drops the failures nothing mounted draws, with what was kept of
// them: the key asked, its nil in the map, and a larger decode it was for.
// Each kept an entry for the session, one per URL whose budget ran out
// (aria.fm-i24e.32). Nothing is lost by it: such a key drawn again is a new
// mount, which starts over with the full budget whether its failure was
// kept (take) or not (a first load); and a wait still out for it finds its
// failure gone and starts nothing (fail). What shows keeps its failure and
// its place in the backoff. It runs as a reference is given back (take).
func (a *artwork) forget() {
	for key := range a.failed {
		if a.drawn(key) {
			continue
		}
		delete(a.failed, key)
		delete(a.asked, key)
		if bmp, ok := a.m[key]; ok && bmp == nil {
			delete(a.m, key)
		}
		if url, ok := strings.CutPrefix(key, "grow:"); ok {
			delete(a.growing, url)
		}
	}
}
