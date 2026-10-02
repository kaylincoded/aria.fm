package app

import (
	"errors"
	"log"

	"aria.fm/provider/spotify/auth"
)

// Reusable librespot credentials: keeping the blob the FFI hands us after a
// successful login, and replaying it on the next launch instead of asking
// for the librespot browser consent again (aria.fm-xzbk.3).
//
// Aria needs TWO Spotify grants (see auth.SessionClientID). The second one
// exists only to start the librespot session, and asking for it means a
// second consent screen on every machine — the part of sign-in that reads as
// a mistake even when it works. A stored credential replaces it from the
// second launch onwards.
//
// Everything here treats the blob as a password, because it is one: it logs
// the account in with no token and no expiry. It is never logged, never
// emitted, never written anywhere but the OS keyring.

// credentialStore is the keyring surface this file needs, declared
// consumer-side like player and authenticator so tests can substitute one.
type credentialStore interface {
	Load() (string, error)
	// Save reports whether it wrote, so the log can say which happened.
	Save(blob string) (changed bool, err error)
	Clear() error
}

// storedSessionCredentials returns a replayable credential, or "" when there
// is none to replay. Never returns an error: every failure here has the same
// answer — fall back to the OAuth grant, which is the path that worked
// before any of this existed.
func (a *App) storedSessionCredentials() string {
	if a.sessionCreds == nil {
		return ""
	}
	blob, err := a.sessionCreds.Load()
	switch {
	case err == nil:
		return blob
	case errors.Is(err, auth.ErrNoCredentials):
		return "" // ordinary: first run on this machine, or discarded
	case errors.Is(err, auth.ErrNotACredential):
		// Something is stored that cannot work. Left in place it would be
		// retried on every launch and rejected every time, while its mere
		// presence suppressed the fallback.
		log.Printf("aria: stored librespot credential is unusable — discarding: %v", err)
		a.discardSessionCredentials("unusable")
		return ""
	case errors.Is(err, auth.ErrKeyringUnavailable):
		// No Secret Service in this session. The token store treats this as
		// "not signed in" rather than fatal, and the same reasoning applies:
		// a machine without a keyring can still play music, it just consents
		// every launch.
		log.Printf("aria: no usable keyring for librespot credentials — using the OAuth grant")
		return ""
	default:
		log.Printf("aria: load librespot credentials: %v", err)
		return ""
	}
}

// rememberSessionCredentials persists the blob from an EventCredentialsStored
// (or a non-empty EventCredentialsReceived, which is the zeroconf handoff's
// shape). Called from the FFI event handler, so it must be cheap — the
// keyring write is the caller's goroutine, not the Rust thread.
//
// The payload is the RAW event payload, deliberately: what gets stored has to
// be byte-identical to what lrs_start_with_credentials expects. The redacted
// form exists for the log, and the two must not be confused (aria.fm-d15g).
func (a *App) rememberSessionCredentials(payload string) {
	if a.sessionCreds == nil {
		return
	}
	if err := auth.ValidateCredentialBlob(payload); err != nil {
		// Not worth storing, and not worth a scary line either: a `{}`
		// payload is the token path's ordinary acknowledgement.
		log.Printf("aria: librespot credential event carried nothing replayable (%v)", err)
		return
	}
	changed, err := a.sessionCreds.Save(payload)
	if err != nil {
		// Non-fatal by design: without persistence the next launch asks for
		// the consent, which is exactly what every launch did before.
		log.Printf("aria: could not store librespot credentials: %v — next launch will ask for consent again", err)
		return
	}
	if !changed {
		// The ordinary case from the second launch on: the AP handed back
		// what the keyring already holds (aria.fm-togj).
		log.Println("aria: reusable librespot credentials unchanged — keyring left alone")
		return
	}
	log.Println("aria: stored reusable librespot credentials — later launches skip the second consent")
}

// discardSessionCredentials drops the stored blob. reason is logged so the
// sequence is legible afterwards: "used, rejected, discarded, consented" is a
// story the log should be able to tell.
func (a *App) discardSessionCredentials(reason string) {
	if a.sessionCreds == nil {
		return
	}
	if err := a.sessionCreds.Clear(); err != nil {
		log.Printf("aria: could not clear librespot credentials (%s): %v", reason, err)
		return
	}
	log.Printf("aria: discarded stored librespot credentials (%s)", reason)
}

// noteCredentialStartUnproven marks that the live session was started from a
// stored credential that the Access Point has not accepted yet.
//
// The distinction matters because a credential's rejection is ASYNCHRONOUS:
// lrs_start_with_credentials returns OK for a revoked blob and the refusal
// arrives later as EventError. Between those two moments the stored
// credential is a suspect; after EventSessionConnected it is proven, and a
// later EventError is a network problem that must NOT cost the user their
// stored credential.
func (a *App) noteCredentialStartUnproven(unproven bool) {
	a.mu.Lock()
	a.credentialStartUnproven = unproven
	a.mu.Unlock()
}

// credentialStartFailed reports whether an error arriving now should be
// blamed on the stored credential, and clears the flag either way: one
// rejection is all it takes, and a second error is not a second verdict.
func (a *App) credentialStartFailed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	was := a.credentialStartUnproven
	a.credentialStartUnproven = false
	return was
}

// discardCredentialsIfUnproven drops the stored credential when the failure
// arriving now is the first verdict on a credential-started session. A no-op
// otherwise — which covers every ordinary disconnect of a session that was
// working, and every session started from a token.
func (a *App) discardCredentialsIfUnproven(reason string) {
	if a.credentialStartFailed() {
		a.discardSessionCredentials(reason)
	}
}
