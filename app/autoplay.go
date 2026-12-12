package app

import (
	"time"

	"aria.fm/internal/radio"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// What happens when a track list runs out: whether to let Spotify's autoplay
// continue, whether the local player's stop was an exhausted list or the
// silent-stop bug, and what context a queue row belongs to.

// replayAfterNext decides whether an unmoved item after a recovered 404'd Next
// means a dropped skip (replay it) or a Next off the end of the list, where a
// replay restarts the finished track. A stopped local player means the latter
// (aria.fm-bq4w).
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
// Spotify's own picks. Empty means the account decides, which is almost always
// yes, so only an explicit "off" stops.
func (a *App) autoplayWanted() bool {
	return a.autoplayPreference() != "off"
}

// continueWithAutoplay picks up where a track list ran out, playing the
// tracks Spotify had already lined up behind it.
//
// It plays that queue rather than resolving a fresh station because the queue
// is what the panel showed; a new resolve returns different tracks in a
// different order. A station is resolved only when nothing was queued.
func (a *App) continueWithAutoplay() {
	a.mu.RLock()
	seed := a.stoppedURI
	if a.lastState != nil && a.lastState.Context != nil && a.lastState.Context.URI != "" {
		seed = a.lastState.Context.URI
	}
	a.mu.RUnlock()

	// Read Spotify's own queue directly: App.GetQueue merges parked adds and
	// honors retirement, neither of which belongs in a decision about what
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

	// No autoplay preview to inherit: resolve a station from the context
	// that just ended.
	if len(play) == 0 {
		if seed == "" {
			a.endList()
			return
		}
		station, err := radio.Open(a.radioBackend(), seed)
		if err != nil {
			radioLog.Warn("autoplay: no station", "seed", seed, "err", err)
			a.endList()
			return
		}
		first, err := station.Take(radioInitialBatch)
		if err != nil || len(first) == 0 {
			radioLog.Warn("autoplay: station yielded nothing", "seed", seed, "err", err)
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
		radioLog.Warn("autoplay", "err", err)
		a.endList()
		return
	}
	radioLog.Info("autoplay: continuing with the tracks Spotify had queued", "tracks", len(play), "seed", seed)
	a.noteAutoplay(seed)

	// Deliberately NOT registering a station: it tops up Spotify's USER
	// queue (maybeExtendRadio), which outranks context tracks and survives a
	// context change with no clear-queue endpoint, so leftovers hijack the
	// next thing played (aria.fm-bq4w). When this batch runs out, autoplay
	// simply continues again from here.
}

// noteAutoplay records that what plays now was picked to follow seed, the
// list that ran out, and says so (aria.fm-0hrx.20). A batch that follows
// one of autoplay's own is the same autoplay: it stays based on what it
// started from, not on the last pick. The name is looked up after the
// songs are playing and announced when it is known, so nothing waits on
// it; a seed with no name to look up is announced without one.
func (a *App) noteAutoplay(seed string) {
	a.mu.Lock()
	if a.autoplaying {
		a.mu.Unlock()
		return
	}
	a.autoplaying, a.autoplaySeed, a.autoplayName = true, seed, ""
	a.mu.Unlock()
	a.emitEvent(AutoplayStarted{Seed: seed})
	name := a.seedName(seed)
	if name == "" {
		return
	}
	a.mu.Lock()
	still := a.autoplaying && a.autoplaySeed == seed
	if still {
		a.autoplayName = name
	}
	a.mu.Unlock()
	if still {
		a.emitEvent(AutoplayStarted{Seed: seed, Name: name})
	}
}

// clearAutoplay ends autoplay's claim on what plays (idempotent): something
// else was asked for, or nothing plays here any more.
func (a *App) clearAutoplay() {
	a.mu.Lock()
	had := a.autoplaying
	a.autoplaying, a.autoplaySeed, a.autoplayName = false, "", ""
	a.mu.Unlock()
	if had {
		a.emitEvent(AutoplayStopped{})
	}
}

// ActiveAutoplay reports whether autoplay picked what plays, and the name of
// what its picks are based on, "" when that has no name or it isn't known
// yet. A UI that has just started uses it, since autoplay:started does not
// fire again.
func (a *App) ActiveAutoplay() (on bool, name string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.autoplaying, a.autoplayName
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
		// Something is loaded again, so a queue can exist and the cloud is
		// worth listening to.
		a.queueRetired = false
		a.listEnded = false
	}
	a.mu.Unlock()
}

// needsRestart reports whether a resume has to re-issue playback rather than
// un-pause. In both cases spirc has nothing loaded, so a resume is a no-op.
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
	// Deliberately ignores is_playing and progress: right after a list runs
	// out the cloud reports its reset track as PLAYING for a poll or two,
	// which would flash the finished queue back into the panel.
	return ps.Item.URI != stoppedURI
}
