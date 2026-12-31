package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// Spotify's up-next queue, and the three things the app compensates for in
// it: a queue add against no live session is accepted and dropped
// (pendingQueue), the endpoint cannot distinguish a hand-queued track from the
// next album track (userQueued), and it answers with a stale list for a beat
// after a context switch (queueSettle).

// GetQueue returns the now-playing track plus the upcoming queue, or nil
// if there is no active playback context and nothing is parked.
//
// Parked adds are appended after whatever the service holds, matching the order
// they go out on flush.
func (a *App) GetQueue() (*types.Queue, error) {
	a.mu.RLock()
	retired := a.queueRetired
	a.mu.RUnlock()
	// A finished list is not a queue, whatever the service still says about it.
	// Parked adds made since then are, so they still come through.
	if retired {
		return a.withCounts(a.withPending(nil)), nil
	}
	q, err := a.api.GetQueue(a.ctx)
	if err != nil {
		return nil, err
	}
	a.noteExplicitAhead(q)
	a.noteQueueMeta(q)
	q = a.withContext(a.withEditing(q))
	a.noteQueueSnap(q)
	return q, nil
}

// withEditing is a snapshot with its hand-queued tracks: as the player here
// holds them, ready to edit, when the queue can be edited here
// (aria.fm-0hrx.9); otherwise counted as they always were, with the reason
// editing is not possible where there is one.
func (a *App) withEditing(q *types.Queue) *types.Queue {
	p, note := a.queueEditState()
	if p != nil && q != nil {
		if held, err := heldQueue(p); err == nil {
			return withHeldQueue(q, held, p.UpcomingTracks(), a.queueTrackMeta)
		}
	}
	q = a.withCounts(a.withPending(q))
	if q != nil {
		q.EditNote = note
	}
	return q
}

// withPending appends the parked queue to a Spotify snapshot, synthesising
// one when Spotify has no session to report.
func (a *App) withPending(q *types.Queue) *types.Queue {
	a.mu.RLock()
	pending := append([]types.Track(nil), a.pendingQueue...)
	a.mu.RUnlock()
	if len(pending) == 0 {
		return q
	}
	if q == nil {
		q = &types.Queue{}
	}
	q.Queue = append(q.Queue, pending...)
	return q
}

// withCounts stamps the "beyond what you started" total onto a snapshot
// before it leaves the app.
func (a *App) withCounts(q *types.Queue) *types.Queue {
	if q == nil {
		return nil
	}
	q.QueuedAt = a.userQueuedAt(q)
	q.Queued = len(q.QueuedAt)
	return q
}

// AddToQueue appends a track URI to the aria.fm queue. URI shape:
// "spotify:track:<id>" or "spotify:episode:<id>".
//
// With no live session Spotify would accept and discard the add, so it is
// parked locally until one exists (aria.fm-bq4w, aria.fm-2kfk).
func (a *App) AddToQueue(uri string) error {
	if _, locked := a.lockedEpisodes.Load(strings.TrimPrefix(uri, types.EpisodeURI)); locked {
		return errors.New("Only for this podcast's subscribers.") //nolint:staticcheck // shown to the listener as it is
	}
	// Another device's queue is its own: an add goes straight to it.
	if id := a.remoteID(); id != "" {
		if err := a.api.AddToQueue(a.ctx, uri, id); err != nil {
			return err
		}
		a.refreshQueueSoon()
		return nil
	}
	a.mu.RLock()
	live := a.cloudActive
	a.mu.RUnlock()
	if live {
		if err := a.api.AddToQueue(a.ctx, uri, a.deviceID()); err != nil {
			return err
		}
		a.mu.Lock()
		a.queueRetired = false
		a.noteUserQueuedLocked(uri)
		a.mu.Unlock()
		// queue:state otherwise goes out only on a track change, so an open
		// panel would never see the add.
		a.refreshQueueSoon()
		return nil
	}
	return a.parkQueueAdd(uri)
}

