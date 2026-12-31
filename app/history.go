package app

import (
	"encoding/json"
	"sync"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/logx"
	"aria.fm/pkg/types"
)

var historyLog = logx.Area("history")

// minRecordedMs is the shortest stream worth a row. Under a second is a
// track flashing past on the way to another. Everything longer is kept,
// skips included: what counts as a listen is decided when the history is
// read, and a row never written cannot be counted later.
const minRecordedMs = 1000

// historyState is the listener's play log and the tracker that feeds it
// (aria.fm-wl67.13). historyMu guards all of it, and is its own lock rather
// than mu because the tracker's sink writes to disk.
type historyState struct {
	historyMu sync.Mutex
	// history is nil when no play log was connected; nothing is recorded.
	history         *history.Store
	historyProvider string
	playTracker     *history.Tracker
	// unsounded are the tracks the player said it could not load and has
	// not played since, each with when it said so (unix ms): the Web API
	// can name one as playing while the player skips past it, and a play of
	// it starting about then is not recorded (aria.fm-0lxg).
	unsounded map[string]int64
	// genresRestUntil is when learning genres may ask the provider again
	// after it failed (aria.fm-wl67.23).
	genresRestUntil time.Time
	// detailsRestUntil is the same for the albums and artists of imported
	// plays (aria.fm-wl67.5).
	detailsRestUntil time.Time
}

// ConnectHistory hands App the listener's play log and the id of the
// provider whose refs it will hold. A function, not a method: it is the
// host's wiring, done once at startup by internal/boot. App closes the store
// in Shutdown.
func ConnectHistory(a *App, h *history.Store, provider string) {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	a.history = h
	a.historyProvider = provider
	a.playTracker = history.NewTracker(a.recordPlay)
}

// HistoryEnabled reports whether plays are being recorded: a play log is
// connected and the listener has not turned it off.
func (a *App) HistoryEnabled() bool {
	a.historyMu.Lock()
	connected := a.history != nil
	a.historyMu.Unlock()
	return connected && !a.historyOff()
}

func (a *App) historyOff() bool {
	return a.settings != nil && a.settings.Get().History.Off
}

// observePlayback shows the play log one snapshot of playback on this
// device.
func (a *App) observePlayback(ps *types.PlaybackState) {
	if ps == nil {
		return
	}
	a.noteEpisode(ps)
	a.presenceObserve(ps)
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	if a.playTracker == nil {
		return
	}
	if a.historyOff() {
		// Turned off partway through a track: that track is not recorded
		// either.
		a.playTracker.Discard()
		return
	}
	snap := history.Snapshot{
		Active:     true,
		Provider:   a.historyProvider,
		ProgressMs: int64(ps.ProgressMs),
		IsPlaying:  ps.IsPlaying,
		Shuffle:    ps.ShuffleState,
		AtUnixMs:   a.now().UnixMilli(),
	}
	// An episode is no song, and the play log and Stats are of songs.
	if it := ps.Item; it != nil && !it.IsEpisode() {
		snap.TrackRef = it.URI
		snap.TrackName = it.Name
		snap.AlbumRef = it.Album.URI
		snap.AlbumName = it.Album.Name
		snap.DurationMs = int64(it.DurationMs)
		snap.Artists = make([]history.Artist, 0, len(it.Artists))
		for _, ar := range it.Artists {
			snap.Artists = append(snap.Artists, history.Artist{Ref: ar.URI, Name: ar.Name})
		}
	}
	if c := ps.Context; c != nil {
		snap.ContextRef = c.URI
		snap.ContextKind = c.Type
	}
	a.playTracker.Observe(snap)
	a.scrobbleObserve()
}

// observeStopped tells the play log that nothing is playing on this device
// any more, which ends the play in progress.
func (a *App) observeStopped() {
	a.presenceObserve(nil)
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	if a.playTracker == nil {
		return
	}
	a.playTracker.Observe(history.Snapshot{AtUnixMs: a.now().UnixMilli()})
}

// maxUnsounded bounds the tracks remembered as never sounded; reaching it
// forgets them all, and their plays are recorded as before.
const maxUnsounded = 64

// unsoundedLeadMs is how long before the player's word a play it disowns
// may have started: the poll dates a stream from its progress, and the
// player tries a song, and asks again after a failed fetch, before giving
// up on it. A play that started longer before was heard: the player also
// reports a song it failed to load ahead of time, as a repeat of the one
// playing.
const unsoundedLeadMs = 10_000

// noteUnsounded remembers that the player could not load the track ref, or,
// with loaded, that it played it after all. A payload with no track is
// ignored.
func (a *App) noteUnsounded(payload string, loaded bool) {
	var p playerPositionPayload
	if json.Unmarshal([]byte(payload), &p) != nil || p.Track == "" {
		return
	}
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	if loaded {
		delete(a.unsounded, p.Track)
		return
	}
	if a.unsounded == nil || len(a.unsounded) >= maxUnsounded {
		a.unsounded = map[string]int64{}
	}
	a.unsounded[p.Track] = a.now().UnixMilli()
}

// recordPlay is the tracker's sink, so it runs with historyMu held.
func (a *App) recordPlay(p history.Play) {
	if a.history == nil || p.MsPlayed < minRecordedMs {
		return
	}
	if at, ok := a.unsounded[p.TrackRef]; ok && p.PlayedAtMs >= at-unsoundedLeadMs {
		delete(a.unsounded, p.TrackRef)
		historyLog.Info("not recorded: the player never loaded it", "track", p.TrackName, "seconds", p.MsPlayed/1000)
		return
	}
	a.scrobbleFinished(p)
	inserted, err := a.history.Record(p)
	if err != nil {
		// Said out loud: a history that silently stops filling looks, from
		// the Stats page, exactly like not having listened.
		historyLog.Error("a play was not recorded", "track", p.TrackName, "err", err)
		return
	}
	historyLog.Info("recorded", "track", p.TrackName, "seconds", p.MsPlayed/1000,
		"start", p.ReasonStart, "end", p.ReasonEnd, "new", inserted)
	if inserted {
		a.emitEvent(PlayRecorded{})
	}
}

// closeHistory records the play in progress and closes the play log.
func (a *App) closeHistory() {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	if a.playTracker != nil {
		if a.historyOff() {
			a.playTracker.Discard()
		}
		a.playTracker.Flush()
		a.playTracker = nil
	}
	if a.history != nil {
		if err := a.history.Close(); err != nil {
			historyLog.Warn("closing the play log", "err", err)
		}
		a.history = nil
	}
}
