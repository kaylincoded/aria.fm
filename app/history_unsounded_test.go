package app

import (
	"testing"
	"time"
)

// A song the player could not load never sounded, however long the Web API
// said it was playing: it is not a play (aria.fm-0lxg).
func TestASongThatNeverSoundedIsNotRecorded(t *testing.T) {
	r := newHistoryRig(t)
	a, b := historyTrack("a"), historyTrack("b")

	// The account names a as playing for six seconds while the player says
	// it is unavailable and skips on, as on 2026-12-18 at 08:09:31.
	playerUnavailable(r.a, "track:a")
	r.listen(a, 6_000)
	playerPlaying(r.a, "track:b")
	r.listen(b, 30_000)
	r.poll(2*time.Second, nil, 0)

	got := r.plays(t)
	if len(got) != 1 || got[0].TrackRef != "track:b" {
		refs := []string{}
		for _, p := range got {
			refs = append(refs, p.TrackRef)
		}
		t.Fatalf("recorded %v, want only track:b: track:a never sounded", refs)
	}
}

// A song that failed once and then loaded did sound, and is recorded.
func TestASongThatLoadedOnRetryIsRecorded(t *testing.T) {
	r := newHistoryRig(t)
	a := historyTrack("a")

	playerUnavailable(r.a, "track:a")
	playerPlaying(r.a, "track:a")
	r.listen(a, 30_000)
	r.poll(2*time.Second, nil, 0)

	if got := r.plays(t); len(got) != 1 || got[0].TrackRef != "track:a" {
		t.Fatalf("recorded %d plays, want track:a: it played once it loaded", len(got))
	}
}

// The player also says a song is unavailable when it fails to load it
// ahead, as the next of the list: a song repeated, failing to load again
// while it still plays, was heard, and is recorded.
func TestAFailedPreloadDoesNotUnrecordThePlayInProgress(t *testing.T) {
	r := newHistoryRig(t)
	a := historyTrack("a")

	playerPlaying(r.a, "track:a")
	r.listen(a, 150_000)
	playerUnavailable(r.a, "track:a") // its repeat fails to load ahead
	for ms := 152_000; ms <= 200_000; ms += 2000 {
		r.poll(2*time.Second, a, ms)
	}
	r.poll(2*time.Second, nil, 0)

	if got := r.plays(t); len(got) != 1 || got[0].TrackRef != "track:a" || got[0].MsPlayed < 150_000 {
		t.Fatalf("recorded %+v, want the 200 s play of track:a that sounded", got)
	}
}
