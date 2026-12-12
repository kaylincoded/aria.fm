package audio

import (
	"sync"
	"time"
)

// A device that runs dry plays silence until the next chunk lands: a skip
// the listener hears. The sink recovers on its own, so without a word in
// the log nothing would tell a skip from smooth playback (aria.fm-f9kj).

const (
	// dryEvery is the least time between two lines about the device
	// running dry: a stretch of skips is one line, with its count.
	dryEvery = 10 * time.Second
	// dryIdle is a wait for audio long enough to be nothing playing (a
	// queue that ended, playback that stopped) rather than a stall: the
	// device that ran dry over it skipped nothing anyone was hearing.
	dryIdle = 5 * time.Second
)

// dryLog counts the times the device ran dry and says when to write them
// down: at most once each dryEvery.
type dryLog struct {
	mu      sync.Mutex
	last    time.Time
	times   int
	longest time.Duration
}

// note counts one time the device ran dry at at, after the sink had waited
// waited for the audio it then wrote. When a line is due it reports true,
// with how many times since the last line and the longest of their waits,
// and starts counting again.
func (d *dryLog) note(at time.Time, waited time.Duration) (due bool, times int, longest time.Duration) {
	if waited >= dryIdle {
		return false, 0, 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.times++
	d.longest = max(d.longest, waited)
	if !d.last.IsZero() && at.Sub(d.last) < dryEvery {
		return false, 0, 0
	}
	times, longest = d.times, d.longest
	d.last, d.times, d.longest = at, 0, 0
	return true, times, longest
}
