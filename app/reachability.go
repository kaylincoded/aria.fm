package app

import (
	"errors"
	"time"

	"aria.fm/internal/tick"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// Reachability is a second connectivity axis beside SessionLifecycle
// (aria.fm-o8dt, aria.fm-a8t). The librespot session lags the network by
// minutes or never notices an outage at all, because read-ahead and the disk
// cache keep audio going (docs/verification/aria.fm-a8t.md). Failed Web API
// polls are the timely signal.
//
// Deliberately NOT folded into SessionLifecycle: a Web API outage with a live
// librespot session is not a dropped session (see also aria.fm-tebo).

// ReachState is what the backend can currently say about its own ability to
// reach Spotify. "Not asking" (unknown) is distinct from "asked and got
// nothing" (lost) so signed-out or reconnecting apps never report an outage.
type ReachState string

const (
	// ReachUnknown — nothing is polling, so there is no evidence either way.
	// Signed out, or the librespot session is not connected (in which case
	// the session banner owns the screen and this axis stays quiet).
	ReachUnknown ReachState = "unknown"
	// ReachOK — a poll got an answer from Spotify inside the freshness window.
	ReachOK ReachState = "ok"
	// ReachLost — polls are expected and nothing has answered for longer than
	// the freshness window. The backend is up; Spotify is not reachable from it.
	ReachLost ReachState = "lost"
	// ReachQuota — the service answers, and refuses: the quota of the listener's
	// own Client ID is used up until QuotaUntilUnixMs (aria.fm-bgo2).
	ReachQuota ReachState = "quota"
)

// reachLostAfter is how long the backend may go without an answer from
// Spotify it asked for before it says so. A poll into a
// blackhole takes 15s to fail (internal/webapi/client.go), so this fires while
// the first failed poll is still hanging rather than waiting for it.
const reachLostAfter = 10 * time.Second

// reachTick is how often the watchdog re-evaluates. It runs on its own
// goroutine, NOT inside emitLoop: during an outage pollPlayback blocks that
// loop in a 15s HTTP timeout (aria.fm-tebo).
const reachTick = time.Second

// ReachStatePayload is the event payload emitted on every reach:state
// transition, and what GetReachState returns.
type ReachStatePayload struct {
	State ReachState `json:"state"`
	// LastOKUnixMs is the wall clock of the last poll Spotify answered, or 0
	// if it has never answered in this session. A timestamp rather than an
	// age so the UI can age it against its own clock (aria.fm-tebo).
	LastOKUnixMs int64 `json:"last_ok_unix_ms"`
	// Failures is the number of consecutive polls that did not get an answer.
	Failures int `json:"failures"`
	// LastError is the most recent poll error, verbatim.
	LastError string `json:"last_error,omitempty"`
	// QuotaUntilUnixMs is when a used-up quota is back, 0 for none.
	QuotaUntilUnixMs int64 `json:"quota_until_unix_ms,omitempty"`
}

// reachInputs is everything decideReach depends on, read once under the lock.
type reachInputs struct {
	now time.Time
	// polling is whether pollPlayback is expected to be talking to Spotify at
	// all; see reachPollingExpected.
	polling bool
	// lastOK is when a poll last got an answer. Zero if never.
	lastOK time.Time
	// pollingSince is when polling last became expected. Staleness runs from
	// the later of the two, so a fresh session gets a full window to answer.
	pollingSince time.Time
}

// decideReach is the whole policy, with no side effects.
func decideReach(in reachInputs, lostAfter time.Duration) ReachState {
	if !in.polling {
		return ReachUnknown
	}
	base := in.lastOK
	if in.pollingSince.After(base) {
		base = in.pollingSince
	}
	if base.IsZero() {
		// No baseline yet; inventing one would report an outage on cold start.
		return ReachUnknown
	}
	if in.now.Sub(base) > lostAfter {
		return ReachLost
	}
	return ReachOK
}

// reachAnswered reports whether a poll's error means Spotify answered.
// ErrNoActiveDevice is a real reply (the ordinary idle state); any other
// error means no answer was obtained.
func reachAnswered(err error) bool {
	if err == nil {
		return true
	}
	_, spent := webapi.QuotaUntil(err)
	return spent || errors.Is(err, webapi.ErrNoActiveDevice)
}

// reachPollingExpected mirrors pollPlayback's fetch guard. If the two drift,
// the watchdog reports an outage against silence it caused itself.
func reachPollingExpected(signedIn bool, st SessionLifecycle) bool {
	return signedIn && st == SessionConnected
}

// reachErrText renders a poll error for the payload, collapsing the
// signed-out sentinel that is not an outage.
func reachErrText(err error) string {
	if err == nil || errors.Is(err, auth.ErrNotSignedIn) {
		return ""
	}
	return err.Error()
}

// === the live half ===

// now is the wall clock, honoring the injected seam when set.
func (a *App) now() time.Time {
	if a.nowFn == nil {
		return time.Now()
	}
	return a.nowFn()
}

// reachLoop is the watchdog. It runs beside emitLoop, not inside it; see
// reachTick.
func (a *App) reachLoop() {
	tick.Run(a.ctx, reachLog, tick.Tick{Name: "reachLoop", Every: reachTick, Run: a.evaluateReach})
}

// recordPollOutcome files what a single poll learned about reachability.
// Called from pollPlayback with the error the fetch returned (and with
// attempted=false when the guards meant no request was made at all).
func (a *App) recordPollOutcome(attempted bool, err error) {
	if !attempted {
		return
	}
	now := a.now()
	until, spent := webapi.QuotaUntil(err)
	if spent {
		playbackLog.Warn("the quota of this Client ID is used up; nothing is asked until it is back", "until", until)
	}
	a.mu.Lock()
	back := !a.quotaUntil.IsZero() && !spent
	a.quotaUntil = until
	if reachAnswered(err) {
		a.reachAskedAt = time.Time{}
		a.reachLastOK = now
		a.reachFailures = 0
		a.reachLastErr = ""
	} else {
		a.reachFailures++
		a.reachLastErr = reachErrText(err)
		if a.reachAskedAt.IsZero() {
			a.reachAskedAt = now
		}
	}
	a.mu.Unlock()
	if back {
		a.quotaBack()
	}
}

// evaluateReach re-reads the inputs, applies decideReach, and emits only when
// the answer changed; the UI ages last_ok_unix_ms itself.
func (a *App) evaluateReach() {
	now := a.now()
	signedIn := a.auth.IsSignedIn()

	a.mu.Lock()
	polling := reachPollingExpected(signedIn, a.sessionState)
	// Maintain the baseline for "polling just started" in the same critical
	// section that reads it, so the first evaluation after a connect cannot
	// race the one that sets it.
	switch {
	case polling && a.reachPollingSince.IsZero():
		a.reachPollingSince = now
		// Asked at once: pollHere is longer than an outage takes (aria.fm-bgo2).
		a.polledAt = time.Time{}
	case !polling && !a.reachPollingSince.IsZero():
		a.reachPollingSince = time.Time{}
		// A new polling window starts from scratch: an answer from before the
		// session went down says nothing about whether Spotify is reachable now.
		a.reachLastOK, a.reachAskedAt = time.Time{}, time.Time{}
		a.reachFailures = 0
		a.reachLastErr = ""
	}
	in := reachInputs{
		now:          now,
		polling:      polling,
		lastOK:       a.reachHeardLocked(now),
		pollingSince: a.reachPollingSince,
	}
	if a.quotaUntil.After(in.pollingSince) && polling {
		in.pollingSince = a.quotaUntil // nothing was asked before
	}
	next := decideReach(in, reachLostAfter)
	if polling && now.Before(a.quotaUntil) {
		next = ReachQuota
	}
	prev := a.reachState
	a.reachState = next
	payload := a.reachPayloadLocked()
	silent := reachSilentFor(in)
	a.mu.Unlock()

	if next == prev {
		return
	}
	switch {
	case next == ReachLost:
		// Led by the silence, not the failure count, which is usually still
		// zero here by design (see reachLostAfter).
		reachLog.Warn("reachLoop: Spotify unreachable — nothing has answered",
			"for", silent.Round(time.Second), "failed_polls", payload.Failures)
	case prev == ReachLost:
		reachLog.Info("reachLoop: Spotify reachable again", "state", next)
	}
	a.emitEvent(ReachChanged{payload})
}

// reachSilentFor is how long it has been since anything was heard from
// Spotify, measured from the same baseline decideReach uses. Zero when there
// is no baseline at all.
func reachSilentFor(in reachInputs) time.Duration {
	base := in.lastOK
	if in.pollingSince.After(base) {
		base = in.pollingSince
	}
	if base.IsZero() {
		return 0
	}
	return in.now.Sub(base)
}

// reachPayloadLocked builds the payload. Caller holds a.mu.
func (a *App) reachPayloadLocked() ReachStatePayload {
	var lastOK int64
	if !a.reachLastOK.IsZero() {
		lastOK = a.reachLastOK.UnixMilli()
	}
	var quota int64
	if a.reachState == ReachQuota {
		quota = a.quotaUntil.UnixMilli()
	}
	return ReachStatePayload{
		QuotaUntilUnixMs: quota,
		State:            a.reachState,
		LastOKUnixMs:     lastOK,
		Failures:         a.reachFailures,
		LastError:        a.reachLastErr,
	}
}

// GetReachState returns a snapshot of the reachability axis. The window
// seeds its connection strip from it as it opens, as it does from
// GetSessionState: reach:state is emitted only on a change, and a window
// that opens mid-outage must not start out claiming health.
func (a *App) GetReachState() ReachStatePayload {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.reachPayloadLocked()
}

// noteAsking marks the start of a request for what plays. The first since the
// last answer counts.
func (a *App) noteAsking(at time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.reachAskedAt.IsZero() {
		a.reachAskedAt = at
	}
}

// notePolled keeps what the service said plays, and that it was asked now.
func (a *App) notePolled(ps *types.PlaybackState, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.polledAt = a.now()
	a.polled = nil
	if err == nil {
		a.polled = ps
	}
}

func (a *App) quotaSpent() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.now().Before(a.quotaUntil)
}

// reachHeardLocked is when the service was last heard from as far as an outage
// goes: silence is one only while a question is open. Caller holds a.mu.
func (a *App) reachHeardLocked(now time.Time) time.Time {
	switch {
	case a.reachAskedAt.IsZero():
		if a.reachLastOK.IsZero() {
			return time.Time{}
		}
		return now
	case a.reachAskedAt.After(a.reachLastOK):
		return a.reachAskedAt
	}
	return a.reachLastOK
}
