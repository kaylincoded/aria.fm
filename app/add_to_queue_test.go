package app

import (
	"reflect"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-2kfk. Commit 4f6c4b4 removed AddToQueue and parkQueueAdd while
// adding the hand-queued counters they feed. The frontend never stopped
// calling POST /api/AddToQueue, and nothing noticed: the route is registered
// by reflection over *App's exported methods, so deleting one deletes an
// endpoint silently.
//
// The behavioural half of this proof — that the click actually queues a track
// — needs the E2E harness that does not exist yet (w1-frontend-proof-05), and
// the general form of the surface check is w2-backend-seams-01. This test
// covers the specific regression that shipped.

func TestAddToQueueIsExportedOnApp(t *testing.T) {
	// registerAPI walks reflect.TypeOf((*app.App)) and mounts POST
	// /api/<MethodName> for each exported method, so presence in the
	// method set is what makes the endpoint exist.
	if _, ok := reflect.TypeOf((*App)(nil)).MethodByName("AddToQueue"); !ok {
		t.Fatal("*App has no exported AddToQueue — POST /api/AddToQueue does not exist, " +
			"and frontend/src/lib/backend.ts still calls it")
	}
}

// The counters 4f6c4b4 introduced are only meaningful if something records an
// add. Before this fix noteUserQueuedLocked had no caller at all, so the
// badge could never be anything but zero.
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
	if got := a.countQueued(q); got != 3 {
		t.Fatalf("countQueued = %d, want 3 (two of a, one of b; c was not hand-queued)", got)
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
	for _, uri := range []string{"", "spotify:episode:xyz", "spotify:track:"} {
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
