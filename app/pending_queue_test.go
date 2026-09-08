package app

import (
	"testing"

	"aria.fm/pkg/types"
)

// Queue adds made with no live session are parked locally (aria.fm-bq4w).
// These cover the two pieces that decide whether the user ever sees them
// again: what the panel is served, and what survives a partial flush.

func track(name string) types.Track {
	return types.Track{Name: name, URI: "spotify:track:" + name}
}

func names(ts []types.Track) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return out
}

func eqNames(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestWithPendingNoParkedTracks(t *testing.T) {
	a := &App{}
	if got := a.withPending(nil); got != nil {
		t.Fatalf("nil snapshot with nothing parked should stay nil, got %+v", got)
	}
	q := &types.Queue{Queue: []types.Track{track("a")}}
	if got := a.withPending(q); got != q {
		t.Fatalf("snapshot should pass through untouched")
	}
}

func TestWithPendingSynthesisesQueueWhenSpotifyHasNone(t *testing.T) {
	// The idle case: Spotify reports no session at all, so the parked adds
	// are the entire queue. Without this the panel says "empty" while the
	// user is looking at tracks they just added.
	a := &App{pendingQueue: []types.Track{track("a"), track("b")}}
	got := a.withPending(nil)
	if got == nil {
		t.Fatal("parked tracks should produce a queue")
	}
	eqNames(t, names(got.Queue), []string{"a", "b"})
}

func TestWithPendingAppendsAfterSpotifysOwn(t *testing.T) {
	// Order is the contract: parked adds were made later and go out last on
	// flush, so the panel has to show them last too.
	a := &App{pendingQueue: []types.Track{track("parked")}}
	got := a.withPending(&types.Queue{Queue: []types.Track{track("live")}})
	eqNames(t, names(got.Queue), []string{"live", "parked"})
}

func TestDropSentPendingClearsEverythingSent(t *testing.T) {
	a := &App{pendingQueue: []types.Track{track("a"), track("b")}, flushing: true}
	a.dropSentPending(2)
	if len(a.pendingQueue) != 0 {
		t.Fatalf("all sent, want empty, got %v", names(a.pendingQueue))
	}
	if a.flushing {
		t.Fatal("flush guard should be released")
	}
}

func TestDropSentPendingKeepsUnsentAndMidFlushAdds(t *testing.T) {
	// One POST failed after the first, and a third add landed while the
	// flush was in flight. Both must survive for the next attempt.
	a := &App{pendingQueue: []types.Track{track("a"), track("b"), track("mid")}, flushing: true}
	a.dropSentPending(1)
	eqNames(t, names(a.pendingQueue), []string{"b", "mid"})
}

// Pressing play after the local player ran off the end of its track list
// (aria.fm-bq4w). The cloud still names a track, so the bar looks resumable —
// but which track it names decides whether resuming is right or replays the
// whole queue the user just finished.

func TestNeedsRestartOnTheTrackWeStoppedOn(t *testing.T) {
	st := &types.PlaybackState{Item: &types.Track{URI: "spotify:track:x"}}
	if !needsRestart(false, true, "spotify:track:x", st) {
		t.Fatal("stopped on this exact track — restart it")
	}
	if !needsRestart(true, false, "", st) {
		t.Fatal("a frozen snapshot must restart, not resume")
	}
}

func TestNeedsRestartRefusesTheCloudsResetTrack(t *testing.T) {
	// The regression this exists to prevent: the list ran out, the cloud
	// answers with its FIRST track, and restarting that plays everything
	// again.
	st := &types.PlaybackState{Item: &types.Track{URI: "spotify:track:first"}}
	if needsRestart(false, true, "spotify:track:last", st) {
		t.Fatal("restarting the cloud's reset track replays the finished queue")
	}
}

func TestNeedsRestartOnlyWithSomethingToRestart(t *testing.T) {
	if needsRestart(true, true, "spotify:track:x", nil) {
		t.Fatal("no snapshot, nothing to restart")
	}
	if needsRestart(true, true, "spotify:track:x", &types.PlaybackState{}) {
		t.Fatal("snapshot without a track, nothing to restart")
	}
	st := &types.PlaybackState{Item: &types.Track{URI: "spotify:track:x"}}
	if needsRestart(false, false, "", st) {
		t.Fatal("a live paused player resumes; it must not be restarted from 0")
	}
}

func TestQueueExhaustedIsTheCursorReset(t *testing.T) {
	reset := &types.PlaybackState{Item: &types.Track{URI: "spotify:track:first"}}
	if !queueExhausted(true, "spotify:track:last", reset) {
		t.Fatal("stopped player + another track paused at 0 = the list ran out")
	}
}

func TestQueueExhaustedIgnoresTheCloudsTransientPlayingFlag(t *testing.T) {
	// For a poll or two after a list runs out, Spotify reports its reset
	// track as playing. Believing that let a refresh through and flashed the
	// whole finished queue back into the panel as it closed.
	playing := &types.PlaybackState{
		Item:       &types.Track{URI: "spotify:track:first"},
		IsPlaying:  true,
		ProgressMs: 1200,
	}
	if !queueExhausted(true, "spotify:track:last", playing) {
		t.Fatal("the local player is stopped — the cloud's claim doesn't count")
	}
}

func TestQueueExhaustedLeavesRealPlaybackAlone(t *testing.T) {
	same := &types.PlaybackState{Item: &types.Track{URI: "spotify:track:last"}}
	if queueExhausted(true, "spotify:track:last", same) {
		t.Fatal("still on the track we stopped on — that one is restartable")
	}
	if queueExhausted(false, "spotify:track:last", same) {
		t.Fatal("a running player is never exhausted")
	}
}
