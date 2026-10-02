package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify/auth"
)

// What these tests defend, in one sentence: an app whose every request to
// Spotify is timing out must say so within the ticket's 15 seconds, and must
// not say it at any of the four moments when it would be lying.
//
// aria.fm-a8t sat open and unproven for four months because nothing automated
// could tell the difference between "the network is fine" and "the network is
// gone and nobody noticed" — both render as a quiet, healthy-looking app. The
// five live runs in docs/verification/aria.fm-a8t.md finally measured it
// (discovery latency 357.7s, 530.8s, and never), and a live run is not
// something CI can do. This is the part that CI can.

// --- the policy ------------------------------------------------------------

func TestDecideReach(t *testing.T) {
	// One instant, so every case below reads as an offset from it rather than
	// as arithmetic the reader has to redo.
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }

	cases := []struct {
		name string
		in   reachInputs
		want ReachState
		why  string
	}{
		{
			name: "signed out",
			in:   reachInputs{now: now, polling: false, lastOK: ago(time.Hour)},
			want: ReachUnknown,
			why:  "nothing is asking Spotify anything, so there is no evidence either way — and an hour-old answer is not evidence of an outage",
		},
		{
			name: "session not connected",
			in:   reachInputs{now: now, polling: false, lastOK: ago(time.Hour), pollingSince: time.Time{}},
			want: ReachUnknown,
			why:  "pollPlayback does not fetch while the session is down; reporting an outage against silence we caused ourselves is the mistake this axis exists to avoid",
		},
		{
			name: "fresh answer",
			in:   reachInputs{now: now, polling: true, lastOK: ago(2 * time.Second), pollingSince: ago(time.Hour)},
			want: ReachOK,
			why:  "one poll interval old is the ordinary steady state",
		},
		{
			name: "exactly at the window",
			in:   reachInputs{now: now, polling: true, lastOK: ago(reachLostAfter), pollingSince: ago(time.Hour)},
			want: ReachOK,
			why:  "the boundary is not yet past; strictly-greater keeps a tick landing on the nose from flapping",
		},
		{
			name: "one millisecond past the window",
			in:   reachInputs{now: now, polling: true, lastOK: ago(reachLostAfter + time.Millisecond), pollingSince: ago(time.Hour)},
			want: ReachLost,
			why:  "past the window is the whole signal",
		},
		{
			name: "mid-outage, minutes in",
			in:   reachInputs{now: now, polling: true, lastOK: ago(9 * time.Minute), pollingSince: ago(time.Hour)},
			want: ReachLost,
			why:  "run 3 held this state for fifteen minutes and the app said nothing at all",
		},
		{
			name: "polling expected but never yet observed",
			in:   reachInputs{now: now, polling: true},
			want: ReachUnknown,
			why:  "no baseline to measure against; inventing one would make every cold start open on an outage banner",
		},
		{
			name: "just connected, first poll still in flight",
			in:   reachInputs{now: now, polling: true, pollingSince: ago(3 * time.Second)},
			want: ReachOK,
			why:  "a session that has been up for three seconds has not failed to answer; it has not been asked yet",
		},
		{
			name: "just connected, and nothing has answered for a full window",
			in:   reachInputs{now: now, polling: true, pollingSince: ago(reachLostAfter + time.Second)},
			want: ReachLost,
			why:  "the grace is a grace, not an exemption — a bring-up into a dead network is exactly the case run 5 reached",
		},
		{
			name: "session came back after an old answer",
			in:   reachInputs{now: now, polling: true, lastOK: ago(time.Hour), pollingSince: ago(2 * time.Second)},
			want: ReachOK,
			why:  "the later of the two is the baseline; an answer from before the session dropped says nothing about now",
		},
		{
			name: "stale answer inside a long-running polling window",
			in:   reachInputs{now: now, polling: true, lastOK: ago(30 * time.Second), pollingSince: ago(time.Hour)},
			want: ReachLost,
			why:  "pollingSince must not rescue a window that HAS answered and then stopped",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := decideReach(c.in, reachLostAfter); got != c.want {
				t.Errorf("decideReach() = %q, want %q\n%s", got, c.want, c.why)
			}
		})
	}
}

