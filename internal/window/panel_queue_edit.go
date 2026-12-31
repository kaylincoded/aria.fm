package window

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// Editing the queue (aria.fm-0hrx.9): removing a song the listener queued,
// moving one, clearing them all, and undoing a removal or a clear. Only
// while this computer's own player plays (Queue.Editable): no other way to
// play can remove or move a queued song, and there the panel says where the
// queue can be changed instead (Queue.EditNote).
//
// An edit shows at once and goes to the backend after; one the backend
// refuses puts the queue back as it was and says why. Edits go out one at
// a time, in the order they were made, each from the queue the one before
// it left.

// queueEditable reports whether q's hand-queued songs can be edited now:
// the backend says so, and every one has its id. A song put back by an
// undo has none until the backend's next snapshot names it.
func queueEditable(q *types.Queue) bool {
	if q == nil || !q.Editable || len(q.QueueIDs) != len(q.QueuedAt) {
		return false
	}
	return !slices.Contains(q.QueueIDs, "")
}

// queuedRows is q's hand-queued songs, in order, each with its id.
func queuedRows(q *types.Queue) (ids []string, tracks []types.Track) {
	for n, i := range q.QueuedAt {
		if i < 0 || i >= len(q.Queue) {
			continue
		}
		tracks = append(tracks, q.Queue[i])
		id := ""
		if n < len(q.QueueIDs) {
			id = q.QueueIDs[n]
		}
		ids = append(ids, id)
	}
	return ids, tracks
}

// withQueued is q with its hand-queued songs replaced by tracks, with ids,
// first, as the backend lays an editable queue out; the rest follows as it
// was. q itself is not changed.
func withQueued(q *types.Queue, ids []string, tracks []types.Track) *types.Queue {
	out := *q
	queued := make(map[int]bool, len(q.QueuedAt))
	for _, i := range q.QueuedAt {
		queued[i] = true
	}
	out.Queue = append([]types.Track(nil), tracks...)
	out.QueuedAt, out.QueueIDs = make([]int, len(tracks)), append([]string(nil), ids...)
	for i := range tracks {
		out.QueuedAt[i] = i
	}
	for i, t := range q.Queue {
		if !queued[i] {
			out.Queue = append(out.Queue, t)
		}
	}
	out.Queued = len(tracks)
	return &out
}

// queueEdit is one edit: what the panel shows at once, and the entries the
// backend is sent (an id keeps that song, a URI queues one).
type queueEdit struct {
	shown   *types.Queue
	entries []string
	// undo, when set, is a toast's: what it says, and what Undo does.
	undo   string
	undoFn func()
}

// editQueue shows e at once and sends it after the edits before it. A
// refusal puts back the queue the panel had, if nothing has changed it
// since, says why, and reads the queue again: what the backend holds is
// the truth.
func (s *Shell) editQueue(st *queuePanel, e queueEdit) {
	before := st.q
	st.q = e.shown
	s.touch()
	prev, done := st.editing, make(chan struct{})
	st.editing = done
	background(func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		err := s.b.EditQueue(e.entries)
		var q *types.Queue
		if err != nil {
			q, _ = s.b.GetQueue()
		}
		s.update(func() {
			if err == nil {
				if e.undo != "" {
					s.toastAction(e.undo, toastInfo, "", "Undo", e.undoFn)
				}
				return
			}
			if st.q == e.shown {
				st.q = before
			}
			if q != nil {
				st.q = q
			}
			s.toast(err.Error(), toastError, "")
		})
	})
}

// removeQueued takes the hand-queued song with id out of the queue, with an
// Undo that puts it back where it was.
func (s *Shell) removeQueued(st *queuePanel, id string) {
	q := st.q
	if !queueEditable(q) {
		return
	}
	ids, tracks := queuedRows(q)
	at := slices.Index(ids, id)
	if at < 0 {
		return
	}
	gone := tracks[at]
	keep := slices.Delete(slices.Clone(ids), at, at+1)
	s.editQueue(st, queueEdit{
		shown:   withQueued(q, keep, slices.Delete(slices.Clone(tracks), at, at+1)),
		entries: keep,
		undo:    "Removed " + quoted(gone.Name) + " from the queue.",
		undoFn:  func() { s.restoreQueued(st, []types.Track{gone}, at) },
	})
}

// clearQueued takes every hand-queued song out, with an Undo that puts them
// back.
func (s *Shell) clearQueued(st *queuePanel) {
	q := st.q
	if !queueEditable(q) {
		return
	}
	_, tracks := queuedRows(q)
	if len(tracks) == 0 {
		return
	}
	s.editQueue(st, queueEdit{
		shown:   withQueued(q, nil, nil),
		entries: []string{},
		undo:    "Cleared the queue.",
		undoFn:  func() { s.restoreQueued(st, tracks, 0) },
	})
}

