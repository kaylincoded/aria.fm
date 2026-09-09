package app

import (
	"testing"
	"time"

	"aria.fm/internal/settings"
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

// The badge counts hand-queued tracks, not "what plays next" — otherwise
// pressing play on an album reads as 99+ queued (aria.fm-bq4w).

func TestCountUserQueuedIgnoresContextTracks(t *testing.T) {
	a := &App{userQueued: map[string]int{"spotify:track:mine": 1}}
	q := &types.Queue{Queue: []types.Track{
		{URI: "spotify:track:mine"},
		{URI: "spotify:track:album2"},
		{URI: "spotify:track:album3"},
	}}
	if got := a.countUserQueued(q); got != 1 {
		t.Fatalf("want 1 hand-queued, got %d", got)
	}
}

func TestCountUserQueuedForgetsWhatHasPlayed(t *testing.T) {
	a := &App{userQueued: map[string]int{"spotify:track:mine": 1}}
	// It played, so it's gone from the queue — and must not keep counting.
	if got := a.countUserQueued(&types.Queue{Queue: []types.Track{{URI: "spotify:track:other"}}}); got != 0 {
		t.Fatalf("want 0, got %d", got)
	}
	if len(a.userQueued) != 0 {
		t.Fatalf("record should be pruned, still holds %v", a.userQueued)
	}
}

func TestCountUserQueuedCountsDuplicatesOnce(t *testing.T) {
	// Queued the same track twice: both are waiting, both count. A third
	// copy that came from the context does not.
	a := &App{userQueued: map[string]int{"spotify:track:x": 2}}
	q := &types.Queue{Queue: []types.Track{
		{URI: "spotify:track:x"}, {URI: "spotify:track:x"}, {URI: "spotify:track:x"},
	}}
	if got := a.countUserQueued(q); got != 2 {
		t.Fatalf("want 2, got %d", got)
	}
}

// The badge counts what the user queued by hand. Autoplay picks are not
// counted however many Spotify lines up — the badge answers "what did I put
// there", and whether autoplay runs at all is a setting (aria.fm-bq4w).

func TestCountQueuedCountsOnlyHandQueued(t *testing.T) {
	a := &App{userQueued: map[string]int{"spotify:track:mine": 1}}
	q := &types.Queue{Queue: []types.Track{
		{URI: "spotify:track:mine"},
		{URI: "spotify:track:autoplay1"},
		{URI: "spotify:track:autoplay2"},
	}}
	if got := a.countQueued(q); got != 1 {
		t.Fatalf("want 1, got %d", got)
	}
}

func TestCountQueuedIsZeroForAPurelyAutoplayQueue(t *testing.T) {
	a := &App{}
	q := &types.Queue{Queue: []types.Track{
		{URI: "spotify:track:autoplay1"},
		{URI: "spotify:track:autoplay2"},
	}}
	if got := a.countQueued(q); got != 0 {
		t.Fatalf("nothing was queued by hand; got %d", got)
	}
}

// Which kind of stop is this? A stop right after an advance — a Next, or a
// track ending — is a list running out, and the bar should go idle. A stop
// out of nowhere is the silent stop of aria.fm-2ve, where the snapshot is
// worth keeping so play can restart it (aria.fm-bq4w).

func TestListRanOutAfterAnAdvance(t *testing.T) {
	a := &App{}
	a.noteAdvance()
	if !a.listRanOut() {
		t.Fatal("stopped right after a Next — the list ran out")
	}
}

func TestListRanOutIgnoresAStopOutOfNowhere(t *testing.T) {
	a := &App{}
	if a.listRanOut() {
		t.Fatal("no advance ever happened — this is a silent stop, freeze it")
	}
	a.advanceAt = time.Now().Add(-30 * time.Second)
	if a.listRanOut() {
		t.Fatal("the advance was half a minute ago; unrelated to this stop")
	}
}

// A Next that 404s gets recovered by re-issuing it when the item hasn't
// moved — the skip was dropped. But a Next off the END of a list leaves the
// item where it was too, and re-issuing there restarts the track that just
// finished (aria.fm-bq4w).

func TestReplayAfterNextReissuesADroppedSkip(t *testing.T) {
	a := &App{}
	if a.replayAfterNext() != replayNow {
		t.Fatal("player still running: the skip was dropped, re-issue it")
	}
}

func TestReplayAfterNextRefusesWhenThePlayerStopped(t *testing.T) {
	a := &App{playerStopped: true}
	if a.replayAfterNext() != replayUnsure {
		t.Fatal("nothing came after the last track — replaying restarts it")
	}
}

// Once a list is over, the cloud keeps calling the finished track playing for
// a poll or two. Believing that put the bar, the pink row and a running
// progress ticker straight back (aria.fm-bq4w).

func TestListEndedClearsWhenSomethingLoadsAgain(t *testing.T) {
	a := &App{listEnded: true, queueRetired: true, playerStopped: true}
	a.setPlayerStopped(false) // what a playing / track-changed event does
	if a.listEnded {
		t.Fatal("something is loaded again — the cloud is worth hearing")
	}
	if a.queueRetired {
		t.Fatal("a queue can exist again too")
	}
}

func TestListEndedSurvivesAnotherStop(t *testing.T) {
	a := &App{}
	a.noteAdvance()
	a.setPlayerStopped(true)
	a.listEnded = true
	a.setPlayerStopped(true) // a second stop must not clear the latch
	if !a.listEnded {
		t.Fatal("still over; only a load clears this")
	}
}

// An explicit Next off the end of a list has to reach the same place as the
// list ending on its own: autoplay carries on when it's on, silence when it
// isn't (aria.fm-bq4w).

func TestAutoplayWantedFollowsTheSetting(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want bool
	}{
		{"", true}, // account decides, which is yes for almost everyone
		{"on", true},
		{"off", false},
	} {
		st, err := settings.NewStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Update(func(s *settings.Settings) { s.Playback.Autoplay = tc.mode }); err != nil {
			t.Fatal(err)
		}
		a := &App{settings: st}
		if got := a.autoplayWanted(); got != tc.want {
			t.Fatalf("autoplay %q: want %v, got %v", tc.mode, tc.want, got)
		}
	}
}

