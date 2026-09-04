// Package statsfm is aria.fm's client for the stats.fm API (bead
// aria.fm-dakj): the token store, the /me health check, and the constants
// the connect flow needs.
//
// aria.fm can't do a loopback OAuth capture for stats.fm the way it does for
// Spotify — stats.fm's login redirects to Spotify with a redirect_uri fixed
// to stats.fm's own server (api.stats.fm/api/v1/auth/callback/spotify), and
// stats.fm mints the token server-side and hands it to its web client in
// localStorage under the key "token". So the connect flow opens stats.fm's
// login in a window and reads that token out; this package validates and
// persists it. AuthURL and TokenLocalStorageKey are exported for the Electron
// side that drives the window.
package statsfm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	// APIBase is the stats.fm API root (versioned paths hang off it).
	APIBase = "https://api.stats.fm/api/v1"

	// AuthURL is stats.fm's web login. We start the connect window here (not
	// at the raw api auth-redirect) so the OAuth callback returns to the
	// stats.fm web app, which is where the token lands in localStorage — the
	// value the connect window reads back out. Starting elsewhere can bounce
	// the final redirect to a place that never populates web localStorage.
	AuthURL = "https://stats.fm/login"

	// TokenLocalStorageKey is where stats.fm's web client stores the token
	// after login. The connect window reads it from here.
	TokenLocalStorageKey = "token"

	keyringService = "aria.fm"
	keyringUser    = "statsfm"

	// browserUA presents the client as a desktop browser, matching the web
	// app whose requests stats.fm's API accepts.
	browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36"
)

// ErrUnauthorized means the token is missing or rejected (health check 401).
var ErrUnauthorized = errors.New("statsfm: unauthorized")

// ErrNoToken means no stats.fm token is stored.
var ErrNoToken = errors.New("statsfm: no token stored")

// User is the slice of stats.fm's /me we surface: enough to show who is
// connected and whether import (Plus) is available.
type User struct {
	ID          string `json:"id"`
	CustomID    string `json:"customId"`
	DisplayName string `json:"displayName"`
	IsPlus      bool   `json:"isPlus"`
}

// Client talks to the stats.fm API.
type Client struct {
	http *http.Client
	base string
}

// New returns a Client with a sane timeout.
func New() *Client {
	return &Client{http: &http.Client{Timeout: 15 * time.Second}, base: APIBase}
}

// Me fetches the authenticated stats.fm user — the health check. A 401 maps
// to ErrUnauthorized so callers can distinguish "token bad, re-auth" from a
// transient network error.
func (c *Client) Me(ctx context.Context, token string) (*User, error) {
	if token == "" {
		return nil, ErrNoToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/me", nil)
	if err != nil {
		return nil, err
	}
	applyAuthHeaders(req, token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		log.Printf("statsfm: /me %d body=%s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("statsfm: /me returned %d", resp.StatusCode)
	}
	var out struct {
		Item User `json:"item"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("statsfm: decode /me: %w", err)
	}
	return &out.Item, nil
}

// bearer normalizes a token into an "Authorization: Bearer …" value,
// tolerating a token the user pasted with the prefix already on it.
func bearer(token string) string {
	t := strings.TrimSpace(token)
	t = strings.TrimPrefix(t, "Bearer ")
	t = strings.TrimPrefix(t, "bearer ")
	return "Bearer " + strings.TrimSpace(t)
}

// applyAuthHeaders presents the request the way stats.fm's web client does:
// a Bearer token plus browser-shaped headers. Its API guard 403s
// "Forbidden resource" on a bare Go request even with a valid token.
func applyAuthHeaders(req *http.Request, token string) {
	req.Header.Set("Authorization", bearer(token))
	req.Header.Set("Origin", "https://stats.fm")
	req.Header.Set("Referer", "https://stats.fm/")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", browserUA)
}

// TokenStore persists the stats.fm token in the OS keyring, separate from the
// two Spotify grants (its own keyring user).
type TokenStore struct{}

func (TokenStore) Load() (string, error) {
	tok, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNoToken
		}
		return "", err
	}
	if tok == "" {
		return "", ErrNoToken
	}
	return tok, nil
}

func (TokenStore) Save(token string) error {
	if token == "" {
		return errors.New("statsfm: refusing to store empty token")
	}
	return keyring.Set(keyringService, keyringUser, token)
}

func (TokenStore) Clear() error {
	err := keyring.Delete(keyringService, keyringUser)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