// refreshQueueSoon re-reads the queue a few times shortly after a write:
// Spotify's queue endpoint is eventually consistent with a POST to it.
func (a *App) refreshQueueSoon() {
	work.Go(queueLog, "refreshQueueSoon", func() {
		// The last read lands past any settle window, so a legitimately empty
		// queue still gets published.
		for _, d := range []time.Duration{250 * time.Millisecond, 1200 * time.Millisecond, 2 * time.Second} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
			}
			a.refreshQueue()
		}
	})
}

// parkQueueAdd holds a URI until a playback session exists. The track's
// metadata is fetched now so the panel shows a real row, and queue:state goes
// out immediately so the add is visible.
func (a *App) parkQueueAdd(uri string) error {
	id := strings.TrimPrefix(strings.TrimPrefix(uri, "spotify:track:"), types.EpisodeURI)
	if id == "" || strings.ContainsRune(id, ':') {
		return fmt.Errorf("app: can't queue %q with nothing playing — start a track first", uri)
	}
	if types.EpisodeURI+id != uri {
		uri = "spotify:track:" + id
	}
	t, err := a.trackOf(uri)
	if err != nil {
		return err
	}
	if t == nil {
		return fmt.Errorf("app: can't queue %q: nothing is known of it", uri)
	}
	a.mu.Lock()
	a.pendingQueue = append(a.pendingQueue, *t)
	n := len(a.pendingQueue)
	a.queueRetired = false
	// withPending appends parked adds to the snapshot, so count them too.
	a.noteUserQueuedLocked(uri)
	a.mu.Unlock()
	queueLog.Info("AddToQueue: nothing playing — parked", "track", t.Name, "waiting", n)
	a.refreshQueue()
	return nil
}

// noteUserQueuedLocked records a deliberate add. Caller holds mu.
func (a *App) noteUserQueuedLocked(uri string) {
	if a.userQueued == nil {
		a.userQueued = make(map[string]int)
	}
	a.userQueued[uri]++
}

// clearUserQueued forgets the hand-queued tracks, for when a new context
// replaces the playback they were queued onto.
func (a *App) clearUserQueued() {
	a.mu.Lock()
	a.userQueued = nil
	a.mu.Unlock()
}

// userQueuedAt reports which entries of q were queued by hand, by their
// place in it, and prunes the record to what is still there; the queue is
// the only signal that a hand-queued track has played.
func (a *App) userQueuedAt(q *types.Queue) []int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.userQueued) == 0 || q == nil {
		return nil
	}
	remaining := make(map[string]int, len(a.userQueued))
	for uri, n := range a.userQueued {
		remaining[uri] = n
	}
	still := make(map[string]int, len(a.userQueued))
	var at []int
	for i, t := range q.Queue {
		if remaining[t.URI] > 0 {
			remaining[t.URI]--
			still[t.URI]++
			at = append(at, i)
		}
	}
	a.userQueued = still
	return at
}

// queueSettling reports whether a playback switch is still in flight, during
// which an empty queue from Spotify means "not yet", not "nothing".
func (a *App) queueSettling(q *types.Queue) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !time.Now().Before(a.queueSettleUntil) {
		return false
	}
	// The switch landed: whatever the queue says now is real.
	if q != nil && q.CurrentlyPlaying != nil &&
		q.CurrentlyPlaying.URI == a.queueSettleTarget {
		return false
	}
	return true
}

