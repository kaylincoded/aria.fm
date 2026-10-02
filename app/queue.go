package app

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// Spotify's up-next queue, and the three things Aria has to compensate for in
// it: that a queue add against no live session is accepted and dropped
// (pendingQueue), that the endpoint cannot distinguish a hand-queued track
// from the next album track (userQueued), and that it answers with a stale
// list for a beat after a context switch (queueSettle).
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// GetQueue returns the now-playing track plus the upcoming queue, or nil
// if there is no active playback context and nothing is parked.
//
// Parked adds (see pendingQueue) are appended after whatever Spotify holds:
// they were added later and go out in that order on flush, so the panel shows
// the same sequence that will actually play.
func (a *App) GetQueue() (*types.Queue, error) {
	a.mu.RLock()
	retired := a.queueRetired
	a.mu.RUnlock()
	// A finished list is not a queue, whatever Spotify still says about it.
	// Parked adds made since then are, so they still come through.
	if retired {
		return a.withCounts(a.withPending(nil)), nil
	}
	q, err := a.api.GetQueue(a.ctx)
	if err != nil {
		return nil, err
	}
	return a.withCounts(a.withPending(q)), nil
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
	q.Queued = a.countQueued(q)
	return q
}

// AddToQueue appends a track URI to the aria.fm queue. URI shape:
// "spotify:track:<id>" or "spotify:episode:<id>".
//
// With no live session the add can't go to Spotify — it would be accepted and
// discarded — so it is parked locally until one exists (aria.fm-bq4w).
//
// Restored after 4f6c4b4 removed it alongside parkQueueAdd while introducing
// the hand-queued counters this now feeds; the frontend never stopped calling
// POST /api/AddToQueue (aria.fm-2kfk).
func (a *App) AddToQueue(uri string) error {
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
		// Nothing else would tell the UI. queue:state is emitted on a track
		// change, and the panel reads once when it opens — so an add made
		// with the panel already open left it reporting "Queue is empty"
		// over a queue that had just grown.
		a.refreshQueueSoon()
		return nil
	}
	return a.parkQueueAdd(uri)
}

// refreshQueueSoon re-reads the queue twice, shortly after a write. Spotify's
// queue endpoint is eventually consistent with a POST to it — an immediate
// read often still shows the pre-add queue — so one read covers the fast
// case and the second covers the slow one. Both are cheap and idempotent.
func (a *App) refreshQueueSoon() {
	go func() {
		// The last read lands past any settle window, so a queue that is
		// legitimately empty — you played its final row — still gets told.
		for _, d := range []time.Duration{250 * time.Millisecond, 1200 * time.Millisecond, 2 * time.Second} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
			}
			a.refreshQueue()
		}
	}()
}

// parkQueueAdd holds a URI until a playback session exists. The track's
// metadata is fetched now so the panel shows a real row instead of a URI, and
// queue:state goes out immediately: an add has to be visible the moment it
// happens, or it reads as the silent drop this replaces.
func (a *App) parkQueueAdd(uri string) error {
	id := strings.TrimPrefix(uri, "spotify:track:")
	if id == "" || strings.ContainsRune(id, ':') {
		// Episodes have no metadata path here and no page to queue from
		// yet; say so rather than parking something the panel can't draw.
		return fmt.Errorf("app: can't queue %q with nothing playing — start a track first", uri)
	}
	t, err := a.api.GetTrack(a.ctx, id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.pendingQueue = append(a.pendingQueue, *t)
	n := len(a.pendingQueue)
	a.queueRetired = false
	// A parked add is a hand-queued track too — withPending appends it to the
	// snapshot, so the badge should count it there.
	a.noteUserQueuedLocked(uri)
	a.mu.Unlock()
	log.Printf("AddToQueue: nothing playing — parked %q (%d waiting)", t.Name, n)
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

// countQueued reports how many upcoming tracks the user queued by hand.
//
// Autoplay picks are deliberately NOT counted, however many of them Spotify
// lines up: the badge answers "what did I put there", and a number that
// climbs on its own is chrome the user can't act on. Whether autoplay runs at
// all is a setting now (aria.fm-bq4w).
func (a *App) countQueued(q *types.Queue) int {
	return a.countUserQueued(q)
}

// countUserQueued reports how many entries of q were queued by hand, and
// prunes the record to what is still there — a hand-queued track that has
// played is no longer waiting, and the queue is the only thing that can tell
// us it went.
func (a *App) countUserQueued(q *types.Queue) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.userQueued) == 0 || q == nil {
		return 0
	}
	remaining := make(map[string]int, len(a.userQueued))
	for uri, n := range a.userQueued {
		remaining[uri] = n
	}
	still := make(map[string]int, len(a.userQueued))
	count := 0
	for _, t := range q.Queue {
		if remaining[t.URI] > 0 {
			remaining[t.URI]--
			still[t.URI]++
			count++
		}
	}
	a.userQueued = still
	return count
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
// Spotify has no "skip to queue position" endpoint, so this doesn't move a
// cursor through the queue — it starts a new playback whose track list IS the
// queue from that point on. Items ahead of the clicked one are dropped, which
// is what "start here" means when you point at a row.
func (a *App) PlayQueueAt(uri string) error {
	log.Printf("PlayQueueAt: %s", uri)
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

	// A row that belongs to what's already playing — the rest of an album,
	// a playlist — is played AS that context, offset to this track. Playing
	// it as a bare uri list would cut the context off at whatever the queue
	// endpoint happened to show (20 rows of a 199-track album), and the
	// album would end there (aria.fm-bq4w).
	//
	// Hand-queued and parked adds are not in any context, so they keep the
	// list form. So does a failed context play: Spotify rejects an offset it
	// can't find in the context, and the list still works.
	contextURI := a.contextForQueueRow(uri)

	// Everything parked is either in this list or ahead of it, so nothing
	// stays parked either way — the queue the user pointed at IS the
	// playback now.
	a.mu.Lock()
	a.pendingQueue = nil
	a.queueRetired = false
	a.userQueued = nil // this list IS the playback now, not a queue on top of it
	a.mu.Unlock()

	// Hold the panel on its current snapshot until Spotify catches up: for a
	// beat after this the queue endpoint answers empty, and publishing that
	// blanks Now playing and Next up before both flash back.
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
		log.Printf("PlayQueueAt: context play failed (%v) — falling back to the queue list", err)
	}
	if err := a.Play(types.PlayRequest{URIs: uris}); err != nil {
		return err
	}
	a.refreshQueueSoon()
	return nil
}

// flushPendingQueue replays parked adds into Spotify's queue now that a
// session exists, in the order they were added. Each POST that lands is
// dropped from the parked list, so a failure part-way leaves the remainder
// parked for the next attempt rather than losing it.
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
			log.Printf("flushPendingQueue: %v (%d of %d sent)", err, sent, len(pending))
			break
		}
		sent++
	}

	a.dropSentPending(sent)

	if sent > 0 {
		log.Printf("flushPendingQueue: sent %d parked track(s) to Spotify", sent)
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
			log.Printf("refreshQueue: %v", err)
		}
		// No device is the normal idle state, and it's exactly when parked
		// adds are the only queue there is — emit those rather than leaving
		// the panel on its last snapshot.
		if pending := a.withCounts(a.withPending(nil)); pending != nil {
			a.emitEvent("queue:state", pending)
		}
		return
	}
	if a.queueSettling(q) && (q == nil || len(q.Queue) == 0) {
		return // mid-switch emptiness; the next read has the real answer
	}
	a.emitEvent("queue:state", q)
}
