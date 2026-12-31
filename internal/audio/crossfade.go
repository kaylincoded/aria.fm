package audio

import (
	"math"
	"sync"
	"time"
)

// Crossfade (aria.fm-0hrx.12): the end of one song under the start of the
// next, each at equal power.
//
// The engine decodes one track at a time, far faster than real time, and
// is paced only by Write blocking. So near the end of a track that will
// crossfade, the mixer stops blocking: the rest of the track goes into a
// FIFO that a pump plays in real time, the engine runs on to the track's
// end and starts the next one at once, and the next one's samples are
// mixed into the FIFO just ahead of the pump. Its Write blocks again
// until the pump nears its place, so the next track stays paced in real
// time and the positions the engine reports for it stay true; only its
// start is reported a little early, which Lead says by how much.
//
// Where a track starts and ends is told by marks, in order with the
// samples (Mark), so the overlap is placed to the sample.

// Kinds of Mark.
const (
	MarkStart = 1 // a track starts: its first bytes follow
	MarkEnd   = 2 // the track playing has no more bytes
	MarkSeek  = 3 // the track playing jumps to PositionMs
)

// Mark is where in the samples a track starts, ends or jumps. Album is the
// key two tracks of one album share; DurationMs and Album are a start's.
type Mark struct {
	Kind       int
	Album      string
	DurationMs uint32
	PositionMs uint32
}

const (
	frameBytes = ChannelCount * 2
	// absorbLead is how long before a fade begins the mixer stops
	// blocking, so the engine has time to decode the rest of the track
	// and start the next before the pump gets there.
	absorbLead = time.Second
	// aheadOfPump is how far the next track may run ahead of the pump.
	aheadOfPump = 4 * 4096
	// pumpChunk is what the pump writes at a time, ~23 ms.
	pumpChunk = 4096
	// lateWait is how long the pump waits, inside an overlap, for samples
	// of the next track that are late, before it plays on without them.
	lateWait = 250 * time.Millisecond
	// MaxCrossfade is the longest crossfade, in seconds.
	MaxCrossfade = 12
)

// bytesOf is the stream bytes of d, whole frames.
func bytesOf(d time.Duration) int {
	return int(d.Seconds()*SampleRate) * frameBytes
}

// msBytes is the stream bytes of ms milliseconds, whole frames.
func msBytes(ms uint32) int {
	return int(uint64(ms)*SampleRate/1000) * frameBytes
}

// fadeGains is the equal-power pair at t, 0..1 through an overlap: the
// ending track's gain and the starting one's. Their squares sum to one,
// so two unrelated songs keep the loudness of one throughout.
func fadeGains(t float64) (out, in float64) {
	t = min(max(t, 0), 1)
	return math.Cos(t * math.Pi / 2), math.Sin(t * math.Pi / 2)
}

// mixer stands between Player.Write and the output (emit).
type mixer struct {
	emit func([]byte) error

	mu   sync.Mutex
	cond *sync.Cond

	// fade is the crossfade's length in bytes, 0 for none.
	fade int
	// wantFade says whether the song after the one playing would fade in
	// over it (a song follows, of another album); read near a track's end.
	wantFade func() bool

	// The track coming in: its album, length and how far into it the
	// bytes have come, and whether its end mark came.
	album string
	dur   int
	pos   int
	ended bool
	// asked and answer are wantFade's answer for this track.
	asked, answer bool

	// tail is whether a pump plays fifo (and Write may not emit itself).
	tail bool
	fifo []byte
	// aLeft is how much of fifo is the ending track's; fadeAt where its
	// fade would begin, negative once the pump is past it. Both shrink as
	// the pump plays.
	aLeft  int
	fadeAt int
	// bOn is whether the next track has started; bAt is where in fifo
	// its next byte goes, ovStart and ovLen the overlap, bStart where it
	// starts sounding. bDone is whether it stopped coming.
	bOn     bool
	bAt     int
	ovStart int
	ovLen   int
	bStart  int
	bDone   bool
}

func newMixer(emit func([]byte) error) *mixer {
	m := &mixer{emit: emit}
	m.cond = sync.NewCond(&m.mu)
	return m
}

// setFade sets the crossfade, 0 for none, and what says whether the next
// song would fade in.
func (m *mixer) setFade(d time.Duration, want func() bool) {
	m.mu.Lock()
	m.fade = bytesOf(min(max(d, 0), MaxCrossfade*time.Second))
	m.wantFade = want
	m.mu.Unlock()
}

