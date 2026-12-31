package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"aria.fm/pkg/types"
)

// Queue editing (aria.fm-0hrx.9): removing, moving and clearing the tracks
// queued by hand. The service's Web API cannot remove or move a queued
// track, so this works only while this computer's own player is the one
// playing, which holds the queue and tells the service, and so the
// listener's other devices, of each change. Elsewhere the panel says where
// the queue can be changed instead.

// errQueueNotChanged is an edit the player took but never applied.
var errQueueNotChanged = errors.New("The queue didn't change. Try again.") //nolint:staticcheck // shown to the listener as it is

// queueEditWait is how long an edit is given to show in the player's queue.
const queueEditWait = 1500 * time.Millisecond

// queueEditPoll is how often the player's queue is read while waiting.
const queueEditPoll = 40 * time.Millisecond

// queuedTrack is a hand-queued track as the player holds it: ID names the
// one entry, so a song queued twice is two.
type queuedTrack struct{ ID, URI string }

// heldQueue reads the player's hand-queued tracks.
func heldQueue(p player) ([]queuedTrack, error) {
	ids, uris, err := p.QueuedTracks()
	if err != nil {
		return nil, err
	}
	out := make([]queuedTrack, 0, len(ids))
	for i := range min(len(ids), len(uris)) {
		out = append(out, queuedTrack{ID: ids[i], URI: uris[i]})
	}
	return out, nil
}

// queueEditState reports whether the hand-queued tracks can be changed here,
// with the player that changes them, and otherwise what to tell the
// listener, "" where there is nothing worth saying (nothing plays, or the
// player build cannot edit at all).
func (a *App) queueEditState() (player, string) {
	p := a.librespot
	if p == nil || !p.CanEditQueue() {
		return nil, ""
	}
	if a.standIn() != nil {
		return nil, "The queue can't be changed while Soloist plays."
	}
	a.mu.RLock()
	var elsewhere string
	switch {
	case a.remote != nil:
		elsewhere = a.remote.Name
	case a.lastState != nil && a.lastState.Device.ID != "" && a.lastState.Device.ID != a.ariaDeviceID:
		elsewhere = a.lastState.Device.Name
	}
	here := a.lastState != nil && a.ariaDeviceID != "" && a.lastState.Device.ID == a.ariaDeviceID
	a.mu.RUnlock()
	switch {
	case elsewhere != "":
		return nil, "Playing on " + elsewhere + ". Change the queue there."
	case !here:
		return nil, ""
	}
	return p, ""
}

// EditQueue sets the hand-queued tracks to entries, in that order: a queued
// track by its id (Queue.QueueIDs), or a track to queue by its URI. Tracks
// left out are removed, so one call removes, moves, clears (no entries) and
// restores (an undone removal comes back by URI). An id that has started
// playing meanwhile is skipped.
//
// It returns once the player's queue shows the edit, or an error the
// listener can read: the queue cannot be changed here, or the edit never
// landed. The panel rolls its own view back on an error.
func (a *App) EditQueue(entries []string) error {
	p, note := a.queueEditState()
	if p == nil {
		if note == "" {
			note = "The queue can't be changed right now."
		}
		return errors.New(note)
	}
	before, err := heldQueue(p)
	if err != nil {
		return err
	}
	want := expectedQueue(before, entries)
	if err := p.SetQueue(entries); err != nil {
		queueLog.Warn("EditQueue: the player refused the edit", "entries", len(entries), "err", err)
		return errQueueNotChanged
	}
	deadline := time.Now().Add(queueEditWait)
	for {
		got, err := heldQueue(p)
		if err == nil && queueShows(got, want) {
			break
		}
		if time.Now().After(deadline) {
			queueLog.Warn("EditQueue: the edit never showed in the player's queue", "want", len(want), "got", len(got), "err", err)
			return errQueueNotChanged
		}
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-time.After(queueEditPoll):
		}
	}
	queueLog.Info("EditQueue", "entries", len(entries))
	a.mu.Lock()
	a.queueRetired = false
	a.mu.Unlock()
	a.refreshQueueSoon()
	return nil
}

