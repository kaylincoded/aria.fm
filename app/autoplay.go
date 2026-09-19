package app

import (
	"log"
	"time"

	"aria.fm/internal/radio"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// What happens when a track list runs out: whether to let Spotify's autoplay
// continue, whether the local player's stop was an exhausted list or the
// silent-stop bug, and what context a queue row belongs to.
//
// This is policy, and it is the policy that decides whether the user hears
// another track or silence. needsRestart and queueExhausted are already pure
// and already tested; the rest is here so they sit next to what calls them.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// replayAfterNext answers what an unmoved item means once a 404'd Next has
// been recovered. Normally it means the skip was dropped and re-issuing it is
// right. But a Next off the END of a list also leaves the item where it was —
// there was nothing to move to — and replaying there restarts the track that
// just finished. The local player having stopped in the meantime is what
// tells the two apart (aria.fm-bq4w).
func (a *App) replayAfterNext() replayDecision {
	a.mu.RLock()
	stopped := a.playerStopped
	a.mu.RUnlock()
	if stopped {
		return replayUnsure
	}
	return replayNow
}

// autoplayWanted reports whether a finished context should carry on with
// Spotify's own picks. Empty means the account decides, which for all but a
// handful of people means yes — so only an explicit "off" stops.
func (a *App) autoplayWanted() bool {
	return a.settings.Get().Playback.Autoplay != "off"
}

// continueWithAutoplay picks up where a track list ran out, playing the
// tracks Spotify had already lined up behind it.
//
// It plays that queue rather than resolving a fresh station, because the
// queue is what the user was looking at: the panel had 19 rows in it, and a
// new resolve returns a different 19 in a different order. What plays after
// Next has to be what the panel said was next.
//
// The station is opened afterwards only to keep the music going once that
// list drains, excluding what already played so it never repeats — the same
// shape PlayStation uses for a displayed snapshot.
func (a *App) continueWithAutoplay() {
	a.mu.RLock()
	seed := a.stoppedURI
	if a.lastState != nil && a.lastState.Context != nil && a.lastState.Context.URI != "" {
		seed = a.lastState.Context.URI
	}
	a.mu.RUnlock()

	// Read Spotify's own queue directly: App.GetQueue merges parked adds and
	// honours retirement, neither of which belongs in a decision about what
	// to play next.
	var play []string
	if q, err := a.api.GetQueue(a.ctx); err == nil && q != nil {
		for _, t := range q.Queue {
			play = append(play, t.URI)
		}
	}
	if len(play) > radioInitialBatch {
		play = play[:radioInitialBatch]
	}

	// Nothing was lined up — no autoplay preview to inherit — so resolve a
	// station from the context that just ended and start there instead.
	if len(play) == 0 {
		if seed == "" {
			a.endList()
			return
		}
		station, err := radio.Open(a.radioBackend(), seed)
		if err != nil {
			log.Printf("autoplay: no station for %s: %v", seed, err)
			a.endList()
			return
		}
		first, err := station.Take(radioInitialBatch)
		if err != nil || len(first) == 0 {
			log.Printf("autoplay: station for %s yielded nothing: %v", seed, err)
			a.endList()
			return
		}
		play = first
	}

	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		a.endList()
		return
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: play, DeviceID: id}); err != nil {
		log.Printf("autoplay: %v", err)
		a.endList()
		return
	}
	log.Printf("autoplay: continuing with %d tracks Spotify had queued (seed %s)", len(play), seed)

	// Deliberately NOT registering a station here.
	//
	// A registered station keeps the queue topped up by pushing tracks into
	// Spotify's USER queue (see maybeExtendRadio), and those outrank context
	// tracks and survive a context change — there is no clear-queue endpoint.
	// The leftovers then hijack whatever the user plays next: start a
	// 199-track album afterwards and its own tracks sit behind them
	// (aria.fm-bq4w).
	//
	// Nothing is lost by leaving it off. When this batch runs out the list
	// ends the same way it just did, and autoplay continues again from there
	// — the same path, one batch at a time, injecting nothing.
}

