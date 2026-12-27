package soloist

import (
	"math"
	"sync/atomic"
)

// QuietVolume is what the program is given while aria.fm plays its audio for
// it: the least it plays at. The system silences the original at the speakers
// and nowhere else: whatever records the whole computer, as screen sharing
// does, gets it along with ours, and the song sounded twice (aria.fm-hlxw.9).
// The original is 57 dB down then, and made up again it differs from the
// full one by less than a thousandth.
const QuietVolume = 1

// macLowest is the lowest of its own volumes the program plays at on macOS.
// Below it is silence.
const macLowest = 11

// macVolume is the program's own volume for the listener's: its silent part
// is left out, so that every volume but 0 can be heard.
func macVolume(percent int) int {
	if percent <= 0 {
		return 0
	}
	return macLowest + (min(percent, 100)-1)*(100-macLowest)/99
}

// macListeners is the listener's volume for the program's own. Some of the
// listener's share one; this is the least.
func macListeners(own int) int {
	for v := range 100 {
		if macVolume(v) >= own {
			return v
		}
	}
	return 100
}

// volumeGain is what the program makes of a listener's volume on macOS: its
// own cubed, measured at nine of them.
func volumeGain(percent int) float32 {
	v := float32(macVolume(percent)) / 100
	return v * v * v
}

// volumes goes between the listener's volume and the program's own, where
// they differ, and remembers which of the listener's each was.
type volumes struct {
	on    bool
	asked [101]atomic.Int32
}

func (v *volumes) own(listeners int) int {
	if !v.on {
		return listeners
	}
	own := macVolume(listeners)
	v.asked[own].Store(int32(listeners))
	return own
}

func (v *volumes) listeners(own int) int {
	if !v.on || own <= 0 || own > 100 {
		return own
	}
	if l := v.asked[own].Load(); l != 0 {
		return int(l)
	}
	return macListeners(own)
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