// expectedQueue is the URIs the player's queue holds once entries are
// applied to before: ids that are still queued keep their song, ids that
// are not are skipped, URIs are new entries.
func expectedQueue(before []queuedTrack, entries []string) []string {
	byID := make(map[string]string, len(before))
	for _, t := range before {
		byID[t.ID] = t.URI
	}
	want := make([]string, 0, len(entries))
	for _, e := range entries {
		if uri, ok := byID[e]; ok {
			want = append(want, uri)
			delete(byID, e) // an id named twice is kept once
			continue
		}
		if playableURI(e) {
			want = append(want, e)
		}
	}
	return want
}

// queueShows reports whether the player's queue got is the one wanted, or
// what is left of it once its first tracks played meanwhile.
func queueShows(got []queuedTrack, want []string) bool {
	uris := make([]string, len(got))
	for i, t := range got {
		uris[i] = t.URI
	}
	for k := 0; k <= len(want); k++ {
		if slices.Equal(uris, want[k:]) {
			return true
		}
	}
	return false
}

// withHeldQueue lays a Web API snapshot out as the player holds it, while
// the queue can be edited here: the hand-queued tracks first, each with its
// id, then what follows them in the player (upcoming, the playing track's
// URI first). The Web API's list catches up with an edit only after a
// moment, and names no ids; the player's is the truth at once. meta finds a
// track the snapshot does not hold, as one just put back by an undo.
func withHeldQueue(q *types.Queue, held []queuedTrack, upcoming []string, meta func(uri string) *types.Track) *types.Queue {
	if q == nil {
		return nil
	}
	known := make(map[string]*types.Track, len(q.Queue))
	for i := range q.Queue {
		if _, ok := known[q.Queue[i].URI]; !ok {
			known[q.Queue[i].URI] = &q.Queue[i]
		}
	}
	find := func(uri string) *types.Track {
		if t := known[uri]; t != nil {
			return t
		}
		return meta(uri)
	}
	out := *q
	out.Queue = make([]types.Track, 0, len(q.Queue)+len(held))
	out.QueuedAt, out.QueueIDs = nil, nil
	for _, h := range held {
		t := find(h.URI)
		if t == nil {
			// Named in no snapshot and not found: still a row, so an edit
			// made from the panel keeps it.
			t = &types.Track{URI: h.URI, Name: "Unknown song"}
		}
		out.QueuedAt = append(out.QueuedAt, len(out.Queue))
		out.QueueIDs = append(out.QueueIDs, h.ID)
		out.Queue = append(out.Queue, *t)
	}
	out.Queued = len(out.QueuedAt)
	// What follows the queue, as the player has it, for as long as the
	// snapshot names those songs: past them, the order is the player's
	// and the songs unknown, so the list ends there.
	next := upcoming
	if len(next) > 0 {
		next = next[1:]
	}
	j := 0
	for _, uri := range next {
		if j < len(held) && uri == held[j].URI {
			j++
			continue
		}
		t := known[uri]
		if t == nil {
			break
		}
		out.Queue = append(out.Queue, *t)
	}
	if len(next) == 0 {
		// No word from the player on what follows: the snapshot's rows that
		// are not the queue, as they stand.
		rest := make(map[string]int, len(held))
		for _, h := range held {
			rest[h.URI]++
		}
		for _, t := range q.Queue {
			if rest[t.URI] > 0 {
				rest[t.URI]--
				continue
			}
			out.Queue = append(out.Queue, t)
		}
	}
	out.Editable = true
	return &out
}

// playableURI reports whether e names a track or an episode, which an edit
// may queue; anything else the player refuses.
func playableURI(e string) bool {
	return strings.Contains(e, ":track:") || strings.Contains(e, ":episode:")
}

// queueTrackMeta is a track the queue names, for a row the Web API's
// snapshot does not hold yet: remembered from earlier snapshots, else
// looked up once.
func (a *App) queueTrackMeta(uri string) *types.Track {
	if t, ok := a.queueMeta.Load(uri); ok {
		return t.(*types.Track)
	}
	t, err := a.trackOf(uri)
	if err != nil || t == nil {
		return nil
	}
	a.queueMeta.Store(uri, t)
	return t
}

// noteQueueMeta remembers the tracks of a snapshot, so a song taken out and
// put back has its row at once.
func (a *App) noteQueueMeta(q *types.Queue) {
	if q == nil {
		return
	}
	for i := range q.Queue {
		t := q.Queue[i]
		a.queueMeta.Store(t.URI, &t)
	}
}
