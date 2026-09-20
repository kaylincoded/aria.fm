package auth

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// Reusable librespot session credentials, kept beside the two OAuth grants
// (aria.fm-xzbk.3).
//
// What this holds is NOT a token: it is the STORED_SPOTIFY_CREDENTIALS blob
// the Spotify Access Point returns at login, which signs the account in on
// its own — no OAuth flow, no refresh endpoint, no expiry anyone can observe.
// Replaying it is what lets a second launch skip the librespot browser
// consent that Aria otherwise asks for on every machine.
//
// That also makes it the most dangerous thing Aria stores. It goes in the OS
// keyring and nowhere else — never a file, never a log line, never the
// WebSocket. librespot's own on-disk credential cache is deliberately left
// disabled on the Rust side for the same reason.

// CredentialsKeyringUser is the keyring entry for the librespot credential
// blob. Separate from both grants' entries (see SessionKeyringUser): it has a
// different lifetime and is revoked by different things.
const CredentialsKeyringUser = "spotify-librespot-credentials"

// ErrNoCredentials means the keyring holds no stored credential — the
// ordinary state before the first successful librespot session, and after
// one is discarded. Callers fall back to the OAuth grant.
var ErrNoCredentials = errors.New("auth: no stored librespot credentials")

// ErrNotACredential means the blob is not a serialized librespot Credentials
// object with usable auth_data. Storing it would guarantee a failed login on
// the next launch, and the FFI would reject it anyway.
var ErrNotACredential = errors.New("auth: not a librespot credential")

// CredentialStore persists one credential blob in the OS keyring.
//
// The three keyring calls are fields rather than direct calls for one
// reason, learned the hard way: a test that reaches the real Secret Service
// EDITS THE MACHINE IT RUNS ON. Deleting the validation in Save once left a
// `{}` entry in the developer's own keyring, written by a test asserting that
// Save rejects `{}`. With the seam, the same assertion is made against a stub
// and the real keyring is never opened.
type CredentialStore struct {
	user string
	get  func(service, user string) (string, error)
	set  func(service, user, secret string) error
	del  func(service, user string) error
}

// NewCredentialStore returns the store for the default keyring entry, backed
// by the OS keyring.
func NewCredentialStore() *CredentialStore {
	return &CredentialStore{
		user: CredentialsKeyringUser,
		get:  keyring.Get,
		set:  keyring.Set,
		del:  keyring.Delete,
	}
}

// Load returns the stored blob verbatim — byte-identical to what the FFI
// emitted, because that is what lrs_start_with_credentials must be handed.
// Returns ErrNoCredentials when there is none, and ErrKeyringUnavailable on a
// session with no Secret Service (same distinction the token store draws:
// "nothing stored" is not "storage is broken").
func (c *CredentialStore) Load() (string, error) {
	raw, err := c.get(keyringService, c.user)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNoCredentials
		}
		if keyringUnavailable(err) {
			return "", fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
		}
		return "", err
	}
	// A blob that cannot be used is worse than none: it would be replayed on
	// every launch and rejected every time, and the fallback would never run
	// because something IS stored. Report it as absent and let the caller
	// clear it.
	if err := ValidateCredentialBlob(raw); err != nil {
		return "", err
	}
	return raw, nil
}

// Save replaces the stored blob. Validates first: the only thing worth
// keeping is something the FFI will accept.
//
// Reports whether it actually wrote. The caller logs the difference, because
// "stored your credentials" on a launch that stored nothing is a log line
// that lies about what the process did.
//
// Idempotent. The FFI emits CREDENTIALS_STORED after EVERY successful login,
// so without this the same bytes would be written to the keyring on every
// launch (aria.fm-togj). A read is the cheaper of the two operations and the
// one least likely to prompt, duplicate an item, or wake a locked keyring —
// this project has already been bitten by a keyring backend that duplicated
// on write rather than replacing.
func (c *CredentialStore) Save(blob string) (changed bool, err error) {
	if err := ValidateCredentialBlob(blob); err != nil {
		return false, err
	}
	// Only an exact match is skipped. Anything else — a different account, a
	// credential Spotify rotated, an unreadable entry — is overwritten,
	// because the blob in hand is the one that just logged in.
	if existing, err := c.get(keyringService, c.user); err == nil && existing == blob {
		return false, nil
	}
	if err := c.set(keyringService, c.user, blob); err != nil {
		if keyringUnavailable(err) {
			return false, fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
		}
		return false, err
	}
	return true, nil
}

// Clear removes the stored blob. Absent is success — the caller wanted it
// gone, and it is.
func (c *CredentialStore) Clear() error {
	if err := c.del(keyringService, c.user); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}

// ValidateCredentialBlob reports whether a blob is a serialized librespot
// Credentials object Aria can replay: parseable, with a username and a
// non-empty auth_data. It deliberately does NOT reject unknown keys —
// discovery adds "source":"zeroconf" and the Rust side ignores extras, so
// rejecting them here would refuse the phone handoff for being well
// documented.
//
// Exported because the app layer validates before it decides to store, and
// duplicating the shape check is how the two drift.
func ValidateCredentialBlob(blob string) error {
	var creds struct {
		Username string `json:"username"`
		AuthType int    `json:"auth_type"`
		AuthData string `json:"auth_data"`
	}
	if err := json.Unmarshal([]byte(blob), &creds); err != nil {
		return fmt.Errorf("%w: %v", ErrNotACredential, err)
	}
	if creds.AuthData == "" {
		return fmt.Errorf("%w: no auth_data", ErrNotACredential)
	}
	if creds.Username == "" {
		return fmt.Errorf("%w: no username", ErrNotACredential)
	}
	return nil
}
