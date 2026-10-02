package app

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/provider/spotify/auth"
)

// The second consent screen is the part of sign-in that reads as a mistake:
// the user has already approved Spotify once, and is asked again. A
// credential kept from the last session removes it (aria.fm-xzbk.3).
//
// These drive the real startSessionAsync — the same function the app runs —
// through the player, authenticator and credential seams.

// fakeCreds is a credentialStore in memory. It records what it was asked to
// do, because "did the app discard the user's credential?" is the question
// most of these tests are actually asking.
type fakeCreds struct {
	mu        sync.Mutex
	blob      string
	loadErr   error
	saveErr   error
	saved     []string
	clears    int
	saveCalls int
}

func (f *fakeCreds) Load() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loadErr != nil {
		return "", f.loadErr
	}
	if f.blob == "" {
		return "", auth.ErrNoCredentials
	}
	return f.blob, nil
}

func (f *fakeCreds) Save(blob string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saveCalls++
	if f.saveErr != nil {
		return false, f.saveErr
	}
	changed := f.blob != blob
	f.saved = append(f.saved, blob)
	f.blob = blob
	return changed, nil
}

func (f *fakeCreds) Clear() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clears++
	f.blob = ""
	return nil
}

func (f *fakeCreds) stored() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.blob
}

func (f *fakeCreds) cleared() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clears
}

func (f *fakeCreds) savedBlobs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.saved...)
}

// A real credential's shape, including the extra key discovery adds.
const testCredentialBlob = `{"username":"31elyzdyzxjizkcn6fd3otukthne","auth_type":1,"auth_data":"QWdEZHEwVFZhaGlkZTdLcGtR"}`

func credApp(t *testing.T) (*App, *fakePlayer, *fakeAuth, *fakeCreds) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	lrs := &fakePlayer{}
	sessionAuth := &fakeAuth{signedIn: true, token: "librespot-token"}
	creds := &fakeCreds{}
	a := &App{
		ctx:         ctx,
		cancel:      cancel,
		auth:        &fakeAuth{signedIn: true},
		sessionAuth: sessionAuth,
		librespot:   lrs,
		emit:        &recordingEmitter{},
		clk:         &steppingClock{},
		// The account gate is a different question, answered by its own
		// tests; pre-verifying keeps /v1/me out of these.
		accountVerified: true,
	}
	a.sessionCreds = creds
	return a, lrs, sessionAuth, creds
}

// The point of the whole issue: a stored credential starts the session and
// the user is asked for nothing.
func TestStoredCredentialStartsSessionWithoutConsent(t *testing.T) {
	a, lrs, sessionAuth, creds := credApp(t)
	creds.blob = testCredentialBlob
	sessionAuth.signedIn = false // no librespot grant on this machine at all

	a.startSessionAsync()

	if lrs.credStartCalls != 1 {
		t.Fatalf("StartWithCredentials called %d time(s), want 1", lrs.credStartCalls)
	}
	if lrs.startCalls != 0 {
		t.Errorf("StartWithToken called %d time(s) — the token path ran anyway", lrs.startCalls)
	}
	if sessionAuth.signInCalls != 0 {
		t.Errorf("opened %d consent screen(s) with a usable credential in hand", sessionAuth.signInCalls)
	}
	// Byte-for-byte: the FFI parses this as a librespot Credentials object,
	// so any re-encoding on the way through is a failed login.
	if lrs.lastCredentials != testCredentialBlob {
		t.Errorf("credential passed through as %q, want it unchanged", lrs.lastCredentials)
	}
}

// Without one, nothing changes: the grant path is still the way in.
func TestNoStoredCredentialUsesTheTokenGrant(t *testing.T) {
	a, lrs, _, creds := credApp(t)
	creds.blob = ""

	a.startSessionAsync()

	if lrs.startCalls != 1 {
		t.Fatalf("StartWithToken called %d time(s), want 1", lrs.startCalls)
	}
	if lrs.credStartCalls != 0 {
		t.Errorf("StartWithCredentials called %d time(s) with nothing stored", lrs.credStartCalls)
	}
}

// A credential the FFI cannot parse would be replayed and refused on every
// launch, and its mere presence would suppress the fallback. It goes.
func TestMalformedCredentialIsDiscardedAndTheTokenPathRuns(t *testing.T) {
	a, lrs, _, creds := credApp(t)
	creds.blob = testCredentialBlob
	lrs.startCredErr = librespot.ErrInvalidArgument

	a.startSessionAsync()

	if creds.cleared() != 1 {
		t.Errorf("cleared %d time(s), want 1 — a credential that cannot parse must not be kept", creds.cleared())
	}
	if lrs.startCalls != 1 {
		t.Errorf("StartWithToken called %d time(s), want 1 — the user must still get a device", lrs.startCalls)
	}
}

// An FFI too old to replay credentials says nothing about the credential.
// Discarding it here would cost the user their stored login for a reason
// that will be gone at the next pin bump.
func TestOldFFIFallsBackButKeepsTheCredential(t *testing.T) {
	a, lrs, _, creds := credApp(t)
	creds.blob = testCredentialBlob
	lrs.startCredErr = librespot.ErrCredentialsUnsupported

	a.startSessionAsync()

	if creds.cleared() != 0 {
		t.Errorf("discarded the credential because the cdylib is old (%d clear(s))", creds.cleared())
	}
	if creds.stored() != testCredentialBlob {
		t.Errorf("stored credential is now %q, want it untouched", creds.stored())
	}
	if lrs.startCalls != 1 {
		t.Errorf("StartWithToken called %d time(s), want 1", lrs.startCalls)
	}
}