// restoreQueued puts songs that were taken out back into the queue, at
// their place among what is queued now, by their URIs. They have no ids
// until the backend's next snapshot, and the queue is not edited until then.
func (s *Shell) restoreQueued(st *queuePanel, songs []types.Track, at int) {
	q := st.q
	if !queueEditable(q) {
		s.toast("The queue can't be changed right now.", toastError, "")
		return
	}
	ids, tracks := queuedRows(q)
	at = min(max(at, 0), len(ids))
	entries := slices.Clone(ids[:at])
	shownIDs := slices.Clone(ids[:at])
	for _, t := range songs {
		entries = append(entries, t.URI)
		shownIDs = append(shownIDs, "")
	}
	entries = append(entries, ids[at:]...)
	shownIDs = append(shownIDs, ids[at:]...)
	shownTracks := slices.Concat(tracks[:at], songs, tracks[at:])
	s.editQueue(st, queueEdit{shown: withQueued(q, shownIDs, shownTracks), entries: entries})
}

// moveQueued moves the hand-queued songs at the places from (among the
// queued ones) before the one at to, len for the end.
func (s *Shell) moveQueued(st *queuePanel, from []int, to int) {
	q := st.q
	if !queueEditable(q) || len(from) == 0 {
		return
	}
	ids, tracks := queuedRows(q)
	for _, i := range from {
		if i < 0 || i >= len(ids) {
			return
		}
	}
	to = min(max(to, 0), len(ids))
	movedIDs := moveItems(ids, from, to)
	if slices.Equal(movedIDs, ids) {
		return
	}
	s.editQueue(st, queueEdit{shown: withQueued(q, movedIDs, moveItems(tracks, from, to)), entries: movedIDs})
}

// moveQueuedBy moves the hand-queued song with id one place up (-1) or
// down (+1), as Alt+Up and Alt+Down do.
func (s *Shell) moveQueuedBy(st *queuePanel, id string, by int) {
	if st.q == nil {
		return
	}
	ids, _ := queuedRows(st.q)
	at := slices.Index(ids, id)
	switch {
	case at < 0:
	case by < 0 && at > 0:
		s.moveQueued(st, []int{at}, at-1)
	case by > 0 && at < len(ids)-1:
		s.moveQueued(st, []int{at}, at+2)
	}
}

// moveItems is items with those at the places rows moved, in order, before
// the one at to (len for the end): what a list's Reorder asks for.
func moveItems[T any](items []T, rows []int, to int) []T {
	taken := make(map[int]bool, len(rows))
	moved := make([]T, 0, len(rows))
	for _, r := range rows {
		taken[r] = true
		moved = append(moved, items[r])
	}
	out := make([]T, 0, len(items))
	at := -1
	for i, it := range items {
		if i == to {
			at = len(out)
		}
		if !taken[i] {
			out = append(out, it)
		}
	}
	if at < 0 {
		at = len(out)
	}
	return slices.Insert(out, at, moved...)
}

// queuedKey is the list key of a hand-queued row the listener can edit: its
// id, which follows it as it moves.
func queuedKey(id string) string { return "m:" + id }

// queuedID is the id in a queuedKey, "" for another row's key.
func queuedID(key string) string {
	id, ok := strings.CutPrefix(key, "m:")
	if !ok {
		return ""
	}
	return id
}

// queueMenu is the items a hand-queued row's menu starts with while the
// queue can be edited: those that apply to it where it is.
func (s *Shell) queueMenu(st *queuePanel, id string) []menuItem {
	if !queueEditable(st.q) {
		return nil
	}
	ids, _ := queuedRows(st.q)
	at := slices.Index(ids, id)
	if at < 0 {
		return nil
	}
	items := []menuItem{{label: "Remove from queue", onSelect: func() { s.removeQueued(st, id) }}}
	if at > 0 {
		items = append(items, menuItem{label: "Move up", onSelect: func() { s.moveQueuedBy(st, id, -1) }})
	}
	if at < len(ids)-1 {
		items = append(items, menuItem{label: "Move down", onSelect: func() { s.moveQueuedBy(st, id, 1) }})
	}
	return items
}

// dragShadow lifts a queued song dragged to another place.
var dragShadow = style.BoxShadow{Y: 4, Blur: 12, Color: style.RGBA(0, 0, 0, 0.3)}

