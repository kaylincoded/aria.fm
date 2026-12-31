package window

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// editableQueue is the fixture with a queue the listener can edit
// (aria.fm-0hrx.9): EditQueue applies an edit as the player does, and fail
// refuses every edit.
type editableQueue struct {
	*fixture
	mu    sync.Mutex
	q     *types.Queue
	fail  error
	edits [][]string
	n     int
}

func (e *editableQueue) GetQueue() (*types.Queue, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	q := *e.q
	q.Queue = slices.Clone(e.q.Queue)
	q.QueuedAt = slices.Clone(e.q.QueuedAt)
	q.QueueIDs = slices.Clone(e.q.QueueIDs)
	return &q, nil
}

func (e *editableQueue) EditQueue(entries []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.edits = append(e.edits, slices.Clone(entries))
	if e.fail != nil {
		return e.fail
	}
	ids, tracks := queuedRows(e.q)
	byID := map[string]types.Track{}
	for i, id := range ids {
		byID[id] = tracks[i]
	}
	known := map[string]types.Track{}
	for _, t := range fixtureSongs {
		known[t.URI] = t
	}
	known[fixtureQueued.URI] = fixtureQueued
	var newIDs []string
	var newTracks []types.Track
	for _, en := range entries {
		if t, ok := byID[en]; ok {
			newIDs, newTracks = append(newIDs, en), append(newTracks, t)
			delete(byID, en)
		} else if t, ok := known[en]; ok {
			e.n++
			newIDs, newTracks = append(newIDs, "n"+itoa(e.n)), append(newTracks, t)
		}
	}
	e.q = withQueued(e.q, newIDs, newTracks)
	return nil
}

func (e *editableQueue) lastEdit() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.edits) == 0 {
		return nil
	}
	return e.edits[len(e.edits)-1]
}

// The three songs the listener queued, then the rest of the album.
var (
	queuedA, queuedB, queuedC = fixtureSongs[4], fixtureQueued, fixtureSongs[7]
)

// editableQueueShell is a shell with the queue panel open on a queue of
// three songs the listener queued.
func editableQueueShell(t *testing.T) (*Shell, *ui.Tester, *editableQueue) {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, false)
	b := &editableQueue{fixture: s.b.(*fixture), q: &types.Queue{
		CurrentlyPlaying: &fixtureSongs[3],
		Queue:            []types.Track{queuedA, queuedB, queuedC, fixtureSongs[2]},
		Queued:           3,
		QueuedAt:         []int{0, 1, 2},
		QueueIDs:         []string{"q1", "q2", "q3"},
		Editable:         true,
		Context:          &types.QueueContext{Type: "album", URI: fixtureSongs[3].Album.URI, Name: fixtureSongs[3].Album.Name},
	}}
	s.b = b
	onShell(s, tt, func() { s.queueOpen = true })
	settle(tt)
	return s, tt, b
}

// queuedNames is the songs the panel lists as queued by hand, in order.
func queuedNames(s *Shell) []string {
	q := queueState(s).q
	if q == nil {
		return nil
	}
	_, tracks := queuedRows(q)
	out := make([]string, len(tracks))
	for i, t := range tracks {
		out[i] = t.Name
	}
	return out
}

// queueRowAt is where the queue panel's row of the song named name is.
func queueRowAt(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	in := false
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleList {
			in = n.Name == queueListLabel
			continue
		}
		if in && n.Role == ui.RoleListItem && n.Name == name {
			return n.Bounds
		}
	}
	t.Fatalf("no queue row for %q", name)
	return ui.Rect{}
}

func names3(a, b, c types.Track) []string { return []string{a.Name, b.Name, c.Name} }