// wants asks, once a track, whether the next song would fade in. The
// question runs with m.mu let go, as it reads the app's state. With m.mu
// held; only the writer's thread changes what it guards meanwhile.
func (m *mixer) wants() bool {
	if !m.asked {
		want := m.wantFade
		m.mu.Unlock()
		yes := want != nil && want()
		m.mu.Lock()
		m.asked, m.answer = true, yes
	}
	return m.answer
}

// absorbAt is where in the track coming in the mixer stops blocking, -1
// where it won't: no crossfade, a track too short for one, its end
// already come.
func (m *mixer) absorbAt() int {
	lead := bytesOf(absorbLead)
	if m.fade == 0 || m.dur == 0 || m.ended || m.dur < 2*m.fade+lead {
		return -1
	}
	return m.dur - m.fade - lead
}

func (m *mixer) write(b []byte) error {
	m.mu.Lock()
	if !m.tail {
		if at := m.absorbAt(); at >= 0 && m.pos+len(b) > at && m.wants() {
			cut := max(at-m.pos, 0) / frameBytes * frameBytes
			head := b[:cut]
			m.pos += cut
			m.mu.Unlock()
			if len(head) > 0 {
				if err := m.emit(head); err != nil {
					return err
				}
			}
			m.mu.Lock()
			m.startTail(b[cut:])
			m.mu.Unlock()
			return nil
		}
		m.pos += len(b)
		m.mu.Unlock()
		return m.emit(b)
	}
	if !m.bOn {
		if !m.ended {
			// The rest of the ending track: kept, not played yet. A track
			// longer than it said is held to a bound like any other.
			for m.tail && len(m.fifo) > m.fade+bytesOf(absorbLead+10*time.Second) {
				m.cond.Wait()
			}
			if m.tail {
				m.fifo = append(m.fifo, b...)
				m.aLeft += len(b)
				m.pos += len(b)
				m.cond.Broadcast()
				m.mu.Unlock()
				return nil
			}
			m.pos += len(b)
			m.mu.Unlock()
			return m.emit(b)
		}
		// Bytes after an end with no start: follow on, gapless.
		m.beginNext(false)
	}
	for m.tail && m.bAt > aheadOfPump {
		m.cond.Wait()
	}
	if !m.tail {
		m.pos += len(b)
		m.mu.Unlock()
		return m.emit(b)
	}
	m.mixIn(b)
	m.pos += len(b)
	m.cond.Broadcast()
	m.mu.Unlock()
	return nil
}

// startTail starts the pump on rest, the first bytes of the ending
// track's tail. With m.mu held.
func (m *mixer) startTail(rest []byte) {
	m.tail = true
	m.fifo = append(m.fifo[:0], rest...)
	m.aLeft = len(rest)
	m.fadeAt = (m.dur - m.fade - m.pos) / frameBytes * frameBytes
	m.pos += len(rest)
	m.bOn, m.bDone = false, false
	go m.pump()
}

// beginNext starts the next track's mixing in: over the ending track's
// fade when fade, else right after its last byte. With m.mu held.
func (m *mixer) beginNext(fade bool) {
	m.bOn, m.bDone = true, false
	m.ovStart, m.ovLen = m.aLeft, 0
	if fade && m.fade > 0 {
		start := min(max(m.fadeAt, 0), m.aLeft)
		n := m.aLeft - start
		if m.dur > 0 {
			// Never more than half the starting track.
			n = min(n, m.dur/2/frameBytes*frameBytes)
		}
		m.ovStart, m.ovLen = m.aLeft-n, n
		// The ending track fades now, whatever comes of the next: should
		// its samples be late, what plays is still the fade, not a jump.
		frames := float64(n / frameBytes)
		for i := m.ovStart; i < m.aLeft; i += 2 {
			t := (float64((i-m.ovStart)/frameBytes) + 0.5) / frames
			g, _ := fadeGains(t)
			putS16(m.fifo[i:], float64(getS16(m.fifo[i:]))*g)
		}
	}
	m.bAt, m.bStart = m.ovStart, m.ovStart
}

// mixIn puts b, the next track's, at bAt: over the overlap at its gain,
// after it as it is. Bytes the pump already played past are dropped, so
// a late track keeps its time. With m.mu held.
func (m *mixer) mixIn(b []byte) {
	i := m.bAt
	m.bAt += len(b)
	if i < 0 {
		if -i >= len(b) {
			return
		}
		b = b[-i:]
		i = 0
	}
	frames := float64(m.ovLen / frameBytes)
	for len(b) >= 2 && i < m.aLeft {
		_, g := fadeGains((float64((i-m.ovStart)/frameBytes) + 0.5) / frames)
		putS16(m.fifo[i:], float64(getS16(m.fifo[i:]))+float64(getS16(b))*g)
		i += 2
		b = b[2:]
	}
	if len(b) > 0 {
		m.fifo = append(m.fifo, b...)
	}
}