// The window has to be inside the ticket's number with room for the poll
// cadence, or the design cannot meet its own acceptance test. Asserted rather
// than left to a comment, because the constant is the whole claim.
func TestReachWindowFitsTheTicketsFifteenSeconds(t *testing.T) {
	// Worst case: the cut lands the instant after a successful poll returns,
	// so the staleness clock starts one poll interval before anything is
	// wrong, and the watchdog can be a full tick late noticing.
	const pollInterval = 2 * time.Second
	worst := pollInterval + reachLostAfter + reachTick
	if worst > 15*time.Second {
		t.Errorf("worst-case discovery is %s, which misses aria.fm-a8t's ~15s requirement", worst)
	}
	// And it must fire BEFORE the HTTP timeout that produces the gap, or the
	// first failed poll would have to return before anything could be said —
	// which is the design that cannot hit 15s at all.
	if reachLostAfter >= 15*time.Second {
		t.Errorf("reachLostAfter %s does not beat webapi's 15s HTTP timeout", reachLostAfter)
	}
}

func TestReachAnswered(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
		why  string
	}{
		{"nil", nil, true, "a poll that succeeded"},
		{"no active device", webapi.ErrNoActiveDevice, true,
			"a real reply from a reachable Spotify — treating idle as an outage would keep the banner up permanently whenever nothing is playing"},
		{"wrapped no active device", fmt.Errorf("get playback: %w", webapi.ErrNoActiveDevice), true,
			"callers wrap; errors.Is is the point"},
		{"context deadline exceeded", context.DeadlineExceeded, false,
			"this is the literal error in the log line that opened aria.fm-o8dt"},
		{"wrapped deadline", fmt.Errorf(`webapi: GET /v1/me/player: %w`, context.DeadlineExceeded), false,
			"the shape webapi actually returns"},
		{"not signed in", auth.ErrNotSignedIn, false,
			"a token refresh that cannot reach the auth host is the outage, seen one hop earlier"},
		{"some other failure", errors.New("500 server error"), false,
			"no answer obtained is no answer obtained, whatever produced it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := reachAnswered(c.err); got != c.want {
				t.Errorf("reachAnswered(%v) = %v, want %v\n%s", c.err, got, c.want, c.why)
			}
		})
	}
}

func TestReachPollingExpectedMirrorsThePollGuard(t *testing.T) {
	// If these two ever disagree, the watchdog reports an outage against
	// silence pollPlayback chose. Assert them against each other rather than
	// restating the condition.
	states := []SessionLifecycle{
		SessionIdle, SessionConnecting, SessionConnected,
		SessionReconnecting, SessionDisconnected,
		SessionPremiumRequired, SessionNotRegistered,
	}
	for _, signedIn := range []bool{true, false} {
		for _, st := range states {
			got := reachPollingExpected(signedIn, st)
			// pollPlayback fetches iff signed in AND connected. decidePoll can
			// additionally skip for reasons that come AFTER the fetch (a
			// non-nil fetchErr), so it is not the thing to compare against —
			// the guard is.
			wantFetch := signedIn && st == SessionConnected
			if got != wantFetch {
				t.Errorf("reachPollingExpected(%v, %q) = %v, but pollPlayback would %s",
					signedIn, st, got, map[bool]string{true: "fetch", false: "not fetch"}[wantFetch])
			}
			// And when the guard says no fetch, decidePoll must already be
			// skipping — otherwise the two have drifted and the watchdog would
			// be reporting an outage against silence pollPlayback chose.
			if !wantFetch && decidePoll(pollInputs{signedIn: signedIn, sessionState: st}) != pollSkip {
				t.Errorf("decidePoll does not skip for (%v, %q) although no fetch happens", signedIn, st)
			}
		}
	}
}

// --- the live half ---------------------------------------------------------

