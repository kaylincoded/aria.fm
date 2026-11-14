package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"aria.fm/app"
)

// lib/reachability.test.ts, case for case, against reach.go
// (aria.fm-cb0f.8). The 0.8.x app's null session and null reach are the
// zero values here: an empty lifecycle and an empty ReachState, and
// reachAgeMs's null is known false.

// aria.fm-a8t: "pull the network cable mid-playback -> banner appears
// within ~15s". The live half needs a cable; this is the half that runs on
// every commit.

const (
	reachNone = false // the suite's NONE: nothing revealed yet
	reachBoth = true  // the suite's BOTH: both session strips revealed
)

// reachPayload is the suite's reach(state, lastOK).
func reachPayload(state app.ReachState, lastOK int64) app.ReachStatePayload {
	r := app.ReachStatePayload{State: state, LastOKUnixMs: lastOK}
	if state == app.ReachLost {
		r.Failures, r.LastError = 3, "context deadline exceeded"
	}
	return r
}

func reachStrip(session app.SessionLifecycle, reach app.ReachState, revealed bool) string {
	return stripKind(string(session), reach, revealed, revealed)
}

// stripKind: raises the unreachable strip on a live session that cannot reach Spotify
func TestReachStripRaisesUnreachableOnALiveSession(t *testing.T) {
	// The librespot session stays connected through an outage, so the
	// session state alone renders nothing.
	if got := reachStrip(app.SessionConnected, app.ReachLost, reachNone); got != stripUnreachable {
		t.Errorf("got %q, want %q", got, stripUnreachable)
	}
}

// stripKind: shows nothing when both axes are healthy
func TestReachStripShowsNothingWhenBothAxesAreHealthy(t *testing.T) {
	if got := reachStrip(app.SessionConnected, app.ReachOK, reachBoth); got != "" {
		t.Errorf("got %q, want no strip", got)
	}
}

// stripKind: shows nothing when reachability is merely unobserved
func TestReachStripShowsNothingWhenReachabilityIsUnobserved(t *testing.T) {
	// unknown is not lost. An app that is not polling has no evidence, and
	// a banner raised on no evidence is the mirror image of this bug.
	if got := reachStrip(app.SessionConnected, app.ReachUnknown, reachNone); got != "" {
		t.Errorf("connected, unknown: got %q, want no strip", got)
	}
	if got := reachStrip(app.SessionIdle, "", reachNone); got != "" {
		t.Errorf("idle, no reading: got %q, want no strip", got)
	}
}

// stripKind: does not delay the unreachable strip
func TestReachStripDoesNotDelayTheUnreachableStrip(t *testing.T) {
	// The backend already spends 10s deciding, against a ~15s budget, so no
	// reveal delay: nothing is revealed and the strip still shows.
	if got := reachStrip(app.SessionConnected, app.ReachLost, reachNone); got != stripUnreachable {
		t.Errorf("got %q, want %q", got, stripUnreachable)
	}
}

// stripKind: keeps the session's own delays
func TestReachStripKeepsTheSessionsOwnDelays(t *testing.T) {
	for _, c := range []struct {
		session  app.SessionLifecycle
		revealed bool
		want     string
	}{
		{app.SessionConnecting, reachNone, ""},
		{app.SessionConnecting, reachBoth, stripConnecting},
		{app.SessionReconnecting, reachNone, ""},
		{app.SessionReconnecting, reachBoth, stripReconnecting},
	} {
		if got := reachStrip(c.session, "", c.revealed); got != c.want {
			t.Errorf("%s, revealed %v: got %q, want %q", c.session, c.revealed, got, c.want)
		}
	}
}

// stripKind: lets a terminal disconnect outrank everything, undelayed
func TestReachStripLetsADisconnectOutrankEverything(t *testing.T) {
	if got := reachStrip(app.SessionDisconnected, app.ReachLost, reachNone); got != stripDisconnected {
		t.Errorf("got %q, want %q", got, stripDisconnected)
	}
}

// stripKind: never claims a dropped session when the session is fine
func TestReachStripNeverClaimsADroppedSessionWhenItIsFine(t *testing.T) {
	// The constraint in one test: a Web API outage with a live librespot
	// session must not render as a reconnect.
	kind := reachStrip(app.SessionConnected, app.ReachLost, reachBoth)
	for _, wrong := range []string{stripReconnecting, stripDisconnected, stripConnecting} {
		if kind == wrong {
			t.Errorf("a live session that cannot reach Spotify showed %q", kind)
		}
	}
}

