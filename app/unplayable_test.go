package app

import (
	"testing"
	"time"

	"aria.fm/internal/librespot"
)

// aria.fm-onez. The player library skips a song it cannot load; when the
// service is failing, the next one fails too, and one press ran through the
// list. Two in a row pause playback and say why; a song that plays between
// them starts the count again.

// unavailable and playing are the player library's reports for track id.
func (r *explicitRig) unavailable(id string) { playerUnavailable(r.a, trackURI(id)) }

func (r *explicitRig) playing(id string) { playerPlaying(r.a, trackURI(id)) }

// playerUnavailable and playerPlaying hand a the player library's reports
// for the track ref, through the handler its thread calls.
func playerUnavailable(a *App, ref string) {
	a.handleLibrespotEvent(librespot.EventPlayerUnavailable, `{"track":"`+ref+`"}`)
}

func playerPlaying(a *App, ref string) {
	a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"`+ref+`","position_ms":"0"}`)
}

// held is how many times the window was told playback was held.
func (r *explicitRig) held() int {
	r.em.mu.Lock()
	defer r.em.mu.Unlock()
	n := 0
	for _, e := range r.em.events {
		if e.name == "playback:held" {
			n++
		}
	}
	return n
}

// pausesSoon is the player's pauses once they stop changing: the pause runs
// off the library's thread.
func (r *explicitRig) pausesSoon(want int) int {
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, pause := r.player.moves()
		if pause == want || time.Now().After(deadline) {
			return pause
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTwoSongsInARowThatCannotLoadPausePlayback(t *testing.T) {
	r := newExplicitRig(t, true)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.unavailable("b")
	time.Sleep(50 * time.Millisecond)
	if _, pause := r.player.moves(); pause != 0 || r.held() != 0 {
		t.Fatalf("one song that would not load: %d pauses, held %d times", pause, r.held())
	}
	r.unavailable("c")
	if pause := r.pausesSoon(1); pause != 1 || r.held() != 1 {
		t.Fatalf("two in a row: %d pauses, held %d times, want one of each", pause, r.held())
	}
	// A song that plays starts the count again.
	r.playing("d")
	r.unavailable("e")
	time.Sleep(50 * time.Millisecond)
	if _, pause := r.player.moves(); pause != 1 || r.held() != 1 {
		t.Errorf("one more after a song played: %d pauses, held %d times", pause, r.held())
	}
	// Two more in a row, as when it is started again by hand, pause again.
	r.unavailable("f")
	if pause := r.pausesSoon(2); pause != 2 || r.held() != 2 {
		t.Errorf("failing again: %d pauses, held %d times, want two of each", pause, r.held())
	}
}

func trackURI(id string) string { return "spotify:track:" + id }