// reachHarness is an App wired with just enough to drive the watchdog: a
// scriptable clock, a scriptable auth, and a recording emitter.
type reachHarness struct {
	app  *App
	emit *recordingEmitter
	auth *fakeAuth
	now  time.Time
}

func newReachHarness(t *testing.T) *reachHarness {
	t.Helper()
	h := &reachHarness{
		emit: &recordingEmitter{},
		auth: &fakeAuth{signedIn: true},
		now:  time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC),
	}
	h.app = &App{
		auth:         h.auth,
		emit:         h.emit,
		sessionState: SessionConnected,
		reachState:   ReachUnknown,
		nowFn:        func() time.Time { return h.now },
	}
	return h
}

// advance moves the clock and runs the watchdog once per tick, which is what
// the real reachLoop does.
func (h *reachHarness) advance(d time.Duration) {
	for elapsed := time.Duration(0); elapsed < d; elapsed += reachTick {
		h.now = h.now.Add(reachTick)
		h.app.evaluateReach()
	}
}

// poll simulates one emitLoop poll landing with the given error.
func (h *reachHarness) poll(err error) { h.app.recordPollOutcome(true, err) }

func (h *reachHarness) reachEvents() []ReachStatePayload {
	h.emit.mu.Lock()
	defer h.emit.mu.Unlock()
	var out []ReachStatePayload
	for _, e := range h.emit.events {
		if e.name == "reach:state" {
			out = append(out, e.data.(ReachStatePayload))
		}
	}
	return out
}

// THE REGRESSION. This is run 3 in miniature: a live authenticated session,
// audio playing, and every Spotify host blackholed — so the session stays
// `connected` (librespot has not noticed, and will not for minutes) while
// every Web API poll times out at 15s. The real run produced zero frames of
// any kind in fifteen minutes. This asserts the frontend is told inside the
// ticket's window instead.
//
// Without the fix there is no reach:state at all and this fails on the very
// first assertion, which is the point: the defect's signature is silence, and
// a test for silence has to assert that something was said.
func TestOutageIsReportedWithinFifteenSeconds(t *testing.T) {
	h := newReachHarness(t)

	// Steady state: the session is up and Spotify is answering.
	h.advance(2 * time.Second)
	h.poll(nil)
	h.advance(4 * time.Second)
	if got := h.app.GetReachState().State; got != ReachOK {
		t.Fatalf("before the cut, reach = %q, want %q", got, ReachOK)
	}

	// The cable comes out. Nothing answers again. emitLoop's polls now take
	// 15s each and return context.DeadlineExceeded — the literal line in the
	// server log that opened this bug.
	cutAt := h.now
	deadline := fmt.Errorf("webapi: GET /v1/me/player: %w", context.DeadlineExceeded)

	var lostAt time.Time
	for elapsed := time.Duration(0); elapsed < 60*time.Second; elapsed += reachTick {
		h.now = h.now.Add(reachTick)
		// A poll returns every 17s (15s timeout + the 2s tick), failing.
		if int(elapsed/time.Second)%17 == 0 && elapsed > 0 {
			h.poll(deadline)
		}
		h.app.evaluateReach()
		if lostAt.IsZero() && h.app.GetReachState().State == ReachLost {
			lostAt = h.now
		}
	}

	if lostAt.IsZero() {
		t.Fatal("the app never reported the outage — this is aria.fm-o8dt exactly: " +
			"every poll timing out, the session still `connected`, and the frontend told nothing")
	}
	discovery := lostAt.Sub(cutAt)
	if discovery > 15*time.Second {
		t.Errorf("discovery latency %s exceeds aria.fm-a8t's ~15s requirement "+
			"(measured live before the fix: 357.7s, 530.8s, and never)", discovery)
	}

	evs := h.reachEvents()
	if len(evs) == 0 {
		t.Fatal("no reach:state frame was emitted — the banner has nothing to render")
	}
	last := evs[len(evs)-1]
	if last.State != ReachLost {
		t.Errorf("last reach:state = %q, want %q", last.State, ReachLost)
	}
	if last.LastOKUnixMs == 0 {
		t.Error("the payload carries no timestamp for the last good answer, " +
			"so the frontend cannot age the reading it is still showing")
	}
	// The frame goes out at ~11s, BEFORE the first poll into the blackhole
	// has returned — a 15s HTTP timeout cannot report inside 15s. So the
	// corroborating detail arrives after the banner does, and is read off the
	// snapshot rather than off the transition frame. This ordering is the
	// reason the window is 10s and not "one failed poll".
	snap := h.app.GetReachState()
	if snap.Failures == 0 {
		t.Error("an outage of timed-out polls filed no failures")
	}
	if snap.LastError == "" {
		t.Error("the error text stayed in the log, which is where it already was")
	}
}

