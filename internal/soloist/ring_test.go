package soloist

import "testing"

func TestPlayoutHandsOnEverySampleInOrder(t *testing.T) {
	var p playout
	in, out := make([]float32, 512), make([]float32, 960)
	next, want, gaps := float32(1), float32(1), 0
	for range 2000 {
		for p.len() < 3*len(out)+playoutHand {
			for i := range in {
				in[i] = next
				next++
				if next > 1<<20 {
					next = 1
				}
			}
			if !p.push(in) {
				t.Fatal("no room")
			}
		}
		p.fill(out)
		for _, v := range out {
			if v == 0 {
				gaps++
				continue
			}
			if v != want {
				t.Fatalf("got %v, want %v", v, want)
			}
			want++
			if want > 1<<20 {
				want = 1
			}
		}
	}
	if gaps != 0 {
		t.Errorf("%d silent samples with music in hand", gaps)
	}
}

func TestPlayoutWaitsForSomeInHandAndCatchesUp(t *testing.T) {
	var p playout
	out := make([]float32, 8)
	p.push(make([]float32, 8))
	p.fill(out)
	if p.len() != 8 {
		t.Error("began with nothing in hand")
	}
	for p.push(make([]float32, 512)) {
	}
	p.fill(out)
	if most := 4 * (len(out) + playoutHand); p.len() > most {
		t.Errorf("%d samples behind, want at most %d", p.len(), most)
	}
	p.push([]float32{0})
	if p.push(make([]float32, len(p.buf))) {
		t.Error("took more than there is room for")
	}
}
