package window

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
)

// playedQueue counts the plays an editableQueue is asked for.
type playedQueue struct {
	*editableQueue
	plays atomic.Int32
}

func (p *playedQueue) PlayQueueAt(string) error {
	p.plays.Add(1)
	return nil
}

// titleIn is the middle of the song's title in the row's button at r, past
// the row's padding, its picture and the gap.
func titleIn(r ui.Rect) ui.Point { return ui.Point{X: r.X + 8 + 36 + 12 + 10, Y: r.Y + 6 + 10} }

// A song's name in the queue opens its album at the song, as everywhere
// else, and does not play it; the rest of the row still plays
// (aria.fm-kw5t.9).
func TestQueueTitlesOpenTheirAlbum(t *testing.T) {
	s, tt, eq := editableQueueShell(t)
	b := &playedQueue{editableQueue: eq}
	s.b = b
	row := queueRowAt(t, tt, queuedB.Name)
	tt.MoveTo(titleIn(row))
	settle(tt)
	shot(t, tt, "queue-title-hover")
	tt.ClickAt(titleIn(row))
	settle(tt)
	at := s.nav.current()
	if at.kind != "album" || at.id != queuedB.Album.ID {
		t.Fatalf("the title went to %+v, want the album %s", at, queuedB.Album.ID)
	}
	if !s.queueOpen {
		t.Error("the queue closed")
	}
	if b.plays.Load() != 0 {
		t.Error("the title played the song")
	}
	// Right of the names, before the heart.
	row = queueRowAt(t, tt, queuedB.Name)
	tt.ClickAt(ui.Point{X: row.X + row.W*0.6, Y: row.Y + 4})
	settle(tt)
	if b.plays.Load() != 1 {
		t.Errorf("the row beside the title played %d times, want once", b.plays.Load())
	}
}

// A queued song is still dragged by its title, and the press that dragged
// it opens nothing (aria.fm-kw5t.9).
func TestAQueuedSongIsDraggedByItsTitle(t *testing.T) {
	s, tt, _ := editableQueueShell(t)
	was := s.nav.current()
	from, to := queueRowAt(t, tt, queuedC.Name), queueRowAt(t, tt, queuedA.Name)
	tt.Drag(titleIn(from), ui.Point{X: to.X + 70, Y: to.Y + 2})
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedC, queuedA, queuedB)) {
		t.Errorf("after the drag: %v", got)
	}
	if at := s.nav.current(); at != was {
		t.Errorf("the drag went to %+v", at)
	}
}

// The row's menu opens over its title.
func TestQueueTitlesHaveTheRowsMenu(t *testing.T) {
	_, tt, _ := editableQueueShell(t)
	tt.RightClickAt(titleIn(queueRowAt(t, tt, queuedB.Name)))
	settle(tt)
	if !tt.HasText("Remove from queue") {
		t.Errorf("no row menu over the title: %q", tt.Texts())
	}
}
