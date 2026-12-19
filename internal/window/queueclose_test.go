package window

import (
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// App.tsx:454 (aria.fm-i24e.19.20): "The last track ended and nothing is
// queued behind it: the session is over, so the panel has nothing left to
// show and closes itself." queueHadContent keeps it from closing when it
// was opened on a session that was already empty (aria.fm-bq4w).

func TestQueuePanelClosesWhenTheSessionEnds(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.queueOpen = true })
	settle(tt)
	if !tt.HasText("Queue") {
		t.Fatal("the panel didn't open")
	}
	e := pbEmitter(s)
	// The backend's end of list: blankPlayback, then refreshQueue.
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	e.Emit(app.WireEvent("queue:state", (*types.Queue)(nil)))
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	shot(t, tt, "queue-after-drain")
	if s.st.track != nil || s.queueCount() != 0 {
		t.Fatalf("setup: track %v, count %d", s.st.track, s.queueCount())
	}
	if s.queueOpen {
		t.Errorf("the queue drained and the bar went idle, and the panel is still open")
	}
	if _, ok := tt.Find("Close queue"); ok {
		t.Errorf("the panel is still drawn")
	}
}

// It stays while there is anything to show: a track loaded with nothing
// queued, or tracks queued with nothing loaded.
func TestQueuePanelStaysWhileThereIsContent(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.queueOpen = true })
	settle(tt)
	e := pbEmitter(s)
	e.Emit(app.WireEvent("queue:state", (*types.Queue)(nil)))
	settle(tt)
	if !s.queueOpen {
		t.Errorf("the panel closed with a track still loaded")
	}
	e.Emit(app.WireEvent("queue:state", &types.Queue{Queued: 2, Queue: []types.Track{fixtureSongs[0], fixtureSongs[1]}}))
	settle(tt)
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	settle(tt)
	if !s.queueOpen {
		t.Errorf("the panel closed with two tracks waiting")
	}
	e.Emit(app.WireEvent("queue:state", (*types.Queue)(nil)))
	settle(tt)
	if s.queueOpen {
		t.Errorf("the panel stayed after the last of it went")
	}
}

// Opened on a session that is already empty, it stays: there was nothing to
// drain. And once something has been in it, it closes when that ends.
func TestQueuePanelOpenedEmptyStays(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	if s.st.track != nil || s.queueCount() != 0 {
		t.Fatalf("setup: the idle fixture has track %v, count %d", s.st.track, s.queueCount())
	}
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	if !s.queueOpen {
		t.Fatalf("opened on an empty session, the panel closed itself")
	}
	e := pbEmitter(s)
	tr := fixtureSongs[0]
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &tr, IsPlaying: true}))
	settle(tt)
	if !s.queueOpen {
		t.Fatalf("the panel closed when a track started")
	}
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	settle(tt)
	if s.queueOpen {
		t.Errorf("the session it had been showing ended and the panel is still open")
	}
}
