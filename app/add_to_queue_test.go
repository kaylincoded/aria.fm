package app

import (
	"reflect"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-2kfk: when the UI reached App over HTTP, routes were registered by
// reflection over its exported methods, so deleting one deleted an endpoint
// silently. cmd/aria.fm's Backend interface makes that a compile error now;
// this holds the method for anything else that calls App.

func TestAddToQueueIsExportedOnApp(t *testing.T) {
	if _, ok := reflect.TypeOf((*App)(nil)).MethodByName("AddToQueue"); !ok {
		t.Fatal("*App has no exported AddToQueue, " +
			"and cmd/aria.fm's Backend still calls it")
	}
}

// The hand-queued counters only mean something if an add is recorded.
func TestUserQueuedCounterHasEffect(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	a.noteUserQueuedLocked("spotify:track:a")
	a.noteUserQueuedLocked("spotify:track:a")
	a.noteUserQueuedLocked("spotify:track:b")
	a.mu.Unlock()

	q := &types.Queue{Queue: []types.Track{
		track("a"), track("a"), track("b"), track("c"),
	}}
	if got := len(a.userQueuedAt(q)); got != 3 {
		t.Fatalf("%d queued by hand, want 3 (two of a, one of b; c was not hand-queued)", got)
	}
}

// A parked add is a hand-queued track too: withPending appends it to the
// snapshot, so the badge has to count it there.
func TestParkedAddIsCountedAsUserQueued(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	a.pendingQueue = append(a.pendingQueue, track("parked"))
	a.noteUserQueuedLocked("spotify:track:parked")
	a.mu.Unlock()

	q := a.withCounts(a.withPending(nil))
	if q == nil {
		t.Fatal("a parked add should synthesise a snapshot, got nil")
	}
	if q.Queued != 1 {
		t.Fatalf("Queued = %d, want 1", q.Queued)
	}
}

// parkQueueAdd rejects what it cannot draw before it reaches the API client,
// so this branch is reachable without a live session.
func TestParkQueueAddRejectsNonTrackURI(t *testing.T) {
	a := &App{}
	for _, uri := range []string{"", "spotify:album:xyz", "spotify:episode:", "spotify:track:"} {
		err := a.parkQueueAdd(uri)
		if err == nil {
			t.Errorf("parkQueueAdd(%q) = nil, want an error naming the problem", uri)
			continue
		}
		if !strings.Contains(err.Error(), "can't queue") {
			t.Errorf("parkQueueAdd(%q) error = %v, want it to say what went wrong", uri, err)
		}
	}
}
