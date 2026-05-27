// Package auth implements the Spotify OAuth 2.0 PKCE flow for Aria.
//
// Flow: SignIn generates a PKCE verifier/challenge, opens the system
// browser to Spotify's consent page, runs a loopback HTTP server on the
// registered redirect URI to catch the auth code, and exchanges that
// code for an access+refresh token pair. The refresh token (and its
// rotated successors) persists in the OS keyring so the user only signs
// in once per machine.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pkg/browser"
)

const (
	authorizeEndpoint = "https://accounts.spotify.com/authorize"
	tokenEndpoint     = "https://accounts.spotify.com/api/token" //nolint:gosec // URL not a secret
)

// Config configures a Manager. RedirectURI must match exactly one of the
// Redirect URIs registered in the Spotify developer dashboard for ClientID.
type Config struct {
	ClientID    string
	RedirectURI string
	Scopes      []string
}

// Manager is the auth surface used by app.App. Methods are goroutine-safe.
type Manager struct {
	cfg   Config
	store *store
	http  *http.Client

	mu    sync.RWMutex
	token *Token
}

func New(cfg Config) (*Manager, error) {
	if cfg.ClientID == "" {
		return nil, errors.New("auth: ClientID required")
	}
	if cfg.RedirectURI == "" {
		return nil, errors.New("auth: RedirectURI required")
	}
	m := &Manager{
		cfg:   cfg,
		store: newStore(),
		http:  &http.Client{Timeout: 15 * time.Second},
	}
	if t, err := m.store.load(); err == nil {
		m.token = t
	} else if !errors.Is(err, ErrNotSignedIn) {
		return nil, fmt.Errorf("auth: load persisted token: %w", err)
	}
	return m, nil
}

// IsSignedIn reports whether a refresh token is held. It does not validate
// the token against Spotify.
func (m *Manager) IsSignedIn() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.token != nil && m.token.RefreshToken != ""
}

// SignIn drives the full interactive flow. Blocks until the user completes
// or denies consent. Safe to call when already signed in (replaces token).
func (m *Manager) SignIn(ctx context.Context) error {
	verifier, err := generateVerifier()
	if err != nil {
		return err
	}
	state, err := generateState()
	if err != nil {
		return err
	}

	// Bind the loopback listener BEFORE opening the browser — otherwise
	// Spotify's redirect can beat the server to the port and the user
	// gets ERR_CONNECTION_REFUSED on the callback.
	ln, u, err := listenCallback(m.cfg.RedirectURI)
	if err != nil {
		log.Printf("auth: sign-in: bind callback: %v", err)
		return err
	}
	log.Printf("auth: sign-in: callback server listening on %s%s", u.Host, u.Path)

	// Open the browser in the background. browser.OpenURL shells out to
	// xdg-open, which on some Linux desktops (Wayland + a browser that
	// doesn't detach cleanly) blocks until the browser process exits.
	// If we waited on it the callback server below would never start
	// serving, so the redirect would hit a bound-but-unserved socket
	// and hang. Fire-and-forget instead; the authorize URL is logged so
	// the user can paste it manually if the launch fails outright.
	authURL := m.buildAuthorizeURL(verifier, state)
	log.Printf("auth: sign-in: awaiting callback — if no browser opens, visit:\n%s", authURL)
	go func() {
		if err := browser.OpenURL(authURL); err != nil {
			log.Printf("auth: sign-in: open browser failed (open the URL above manually): %v", err)
		}
	}()

	code, err := serveCallback(ctx, ln, u.Path, state)
	if err != nil {
		log.Printf("auth: sign-in: callback failed: %v", err)
		return err
	}
	log.Printf("auth: sign-in: got authorization code, exchanging for token")

	tok, err := m.exchangeCode(ctx, code, verifier)
	if err != nil {
		log.Printf("auth: sign-in: token exchange failed: %v", err)
		return err
	}
	log.Printf("auth: sign-in: token exchange ok")

	if err := m.store.save(tok); err != nil {
		return fmt.Errorf("auth: persist token: %w", err)
	}

	m.mu.Lock()
	m.token = tok
	m.mu.Unlock()
	return nil
}

