package signinproof

import (
	"strings"
	"testing"
)

const thisDevice = "aria.fm (nova)"

func snap(entries map[string]int, foreign ...string) *KeyringSnapshot {
	total := 0
	for _, c := range entries {
		total += c
	}
	return &KeyringSnapshot{Service: KeyringService, Entries: entries, Foreign: foreign, Total: total}
}

// goodRun is what the human's run is SUPPOSED to produce. Every other fixture
// in this file is this one with exactly one thing wrong, so a failing clause
// names the thing.
func goodRun() Run {
	return Run{
		Recording:   "/home/kaylin/Videos/aria-c2-signin-2026-09-18.mp4",
		DeviceName:  thisDevice,
		BeforeClear: snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1}),
		AfterClear:  snap(map[string]int{}),
		AfterSignIn: snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1}),
		SignIn: Phase{
			Markers:           []string{MarkerWebAPIGrant, MarkerLibrespotGrant},
			Events:            []string{"session:state=connecting", "connect:credentials", "connect:connected", "connect:playing", "player:playing"},
			ConsentPortsBound: []int{ConsentPortWebAPI, ConsentPortLibrespot},
			ActiveDevice:      thisDevice,
		},
		AfterRestart: snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1}),
		Restart: Phase{
			Events:            []string{"session:state=connecting", "connect:connected", "player:playing"},
			ConsentPortsBound: nil,
			ActiveDevice:      thisDevice,
		},
	}
}

func failedClauses(t *testing.T, r Run) map[string]string {
	t.Helper()
	v := Decide(r)
	out := map[string]string{}
	for _, c := range v.Clauses {
		if !c.Pass {
			out[c.ID] = c.Detail
		}
	}
	return out
}

func TestGoodRunPasses(t *testing.T) {
	if bad := failedClauses(t, goodRun()); len(bad) != 0 {
		t.Fatalf("the intended run should pass every clause; failed: %v", bad)
	}
}

// The core case. Contract C-2: "A successful API call is NOT sufficient
// evidence — grant one alone satisfies it while grant two is missing."
//
// Grant 1 works and App.IsSignedIn() is true; the user closed the browser on
// the second consent. Nothing in the UI looks wrong, and Decide must fail it.
func TestGrantOneAloneIsRejected(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1})
	r.AfterRestart = snap(map[string]int{EntryWebAPI: 1})
	r.SignIn.Markers = []string{MarkerWebAPIGrant}
	// No librespot session: spclient refuses the app's own client-id
	// bearer, so connect:connected never arrives.
	r.SignIn.Events = []string{"session:state=connecting"}
	r.SignIn.ActiveDevice = ""
	// On restart, librespotGrantToken (app/session.go) opens a consent
	// window because the librespot grant is missing.
	r.Restart.Markers = []string{MarkerConsentOnRestart}
	r.Restart.ConsentPortsBound = []int{ConsentPortLibrespot}
	r.Restart.Events = []string{"session:state=connecting"}
	r.Restart.ActiveDevice = ""

	bad := failedClauses(t, r)
	for _, id := range []string{"D1", "D2", "D3", "C2", "P2"} {
		if _, ok := bad[id]; !ok {
			t.Errorf("clause %s passed on a grant-1-only run — the rig cannot see a missing grant 2", id)
		}
	}
	if Decide(r).Pass() {
		t.Fatal("a grant-1-only run was accepted as satisfying C-2")
	}
}

// The same, except the user's phone is playing the track, which grant 1 can
// arrange through the Web API. Only the active-device identity catches it.
func TestPlaybackOnSomeoneElsesDeviceIsRejected(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1})
	r.SignIn.Markers = []string{MarkerWebAPIGrant}
	r.SignIn.Events = []string{"session:state=connecting", "player:playing"}
	r.SignIn.ActiveDevice = "Kaylin's Phone"

	bad := failedClauses(t, r)
	if _, ok := bad["C2"]; !ok {
		t.Error("C2 passed while the audible track was playing on another device")
	}
	if _, ok := bad["P2"]; !ok {
		t.Error("P2 passed while the audible track was playing on another device")
	}
	if !strings.Contains(Decide(r).String(), "Kaylin's Phone") {
		t.Error("the verdict should name the device it rejected")
	}
}