// Clicking a queue row that belongs to what's already playing has to keep
// that context, or the album ends at whatever the queue endpoint happened to
// show — 20 rows of a 199-track record (aria.fm-bq4w).

func TestContextForQueueRowKeepsTheAlbum(t *testing.T) {
	a := &App{lastState: &types.PlaybackState{
		Context: &types.PlaybackContext{Type: "album", URI: "spotify:album:a"},
	}}
	if got := a.contextForQueueRow("spotify:track:x"); got != "spotify:album:a" {
		t.Fatalf("want the album context, got %q", got)
	}
}

func TestContextForQueueRowRefusesForHandQueuedRows(t *testing.T) {
	// A hand-queued track belongs to no context; offsetting an album to it
	// would just be rejected.
	a := &App{
		userQueued: map[string]int{"spotify:track:mine": 1},
		lastState: &types.PlaybackState{
			Context: &types.PlaybackContext{Type: "album", URI: "spotify:album:a"},
		},
	}
	if got := a.contextForQueueRow("spotify:track:mine"); got != "" {
		t.Fatalf("hand-queued rows have no context, got %q", got)
	}
	a.pendingQueue = []types.Track{{URI: "spotify:track:parked"}}
	if got := a.contextForQueueRow("spotify:track:parked"); got != "" {
		t.Fatalf("parked rows have no context, got %q", got)
	}
}

func TestContextForQueueRowWithNothingPlaying(t *testing.T) {
	a := &App{}
	if got := a.contextForQueueRow("spotify:track:x"); got != "" {
		t.Fatalf("no playback, no context; got %q", got)
	}
}
