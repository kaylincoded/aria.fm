package soloist

import (
	"math"
	"sync/atomic"
)

// QuietVolume is what the program's own volume is while aria.fm plays its
// audio for it. The system silences the original at the speakers and nowhere
// else: whatever records the whole computer, as screen sharing does, gets it
// along with ours, and the song sounded twice (aria.fm-hlxw.9). At 12 the
// original is 55 dB down, and made up again it differs from the full one by
// less than a thousandth. A listener who wants less than that gets it from
// the program itself, or the original would go on at a volume of 0.
const QuietVolume = 12

// silentVolume is the most at which the program plays nothing at all.
const silentVolume = 10

// volumeGain is what the program makes of a volume on macOS, measured at
// nine of them from 11 to 100.
func volumeGain(percent int) float32 {
	v := float32(min(max(percent, 0), 100)) / 100
	return v * v * v
}

const (
	// levelMost is louder than any song at full volume, peaks between its
	// samples included.
	levelMost = 1.5
	// levelHold is how many frames stay silent after one that was.
	levelHold = 1 << 13
)

// level brings audio taken at the program's volume up to full, and after
// the equalizer to the listener's.
type level struct {
	source, want atomic.Int32
	hold         int
	last         float32
	begun        bool
}

func (l *level) set(source, want int) {
	l.source.Store(int32(source))
	l.want.Store(int32(want))
}

// full makes s what it was before the program's volume. That changes a
// moment before anybody says so, and audio brought up by hundreds must not
// come out then: more than a song can be is silence instead.
func (l *level) full(s []float32) {
	gain := volumeGain(int(l.source.Load()))
	if gain == 1 {
		l.hold = 0
		return
	}
	if gain == 0 {
		clear(s)
		return
	}
	peak := float32(0)
	for i, v := range s {
		s[i] = v / gain
		peak = max(peak, float32(math.Abs(float64(s[i]))))
	}
	if peak > levelMost {
		l.hold = levelHold
	}
	if l.hold > 0 {
		l.hold -= len(s) / 2
		clear(s)
	}
}

// out gives s, in stereo, the listener's volume, and goes over to a new one
// across it.
func (l *level) out(s []float32) {
	to := volumeGain(int(l.want.Load()))
	if !l.begun {
		l.begun, l.last = true, to
	}
	step := (to - l.last) / float32(max(len(s)/2, 1))
	for i := 0; i+1 < len(s); i += 2 {
		l.last += step
		s[i] *= l.last
		s[i+1] *= l.last
	}
	l.last = to
}