// The keyring-duplicate trap. go-keyring reads and deletes results[0] of a
// subset search, so a second item under the same service and username (e.g.
// one secret-tool wrote) may be read instead and survives a delete. Only an
// item count reveals a clear that left a shadow behind.
func TestShadowedEntryFailsTheClearedStart(t *testing.T) {
	r := goodRun()
	// The clear removed go-keyring's item and left a foreign one behind.
	r.AfterClear = snap(map[string]int{EntryWebAPI: 1}, EntryWebAPI)
	bad := failedClauses(t, r)
	if _, ok := bad["P1"]; !ok {
		t.Error("P1 passed with an item still under the service after the clear")
	}
	if !strings.Contains(Decide(r).String(), "after the clear: 1 items") {
		t.Errorf("the verdict should show what was left behind:\n%s", Decide(r))
	}
}

func TestDuplicateEntryFailsOwnEntryClause(t *testing.T) {
	r := goodRun()
	// Two items answering to "spotify": the app reads one at random.
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 2, EntryLibrespot: 1})
	if _, ok := failedClauses(t, r)["D2"]; !ok {
		t.Error("D2 passed with a duplicate item under the Web API entry name")
	}
}

// A restart that resumed AND opened a browser is still a failure: the
// contract says "resumes signed in with NO browser round-trip".
func TestRestartThatOpensAConsentFails(t *testing.T) {
	r := goodRun()
	r.Restart.ConsentPortsBound = []int{ConsentPortLibrespot}
	if _, ok := failedClauses(t, r)["D3"]; !ok {
		t.Error("D3 passed although a consent loopback port was bound during the restart")
	}
	// And the log-marker half on its own, with no port seen.
	r2 := goodRun()
	r2.Restart.Markers = []string{MarkerConsentOnRestart}
	if _, ok := failedClauses(t, r2)["D3"]; !ok {
		t.Error("D3 passed although the app logged that it was opening a consent")
	}
}

func TestRestartThatNeverReconnectsFails(t *testing.T) {
	r := goodRun()
	r.Restart.Events = []string{"session:state=connecting"}
	if _, ok := failedClauses(t, r)["D3"]; !ok {
		t.Error("D3 passed although the session never reconnected after the restart")
	}
}

func TestSurvivingLeakFailsTheRun(t *testing.T) {
	r := goodRun()
	r.SignIn.Leaks = 1
	if _, ok := failedClauses(t, r)["C1"]; !ok {
		t.Error("C1 passed with a credential-shaped string surviving redaction")
	}
}

func TestMissingRecordingFailsTheRun(t *testing.T) {
	r := goodRun()
	r.Recording = ""
	if _, ok := failedClauses(t, r)["P3"]; !ok {
		t.Error("P3 passed with no recording")
	}
}

// No partial credit: a verdict that passed most clauses still reads as NOT
// satisfied.
func TestVerdictHasNoPartialCredit(t *testing.T) {
	r := goodRun()
	r.SignIn.Markers = []string{MarkerWebAPIGrant}
	v := Decide(r)
	if v.Pass() {
		t.Fatal("a run missing one clause was reported as passing")
	}
	if !strings.Contains(v.String(), "C-2: NOT satisfied.") {
		t.Errorf("the verdict text should say plainly that C-2 is not satisfied:\n%s", v)
	}
}

// The verdict never handles a secret, so it can never print one.
func TestVerdictOutputCarriesNoCredentialShapes(t *testing.T) {
	if got := Leaks(Decide(goodRun()).String()); len(got) != 0 {
		t.Errorf("verdict output contains credential-shaped strings: %q", got)
	}
}

