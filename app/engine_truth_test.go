package app

import (
	"testing"
	"time"

	"aria.fm/internal/librespot"
)

// aria.fm-dpa4.11. The player on this computer moved off a song it was
// loading and plays another; the Web API went on naming the song it left,
// and the bar showed that one over the music playing (22:21:29Z: Dudu
// playing, the bar on harvest sky). What plays here is what the player
// says.
func TestTheBarShowsTheSongThePlayerMovedTo(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.api.ret["GetTrack"] = historyTrack("b")
	r.playing(historyTrack("z"), 30_000, tracks("a", "b")...)

	// The player starts loading a, gives it up and plays b.
	r.a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"track:a"}`)
	r.a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"track:b"}`)
	r.changed(historyTrack("b"))
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:b","position_ms":"0"}`)

	for i := 0; i < 3; i++ {
		r.poll(time.Second, historyTrack("a"), 1_000*(i+1))
		if got := r.shown(); got != "Track b" {
			t.Fatalf("poll %d naming the song the player left: the bar shows %q, want Track b", i, got)
		}
	}

	// Once the service catches up, its answer is the bar's again.
	r.poll(time.Second, historyTrack("b"), 4_000)
	if got := r.shown(); got != "Track b" {
		t.Errorf("the service caught up and the bar shows %q, want Track b", got)
	}
}

// The service naming a song the player is loading is ahead of the player,
// not behind it: it is shown, as before.
func TestASongThePlayerIsLoadingStillShows(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	r.playing(historyTrack("z"), 30_000, tracks("a", "b")...)
	r.changed(historyTrack("z"))
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:z","position_ms":"30000"}`)
	r.a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"track:a"}`)

	r.poll(time.Second, historyTrack("a"), 0)
	if got := r.shown(); got != "Track a" {
		t.Errorf("a poll naming the song loading shows %q, want Track a", got)
	}
}
