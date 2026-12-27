package soloist

import "sync/atomic"

// ring hands stereo samples from one thread to one other without either
// waiting: the system's audio threads must not.
type ring struct {
	buf         [1 << 15]float32
	read, wrote atomic.Uint64
}

func (r *ring) len() int { return int(r.wrote.Load() - r.read.Load()) }

// push adds all of s, or nothing when there is no room.
func (r *ring) push(s []float32) bool {
	w := r.wrote.Load()
	if uint64(len(s)) > uint64(len(r.buf))-(w-r.read.Load()) {
		return false
	}
	for i, v := range s {
		r.buf[(w+uint64(i))%uint64(len(r.buf))] = v
	}
	r.wrote.Store(w + uint64(len(s)))
	return true
}

// pop fills to from what there is, and says how much that was.
func (r *ring) pop(to []float32) int {
	at := r.read.Load()
	n := min(len(to), int(r.wrote.Load()-at))
	for i := range n {
		to[i] = r.buf[(at+uint64(i))%uint64(len(r.buf))]
	}
	r.read.Store(at + uint64(n))
	return n
}

// drop has the reader pass over all but the last keep samples.
func (r *ring) drop(keep int) {
	if over := r.len() - keep; over > 0 {
		r.read.Add(uint64(over))
	}
}

// playout reads a ring for the speakers. It begins once some is in hand, so
// that a late delivery is not a gap in the music.
type playout struct {
	ring
	going bool
	gaps  atomic.Int32
}

// fill writes the next of it to out, and silence where there is none.
func (p *playout) fill(out []float32) {
	hand := len(out) + playoutHand
	if !p.going && p.len() >= hand {
		p.going = true
	}
	n := 0
	if p.going {
		p.drop(4 * hand) // far behind: catch up rather than stay late
		n = p.pop(out)
		if p.going = n == len(out); !p.going {
			p.gaps.Add(1)
		}
	}
	clear(out[n:])
}

// playoutHand is how many samples are kept in hand, both sides counted.
const playoutHand = 2 * 384