// The duplicate trap and the C2 discriminator, in one run.
//
// A stale grant-2 entry survived the clear into a run that obtained only
// grant 1, so the keyring witness passes wrongly. The session and device
// witnesses must still fail C2.
func TestStaleGrantTwoEntryDoesNotSatisfyC2(t *testing.T) {
	r := goodRun()
	r.AfterClear = snap(map[string]int{EntryLibrespot: 1})
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1})
	r.SignIn.Markers = []string{MarkerWebAPIGrant}
	r.SignIn.Events = []string{"session:state=connecting"}
	r.SignIn.ActiveDevice = ""

	bad := failedClauses(t, r)
	if _, ok := bad["P1"]; !ok {
		t.Error("P1 passed although the clear left an item behind")
	}
	if _, ok := bad["C2"]; !ok {
		t.Error("C2 was satisfied by a stale entry name — the entry-name witness was trusted alone")
	}
}

// Each of C2's three witnesses is load-bearing on its own; in the runs above
// more than one is already false, so dropping one would go unnoticed.

// The instrument missed connect:connected. The rig must fail: "nothing
// recorded it" is not "it happened" (aria.fm-tebo).
func TestC2NeedsTheSessionEventEvenWhenEverythingElseLooksRight(t *testing.T) {
	r := goodRun()
	r.SignIn.Events = []string{"session:state=connecting", "connect:playing", "player:playing"}
	if _, ok := failedClauses(t, r)["C2"]; !ok {
		t.Error("C2 passed without connect:connected — the session witness is not being consulted")
	}
}

// Grant 2 really did connect, but the user pressed play on their phone. The
// recording doesn't show what C-2 asks for, so this fails; the fix is to play
// on this device and re-record.
func TestC2NeedsThePlayingTrackToBeOnThisDevice(t *testing.T) {
	r := goodRun()
	r.SignIn.ActiveDevice = "Kaylin's Phone"
	bad := failedClauses(t, r)
	if _, ok := bad["C2"]; !ok {
		t.Error("C2 passed with the track playing on another device — the device witness is not being consulted")
	}
	for _, id := range []string{"D1", "D2", "D3"} {
		if _, ok := bad[id]; ok {
			t.Errorf("clause %s should still pass: the grant was obtained, only the recording is wrong", id)
		}
	}
}

// And the entry name itself: a session that connected but wrote nothing
// durable has not satisfied "writes each to its own keyring entry".
func TestC2NeedsTheKeyringEntry(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1})
	if _, ok := failedClauses(t, r)["C2"]; !ok {
		t.Error("C2 passed with no librespot keyring entry — the keyring witness is not being consulted")
	}
}

// libsecret adds xdg:schema whoever writes, so every item looks "foreign".
// The snapshot may record that; no clause may fail on it alone.
func TestSchemaAttributeAloneDoesNotFailOwnEntryClause(t *testing.T) {
	r := goodRun()
	// Exactly the live reading: one item per grant, both "foreign".
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1},
		EntryWebAPI, EntryLibrespot)
	if _, ok := failedClauses(t, r)["D2"]; ok {
		t.Errorf("D2 failed a clean one-item-per-grant keyring:\n%s", Decide(r))
	}
}

// A shadow with the same attributes as the real item must still be caught,
// by the count.
func TestShadowedEntryStillFailsWhenAttributesMatch(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 2, EntryLibrespot: 1})
	if _, ok := failedClauses(t, r)["D2"]; !ok {
		t.Errorf("D2 passed a shadowed Web API entry:\n%s", Decide(r))
	}
}

// An unrelated token under the same service (stats.fm keeps one there) is
// not this contract's business.
func TestUnrelatedEntryUnderTheServiceIsReportedNotFailed(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1, "statsfm": 1})
	if _, ok := failedClauses(t, r)["D2"]; ok {
		t.Errorf("D2 failed because of an unrelated entry:\n%s", Decide(r))
	}
	if !strings.Contains(Decide(r).String(), "statsfm") {
		t.Errorf("the unrelated entry should still be reported:\n%s", Decide(r))
	}
}
