package app

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// How often the service is asked what plays (aria.fm-bgo2). It was every 2 s,
// 43200 times a day, and a listener's own Client ID has a quota that two
// computers used up in twelve hours. What plays on this computer the player
// says itself, at no cost, so between the service's answers the bar, the play
// log and the media keys follow that. The service is asked when the player
// says something changed, and seldom otherwise.
const (
	// beatEvery is how often what the player says is published.
	beatEvery = 2 * time.Second
	// pollHere is the pace while the sound is on this computer or nowhere:
	// only a change made on another device waits for it.
	pollHere = 30 * time.Second
	// pollElsewhere is the pace while another device plays, whose changes
	// nothing else tells of.
	pollElsewhere = 15 * time.Second
	// pollQuick is the pace for pollQuickFor after a command whose result
	// was not seen yet, and pollSongEnd the least wait for the end of a song
	// on another device.
	pollQuick    = 4 * time.Second
	pollQuickFor = 10 * time.Second
	pollSongEnd  = 5 * time.Second
	// pollLookAgain is how old an answer may be when the listener comes back
	// to the window.
	pollLookAgain = 10 * time.Second
)

// paceInputs is what the wait for the next poll depends on.
type paceInputs struct {
	// failing is a poll without an answer since the last one with; settling
	// a player on its way back (pollInputs).
	failing, settling, quick bool
	// remotePlays is music on another device, and left what it had left of
	// its song at the last answer, 0 when not known.
	remotePlays bool
	left        time.Duration
}

// pollWait is how long after one poll the next is due.
func pollWait(in paceInputs) time.Duration {
	switch {
	case in.failing, in.settling:
		return beatEvery
	case in.quick:
		return pollQuick
	case in.remotePlays && in.left > 0:
		return min(pollElsewhere, max(in.left+time.Second, pollSongEnd))
	case in.remotePlays:
		return pollElsewhere
	}
	return pollHere
}

// beat is emitLoop's run: a poll when one is due, and otherwise what the
// player on this computer says.
func (a *App) beat() {
	a.skipExpire()
	if a.pollDue() {
		a.pollPlayback()
		return
	}
	a.probeService()
	a.publishPlayer()
}

func (a *App) pollDue() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	now := a.now()
	if now.Before(a.quotaUntil) {
		return false
	}
	if a.polledAt.IsZero() {
		return true
	}
	in := paceInputs{
		failing:  a.reachFailures > 0,
		settling: now.Before(a.soloSettling),
		quick:    now.Before(a.pollQuickUntil),
	}
	if st := a.lastState; a.remote != nil && st != nil && st.IsPlaying {
		in.remotePlays = true
		if st.Item != nil {
			in.left = time.Duration(st.Item.DurationMs-st.ProgressMs) * time.Millisecond
		}
	}
	// The beat is never exact, and a hair early must not mean one beat late.
	return now.Sub(a.polledAt) >= pollWait(in)-beatEvery/4
}

// reconcilePlayback asks the service a few times after something changed, so
// metadata doesn't lag the audio, and stops as soon as its answer is what the
// player says. A later call takes over from an earlier one.
func (a *App) reconcilePlayback() {
	mine := a.pollBurst.Add(1)
	work.Go(playbackLog, "reconcilePlayback", func() {
		for _, d := range []time.Duration{
			120 * time.Millisecond,
			300 * time.Millisecond,
			700 * time.Millisecond,
			1400 * time.Millisecond,
		} {
			time.Sleep(d)
			if a.ctx.Err() != nil || a.pollBurst.Load() != mine {
				return
			}
			a.pollPlayback()
			if a.pollAgrees() {
				return
			}
		}
		a.mu.Lock()
		a.pollQuickUntil = a.now().Add(pollQuickFor)
		a.mu.Unlock()
	})
}

// LookAgain is for the listener coming back to the window: what changed on
// another device meanwhile should not wait for the next poll.
func (a *App) LookAgain() {
	a.mu.RLock()
	old := a.now().Sub(a.polledAt) >= pollLookAgain
	a.mu.RUnlock()
	if old {
		work.Go(playbackLog, "lookAgain", a.pollPlayback)
	}
}

// isLoadedLocked reports whether the player on this computer has item and
// said where in it it is. The service can name a song by another id than the
// player does, so one of the same name is the same. Caller holds mu.
func (a *App) isLoadedLocked(item *types.Track) bool {
	if item == nil || !a.localPos.valid || a.playerStopped {
		return false
	}
	return a.localPos.uri == item.URI ||
		a.loadedName != "" && a.loadedTrack == a.localPos.uri && a.loadedName == item.Name
}

// pollAgrees reports whether the last answer is what the player says.
func (a *App) pollAgrees() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	ps := a.polled
	if a.now().Before(a.quotaUntil) {
		return true // nothing more to be had
	}
	return ps != nil && a.ariaDeviceID != "" && ps.Device.ID == a.ariaDeviceID &&
		a.isLoadedLocked(ps.Item) && ps.IsPlaying == a.localPos.playing
}

// publishPlayer moves the last state on to where the player on this computer
// is, as a poll would.
func (a *App) publishPlayer() {
	a.mu.RLock()
	last := a.lastState
	if a.skip.active || a.librespot == nil || last == nil || a.playbackFrozen || a.listEnded || a.remote != nil ||
		a.ariaDeviceID == "" || last.Device.ID != a.ariaDeviceID || !a.isLoadedLocked(last.Item) {
		a.mu.RUnlock()
		return
	}
	ps := *last
	ps.IsPlaying = a.localPos.playing
	ps.ProgressMs, _ = a.localPositionForLocked(a.localPos.uri, last.Item.DurationMs)
	a.mu.RUnlock()

	next := a.atStandIn(&ps)
	a.observePlayback(next)
	changed, encoded := a.stateChanged(next)
	if !changed {
		return
	}
	a.mu.Lock()
	if a.lastState != last { // an answer came in between, and knows more
		a.mu.Unlock()
		return
	}
	a.setLastStateLocked(next, encoded)
	a.mu.Unlock()
	a.emitEvent(PlaybackChanged{next})
	a.pushMPRISState(next)
}