// queueRowIDs is the id of each of q's rows by its place, "" for a row that
// cannot be edited.
func queueRowIDs(q *types.Queue) []string {
	ids := make([]string, len(q.Queue))
	if !queueEditable(q) {
		return ids
	}
	for n, i := range q.QueuedAt {
		if i >= 0 && i < len(ids) {
			ids[i] = q.QueueIDs[n]
		}
	}
	return ids
}

// queueDrag is a hand-queued song dragged to another place among them.
type queueDrag struct{ id string }

// queueDrop is where a queueDrag over the list would go: before the queued
// song at at, len for after the last; on is false while none is over it.
type queueDrop struct {
	on bool
	at int
}

// dragQueued makes a hand-queued row's button drag it. A press that moves a
// little is still a press that plays.
func (s *Shell) dragQueued(row ui.Element, id string) {
	row.DragFrom(func() any { return queueDrag{id: id} }).DragStartDistance(8).
		DragLook(style.Opacity(0.95), style.Background(s.k.Card), style.Radius(rounded), style.Shadow(dragShadow))
}

// takesQueuedDrop makes the list row el, keyed key, take a queued song
// dropped on it: before or after it, by the half it is dropped on, when it
// is queued too, else after the last queued song, since those come first.
// A line between rows shows where it would go, drawn over the gap so
// nothing moves (aria.fm-0hrx.9).
func (s *Shell) takesQueuedDrop(st *queuePanel, el ui.Element, key string, items func() []queueItem) {
	at := func(p ui.Point) int {
		ids := queuedIDs(items())
		i := slices.Index(ids, queuedID(key))
		if i < 0 {
			return len(ids)
		}
		_, top := el.LocalToWindow(0, 0)
		if p.Y >= top+el.Bounds().H/2 {
			i++
		}
		return i
	}
	el.OnDragMove(func(_ queueDrag, p ui.Point) { st.drop.Set(queueDrop{on: true, at: at(p)}) })
	el.OnDragOver(func(_ queueDrag, over bool) {
		if !over {
			st.drop.Set(queueDrop{})
		}
	})
	el.OnDrop(func(v queueDrag, p ui.Point) {
		st.drop.Set(queueDrop{})
		ids := queuedIDs(items())
		if from := slices.Index(ids, v.id); from >= 0 {
			s.act(func() { s.moveQueued(st, []int{from}, at(p)) })()
		}
	})
	id := queuedID(key)
	if id == "" {
		return
	}
	line := func(before bool) {
		edge := style.Top(-listGap/2 - 1)
		if !before {
			edge = style.Bottom(-listGap/2 - 1)
		}
		ui.Show(func() bool {
			d := st.drop.Get()
			if !d.on {
				return false
			}
			ids := queuedIDs(items())
			i := slices.Index(ids, id)
			return i >= 0 && (before && d.at == i || !before && i == len(ids)-1 && d.at == len(ids))
		}, func() {
			ui.Row().Key("drop-line").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), edge, style.Height(2),
				style.Radius(1), s.themed(func() style.Attr { return style.Background(s.k.Primary) }))
		})
	}
	line(true)
	line(false)
}

// queuedIDs is the ids of the hand-queued rows among items, in order.
func queuedIDs(items []queueItem) []string {
	var ids []string
	for _, it := range items {
		if id := queuedID(it.key); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// queuedHeading is the heading of the listener's own queued songs: with
// Clear at its end while they can be edited, and under it, while they
// cannot, where they can be.
func (s *Shell) queuedHeading(st *queuePanel, label string) {
	k := &s.k
	ui.Row().Key("queued-heading").Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Start)).Children(func() {
		s.queueHeading(label, 8)
		ui.Show(s.when(func() bool { return queueEditable(st.q) }), func() {
			b := ui.ButtonBase().Key("clear-queue").Label("Clear the queue").Style(style.Radius(linkRadius))
			b.OnClick(s.act(func() { s.clearQueued(st) }))
			b.Children(func() {
				text10.on(ui.Text("CLEAR")).Style(style.LetterSpacing(1),
					s.themed(func() style.Attr {
						return style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.GroupHover(style.TextColor(k.Foreground)), style.Hover(style.TextColor(k.Foreground)))
					}))
			})
		})
	})
	ui.Show(s.when(func() bool { return st.q != nil && !st.q.Editable && st.q.EditNote != "" }), func() {
		textXS.on(ui.Text(s.text(func() string {
			if st.q == nil {
				return ""
			}
			return st.q.EditNote
		})).Key("queue-note").Style(style.Margin(-4, 0, 8, 0))).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
	})
}