// PlayQueueAt starts playback from a track in the queue: that one first, and
// everything the queue held behind it after it (aria.fm-bq4w).
//
// Spotify has no "skip to queue position" endpoint, so this starts a new
// playback whose track list IS the queue from that point on.
func (a *App) PlayQueueAt(uri string) error {
	queueLog.Info("PlayQueueAt", "uri", uri)
	q, err := a.GetQueue()
	if err != nil {
		return err
	}
	idx := -1
	if q != nil {
		for i, t := range q.Queue {
			if t.URI == uri {
				idx = i
				break
			}
		}
	}
	// Gone from the queue between render and click (it played, or another
	// device drained it): the row still names a track, so play that.
	if idx < 0 {
		return a.Play(types.PlayRequest{URIs: []string{uri}})
	}

	tail := q.Queue[idx:]
	// Spotify caps a uris list at 100; the rest of a longer queue is
	// unreachable this way, and cutting it here beats a 400 from the API.
	if len(tail) > 100 {
		tail = tail[:100]
	}
	uris := make([]string, 0, len(tail))
	for _, t := range tail {
		uris = append(uris, t.URI)
	}

	// A row from the playing context is played AS that context, offset to
	// this track; a bare uri list would end the album wherever the queue
	// endpoint's page stopped (aria.fm-bq4w). Hand-queued adds, and a context
	// play Spotify rejects, fall back to the list.
	contextURI := a.contextForQueueRow(uri)

	// Everything parked is either in this list or ahead of it.
	a.mu.Lock()
	a.pendingQueue = nil
	a.queueRetired = false
	a.userQueued = nil // this list IS the playback now, not a queue on top of it
	a.mu.Unlock()

	// For a beat the queue endpoint answers empty; hold the panel on its
	// snapshot so Now playing and Next up don't flash blank.
	a.mu.Lock()
	a.queueSettleUntil = time.Now().Add(3 * time.Second)
	a.queueSettleTarget = uri
	a.mu.Unlock()

	if contextURI != "" {
		err := a.Play(types.PlayRequest{ContextURI: contextURI, OffsetURI: uri})
		if err == nil {
			a.refreshQueueSoon()
			return nil
		}
		queueLog.Warn("PlayQueueAt: context play failed — falling back to the queue list", "err", err)
	}
	if err := a.Play(types.PlayRequest{URIs: uris}); err != nil {
		return err
	}
	a.refreshQueueSoon()
	return nil
}

// flushPendingQueue replays parked adds into Spotify's queue now that a
// session exists, in order. A failure part-way leaves the remainder parked
// for the next attempt.
func (a *App) flushPendingQueue() {
	a.mu.Lock()
	if a.flushing || len(a.pendingQueue) == 0 {
		a.mu.Unlock()
		return
	}
	a.flushing = true
	pending := append([]types.Track(nil), a.pendingQueue...)
	a.mu.Unlock()

	device := a.deviceID()
	sent := 0
	for _, t := range pending {
		if err := a.api.AddToQueue(a.ctx, t.URI, device); err != nil {
			queueLog.Warn("flushPendingQueue", "err", err, "sent", sent, "of", len(pending))
			break
		}
		sent++
	}

	a.dropSentPending(sent)

	if sent > 0 {
		queueLog.Info("flushPendingQueue: sent parked tracks to Spotify", "sent", sent)
		a.refreshQueue()
	}
}

// dropSentPending removes the first sent parked tracks and releases the flush
// guard. Adds that arrived mid-flush are at the tail, so dropping a prefix
// keeps them rather than losing them to a snapshot taken before they landed.
func (a *App) dropSentPending(sent int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sent >= len(a.pendingQueue) {
		a.pendingQueue = nil
	} else {
		a.pendingQueue = a.pendingQueue[sent:]
	}
	a.flushing = false
}

// refreshQueue fetches the live queue and emits queue:state. Silent on
// the not-signed-in / no-active-device paths since those are normal idle
// states, not errors.
func (a *App) refreshQueue() {
	q, err := a.GetQueue()
	if err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) && !errors.Is(err, auth.ErrNotSignedIn) {
			queueLog.Warn("refreshQueue", "err", err)
		}
		// With no device, parked adds are the only queue there is.
		if pending := a.withCounts(a.withPending(nil)); pending != nil {
			a.emitEvent(QueueChanged{pending})
		}
		return
	}
	if a.queueSettling(q) && (q == nil || len(q.Queue) == 0) {
		return // mid-switch emptiness; the next read has the real answer
	}
	a.emitEvent(QueueChanged{q})
}