// Emitting on change and not on every tick is what makes a fifteen-minute
// outage cost one frame instead of nine hundred.
func TestOutageEmitsOncePerTransition(t *testing.T) {
	h := newReachHarness(t)
	h.poll(nil)
	h.advance(5 * time.Second)
	h.advance(5 * time.Minute) // the whole outage, nothing answering

	evs := h.reachEvents()
	if len(evs) != 2 {
		t.Fatalf("got %d reach:state frames, want 2 (ok, then lost): %+v", len(evs), evs)
	}
	if evs[0].State != ReachOK || evs[1].State != ReachLost {
		t.Errorf("transitions = %q -> %q, want ok -> lost", evs[0].State, evs[1].State)
	}
}

// The recovery half of the acceptance test: restore the network, the banner
// clears.
func TestRecoveryIsReportedToo(t *testing.T) {
	h := newReachHarness(t)
	h.poll(nil)
	h.advance(5 * time.Second)
	h.advance(30 * time.Second)
	if got := h.app.GetReachState().State; got != ReachLost {
		t.Fatalf("mid-outage reach = %q, want %q", got, ReachLost)
	}

	h.poll(nil) // the network is back and a poll answered
	h.advance(2 * time.Second)

	if got := h.app.GetReachState().State; got != ReachOK {
		t.Errorf("after recovery reach = %q, want %q", got, ReachOK)
	}
	if f := h.app.GetReachState().Failures; f != 0 {
		t.Errorf("failure count = %d after recovery, want 0", f)
	}
}

// The four moments this axis must stay quiet. Each one is a way the fix could
// have been worse than the bug: a banner that cries outage while the user is
// signed out, or while the session banner is already describing the same
// event, is a UI claiming the wrong condition — which is the specific thing
// aria.fm-o8dt says not to do.
func TestReachStaysQuietWhenItCannotKnow(t *testing.T) {
	t.Run("signed out", func(t *testing.T) {
		h := newReachHarness(t)
		h.auth.signedIn = false
		h.advance(5 * time.Minute)
		if got := h.app.GetReachState().State; got != ReachUnknown {
			t.Errorf("reach = %q while signed out, want %q", got, ReachUnknown)
		}
		if evs := h.reachEvents(); len(evs) != 0 {
			t.Errorf("emitted %d reach:state frames while signed out: %+v", len(evs), evs)
		}
	})

	t.Run("session reconnecting", func(t *testing.T) {
		h := newReachHarness(t)
		h.poll(nil)
		h.advance(3 * time.Second)
		// The librespot session drops. The session banner owns this; the
		// reachability axis has nothing to add and stops polling anyway.
		h.app.mu.Lock()
		h.app.sessionState = SessionReconnecting
		h.app.mu.Unlock()
		h.advance(5 * time.Minute)
		if got := h.app.GetReachState().State; got != ReachUnknown {
			t.Errorf("reach = %q while the session is reconnecting, want %q", got, ReachUnknown)
		}
	})

	t.Run("cold start before any poll", func(t *testing.T) {
		h := newReachHarness(t)
		if got := h.app.GetReachState().State; got != ReachUnknown {
			t.Errorf("reach = %q at construction, want %q", got, ReachUnknown)
		}
		h.advance(3 * time.Second)
		if got := h.app.GetReachState().State; got == ReachLost {
			t.Error("a three-second-old app reported an outage it has not observed")
		}
	})

	t.Run("nothing playing is not an outage", func(t *testing.T) {
		h := newReachHarness(t)
		h.poll(nil)
		h.advance(3 * time.Second)
		for i := 0; i < 20; i++ {
			h.poll(webapi.ErrNoActiveDevice)
			h.advance(2 * time.Second)
		}
		if got := h.app.GetReachState().State; got != ReachOK {
			t.Errorf("reach = %q with an idle but reachable Spotify, want %q", got, ReachOK)
		}
	})
}