// endList is what happens when nothing follows: the bar goes to its idle
// strip, the queue retires, and the panel closes itself.
func (a *App) endList() {
	a.mu.Lock()
	a.listEnded = true
	a.queueRetired = true
	a.userQueued = nil
	a.mu.Unlock()
	a.blankPlayback()
	a.refreshQueue()
}

// noteAdvance marks playback as having been asked to move on.
func (a *App) noteAdvance() {
	a.mu.Lock()
	a.advanceAt = time.Now()
	a.mu.Unlock()
}

// listRanOut reports whether a stop arrived on the heels of an advance —
// a Next, or a track ending — which is what running off the end of a track
// list looks like. Everything else is the silent stop of aria.fm-2ve, where
// the snapshot is worth keeping and restarting.
func (a *App) listRanOut() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.advanceAt.IsZero() && time.Since(a.advanceAt) < 5*time.Second
}

// contextForQueueRow returns the context a queue row can be played inside —
// the album or playlist already playing — or "" when the row is something the
// user queued by hand, which belongs to no context.
func (a *App) contextForQueueRow(uri string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.userQueued[uri] > 0 {
		return ""
	}
	for _, t := range a.pendingQueue {
		if t.URI == uri {
			return ""
		}
	}
	if a.lastState == nil || a.lastState.Context == nil {
		return ""
	}
	return a.lastState.Context.URI
}

// setPlayerStopped records whether the local player is stopped (nothing
// loaded) as opposed to paused (a track loaded and holding position).
func (a *App) setPlayerStopped(v bool) {
	a.mu.Lock()
	a.playerStopped = v
	if v {
		if a.lastState != nil && a.lastState.Item != nil {
			a.stoppedURI = a.lastState.Item.URI
		}
	} else {
		a.stoppedURI = ""
		// Something is loaded again, so a queue can exist again — and the
		// cloud is worth listening to again.
		a.queueRetired = false
		a.listEnded = false
	}
	a.mu.Unlock()
}

// needsRestart reports whether a resume has to re-issue playback rather than
// un-pause. Both inputs mean the same thing to the user — the bar shows a
// track and the play button is right there — and the same thing to spirc:
// nothing is loaded, so resume is a no-op with an error in the log.
//
// frozen is the silent-stop case (aria.fm-2ve); stopped is the local player
// running off the end of its track list, which survives the freeze being
// cleared by the next real cloud snapshot (aria.fm-bq4w).
func needsRestart(frozen, stopped bool, stoppedURI string, st *types.PlaybackState) bool {
	if st == nil || st.Item == nil {
		return false
	}
	if frozen {
		return true
	}
	// Only the track we actually stopped on. After an exhausted list the
	// cloud names the list's FIRST track instead, and restarting that replays
	// the entire queue the user just listened through.
	return stopped && stoppedURI != "" && st.Item.URI == stoppedURI
}

// queueExhausted reports the shape the cloud takes when a track list runs
// out: the local player stopped, and Spotify answers with its cursor reset to
// some other track in the list, paused at zero. It reads like something is
// loaded and ready to resume; nothing is. Showing it leaves a phantom track
// in the bar (aria.fm-bq4w).
func queueExhausted(stopped bool, stoppedURI string, ps *types.PlaybackState) bool {
	if !stopped || stoppedURI == "" || ps == nil || ps.Item == nil {
		return false
	}
	// Deliberately ignores is_playing and progress. Right after a list runs
	// out the cloud reports its reset track as PLAYING for a poll or two
	// before settling to paused-at-zero; believing that let one refresh
	// through, and the whole finished queue flashed back into the panel on
	// its way out. The local player is stopped — nothing is playing here,
	// whatever the cloud says about it.
	return ps.Item.URI != stoppedURI
}
