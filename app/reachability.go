package app

import (
	"errors"
	"log"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify/auth"
)

// Reachability is the second connectivity axis, and the reason this file
// exists is that there was only ever one (aria.fm-o8dt, aria.fm-a8t).
//
// SessionLifecycle tracks the LIBRESPOT session: the dealer websocket and the
// Connect device registration. ConnectionBanner renders off it, and for four
// months that was taken to mean "the banner covers connectivity". It does not.
// Five live outages in docs/verification/aria.fm-a8t.md measured what a pulled
// cable actually does to that state: nothing, for 357.7s, then 530.8s, then —
// across a fifteen-minute total blackout with audio playing — nothing at all.
// Two layers hold the illusion up. librespot's read-ahead buffer and the
// on-disk cache keep the audio going (300 unbroken seconds in run 1, across a
// track change), and the session only dies once the dealer's TCP retransmits
// time out. So the session state is a lagging indicator of the network by
// minutes, and sometimes not an indicator at all.
//
// Meanwhile emitLoop knew the whole time. Every 15 seconds, on every failed
// poll, it logged
//
//	webapi: GET /v1/me/player -> ERR (15.0s): context deadline exceeded
//
// and told the frontend nothing.
//
// This is that knowledge, given a name the frontend can render. It is
// deliberately NOT folded into SessionLifecycle: a Web API outage with a live
// librespot session is not a dropped session, and a UI that claims the wrong
// one is a different bug rather than a fix for this one. aria.fm-tebo
// established the same thing from the other side — connect:revoked is not on
// this path either, because postToken classifies a network failure as
// transient.

// ReachState is what the backend can currently say about its own ability to
// reach Spotify.
//
// Three values and not two: "we are not asking" has to be distinguishable
// from "we asked and got nothing", or every signed-out app and every app
// mid-reconnect would report an outage it is not in a position to observe.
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
)

// reachLostAfter is how long the backend may go without an answer from
// Spotify before it says so.
//
// Sized against the two clocks it sits between. emitLoop polls every 2s, so
// four missed ticks is not jitter. And webapi's HTTP client has a 15s timeout
// (internal/webapi/client.go), which means a poll issued into a blackhole does
// not even RETURN for 15s — so a design that waited for the first failed poll
// could not meet the ticket's "~15s from the cable" at all, since the cut can
// land up to 2s before a poll starts. Ten seconds fires while that first poll
// is still hanging, which is the only way the number is reachable.
const reachLostAfter = 10 * time.Second

// reachTick is how often the watchdog re-evaluates.
//
// It runs on its own goroutine and NOT inside emitLoop, which is the load-
// bearing detail: pollPlayback calls GetPlaybackState synchronously, so during
// an outage the emit loop is blocked in a 15s HTTP timeout and cannot notice
// anything. That is visible in aria.fm-tebo's frame log — the 2s
// aria:heartbeat arrived 25 times in 100 seconds during the `all` cut, because
// the loop was spending 15s of every 17 inside a dead socket. A watchdog
// living in that loop would inherit its blindness.
const reachTick = time.Second

// ReachStatePayload is the event payload emitted on every reach:state
// transition, and the RPC shape GetReachState returns.
type ReachStatePayload struct {
	State ReachState `json:"state"`
	// LastOKUnixMs is the wall clock of the last poll Spotify answered, or 0
	// if it has never answered in this session.
	//
	// A timestamp rather than an age, deliberately. An age is only true at the
	// instant it is sent, and a receiver that renders one as the present tense
	// is doing precisely what the now-playing bar did for 152 seconds in
	// aria.fm-tebo's 150s run and what the observation harness itself did in
	// the same run. Shipping the instant lets the renderer age it against its
	// own clock and keep being right as the outage goes on.
	LastOKUnixMs int64 `json:"last_ok_unix_ms"`
	// Failures is the number of consecutive polls that did not get an answer.
	Failures int `json:"failures"`
	// LastError is the most recent poll error, verbatim. This is the text that
	// was in the log and nowhere else.
	LastError string `json:"last_error,omitempty"`
}

// reachInputs is everything decideReach depends on, read once under the lock.
type reachInputs struct {
	now time.Time
	// polling is whether pollPlayback is expected to be talking to Spotify at
	// all: signed in AND the librespot session connected, which is exactly
	// pollPlayback's own guard.
	polling bool
	// lastOK is when a poll last got an answer. Zero if never.
	lastOK time.Time
	// pollingSince is when polling last became expected. The staleness clock
	// runs from whichever of these two is later, so a session that has just
	// come up gets a full window to produce its first answer instead of being
	// declared unreachable for not having replied yet.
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
		// Polling is expected but has not been observed starting and has never
		// answered. Nothing to measure against, and inventing a baseline here
		// would make the first evaluation after a cold start report an outage.
		return ReachUnknown
	}
	if in.now.Sub(base) > lostAfter {
		return ReachLost
	}
	return ReachOK
}