// publishWithoutService shows the song the player on this computer has while
// the service answers nothing about it: its quota is used up. The song itself
// is asked for under another endpoint, which may still answer, and is its
// name alone when that does not either.
func (a *App) publishWithoutService() {
	a.mu.RLock()
	uri, name, ok := a.localPos.uri, "", a.librespot != nil && a.localPos.valid && !a.playerStopped
	if a.loadedTrack == uri {
		name = a.loadedName
	}
	last, here, playing := a.lastState, a.ariaDeviceID, a.localPos.playing
	shown := last != nil && a.remote == nil && !a.playbackFrozen && a.isLoadedLocked(last.Item)
	a.mu.RUnlock()
	if !ok || uri == "" || here == "" || shown || a.remoteID() != "" && !playing {
		return
	}
	t, err := a.trackOf(uri)
	if err != nil || t == nil {
		t = &types.Track{ID: trackID(uri), URI: uri, Name: name}
	}
	ps := &types.PlaybackState{Item: t}
	if last != nil {
		ps.ShuffleState, ps.RepeatState, ps.Context = last.ShuffleState, last.RepeatState, last.Context
	}
	ps.Device = types.Device{ID: here, Name: connectDeviceName(), IsActive: true}
	a.setElsewhere(nil)
	a.setRemote(nil)

	a.mu.Lock()
	if a.localPos.uri != uri || a.lastState != last {
		a.mu.Unlock()
		return
	}
	ps.IsPlaying = a.localPos.playing
	ps.ProgressMs, _ = a.localPositionForLocked(uri, t.DurationMs)
	a.setLastStateLocked(ps, nil)
	a.lastTrackURI, a.playbackFrozen = t.URI, false
	a.cloudActive = true // songs added go to the player, not aside
	a.mu.Unlock()
	a.observePlayback(ps)
	a.emitEvent(PlaybackChanged{ps})
	a.pushMPRISState(ps)
	a.flushPendingQueue()
}

// unlistedDevice is this computer's id while the service does not list its
// devices and the engine's own is therefore not known. It names the player
// here for everything that stays on this computer.
const unlistedDevice = "this-computer"

// useUnlistedDevice settles this computer's id without the service: its quota
// is used up. Soloist knows its own.
func (a *App) useUnlistedDevice() string {
	id := unlistedDevice
	if s := a.standIn(); s != nil {
		id = s.Device()
	}
	a.mu.Lock()
	a.ariaDeviceID = id
	a.mu.Unlock()
	return id
}

// quotaBack finds this computer's real id once the service answers again.
func (a *App) quotaBack() {
	a.mu.Lock()
	unlisted := a.ariaDeviceID == unlistedDevice
	if unlisted {
		a.ariaDeviceID = ""
	}
	a.mu.Unlock()
	if unlisted {
		work.Go(playbackLog, "resolveAriaDeviceID", a.resolveAriaDeviceID)
	}
}

// noteMoved keeps where a seek left the player, which goes on as it was.
func (a *App) noteMoved(uri string, ms int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.localPos.valid || uri != "" && uri != a.localPos.uri {
		return
	}
	a.localPos.ms, a.localPos.at = ms, a.now()
}

// notePlayerMoved is noteMoved for the player's own word, such as after a
// seek made on a phone.
func (a *App) notePlayerMoved(payload string) {
	var p struct{ Kind string }
	if json.Unmarshal([]byte(payload), &p) != nil || p.Kind != "seeked" && p.Kind != "position_correction" {
		return
	}
	if uri, ms, ok := parsePlayerPosition(payload); ok {
		a.noteMoved(uri, ms)
	}
}

// noteChosen puts a mode the listener chose into the last state, which goes
// on being published until the service is asked again.
func (a *App) noteChosen(set func(*types.PlaybackState)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lastState == nil {
		return
	}
	ps := *a.lastState
	set(&ps)
	a.setLastStateLocked(&ps, nil)
}

// === is the service there ===

const (
	// probeEvery is how often a connection to the service is tried between
	// polls. It costs no quota, and one that fails has the next poll made at
	// once, which is what says whether the service is lost.
	probeEvery   = 3500 * time.Millisecond // every other beat
	probeTimeout = 3 * time.Second
	// probeRest is how long to leave it after a probe failed and the poll
	// was answered: requests go another way here, such as through a proxy.
	probeRest = 10 * time.Minute
)

// dialService opens a connection to the service and closes it.
func dialService(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", webapi.HostPort)
	if err != nil {
		return err
	}
	return c.Close()
}

func (a *App) probeService() {
	now := a.now()
	a.mu.Lock()
	due := a.probe != nil && reachPollingExpected(a.auth.IsSignedIn(), a.sessionState) &&
		!now.Before(a.probeAt) && !now.Before(a.quotaUntil)
	if due {
		a.probeAt = now.Add(probeEvery)
	}
	a.mu.Unlock()
	if !due {
		return
	}
	work.Go(reachLog, "probeService", func() {
		if a.probe(a.ctx) == nil || a.ctx.Err() != nil {
			return
		}
		a.noteAsking(now)
		a.pollPlayback()
		a.mu.Lock()
		if a.reachFailures == 0 {
			a.probeAt = a.now().Add(probeRest)
		}
		a.mu.Unlock()
	})
}