// A session that goes down and comes back must not carry its old answer
// across the gap: "Spotify replied before the session dropped" is not evidence
// that Spotify replies now.
func TestBaselineResetsAcrossASessionGap(t *testing.T) {
	h := newReachHarness(t)
	h.poll(nil)
	h.advance(3 * time.Second)

	h.app.mu.Lock()
	h.app.sessionState = SessionReconnecting
	h.app.mu.Unlock()
	h.advance(2 * time.Second)

	h.app.mu.Lock()
	h.app.sessionState = SessionConnected
	h.app.mu.Unlock()
	h.advance(3 * time.Second)

	// Freshly connected, no poll has answered yet — but the grace is running,
	// not an old answer.
	if got := h.app.GetReachState().State; got != ReachOK {
		t.Fatalf("just after reconnect, reach = %q, want %q (inside the grace)", got, ReachOK)
	}
	h.advance(15 * time.Second)
	if got := h.app.GetReachState().State; got != ReachLost {
		t.Errorf("a reconnected session that never answers reports %q, want %q", got, ReachLost)
	}
}

// pollPlayback must file the outcome even though decidePoll throws the error
// away. This is the exact seam the bug lived at: the knowledge existed and
// stopped here.
func TestPollPlaybackFilesTheOutcome(t *testing.T) {
	h := newReachHarness(t)
	h.app.recordPollOutcome(false, nil) // guards meant no request was made
	if got := h.app.GetReachState(); got.Failures != 0 || got.LastError != "" {
		t.Errorf("a poll that never happened was filed as a failure: %+v", got)
	}
	h.app.recordPollOutcome(true, context.DeadlineExceeded)
	if got := h.app.GetReachState(); got.Failures != 1 {
		t.Errorf("failures = %d after one timed-out poll, want 1", got.Failures)
	}
}

// Run 4's entry, refused. The hang itself is not fixed here (aria.fm-l4h5);
// what is fixed is the app walking into it while it already knows the network
// is gone, and reporting success for having done so.
func TestRestartIsRefusedIntoAKnownOutage(t *testing.T) {
	h := newReachHarness(t)
	lrs := &fakePlayer{}
	h.app.librespot = lrs
	h.poll(nil)
	h.advance(3 * time.Second)

	// Network is fine: the restart goes through and the teardown is attempted.
	if err := h.app.requestSessionRestart(false); err != nil {
		t.Fatalf("restart refused while Spotify was reachable: %v", err)
	}
	if lrs.stopCalls != 1 {
		t.Fatalf("librespot.Stop called %d times, want 1", lrs.stopCalls)
	}

	h.advance(30 * time.Second) // the cable is out
	if got := h.app.GetReachState().State; got != ReachLost {
		t.Fatalf("reach = %q, want %q", got, ReachLost)
	}

	err := h.app.requestSessionRestart(false)
	if err == nil {
		t.Fatal("Apply during a known outage was accepted — this is run 4: " +
			"librespot.Stop() stops the player, spirc never winds down, and 175s " +
			"later there is no teardown, no state change and nothing said")
	}
	if !strings.Contains(err.Error(), "reach Spotify") {
		t.Errorf("the refusal does not say why: %q", err)
	}
	// And crucially it did not attempt the teardown that cannot land.
	if lrs.stopCalls != 1 {
		t.Errorf("librespot.Stop called %d times, want 1 — the refused restart "+
			"still walked into the hang", lrs.stopCalls)
	}
}
