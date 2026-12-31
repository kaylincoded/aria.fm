package app

import (
	"testing"

	"aria.fm/internal/librespot"
)

// aria.fm-dpa4.13. Presses past the queue the Web API names (about 20
// songs) went where the bar could not name: it stayed on the last song it
// knew, loading, while the presses still counted (live 2026-12-30, Good
// Enough). The player has up to 80 songs ahead; the bar names them.

// aheadRig is a skip rig whose queue names b and c after a, and whose
// player has d, e and f after them too.
func aheadRig(t *testing.T) *skipRig {
	r := newSkipRig(t, true)
	r.tt = t
	r.a.skipAheadGo = func(f func()) { f() }
	r.playing(historyTrack("a"), 30_000, tracks("b", "c")...)
	r.player.mu.Lock()
	r.player.upcoming = []string{"track:a", "track:b", "track:c", "track:d", "track:e", "track:f"}
	r.player.mu.Unlock()
	r.api.ret["GetTracks"] = tracks("d", "e", "f")
	return r
}

func TestPressesPastTheQueueKnownNameThePlayersSongs(t *testing.T) {
	r := aheadRig(t)
	for i, want := range []string{"Track b", "Track c", "Track d", "Track e"} {
		r.press(1)
		if got := r.shown(); got != want {
			t.Fatalf("press %d shows %q, want %s", i+1, got, want)
		}
	}
	r.flush()
	if n, _ := r.sent(); n != 4 {
		t.Errorf("4 presses sent %d Nexts, want 4", n)
	}
}

// The player's songs are asked for once, however many presses follow.
func TestThePlayersSongsAreReadOnce(t *testing.T) {
	r := aheadRig(t)
	for i := 0; i < 5; i++ {
		r.press(1)
	}
	if n := r.api.count("GetTracks"); n != 1 {
		t.Errorf("5 presses read the player's songs %d times, want 1", n)
	}
}

// Presses that went past what was known before the player's songs could be
// read: the bar picks up a song a press from where it stopped, and the
// player is still told one Next a press.
func TestTheBarPicksUpWherePressesPastTheQueueWent(t *testing.T) {
	r := aheadRig(t)
	r.player.mu.Lock()
	r.player.upcoming = nil // the player has not said yet
	r.player.mu.Unlock()
	for i := 0; i < 4; i++ {
		r.press(1)
	}
	if got := r.shown(); got != "Track c" {
		t.Fatalf("with nothing known past c, 4 presses show %q, want Track c", got)
	}
	r.player.mu.Lock()
	r.player.upcoming = []string{"track:a", "track:b", "track:c", "track:d", "track:e", "track:f", "track:g"}
	r.player.mu.Unlock()
	r.api.ret["GetTracks"] = tracks("d", "e", "f", "g")
	r.press(1)
	if got := r.shown(); got != "Track f" {
		t.Errorf("5 presses from a show %q, want Track f", got)
	}
	r.press(1)
	if got := r.shown(); got != "Track g" {
		t.Errorf("6 presses from a show %q, want Track g", got)
	}
	r.flush()
	if n, _ := r.sent(); n != 6 {
		t.Errorf("6 presses sent %d Nexts, want 6", n)
	}
}

// The service leaving a song out stops the names there, rather than
// putting each name after it on the song before.
func TestASongTheServiceLeavesOutStopsTheNames(t *testing.T) {
	r := aheadRig(t)
	r.api.ret["GetTracks"] = tracks("d", "f") // e left out
	for i := 0; i < 3; i++ {
		r.press(1)
	}
	if got := r.shown(); got != "Track d" {
		t.Fatalf("3 presses show %q, want Track d", got)
	}
	r.press(1)
	if got := r.shown(); got == "Track f" {
		t.Error("the song after the one left out was put in its place")
	}
}

// A Next past everything known, whose song the player has already started
// by the time its songs ahead are read: the read names the song, but must
// not tell the bar it is loading. Nothing would settle that load, since the
// player's playing came first, and the bar said "Waiting on Spotify…" over a
// playing song with its clock held at 0:00 (aria.fm-kw5t.2, live
// 2026-12-31, Run Away With Me).
func TestAReadThatEndsAfterThePlayerStartedDoesNotShowALoad(t *testing.T) {
	r := newSkipRig(t, true)
	r.tt = t
	var later func()
	r.a.skipAheadGo = func(f func()) { later = f }
	r.playing(historyTrack("a"), 30_000)
	r.player.mu.Lock()
	r.player.upcoming = []string{"track:a", "track:b", "track:c"}
	r.player.mu.Unlock()
	r.api.ret["GetTracks"] = tracks("b", "c")
	r.press(1)
	if later == nil {
		t.Fatal("a press past what is known did not read the player's songs")
	}
	r.changed(historyTrack("b"))
	r.a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"track:b","position_ms":"0"}`)
	before := len(r.playerEvents("playback:skip-shown"))
	later()
	if got := len(r.playerEvents("playback:skip-shown")); got != before {
		t.Errorf("the read told the bar Track b is loading after the player played it")
	}
	if got := r.shown(); got != "Track b" {
		t.Errorf("the bar shows %q, want Track b", got)
	}
}
