package window

import (
	"testing"
)

// lib/queueCount.ts reads GetQueue once at mount, so the bar shows what is
// waiting as the window opens. The QA sweep saw the 0.8.x app's bar show "2" and
// the native one nothing, with the same fixture (aria.fm-i24e.19.47): the
// native app makes the same read, in loadLive, and the fixture the tests
// draw (loadFixture) is loaded without it. This is that read, against the
// fixture's backend.
func TestQueueCountIsSeededOnArrival(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if _, ok := tt.Find("Toggle queue"); !ok {
		t.Fatalf("setup: the fixture shell already has a count: %q", tt.Texts())
	}
	q, err := s.b.GetQueue()
	if err != nil || q == nil || q.Queued != 2 {
		t.Fatalf("setup: the fixture's queue is %+v, %v", q, err)
	}
	edit(s, tt, func() { s.seedQueue() })
	settle(tt)
	shot(t, tt, "queue-count-on-arrival")
	if s.queueCount() != 2 {
		t.Errorf("after the arrival read the count is %d, want the fixture's 2", s.queueCount())
	}
	if _, ok := tt.Find("Toggle queue, 2 waiting"); !ok {
		t.Errorf("the queue button doesn't say what is waiting: %q", tt.Texts())
	}
	if !tt.HasText("2") {
		t.Errorf("no badge on the bar")
	}
	// The panel has the snapshot too, before it is ever opened.
	if st := queueState(s); st.q == nil || len(st.q.Queue) != len(q.Queue) {
		t.Errorf("the panel didn't take the snapshot: %+v", st.q)
	}
}
