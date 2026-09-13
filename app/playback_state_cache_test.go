package app

import (
	"encoding/json"
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-lsf: the poll's change check used to marshal BOTH the previous and
// the new snapshot on every tick. The previous one's encoding is now kept
// beside it, so only the new one is marshalled.
//
// That introduces a hazard the old code did not have: two fields describing
// one thing. If lastStateJSON is ever left describing a snapshot that is no
// longer in lastState, a real change compares equal and the UI simply stops
// updating — silently, at a 2s cadence, in the direction that loses data.
// These tests exist for that hazard, not for the saved marshal.

func playing(name string, progress int) *types.PlaybackState {
	return &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: progress,
		Item:       &types.Track{Name: name, URI: "spotify:track:" + name},
	}
}

// The invariant, asserted directly: whatever is in lastState, lastStateJSON is
// its encoding. Every path that writes one must write the other.
func assertCacheCoherent(t *testing.T, a *App, where string) {
	t.Helper()
	a.mu.RLock()
	ps, cached := a.lastState, a.lastStateJSON
	a.mu.RUnlock()

	if ps == nil {
		if cached != nil {
			t.Errorf("%s: lastState is nil but lastStateJSON still holds %s", where, cached)
		}
		return
	}
	want, err := json.Marshal(ps)
	if err != nil {
		t.Fatal(err)
	}
	if string(cached) != string(want) {
		t.Errorf("%s: cached encoding has drifted\n cached: %s\n actual: %s", where, cached, want)
	}
}

func TestFreezePlaybackKeepsTheCachedEncodingCoherent(t *testing.T) {
	a := &App{emit: &recordingEmitter{}}
	a.mu.Lock()
	a.setLastStateLocked(playing("Loaded", 30_000), nil)
	a.mu.Unlock()
	assertCacheCoherent(t, a, "after the initial store")

	a.freezePlayback()
	assertCacheCoherent(t, a, "after freezePlayback")

	// And the consequence, stated as behaviour: re-offering the frozen state
	// must read as no change. With a stale encoding it would look like a
	// change, and the app would emit on every poll forever.
	a.mu.RLock()
	frozen := *a.lastState
	a.mu.RUnlock()
	if changed, _ := a.stateChanged(&frozen); changed {
		t.Error("the frozen state compares as changed against itself")
	}
}

func TestBlankPlaybackClearsTheCachedEncoding(t *testing.T) {
	a := &App{emit: &recordingEmitter{}}
	a.mu.Lock()
	a.setLastStateLocked(playing("Loaded", 1), nil)
	a.mu.Unlock()

	a.blankPlayback()
	assertCacheCoherent(t, a, "after blankPlayback")
}

// The check still has to notice real changes — including the smallest one the
// poll produces, a progress tick with everything else identical.
func TestStateChangedStillDetectsChanges(t *testing.T) {
	a := &App{emit: &recordingEmitter{}}
	a.mu.Lock()
	a.setLastStateLocked(playing("Loaded", 30_000), nil)
	a.mu.Unlock()

	cases := []struct {
		name string
		next *types.PlaybackState
		want bool
	}{
		{"identical", playing("Loaded", 30_000), false},
		{"progress moved", playing("Loaded", 32_000), true},
		{"different track", playing("Other", 30_000), true},
		{"nothing playing", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := a.stateChanged(c.next); got != c.want {
				t.Fatalf("stateChanged = %v, want %v", got, c.want)
			}
		})
	}
}

// stateChanged hands back the encoding it just computed so the caller can
// store it instead of marshalling again. If it returned something else, the
// cache would be poisoned at the moment of the store rather than later.
func TestStateChangedReturnsTheEncodingOfWhatItWasGiven(t *testing.T) {
	a := &App{emit: &recordingEmitter{}}
	a.mu.Lock()
	a.setLastStateLocked(playing("Loaded", 1), nil)
	a.mu.Unlock()

	next := playing("Loaded", 2)
	changed, encoded := a.stateChanged(next)
	if !changed {
		t.Fatal("a progress change read as no change")
	}
	want, _ := json.Marshal(next)
	if string(encoded) != string(want) {
		t.Fatalf("returned encoding does not describe the snapshot\n got: %s\nwant: %s", encoded, want)
	}
}
