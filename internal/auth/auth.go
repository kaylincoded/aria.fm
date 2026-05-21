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

	authURL := m.buildAuthorizeURL(verifier, state)
	if err := browser.OpenURL(authURL); err != nil {
		return fmt.Errorf("auth: open browser: %w", err)
	}

	code, err := runCallbackServer(ctx, m.cfg.RedirectURI, state)
	if err != nil {
		return err
	}

	tok, err := m.exchangeCode(ctx, code, verifier)
	if err != nil {
		return err
	}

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

func (m *Manager) postToken(ctx context.Context, form url.Values) (*Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := m.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("auth: token request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth: token endpoint %d: %s", resp.StatusCode, string(body))
	}

	var raw tokenResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("auth: decode token response: %w", err)
	}
	return &Token{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(raw.ExpiresIn) * time.Second),
		Scope:        raw.Scope,
	}, nil
}