// SignOut clears the persisted token. Returns nil if no token was stored.
func (m *Manager) SignOut() error {
	m.mu.Lock()
	m.token = nil
	m.mu.Unlock()
	return m.store.clear()
}

// GetAccessToken returns a non-expired access token, refreshing if needed.
func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
	m.mu.RLock()
	t := m.token
	m.mu.RUnlock()

	if t == nil {
		return "", ErrNotSignedIn
	}
	if !t.expired() {
		return t.AccessToken, nil
	}

	refreshed, err := m.refresh(ctx, t.RefreshToken)
	if err != nil {
		return "", err
	}

	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = t.RefreshToken
	}
	if err := m.store.save(refreshed); err != nil {
		return "", fmt.Errorf("auth: persist refreshed token: %w", err)
	}

	m.mu.Lock()
	m.token = refreshed
	m.mu.Unlock()
	return refreshed.AccessToken, nil
}

func (m *Manager) buildAuthorizeURL(verifier, state string) string {
	q := url.Values{}
	q.Set("client_id", m.cfg.ClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", m.cfg.RedirectURI)
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", challengeFor(verifier))
	q.Set("state", state)
	q.Set("scope", strings.Join(m.cfg.Scopes, " "))
	return authorizeEndpoint + "?" + q.Encode()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

func (m *Manager) exchangeCode(ctx context.Context, code, verifier string) (*Token, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", m.cfg.RedirectURI)
	form.Set("client_id", m.cfg.ClientID)
	form.Set("code_verifier", verifier)
	return m.postToken(ctx, form)
}

func (m *Manager) refresh(ctx context.Context, refreshToken string) (*Token, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", m.cfg.ClientID)
	return m.postToken(ctx, form)
}

// tokenMaxAttempts is the total number of token-endpoint attempts. Spotify's
// token endpoint intermittently returns 5xx ("server_error: Failed to remove
// token") or 429; a retry or two clears it without surfacing a startup error.
const tokenMaxAttempts = 3

// tokenRetryDelay is the wait between transient token-endpoint retries.
var tokenRetryDelay = 400 * time.Millisecond

// postToken POSTs to the token endpoint, retrying transient failures. A 400
// invalid_grant (dead refresh token) is non-retryable and surfaces as
// ErrRefreshTokenRevoked so callers re-auth instead of looping.
func (m *Manager) postToken(ctx context.Context, form url.Values) (*Token, error) {
	encoded := form.Encode()
	var lastErr error
	for attempt := 1; attempt <= tokenMaxAttempts; attempt++ {
		tok, status, body, err := m.postTokenOnce(ctx, encoded)
		if err == nil {
			return tok, nil
		}
		lastErr = err

		if status == http.StatusBadRequest && tokenErrorCode(body) == "invalid_grant" {
			return nil, ErrRefreshTokenRevoked
		}

		// Retry only transient failures: 5xx, 429, or a network error
		// (status 0) that isn't a context cancellation.
		transient := status >= 500 || status == http.StatusTooManyRequests ||
			(status == 0 && ctx.Err() == nil)
		if !transient || attempt == tokenMaxAttempts {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(tokenRetryDelay):
		}
	}
	return nil, lastErr
}

// postTokenOnce performs a single token-endpoint POST. On 2xx it returns the
// decoded token; otherwise it returns the (status, body) for the caller to
// classify, along with a formatted error. status is 0 on a transport failure.
func (m *Manager) postTokenOnce(ctx context.Context, encodedForm string) (*Token, int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(encodedForm))
	if err != nil {
		return nil, 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := m.http.Do(req)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("auth: token request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, body, fmt.Errorf("auth: token endpoint %d: %s", resp.StatusCode, string(body))
	}

	var raw tokenResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, resp.StatusCode, body, fmt.Errorf("auth: decode token response: %w", err)
	}
	return &Token{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(raw.ExpiresIn) * time.Second),
		Scope:        raw.Scope,
	}, resp.StatusCode, body, nil
}

// tokenErrorCode pulls the OAuth "error" field (e.g. "invalid_grant",
// "server_error") out of a token-endpoint error body; "" when absent.
func tokenErrorCode(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error
}