// The rejection that matters is asynchronous: a revoked credential returns
// OK from the start call and is refused later, on the event channel. If that
// verdict did not reach the keyring, the app would replay the dead blob on
// every launch and never fall back.
func TestCredentialRefusedBySpotifyIsDiscarded(t *testing.T) {
	a, _, _, creds := credApp(t)
	creds.blob = testCredentialBlob
	a.api = newFakeAPI()

	a.startSessionAsync() // starts from the credential, unproven
	a.handleLibrespotEvent(librespot.EventError, `{"err":"bad credentials"}`)

	if creds.cleared() != 1 {
		t.Fatalf("cleared %d time(s), want 1 — a refused credential must not survive", creds.cleared())
	}
}

// ...but once the Access Point has accepted it, the credential is proven,
// and the next error is the network's fault. Discarding it there would
// re-introduce the consent screen on the first flaky connection.
func TestProvenCredentialSurvivesALaterError(t *testing.T) {
	a, _, _, creds := credApp(t)
	creds.blob = testCredentialBlob
	a.api = newFakeAPI()

	a.startSessionAsync()
	a.handleLibrespotEvent(librespot.EventSessionConnected, "{}")
	a.handleLibrespotEvent(librespot.EventError, `{"err":"connection reset"}`)

	if creds.cleared() != 0 {
		t.Errorf("cleared %d time(s) after a connection error — a proven credential was thrown away", creds.cleared())
	}
}

// A session started from a token must never be blamed for anything: the flag
// only ever describes a credential start.
func TestTokenStartedSessionNeverTouchesTheCredential(t *testing.T) {
	a, _, _, creds := credApp(t)
	creds.blob = ""
	a.api = newFakeAPI()

	a.startSessionAsync()
	a.handleLibrespotEvent(librespot.EventError, `{"err":"boom"}`)

	if creds.cleared() != 0 {
		t.Errorf("cleared %d time(s) on a token-started session", creds.cleared())
	}
}

// The credential the FFI hands back is what makes the NEXT launch quiet, so
// it has to be stored verbatim — the redacted form is for the log only
// (aria.fm-d15g).
func TestCredentialsStoredEventPersistsTheRawBlob(t *testing.T) {
	a, _, _, creds := credApp(t)

	a.handleLibrespotEvent(librespot.EventCredentialsStored, testCredentialBlob)

	waitFor(t, func() bool { return len(creds.savedBlobs()) == 1 })
	if got := creds.savedBlobs()[0]; got != testCredentialBlob {
		t.Errorf("stored %q, want the raw payload %q", got, testCredentialBlob)
	}
}

// The token path's CREDENTIALS_RECEIVED is an empty acknowledgement. Storing
// it would put a credential in the keyring that logs nobody in.
func TestEmptyCredentialPayloadIsNotStored(t *testing.T) {
	a, _, _, creds := credApp(t)

	a.rememberSessionCredentials("{}")

	if len(creds.savedBlobs()) != 0 {
		t.Errorf("stored %v, want nothing", creds.savedBlobs())
	}
}

// Signing out has to take the credential with it. It is not a token and
// nothing expires it: left behind, it is a working key to the account of
// someone who asked to be signed out.
func TestSignOutClearsTheStoredCredential(t *testing.T) {
	a, _, _, creds := credApp(t)
	creds.blob = testCredentialBlob

	if err := a.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}

	if creds.stored() != "" {
		t.Errorf("credential survived sign-out: %q", creds.stored())
	}
	if creds.cleared() == 0 {
		t.Error("SignOut never cleared the credential store")
	}
}

// A keyring that cannot be read is not a reason to fail: that machine signs
// in the way every machine did before this existed.
func TestUnreadableKeyringFallsBackToTheGrant(t *testing.T) {
	a, lrs, _, creds := credApp(t)
	creds.loadErr = auth.ErrKeyringUnavailable

	a.startSessionAsync()

	if lrs.startCalls != 1 {
		t.Errorf("StartWithToken called %d time(s), want 1", lrs.startCalls)
	}
	if lrs.credStartCalls != 0 {
		t.Errorf("tried to replay a credential the keyring could not produce")
	}
}

// Something stored that is not a credential is cleared on sight, for the
// same reason a malformed one is: it can only ever fail, and while it sits
// there the fallback never runs.
func TestUnusableStoredValueIsCleared(t *testing.T) {
	a, lrs, _, creds := credApp(t)
	// Wrapped, the way the real store returns it: errors.Is must still see it.
	creds.loadErr = fmt.Errorf("%w: no auth_data", auth.ErrNotACredential)

	a.startSessionAsync()

	if creds.cleared() != 1 {
		t.Errorf("cleared %d time(s), want 1", creds.cleared())
	}
	if lrs.startCalls != 1 {
		t.Errorf("StartWithToken called %d time(s), want 1", lrs.startCalls)
	}
}

// waitFor polls a condition, for the assertions that follow a goroutine —
// the keyring write is deliberately off the FFI callback thread.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}