// pump plays fifo in real time (emit blocks at the device's pace) until it
// is empty after the ending track's end, then hands the output back to
// Write.
func (m *mixer) pump() {
	for {
		m.mu.Lock()
		// Empty after the ending track's end, or with the next track
		// caught up to the pump: the output goes back to Write.
		for len(m.fifo) == 0 && !m.ended && !m.bOn {
			m.cond.Wait()
		}
		if len(m.fifo) == 0 {
			m.stopTail()
			m.mu.Unlock()
			return
		}
		n := min(pumpChunk, len(m.fifo))
		m.waitLate(n)
		n = min(n, len(m.fifo))
		out := make([]byte, n)
		copy(out, m.fifo)
		m.fifo = m.fifo[n:]
		if len(m.fifo) == 0 {
			m.fifo = nil
		}
		m.aLeft = max(m.aLeft-n, 0)
		m.fadeAt -= n
		m.bAt -= n
		m.ovStart -= n
		m.bStart -= n
		m.cond.Broadcast()
		m.mu.Unlock()
		if err := m.emit(out); err != nil {
			m.mu.Lock()
			m.fifo = nil
			m.ended = true
			m.stopTail()
			m.mu.Unlock()
			return
		}
	}
}

// waitLate holds the pump, inside an overlap, until the next track has
// filled the n bytes it would play, for at most lateWait. With m.mu held.
func (m *mixer) waitLate(n int) {
	var deadline time.Time
	for m.bOn && !m.bDone && m.ovLen > 0 && m.bAt < min(n, m.aLeft) && m.bAt < m.ovStart+m.ovLen {
		if deadline.IsZero() {
			deadline = time.Now().Add(lateWait)
			time.AfterFunc(lateWait, func() {
				m.mu.Lock()
				m.cond.Broadcast()
				m.mu.Unlock()
			})
		}
		if !time.Now().Before(deadline) {
			return
		}
		m.cond.Wait()
	}
}

// stopTail hands the output back to Write. With m.mu held.
func (m *mixer) stopTail() {
	m.tail, m.bOn = false, false
	m.aLeft, m.ovLen = 0, 0
	m.cond.Broadcast()
}

// cut drops what the pump has not played and waits for it to stop, as a
// skip or a seek does to a crossfade under way. With m.mu held.
func (m *mixer) cut() {
	if !m.tail {
		return
	}
	m.fifo = nil
	m.aLeft = 0
	m.ended = true
	m.bDone = true
	m.cond.Broadcast()
	for m.tail {
		m.cond.Wait()
	}
}

// mark takes a mark, on the writer's thread, between two writes.
func (m *mixer) mark(mk Mark) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch mk.Kind {
	case MarkStart:
		next := m.tail && m.ended && !m.bOn
		if !next {
			// A start that does not follow an end is the listener's own
			// skip, or a new list: it cuts at once, as without crossfade.
			m.cut()
		}
		prev := m.album
		m.album, m.dur, m.pos, m.ended, m.asked = mk.Album, msBytes(mk.DurationMs), msBytes(mk.PositionMs), false, false
		if next {
			// Inside one album the songs run on into each other: gapless.
			m.beginNext(mk.Album == "" || mk.Album != prev)
		}
	case MarkEnd:
		if m.bOn {
			m.bDone = true
		}
		m.ended = true
		m.cond.Broadcast()
	case MarkSeek:
		m.cut()
		m.pos, m.ended, m.asked = msBytes(mk.PositionMs), false, false
	}
}

// lead is how long until the track that started last starts sounding: the
// ending track's tail still to play before it.
func (m *mixer) lead() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.tail {
		return 0
	}
	at := m.bStart
	if !m.bOn {
		at = m.fadeAt
	}
	if at <= 0 {
		return 0
	}
	return time.Duration(at) * time.Second / BytesPerSec
}

func getS16(b []byte) int16 { return int16(uint16(b[0]) | uint16(b[1])<<8) }

func putS16(b []byte, v float64) {
	v = math.Round(v)
	switch {
	case v > math.MaxInt16:
		v = math.MaxInt16
	case v < math.MinInt16:
		v = math.MinInt16
	}
	s := uint16(int16(v))
	b[0], b[1] = byte(s), byte(s>>8)
}