// stripIsUnambiguous: holds for every state the backend can actually produce
func TestReachStripIsUnambiguousForEveryProducibleState(t *testing.T) {
	for _, c := range []struct {
		session app.SessionLifecycle
		reach   app.ReachState
	}{
		{app.SessionConnected, app.ReachLost},
		{app.SessionConnected, app.ReachOK},
		{app.SessionReconnecting, app.ReachUnknown},
		{app.SessionIdle, app.ReachUnknown},
	} {
		if !stripIsUnambiguous(string(c.session), c.reach) {
			t.Errorf("%s with %s flagged as ambiguous", c.session, c.reach)
		}
	}
}

// stripIsUnambiguous: flags the combination that would mean the two axes had drifted
func TestReachStripIsUnambiguousFlagsDriftedAxes(t *testing.T) {
	// The backend stops polling when the session leaves connected, so a
	// lost reading beside a reconnecting session cannot happen — and if it
	// ever starts happening, one event is being reported twice.
	for _, session := range []app.SessionLifecycle{app.SessionReconnecting, app.SessionIdle} {
		if stripIsUnambiguous(string(session), app.ReachLost) {
			t.Errorf("%s with lost passed as unambiguous", session)
		}
	}
}

// the sentence on the strip: names the condition without claiming a dropped session
func TestReachLabelNamesTheConditionWithoutClaimingADroppedSession(t *testing.T) {
	label := reachBannerLabel(42_000, true)
	if want := "Can't reach Spotify — retrying. Last response 42s ago."; label != want {
		t.Errorf("got %q, want %q", label, want)
	}
	// The observation harness classifies by matching the rendered line, so
	// this must not collide with the session strips' wording.
	if regexp.MustCompile(`(?i)(re)?connecting to spotify`).MatchString(label) {
		t.Errorf("%q reads as a connecting strip", label)
	}
	if regexp.MustCompile(`(?i)disconnected from spotify`).MatchString(label) {
		t.Errorf("%q reads as the disconnected strip", label)
	}
	if !regexp.MustCompile(`(?i)can't reach spotify`).MatchString(label) {
		t.Errorf("%q does not say it can't reach Spotify", label)
	}
}

