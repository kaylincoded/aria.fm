package app

import (
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-6g5g. pollPlayback emits playback:state only on a change, so a
// client that connects between changes needs CurrentPlaybackSnapshot
// (aria.fm-i3mb).

func TestCurrentPlaybackSnapshotReturnsHeldState(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	a.lastState = &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: 42_000,
		Item:       &types.Track{Name: "held", URI: "spotify:track:held"},
	}
	a.mu.Unlock()

	got, err := a.CurrentPlaybackSnapshot()
	if err != nil {
		t.Fatalf("CurrentPlaybackSnapshot: %v", err)
	}
	if got == nil {
		t.Fatal("returned nil while a state was held")
	}
	if got.Item == nil || got.Item.Name != "held" || got.ProgressMs != 42_000 {
		t.Fatalf("got %+v, want the held snapshot", got)
	}
}

// Nothing held is not an error — it is a client that loaded before anything
// ever played, and the UI shows the idle strip.
func TestCurrentPlaybackSnapshotNilWhenNothingHeld(t *testing.T) {
	a := &App{}
	got, err := a.CurrentPlaybackSnapshot()
	if err != nil {
		t.Fatalf("CurrentPlaybackSnapshot: %v", err)
	}
	if got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

// The caller must not be able to mutate what the app is holding.
func TestCurrentPlaybackSnapshotIsACopy(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	a.lastState = &types.PlaybackState{ProgressMs: 1_000, Item: &types.Track{Name: "original"}}
	a.mu.Unlock()

	got, _ := a.CurrentPlaybackSnapshot()
	got.ProgressMs = 999_999

	again, _ := a.CurrentPlaybackSnapshot()
	if again.ProgressMs != 1_000 {
		t.Fatalf("mutating the returned snapshot changed the held one: %d", again.ProgressMs)
	}
}

// It must work during a dropout, when GetPlaybackState would not.
func TestCurrentPlaybackSnapshotServesDuringADropout(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	a.sessionState = SessionReconnecting
	a.lastState = &types.PlaybackState{
		IsPlaying: false,
		Item:      &types.Track{Name: "still on the bar", URI: "spotify:track:x"},
	}
	a.mu.Unlock()

	got, err := a.CurrentPlaybackSnapshot()
	if err != nil {
		t.Fatalf("CurrentPlaybackSnapshot during a dropout: %v", err)
	}
	if got == nil || got.Item == nil || got.Item.Name != "still on the bar" {
		t.Fatal("the held metadata did not survive a non-connected session state")
	}
}