// reachAnswered reports whether a poll's error means Spotify answered.
//
// Not the same question as shouldLogFetchError. ErrNoActiveDevice is a real
// reply from a reachable Spotify — a 204, or a 404 with NO_ACTIVE_DEVICE —
// and treating it as a failure would put the whole app into a permanent
// outage banner whenever nothing happens to be playing, which is the ordinary
// idle state. Everything else that is not nil — a timeout, a DNS failure, a
// refused connection, a 5xx, a token refresh that could not reach the auth
// host — means no answer was obtained, and that is what this axis reports.
func reachAnswered(err error) bool {
	if err == nil {
		return true
	}
	return errors.Is(err, webapi.ErrNoActiveDevice)
}

// reachPollingExpected mirrors pollPlayback's fetch guard. Kept beside
// decideReach rather than inlined at the call site so the two cannot drift:
// if this said "polling" while pollPlayback did not poll, the watchdog would
// report an outage against silence it caused itself.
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

// now is the wall clock, honouring the injected seam. Nil-safe like every
// other dependency on App.
func (a *App) now() time.Time {
	if a.nowFn == nil {
		return time.Now()
	}
	return a.nowFn()
}

// reachLoop is the watchdog. It runs beside emitLoop rather than inside it —
// see reachTick for why that is not a style choice.
func (a *App) reachLoop() {
	log.Println("reachLoop: started")
	defer log.Println("reachLoop: stopped")

	ticker := time.NewTicker(reachTick)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.evaluateReach()
		}
	}
}

// recordPollOutcome files what a single poll learned about reachability.
// Called from pollPlayback with the error the fetch returned (and with
// attempted=false when the guards meant no request was made at all).
func (a *App) recordPollOutcome(attempted bool, err error) {
	if !attempted {
		return
	}
	now := a.now()
	a.mu.Lock()
	if reachAnswered(err) {
		a.reachLastOK = now
		a.reachFailures = 0
		a.reachLastErr = ""
	} else {
		a.reachFailures++
		a.reachLastErr = reachErrText(err)
	}
	a.mu.Unlock()
}

// evaluateReach re-reads the inputs, applies decideReach, and emits only when
// the answer changed.
//
// Emitting on change and not on every tick is what makes the payload's
// timestamp meaningful: a frontend counting up from last_ok_unix_ms stays
// correct through a fifteen-minute outage without a single further frame,
// which is the shape run 3 produced and the shape a per-tick duration would
// have needed 900 frames to describe.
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
	case !polling && !a.reachPollingSince.IsZero():
		a.reachPollingSince = time.Time{}
		// A new polling window starts from scratch: an answer from before the
		// session went down says nothing about whether Spotify is reachable now.
		a.reachLastOK = time.Time{}
		a.reachFailures = 0
		a.reachLastErr = ""
	}
	in := reachInputs{
		now:          now,
		polling:      polling,
		lastOK:       a.reachLastOK,
		pollingSince: a.reachPollingSince,
	}
	next := decideReach(in, reachLostAfter)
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
		// Deliberately led by the silence rather than by the failure count,
		// which at this instant is usually still zero: the watchdog fires at
		// ~11s and the first poll into a blackhole does not RETURN until 15s.
		// That ordering is the design (see reachLostAfter) and a log line
		// reading "0 failed polls" alongside an outage would read as a bug.
		log.Printf("reachLoop: Spotify unreachable — nothing has answered for %s (%d failed polls so far)",
			silent.Round(time.Second), payload.Failures)
	case prev == ReachLost:
		log.Printf("reachLoop: Spotify reachable again (%s)", next)
	}
	a.emitEvent("reach:state", payload)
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
	return ReachStatePayload{
		State:        a.reachState,
		LastOKUnixMs: lastOK,
		Failures:     a.reachFailures,
		LastError:    a.reachLastErr,
	}
}

// GetReachState returns a snapshot of the reachability axis. The frontend
// calls it on mount for the same reason it calls GetSessionState: a
// reach:state emitted before the listener attached is gone, and an app that
// loads mid-outage must not start out claiming health.
func (a *App) GetReachState() ReachStatePayload {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.reachPayloadLocked()
}
