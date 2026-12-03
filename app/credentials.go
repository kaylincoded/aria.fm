package app

import (
	"errors"

	"aria.fm/provider/spotify/auth"
)

// Reusable librespot credentials: the blob the FFI hands back after a login,
// replayed on later launches so the second consent screen (see
// auth.SessionClientID) is skipped (aria.fm-xzbk.3).
//
// The blob is a password: it logs the account in with no token and no expiry.
// Never log it, emit it, or write it anywhere but the OS keyring.

// credentialStore is the keyring surface this file needs, declared
// consumer-side like player and authenticator so tests can substitute one.
type credentialStore interface {
	Load() (string, error)
	// Save reports whether it wrote, so the log can say which happened.
	Save(blob string) (changed bool, err error)
	Clear() error
}

// storedSessionCredentials returns a replayable credential, or "" when there
// is none. Every failure means the same thing: fall back to the OAuth grant.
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
		// Left in place it would be rejected on every launch while its
		// presence suppressed the fallback.
		sessionLog.Warn("stored librespot credential is unusable — discarding", "err", err)
		a.discardSessionCredentials("unusable")
		return ""
	case errors.Is(err, auth.ErrKeyringUnavailable):
		// No Secret Service. Not fatal: the machine still plays music, it
		// just consents every launch.
		sessionLog.Info("no usable keyring for librespot credentials — using the OAuth grant")
		return ""
	default:
		sessionLog.Warn("load librespot credentials", "err", err)
		return ""
	}
}

// rememberSessionCredentials persists the blob from an EventCredentialsStored
// (or a non-empty EventCredentialsReceived, which is the zeroconf handoff's
// shape). Called from the FFI event handler; the keyring write runs on the
// caller's goroutine, not the Rust thread.
//
// payload must be the RAW event payload, byte-identical to what
// lrs_start_with_credentials expects, never the redacted log form
// (aria.fm-d15g).
func (a *App) rememberSessionCredentials(payload string) {
	if a.sessionCreds == nil {
		return
	}
	if err := auth.ValidateCredentialBlob(payload); err != nil {
		// A `{}` payload is the token path's ordinary acknowledgement.
		sessionLog.Warn("librespot credential event carried nothing replayable", "err", err)
		return
	}
	changed, err := a.sessionCreds.Save(payload)
	if err != nil {
		// Non-fatal: the next launch just asks for consent again.
		sessionLog.Warn("could not store librespot credentials — next launch will ask for consent again", "err", err)
		return
	}
	if !changed {
		// The ordinary case after the first launch: the AP handed back what
		// the keyring already holds (aria.fm-togj).
		sessionLog.Info("reusable librespot credentials unchanged — keyring left alone")
		return
	}
	sessionLog.Info("stored reusable librespot credentials — later launches skip the second consent")
}

// discardSessionCredentials drops the stored blob. reason is logged so the
// used/rejected/discarded sequence is legible afterwards.
func (a *App) discardSessionCredentials(reason string) {
	if a.sessionCreds == nil {
		return
	}
	if err := a.sessionCreds.Clear(); err != nil {
		sessionLog.Warn("could not clear librespot credentials", "reason", reason, "err", err)
		return
	}
	sessionLog.Info("discarded stored librespot credentials", "reason", reason)
}

// noteCredentialStartUnproven marks that the live session was started from a
// stored credential that the Access Point has not accepted yet.
//
// Rejection is asynchronous: lrs_start_with_credentials returns OK for a
// revoked blob and the refusal arrives later as EventError. After
// EventSessionConnected the credential is proven, and a later EventError is a
// network problem that must NOT discard it.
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
// arriving now is the first verdict on a credential-started session, and is a
// no-op otherwise.
func (a *App) discardCredentialsIfUnproven(reason string) {
	if a.credentialStartFailed() {
		a.discardSessionCredentials(reason)
	}
}