func TestAQueuedSongIsRemovedFromItsRowAndComesBackWithUndo(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	if err := tt.Hover(queuedB.Name); err != nil {
		t.Fatal(err)
	}
	shot(t, tt, "queue-edit-hover")
	if err := tt.Click("Remove " + queuedB.Name + " from the queue"); err != nil {
		t.Fatalf("no remove on the hovered row: %v", err)
	}
	// It goes at once, before the backend answers.
	if got := queuedNames(s); !slices.Equal(got, []string{queuedA.Name, queuedC.Name}) {
		t.Fatalf("shown at once: %v", got)
	}
	settle(tt)
	if got := b.lastEdit(); !slices.Equal(got, []string{"q1", "q3"}) {
		t.Fatalf("sent %v", got)
	}
	undo := "Removed " + quoted(queuedB.Name) + " from the queue."
	if !tt.HasText(undo) {
		t.Fatalf("no toast %q among %q", undo, tt.Texts())
	}
	shot(t, tt, "queue-edit-removed")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := b.lastEdit(); !slices.Equal(got, []string{"q1", queuedB.URI, "q3"}) {
		t.Fatalf("Undo sent %v", got)
	}
	if got := queuedNames(s); !slices.Equal(got, names3(queuedA, queuedB, queuedC)) {
		t.Fatalf("after Undo: %v", got)
	}
}

func TestTheQueueClearsWithUndo(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	if err := tt.Click("Clear the queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := b.lastEdit(); got == nil || len(got) != 0 {
		t.Fatalf("sent %v", got)
	}
	if tt.HasText("NEXT IN QUEUE (3)") || len(queuedNames(s)) != 0 {
		t.Fatalf("still queued: %v", queuedNames(s))
	}
	if q := queueState(s).q; q == nil || len(q.Queue) != 1 || q.Queue[0].URI != fixtureSongs[2].URI {
		t.Errorf("what plays after the queue left with it: %v", q)
	}
	shot(t, tt, "queue-edit-cleared")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedA, queuedB, queuedC)) {
		t.Fatalf("after Undo: %v", got)
	}
}

// A refused edit puts the queue back and says why.
func TestARefusedEditPutsTheQueueBack(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	b.fail = errors.New("The queue didn't change. Try again.")
	if err := tt.Hover(queuedA.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Remove " + queuedA.Name + " from the queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedA, queuedB, queuedC)) {
		t.Fatalf("after a refusal: %v", got)
	}
	if !tt.HasText("The queue didn't change. Try again.") {
		t.Errorf("the refusal said nothing: %q", tt.Texts())
	}
	if tt.HasText("Removed " + quoted(queuedA.Name) + " from the queue.") {
		t.Error("a refused removal offered an Undo")
	}
}

func TestTheKeysMoveAndRemoveTheChosenQueuedSong(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	tabsTo(t, tt, queueListLabel, 60)
	for chosenRow(tt, queueListLabel) != queuedA.Name {
		press(tt, ui.KeyDown)
		if chosenRow(tt, queueListLabel) == fixtureSongs[2].Name {
			t.Fatalf("never chose %q", queuedA.Name)
		}
	}
	tt.Key(ui.Alt, ui.KeyDown)
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedB, queuedA, queuedC)) {
		t.Fatalf("Alt+Down: %v", got)
	}
	if got := b.lastEdit(); !slices.Equal(got, []string{"q2", "q1", "q3"}) {
		t.Fatalf("Alt+Down sent %v", got)
	}
	if got := chosenRow(tt, queueListLabel); got != queuedA.Name {
		t.Errorf("the choice did not follow the song it moved: %q", got)
	}
	tt.Key(ui.Alt, ui.KeyUp)
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedA, queuedB, queuedC)) {
		t.Fatalf("Alt+Up: %v", got)
	}
	press(tt, ui.KeyDelete)
	if got := queuedNames(s); !slices.Equal(got, []string{queuedB.Name, queuedC.Name}) {
		t.Fatalf("Delete: %v", got)
	}
}

func TestAQueuedSongIsDraggedToAnotherPlace(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	from, to := queueRowAt(t, tt, queuedC.Name), queueRowAt(t, tt, queuedA.Name)
	tt.Drag(ui.Point{X: from.X + 4, Y: from.Y + from.H/2}, ui.Point{X: to.X + 4, Y: to.Y + 2})
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedC, queuedA, queuedB)) {
		t.Fatalf("after the drag: %v (sent %v)", got, b.edits)
	}
	// A song of the album is not the listener's to move.
	rest := queueRowAt(t, tt, fixtureSongs[2].Name)
	tt.Drag(ui.Point{X: rest.X + 4, Y: rest.Y + rest.H/2}, ui.Point{X: to.X + 4, Y: to.Y + 2})
	settle(tt)
	if n := len(b.edits); n != 1 {
		t.Fatalf("dragging the album's song sent %v", b.edits)
	}
}

