package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "aria.fm"
	keyringUser    = "spotify"
)

// ErrNotSignedIn means no persisted token was found in the OS keyring.
var ErrNotSignedIn = errors.New("auth: not signed in")

// ErrKeyringUnavailable means there is no usable OS keyring in this session —
// distinct from the keyring working and holding no token (ErrNotSignedIn), and
// from it failing for a real reason.
//
// On Linux this is the freedesktop Secret Service being absent: a minimal WM
// session, a container, or a Flatpak without
// --talk-name=org.freedesktop.secrets. Startup treats it as "not signed in"
// rather than fatal, because the alternative is the app refusing to open at
// all; see the comment on keyringUnavailable and the handling in New.
//
// Sign-in will still fail at save() on such a session, which is the right
// place for it to fail: the user is doing something that genuinely requires
// persistence, and gets an error naming the keyring.
var ErrKeyringUnavailable = errors.New("auth: no usable OS keyring in this session")

// ErrRefreshTokenRevoked means the persisted refresh token is no longer
// valid — the token endpoint answered 400 invalid_grant (revoked, password
// change, scope revocation). Unlike a transient failure this can't be
// retried; the user must sign in again. Callers should treat it as a
// sign-out + re-auth prompt, not a reconnect.
var ErrRefreshTokenRevoked = errors.New("auth: refresh token revoked")

// ErrCodeExchangeRejected means the token endpoint refused an authorization
// code from the phone flow (aria.fm-xzbk.2). Spotify answers a bad or
// already-redeemed code with the same 400 invalid_grant it uses for a dead
// refresh token, so postToken classifies it as ErrRefreshTokenRevoked; the
// phone /callback re-wraps it as this error, without the revoked sentinel in
// its chain, because app treats revocation as "sign out and start over" and a
// mistyped code must not tear down a grant that is perfectly healthy.
var ErrCodeExchangeRejected = errors.New("auth: phone link: code exchange rejected")

// ErrNoLANAddress means this host has no private IPv4 a phone on the same
// Wi-Fi could reach, so the phone-link listener was not started
// (aria.fm-xzbk.2). A normal offline condition, not a fault: app renders it
// as the phone door being unavailable.
var ErrNoLANAddress = errors.New("auth: phone link: no private IPv4 address")

// Token is the persisted shape. Access token is included so we can avoid a
// refresh round-trip on every cold start, but it's short-lived (1h) so
// callers must check ExpiresAt before use.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	Scope        string    `json:"scope"`
}

func (t *Token) expired() bool {
	return time.Now().After(t.ExpiresAt.Add(-30 * time.Second))
}

// tokenStore abstracts token persistence so tests can substitute an
// in-memory store for the OS keyring.
type tokenStore interface {
	load() (*Token, error)
	save(*Token) error
	clear() error
}

// store persists one token under keyringService/user. The user key is
// parameterized because Aria holds two independent grants — see
// SessionKeyringUser — and they must not overwrite each other.
type store struct{ user string }

func newStore(user string) *store {
	if user == "" {
		user = keyringUser
	}
	return &store{user: user}
}

func (s *store) load() (*Token, error) {
	raw, err := keyring.Get(keyringService, s.user)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil, ErrNotSignedIn
		}
		if keyringUnavailable(err) {
			return nil, fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
		}
		return nil, err
	}
	var t Token
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *store) save(t *Token) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	// Wrapped for legibility, not to soften it: unlike load(), a save that
	// cannot reach the keyring is a genuine failure and must stay an error —
	// silently "succeeding" would strand the user re-authenticating on every
	// launch with no explanation.
	if err := keyring.Set(keyringService, s.user, string(raw)); err != nil {
		if keyringUnavailable(err) {
			return fmt.Errorf("%w: %w", ErrKeyringUnavailable, err)
		}
		return err
	}
	return nil
}

func (s *store) clear() error {
	if err := keyring.Delete(keyringService, s.user); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}
