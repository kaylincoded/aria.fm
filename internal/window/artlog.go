package window

import (
	"fmt"
	"os"
	"time"
)

// ARIA_ART_LOG has the artwork cache say what it holds, at most once a
// second and only when that has changed: the instrument for tuning
// artCacheLimit on a real account, which nothing in the tests can stand in
// for (aria.fm-i24e.24). A line reads
//
//	native: art: 25 on screen (52.1 MiB, peak 52.1), 29 kept (63.0 of 64 MiB), 91 dropped, 15 loaded again
//
// on screen is what mounted elements draw, which the limit never takes; kept
// is everything decoded; dropped is how many bitmaps the limit has taken,
// and loaded again how many of those were asked for and decoded a second
// time. A limit too low for the way the app is used shows as loaded again
// climbing while pages are gone back to; one that could be lower shows as
// kept sitting far above on screen with nothing loaded again.
const artLogEnv = "ARIA_ART_LOG"

// artLog is the cache's count of its own work, kept only while on.
type artLog struct {
	on             bool
	dropped, again int
	// gone are the keys the limit took, which tell a load from a load
	// again; forgotten wholesale past artLogKeys.
	gone map[string]bool
	peak int64
	said string
	at   time.Time
	// now and say are the clock and the log, which a test supplies.
	now func() time.Time
	say func(string)
}

// artLogKeys bounds what the log remembers of the keys dropped.
const artLogKeys = 8192

func newArtLog() artLog {
	return artLog{on: os.Getenv(artLogEnv) != "", gone: map[string]bool{}, now: time.Now, say: func(s string) { artworkLog.Info(s) }}
}

// drop notes that the limit took key.
func (l *artLog) drop(key string) {
	if !l.on {
		return
	}
	l.dropped++
	if len(l.gone) >= artLogKeys {
		clear(l.gone)
	}
	l.gone[key] = true
}

// load notes that key is being loaded, again if the limit had taken it.
func (l *artLog) load(key string) {
	if l.on && l.gone[key] {
		l.again++
		delete(l.gone, key)
	}
}

// report says what the cache holds after a presented frame (the shell's
// ui.AfterFrame), when it has changed and a second has passed.
func (a *artwork) report() {
	l := &a.log
	if !l.on {
		return
	}
	var shown int64
	n, kept := 0, 0
	for key, h := range a.held {
		if h.pinned {
			continue
		}
		kept++
		// On screen is what a mounted element draws: MyGo 1.0 counts no
		// frames, so v0.11's "used on the last frame" read every cached
		// cover as on screen (aria.fm-gt8g).
		if a.refs[key] > 0 {
			shown += h.cost
			n++
		}
	}
	l.peak = max(l.peak, shown)
	now := l.now()
	if kept == 0 && l.dropped == 0 || now.Sub(l.at) < time.Second {
		return
	}
	mib := func(b int64) float64 { return float64(b) / (1 << 20) }
	line := fmt.Sprintf("native: art: %d on screen (%.1f MiB, peak %.1f), %d kept (%.1f of %d MiB), %d dropped, %d loaded again",
		n, mib(shown), mib(l.peak), kept, mib(a.size), a.room()>>20, l.dropped, l.again)
	if line == l.said {
		return
	}
	l.said, l.at = line, now
	l.say(line)
}