// While a queued song is held over the album's songs, a line after the last
// queued song says it goes there, the end of what the listener queued, and
// letting go puts it there.
func TestADraggedQueuedSongShowsWhereItGoes(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	from, over := queueRowAt(t, tt, queuedA.Name), queueRowAt(t, tt, fixtureSongs[2].Name)
	start := ui.Point{X: from.X + 4, Y: from.Y + from.H/2}
	end := ui.Point{X: over.X + 4, Y: over.Y + over.H/2}
	tt.PressButton(start, 0, 1)
	tt.MoveTo(ui.Point{X: start.X, Y: start.Y + 12})
	tt.MoveTo(end)
	if d := queueState(s).drop.Peek(); d != (queueDrop{on: true, at: 3}) {
		t.Fatalf("held over the album's song: %+v, want after the third queued song", d)
	}
	shot(t, tt, "queue-edit-drop-line")
	tt.ReleaseButton(end, 0)
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedB, queuedC, queuedA)) {
		t.Fatalf("after the drop: %v (sent %v)", got, b.edits)
	}
	if d := queueState(s).drop.Peek(); d.on {
		t.Fatalf("the line outlived the drop: %+v", d)
	}
}

// Where the queue cannot be changed here, the panel says where it can and
// draws no control that would do nothing.
func TestTheQueuePlayingElsewhereSaysWhereToChangeIt(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	b.mu.Lock()
	b.q.Editable, b.q.QueueIDs, b.q.EditNote = false, nil, "Playing on Pixel. Change the queue there."
	b.mu.Unlock()
	onShell(s, tt, func() { s.queueOpen = false })
	onShell(s, tt, func() { s.queueOpen = true })
	settle(tt)
	if !tt.HasText("Playing on Pixel. Change the queue there.") {
		t.Fatalf("no note among %q", tt.Texts())
	}
	if _, ok := tt.Find("Clear the queue"); ok {
		t.Error("Clear is drawn on a queue that cannot be changed")
	}
	if err := tt.Hover(queuedB.Name); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Remove " + queuedB.Name + " from the queue"); ok {
		t.Error("a remove button is drawn on a queue that cannot be changed")
	}
	shot(t, tt, "queue-edit-elsewhere")
}

func TestAQueuedRowsMenuRemovesAndMovesIt(t *testing.T) {
	s, tt, b := editableQueueShell(t)
	r := queueRowAt(t, tt, queuedB.Name)
	tt.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	for _, want := range []string{"Remove from queue", "Move up", "Move down", "Save to Liked Songs"} {
		if !tt.HasText(want) && !tt.HasText(strings.Replace(want, "Save to", "Remove from", 1)) {
			t.Errorf("no %q in the menu: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "queue-edit-menu")
	if err := tt.Click("Move up"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := queuedNames(s); !slices.Equal(got, names3(queuedB, queuedA, queuedC)) {
		t.Fatalf("Move up: %v (sent %v)", got, b.edits)
	}
}

func TestMoveItemsIsWhatAListsReorderAsks(t *testing.T) {
	in := []string{"a", "b", "c", "d", "e"}
	for _, c := range []struct {
		rows []int
		to   int
		want string
	}{
		{[]int{4}, 1, "aebcd"}, // fifth to second
		{[]int{0}, 5, "bcdea"},
		{[]int{1}, 3, "acbde"},
		{[]int{1, 3}, 0, "bdace"},
	} {
		if got := strings.Join(moveItems(in, c.rows, c.to), ""); got != c.want {
			t.Errorf("move %v before %d: %s, want %s", c.rows, c.to, got, c.want)
		}
	}
}
