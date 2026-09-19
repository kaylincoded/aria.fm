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

// THE TEST THIS RIG EXISTS FOR.
//
// Contract C-2, verbatim: "A successful API call is NOT sufficient evidence —
// grant one alone satisfies it while grant two is missing, which is the exact
// failure mode this contract exists to catch."
//
// This is that run. Grant 1 was obtained and persisted. The Web API works —
// /v1/me answered, the library rendered, App.IsSignedIn() returns true
// because it consults the Web API grant and nothing else. The user approved
// the first consent screen and closed the browser on the second. Nothing in
// the UI says anything is wrong.
//
// If Decide passes this, the rig is worthless no matter how good the
// recording looks, so this test is the rig's own red proof.
func TestGrantOneAloneIsRejected(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1})
	r.AfterRestart = snap(map[string]int{EntryWebAPI: 1})
	r.SignIn.Markers = []string{MarkerWebAPIGrant}
	// No librespot session: spclient refuses the Aria-id bearer, so
	// connect:connected never arrives and nothing plays on this device.
	r.SignIn.Events = []string{"session:state=connecting"}
	r.SignIn.ActiveDevice = ""
	// The restart is where it shows loudest: app/app.go's migration path
	// opens a consent window because the librespot grant is missing.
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

// The subtler impostor: everything above, EXCEPT the user's phone is playing
// the track, so the recording shows and sounds like a successful end-to-end
// run. Grant 1 can start playback on another device through the Web API
// perfectly well, so audio in the recording is not by itself evidence of
// grant 2. Only the active-device identity closes this.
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

// THE KEYRING-DUPLICATE TRAP.
//
// go-keyring writes items with exactly the attributes {service, username}
// and reads them back with a SUBSET search that takes results[0]. Anything
// else that writes a Secret Service item under the same service and username
// — secret-tool adds an xdg:schema attribute, so its store does not replace
// go-keyring's item, it sits beside it — produces a second match that the app
// may read instead, and that go-keyring's Delete (also results[0]) removes
// only one of.
//
// So a clear that leaves a shadow behind makes the whole run lie: the app
// reports itself signed out, the sign-in appears to start from nothing, and
// the entry the app actually reads afterwards may be the stale one. The
// snapshot counts items rather than asking "is it present", which is the only
// way to see this.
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
	// Two items answering to "spotify": the app reads one of them at
	// random, and which one it is can change between runs.
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 2, EntryLibrespot: 1})
	if _, ok := failedClauses(t, r)["D2"]; !ok {
		t.Error("D2 passed with a duplicate item under the Web API entry name")
	}
}

// TestForeignAttributesFailOwnEntryClause USED TO BE HERE and asserted that an
// item carrying an attribute beyond {service, username} fails D2, on the
// theory that such an item was written by something other than the app.
//
// It is gone because the theory is false, and the first live run of this rig
// (2026-09-19) is what disproved it. libsecret adds xdg:schema on store
// whoever does the storing, so EVERY item under the service carries it,
// including the two the app created seconds after the keyring was emptied to
// zero. The attribute value does not separate them either — the app's items
// and secret-tool's both read org.freedesktop.Secret.Generic.
//
// This is a deletion, not a relaxation. The behaviour it asserted was wrong,
// and keeping it would mean C-2 can never pass on a real machine. What it was
// reaching for — a shadowed entry the app cannot see past — is covered by
// TestShadowedEntryStillFailsWhenAttributesMatch, on the count, which detects
// the shadow whoever wrote it.

// A restart that resumed AND opened a browser is still a failure: the
// contract says "resumes signed in with NO browser round-trip", and the
// resume is worth nothing if it cost a consent.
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

// No partial credit. The contract's own wording is that a partial sign-in is
// a failure rather than a degraded success, so a verdict that passed most
// clauses must still read as NOT satisfied.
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

// The verdict never handles a secret, so it can never print one. Stated as a
// test because "we were careful" is the thing the audit found to be worth
// nothing a month later.
func TestVerdictOutputCarriesNoCredentialShapes(t *testing.T) {
	if got := Leaks(Decide(goodRun()).String()); len(got) != 0 {
		t.Errorf("verdict output contains credential-shaped strings: %q", got)
	}
}

// The duplicate trap and the C2 discriminator, in one run.
//
// The clear removed one of two items answering to "spotify-librespot" — which
// is all go-keyring's Delete ever removes — so a STALE grant-2 entry survived
// into a run that then obtained only grant 1. The keyring witness is now a
// liar: the entry name is present and it is not this run's grant.
//
// This is why C2 does not rest on the entry name. connect:connected cannot
// arrive without a live librespot session, and the active device cannot be
// this install's without one, so the other two witnesses hold the line while
// the cheapest one is wrong.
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

// Each of C2's three witnesses is load-bearing on its own. Without these the
// witnesses could be quietly dropped one at a time and every other test here
// would stay green, because in the runs above more than one of them is
// already false.

// The instrument missed connect:connected — the observer attached late, or
// the frame was dropped. Everything else looks right. The rig must fail:
// "nothing recorded it" is not "it happened", which is the reading error
// that produced three unusable outage runs on aria.fm-tebo.
func TestC2NeedsTheSessionEventEvenWhenEverythingElseLooksRight(t *testing.T) {
	r := goodRun()
	r.SignIn.Events = []string{"session:state=connecting", "connect:playing", "player:playing"}
	if _, ok := failedClauses(t, r)["C2"]; !ok {
		t.Error("C2 passed without connect:connected — the session witness is not being consulted")
	}
}

// Grant 2 really did connect, and the user pressed play on their phone. D1,
// D2 and D3 are all satisfied; the recording still does not show what C-2
// asks it to show, because the audible track came from a device grant 1
// alone could have driven. Failing here is a false negative on the grant and
// the right answer on the artifact: the fix is to play on Aria and re-record.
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

// The regression from this rig's first live run (2026-09-19). A sound sign-in
// was failed at D2 because every item carried xdg:schema, which libsecret
// adds on store whoever writes it — so the items the app had just created
// from an empty keyring were read as another tool's. The run proved it
// itself: the clear took the keyring to 0, and the two items that came back
// could only have been go-keyring's.
//
// The snapshot may still RECORD such items; what must not happen is a clause
// failing on that alone.
func TestSchemaAttributeAloneDoesNotFailOwnEntryClause(t *testing.T) {
	r := goodRun()
	// Exactly the live reading: one item per grant, both "foreign".
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 1, EntryLibrespot: 1},
		EntryWebAPI, EntryLibrespot)
	if _, ok := failedClauses(t, r)["D2"]; ok {
		t.Errorf("D2 failed a clean one-item-per-grant keyring:\n%s", Decide(r))
	}
}

// The trap the clause actually exists for must still be caught, and caught
// when the shadow carries the same attributes as the real item — which,
// after the fix above, is the only way a shadow ever presents.
func TestShadowedEntryStillFailsWhenAttributesMatch(t *testing.T) {
	r := goodRun()
	r.AfterSignIn = snap(map[string]int{EntryWebAPI: 2, EntryLibrespot: 1})
	if _, ok := failedClauses(t, r)["D2"]; !ok {
		t.Errorf("D2 passed a shadowed Web API entry:\n%s", Decide(r))
	}
}

// An unrelated token under the same service is not this contract's business.
// stats.fm keeps one there; failing C-2 for it would be the instrument
// inventing a defect, which is the mistake this whole file is downstream of.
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
