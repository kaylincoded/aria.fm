package soloist

import (
	"math"
	"testing"
)

func tone(peak float32) []float32 {
	s := make([]float32, 1024)
	for i := range s {
		s[i] = peak * float32(math.Sin(float64(i/2)/7))
	}
	return s
}

func loudest(s []float32) (m float32) {
	for _, v := range s {
		m = max(m, float32(math.Abs(float64(v))))
	}
	return m
}

func TestAQuietSourceComesOutAtTheListenersVolume(t *testing.T) {
	for _, c := range []struct{ source, want int }{{100, 100}, {QuietVolume, 100}, {QuietVolume, 50}, {QuietVolume, 5}, {50, 50}, {QuietVolume, 0}} {
		var l level
		l.set(c.source, c.want)
		s := tone(0.8 * volumeGain(c.source))
		l.full(s)
		l.out(s)
		if got, want := loudest(s), 0.8*volumeGain(c.want); math.Abs(float64(got-want)) > 0.001 {
			t.Errorf("source %d, wanted %d: %v, want %v", c.source, c.want, got, want)
		}
	}
}

func TestASourceTurnedUpUnannouncedIsNotBroughtUpToo(t *testing.T) {
	var l level
	l.set(QuietVolume, 100)
	s := tone(0.8)
	l.full(s)
	if loudest(s) != 0 {
		t.Fatalf("came out at %v", loudest(s))
	}
	s = tone(0.8 * volumeGain(QuietVolume))
	l.full(s)
	if loudest(s) != 0 {
		t.Error("came back at once")
	}
	for range levelHold / 512 {
		s = tone(0.8 * volumeGain(QuietVolume))
		l.full(s)
	}
	if got := loudest(s); math.Abs(float64(got-0.8)) > 0.01 {
		t.Errorf("never came back: %v", got)
	}
}

func TestEveryVolumeButNoneIsHeardAndComesBackAsItWas(t *testing.T) {
	v := volumes{on: true}
	last := 0
	for l := range 101 {
		own := v.own(l)
		if l > 0 && own < macLowest || own < last || l == 0 && own != 0 || l == 100 && own != 100 {
			t.Errorf("%d is given as %d, after %d", l, own, last)
		}
		last = own
		if got := v.listeners(own); got != l {
			t.Errorf("%d came back as %d", l, got)
		}
	}
	fresh := volumes{on: true}
	for own := 1; own <= 100; own++ {
		if l := fresh.listeners(own); l < 1 || macVolume(l) < own || own >= macLowest && macVolume(l) != own {
			t.Errorf("%d from elsewhere is taken for %d", own, l)
		}
	}
	var same volumes
	if same.own(5) != 5 || same.listeners(5) != 5 {
		t.Error("changed where the two are one")
	}
}
