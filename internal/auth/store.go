package auth

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "aria.fm"
	keyringUser    = "spotify"
)

// ErrNotSignedIn means no persisted token was found in the OS keyring.
var ErrNotSignedIn = errors.New("auth: not signed in")

// ErrRefreshTokenRevoked means the persisted refresh token is no longer
// valid — the token endpoint answered 400 invalid_grant (revoked, password
// change, scope revocation). Unlike a transient failure this can't be
// retried; the user must sign in again. Callers should treat it as a
// sign-out + re-auth prompt, not a reconnect.
var ErrRefreshTokenRevoked = errors.New("auth: refresh token revoked")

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

type store struct{}

func newStore() *store { return &store{} }

func (s *store) load() (*Token, error) {
	raw, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil, ErrNotSignedIn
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
	return keyring.Set(keyringService, keyringUser, string(raw))
}

func (s *store) clear() error {
	if err := keyring.Delete(keyringService, keyringUser); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}
