package window

import (
	"github.com/egoist/mygo/ui"

	"fmt"
	"testing"

	"aria.fm/pkg/types"
)

// The panel opens from the bar, fetches once, and shows its sections.
func TestQueuePanelOpens(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.queueOpen {
		t.Fatal("the bar's queue button didn't open the panel")
	}
	if got := next(t, calls); got != "get-queue" {
		t.Errorf("opening the panel called %q", got)
	}
	for _, want := range []string{"Queue", "NOW PLAYING", "NEXT IN QUEUE (2)", "Neon Grave", "Hollow Static"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// A second frame must not fetch again: the one-shot is per opening.
	settle(tt)
	select {
	case got := <-calls:
		t.Errorf("the open panel kept calling the backend: %q", got)
	default:
	}
	shot(t, tt, "queue-1280")
}

// A row starts the queue there rather than playing that track alone
// (aria.fm-bq4w).
func TestQueueRowPlaysFromThere(t *testing.T) {
	_, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	drain(calls)
	if err := tt.Click("Hollow Static"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "play-queue-at" {
		t.Errorf("a queue row called %q", got)
	}
}

// The close button closes it, and closing arms the next opening's fetch.
func TestQueuePanelCloses(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Close queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.queueOpen || tt.HasText("NEXT IN QUEUE") {
		t.Errorf("the panel stayed up: open %v, texts %q", s.queueOpen, tt.Texts())
	}
	drain(calls)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := next(t, calls); got != "get-queue" {
		t.Errorf("reopening called %q", got)
	}
}

// queue:state carries the snapshot, not just the badge's count: an empty
// queue and no queue at all read differently.
func TestQueueStateEvent(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	edit(s, tt, func() { s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3]}) })
	settle(tt)
	if !tt.HasText("NOW PLAYING") || !tt.HasText("Nothing queued.") {
		t.Errorf("with an empty queue, texts %q", tt.Texts())
	}
	shot(t, tt, "queue-empty")
	edit(s, tt, func() { s.setQueue(nil) })
	settle(tt)
	if !tt.HasText("Nothing playing") || !tt.HasText("Start a track from your library or search and the queue will fill in here.") {
		t.Errorf("without a queue, texts %q", tt.Texts())
	}
	shot(t, tt, "queue-none")
}

// TestQueueScreenshots writes the panel at the widths the layout changes at.
func TestQueueScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		s, tt, _ := newTestShell(t, sz.w, sz.h, false)
		edit(s, tt, func() { s.queueOpen = true })
		settle(tt)
		shot(t, tt, fmt.Sprintf("queue-%dx%d", sz.w, sz.h))
	}
}

// The queue panel stops at the bar's top (aria.fm-0hrx.25), where the
// TSX's fixed h-full z-20 ran it over the bar (aria.fm-epux.11): the bar
// is whole under it, and its toggle takes the click that closes the panel.
func TestQueuePanelLeavesTheBarLive(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Toggle queue")
	if !ok {
		t.Fatal("no queue toggle in the bar")
	}
	edit(s, tt, func() { s.queueOpen = true })
	settle(tt)
	shot(t, tt, "queue-over-bar")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	if s.queueOpen {
		t.Error("the bar's toggle took no click with the panel open: the panel covers the bar")
	}
}
