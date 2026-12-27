package app

import (
	"errors"
	"testing"
	"time"

	"aria.fm/internal/librespot"
)

func (r *explicitRig) refusals() int {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	n := 0
	for _, e := range r.em.events {
		if e.name == "playback:refused" {
			n++
		}
	}
	return n
}

// byPlay is how many of the refusals a play found out.
func (r *explicitRig) byPlay() int {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	n := 0
	for _, e := range r.em.events {
		if ev, ok := e.data.(AccountRefused); ok && ev.Played {
			n++
		}
	}
	return n
}

func TestTheAccountIsCheckedOnceItHasASession(t *testing.T) {
	for _, c := range []struct {
		name     string
		refused  bool
		err      error
		refusals int
		again    int // checks after a second connection
	}{
		{"can play", false, nil, 0, 1},
		{"refused", true, nil, 1, 2},
		{"no answer", false, errors.New("offline"), 0, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newExplicitRig(t, true)
			r.player.checkRefused, r.player.checkErr = c.refused, c.err
			r.a.checkPlayback()
			if n := r.refusals(); n != c.refusals {
				t.Errorf("the window was told %d times, want %d", n, c.refusals)
			}
			if n := r.byPlay(); n != 0 {
				t.Errorf("%d of them as a play's, with nothing played", n)
			}
			r.a.checkPlayback()
			if r.player.checkCalls != c.again {
				t.Errorf("asked %d times over two connections, want %d", r.player.checkCalls, c.again)
			}
		})
	}
}

func TestAConnectedSessionIsChecked(t *testing.T) {
	r := newExplicitRig(t, true)
	r.player.checkRefused = true
	r.a.handleLibrespotEvent(librespot.EventSessionConnected, "{}")
	for deadline := time.Now().Add(2 * time.Second); r.refusals() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the session came up and the window was not told the account is refused")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The player stops by itself at a refused account: it is not a song that
// would not load, and playback is not held on top of it.
func TestARefusedPlayIsSaidOnceAndHoldsNothing(t *testing.T) {
	r := newExplicitRig(t, true)
	r.unavailable("a")
	r.a.handleLibrespotEvent(librespot.EventAccountRefused, `{"track":"spotify:track:b"}`)
	time.Sleep(50 * time.Millisecond)
	if r.refusals() != 1 || r.held() != 0 {
		t.Errorf("told refused %d times and held %d, want 1 and 0", r.refusals(), r.held())
	}
	if r.byPlay() != 1 {
		t.Error("the window was not told that a play found out")
	}
	if _, pause := r.player.moves(); pause != 0 {
		t.Errorf("paused %d times", pause)
	}
}