// the sentence on the strip: stays honest before Spotify has ever answered
func TestReachLabelStaysHonestBeforeSpotifyHasAnswered(t *testing.T) {
	if got, want := reachBannerLabel(0, false), "Can't reach Spotify — retrying."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// the sentence on the strip: ages through the long outages that were actually measured
func TestReachLabelAgesThroughMeasuredOutages(t *testing.T) {
	for _, c := range []struct {
		ms   int64
		want string
	}{{900_000, "15m ago"}, {357_700, "5m 57s ago"}} {
		if got := reachBannerLabel(c.ms, true); !strings.Contains(got, c.want) {
			t.Errorf("%dms: %q does not contain %q", c.ms, got, c.want)
		}
	}
}

// fmtAge: %ims -> %s
func TestReachFmtAge(t *testing.T) {
	for _, c := range []struct {
		ms   int64
		want string
	}{
		{0, "0s"},
		{999, "0s"},
		{1_000, "1s"},
		{59_999, "59s"},
		{60_000, "1m"},
		{61_000, "1m 1s"},
		{530_800, "8m 50s"},
	} {
		if got := fmtAge(c.ms); got != c.want {
			t.Errorf("fmtAge(%d) = %q, want %q", c.ms, got, c.want)
		}
	}
}

// reachAgeMs: ages the timestamp against the caller's clock, not the sender's
func TestReachAgeAgesAgainstTheCallersClock(t *testing.T) {
	// Shipping an instant keeps this right as the outage goes on with no
	// further frames.
	r := reachPayload(app.ReachLost, 1_000_000)
	for _, c := range []struct{ now, want int64 }{{1_010_000, 10_000}, {1_900_000, 900_000}} {
		if got, known := reachAgeMs(r, time.UnixMilli(c.now)); got != c.want || !known {
			t.Errorf("at %d: age %d (known %v), want %d", c.now, got, known, c.want)
		}
	}
}

// reachAgeMs: is null when Spotify has never answered
func TestReachAgeIsUnknownWhenSpotifyHasNeverAnswered(t *testing.T) {
	if _, known := reachAgeMs(reachPayload(app.ReachLost, 0), time.UnixMilli(1_000_000)); known {
		t.Error("lost and never answered: the age is known")
	}
	if _, known := reachAgeMs(app.ReachStatePayload{}, time.UnixMilli(1_000_000)); known {
		t.Error("no reading at all: the age is known")
	}
}

// reachAgeMs: never goes negative on a clock that disagrees
func TestReachAgeNeverGoesNegative(t *testing.T) {
	if got, _ := reachAgeMs(reachPayload(app.ReachLost, 2_000_000), time.UnixMilli(1_000_000)); got != 0 {
		t.Errorf("age %d, want 0", got)
	}
}

// transportMode: is stale when the backend is up and Spotify is not reachable
func TestReachTransportIsStaleWhenSpotifyIsUnreachable(t *testing.T) {
	if got := transportFor(false, false, true); got != transportStale {
		t.Errorf("got %q, want stale", got)
	}
}

// transportMode: is live when everything is fine
func TestReachTransportIsLiveWhenEverythingIsFine(t *testing.T) {
	if got := transportFor(false, false, false); got != transportLive {
		t.Errorf("got %q, want live", got)
	}
}

// transportMode: lets a dead backend subsume a Spotify outage
func TestReachTransportLetsADeadBackendSubsumeAnOutage(t *testing.T) {
	// If the process is gone, its last word about Spotify is as stale as
	// everything else it said.
	if got := transportFor(true, false, true); got != transportDown {
		t.Errorf("down, not carried: got %q, want down", got)
	}
	if got := transportFor(true, true, true); got != transportDown {
		t.Errorf("down and carried: got %q, want down", got)
	}
}

// transportMode: keeps carried ahead of stale
func TestReachTransportKeepsCarriedAheadOfStale(t *testing.T) {
	if got := transportFor(false, true, true); got != transportCarried {
		t.Errorf("got %q, want carried", got)
	}
}

// progressReading: withholds the position during an outage and keeps it under another name
func TestReachProgressWithholdsThePositionDuringAnOutage(t *testing.T) {
	// A position frozen during an outage must not be presented as current
	// (docs/verification/aria.fm-a8t.md). Go has no null: a withheld
	// reading is vouched false, and the readout draws unvouchedTime for it.
	ms, lastKnown, vouched := progressReading(4_000, transportStale)
	if vouched {
		t.Error("a stale position was vouched for")
	}
	if ms != 0 {
		t.Errorf("a withheld reading still carries %dms as the present", ms)
	}
	if lastKnown != 4_000 {
		t.Errorf("lastKnown %d, want 4000", lastKnown)
	}
}

// progressReading: vouches for the position in every other mode
func TestReachProgressVouchesInEveryOtherMode(t *testing.T) {
	for _, mode := range []transportMode{transportLive, transportDown, transportCarried} {
		ms, _, vouched := progressReading(154_396, mode)
		if ms != 154_396 || !vouched {
			t.Errorf("%s: ms %d vouched %v, want 154396 vouched", mode, ms, vouched)
		}
	}
}

// progressReading: renders the withheld reading as something no one can read as a time
func TestReachProgressWithheldReadingHasNoDigits(t *testing.T) {
	if regexp.MustCompile(`\d`).MatchString(unvouchedTime) {
		t.Errorf("%q could be read as a time", unvouchedTime)
	}
}

// progressTitle: names the last confirmed position rather than hiding it
func TestReachProgressTitleNamesTheLastConfirmedPosition(t *testing.T) {
	// The bar can show 2 seconds while the track is really minutes in, so
	// the title says both numbers.
	got := progressTitle(2_000, 152_000, true, fmtTime)
	if want := "Position unconfirmed for 2m 32s — last known 0:02"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// progressTitle: copes with never having had a confirmation
func TestReachProgressTitleCopesWithNoConfirmation(t *testing.T) {
	got := progressTitle(0, 0, false, fmtTime)
	if want := "Position unconfirmed — last known 0:00"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
