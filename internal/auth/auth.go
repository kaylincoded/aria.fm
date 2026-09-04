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
	"net"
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

// openURL launches the system browser. A package variable rather than a
// direct call so tests can count launches without a browser existing on the
// test host (aria.fm-xzbk).
var openURL = browser.OpenURL

// Sentinels for the ways an interactive sign-in can fail short of the token
// endpoint. app maps them to user-facing sentences with errors.Is; matching
// on rendered text was rejected because a reworded log line would silently
// downgrade a "denied" into "internal" (aria.fm-xzbk). Each renders exactly
// the string the ad-hoc errors used to, so existing logs and tests read the
// same.
var (
	// ErrConsentDenied is Spotify's ?error= on the callback. Wrapped as
	// fmt.Errorf("%w: %s", ErrConsentDenied, code).
	ErrConsentDenied = errors.New("auth: spotify denied")
	// ErrStateMismatch means the callback's state did not echo ours.
	ErrStateMismatch = errors.New("auth: state mismatch (possible CSRF)")
	// ErrMissingCode means the callback carried neither code nor error.
	ErrMissingCode = errors.New("auth: callback missing code")
	// ErrBind means the loopback listener could not bind its registered
	// host:port. Wrapped as fmt.Errorf("%w %s: %w", ErrBind, host, err).
	ErrBind = errors.New("auth: bind")
	// ErrCallbackExited means the loopback server stopped before Spotify
	// redirected back. Wrapped with the serve error when there is one.
	ErrCallbackExited = errors.New("auth: callback server exited before result")
	// ErrTokenExchange marks a failure redeeming an authorization code at
	// the token endpoint — refused, unreachable, or an undecodable reply.
	// Wrapped around the underlying error (fmt.Errorf("%w: %w", ...)) by
	// both the browser and the phone flows so app can classify every
	// exchange failure with one errors.Is instead of matching on the
	// several rendered strings postToken produces (aria.fm-xzbk). A
	// cancellation is never wrapped: Wait returns the bare ctx.Err().
	ErrTokenExchange = errors.New("auth: token exchange failed")
)

// Config configures a Manager. RedirectURI must match exactly one of the
// Redirect URIs registered in the Spotify developer dashboard for ClientID.
type Config struct {
	ClientID    string
	RedirectURI string
	Scopes      []string
	// KeyringUser names the keyring entry this Manager reads and writes.
	// Empty means the default ("spotify"), which is the Web API grant.
	// The librespot grant uses SessionKeyringUser so the two coexist.
	KeyringUser string
}

// Manager is the auth surface used by app.App. Methods are goroutine-safe.
type Manager struct {
	cfg   Config
	store tokenStore
	http  *http.Client
	// tokenURL is the token endpoint. A field rather than the const so tests
	// can point a Manager at an httptest server and exercise the real
	// exchange path (aria.fm-xzbk).
	tokenURL string

	mu    sync.RWMutex
	token *Token
	// authGen increments on every SignIn/SignOut so an in-flight refresh
	// can tell its result is stale and must not be committed (aria.fm-8bm).
	authGen uint64

	// refreshMu serializes the refresh round-trip. Spotify rotates the
	// refresh token on every refresh, so two concurrent refreshes with the
	// same token trip reuse detection and revoke the whole grant, forcing
	// a re-sign-in (aria.fm-8bm).
	refreshMu sync.Mutex
}

func New(cfg Config) (*Manager, error) {
	if cfg.ClientID == "" {
		return nil, errors.New("auth: ClientID required")
	}
	if cfg.RedirectURI == "" {
		return nil, errors.New("auth: RedirectURI required")
	}
	m := &Manager{
		cfg:      cfg,
		store:    newStore(cfg.KeyringUser),
		http:     &http.Client{Timeout: 15 * time.Second},
		tokenURL: tokenEndpoint,
	}
	switch t, err := m.store.load(); {
	case err == nil:
		m.token = t
	case errors.Is(err, ErrNotSignedIn):
		// Normal cold start with nothing persisted.
	case errors.Is(err, ErrKeyringUnavailable):
		// Start signed-out rather than refusing to start. A session with no
		// Secret Service (minimal WM, container, Flatpak missing
		// --talk-name=org.freedesktop.secrets) used to fail here and take the
		// whole sidecar down with it, so the app never bound its port and the
		// window never loaded — indistinguishable from a broken build.
		//
		// Logged rather than swallowed: a user who WAS signed in needs to know
		// why they are being asked to sign in again, and sign-in itself will
		// fail at save() with the same wrapped error.
		// No "auth: " prefix here — ErrKeyringUnavailable already carries one.
		log.Printf("%v — starting signed out; sign-in cannot persist until a keyring is available", err)
	default:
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

// SignInAttempt is one bound-and-waiting authorization: BeginSignIn has
// bound the loopback listener and minted the PKCE pair; Wait serves the
// listener, exchanges the code and installs the token. No browser is opened
// by either — the caller decides how (and whether) the authorize URL reaches
// the user, which is what lets app publish the URL for "Copy link" before
// any tab opens (aria.fm-xzbk).
//
// Every attempt must end in exactly one Wait call: it owns the listener and
// closes it on every return path. An attempt that is begun and never waited
// on leaks its port until the process exits.
type SignInAttempt struct {
	m            *Manager
	ln           net.Listener
	path         string
	state        string
	verifier     string
	authorizeURL string
}

// BeginSignIn mints the PKCE verifier and state and binds the loopback
// listener for m's redirect URI. It returns before any browser opens.
//
// Bind BEFORE the browser: Spotify's redirect can beat a later net.Listen to
// the port (consent cached, browser already open) and the user gets
// ERR_CONNECTION_REFUSED. A busy port surfaces here as a wrapped ErrBind so
// the caller can render it — it used to be swallowed into a generic
// "sign-in failed" toast.
func (m *Manager) BeginSignIn(ctx context.Context) (*SignInAttempt, error) {
	verifier, err := generateVerifier()
	if err != nil {
		return nil, err
	}
	state, err := generateState()
	if err != nil {
		return nil, err
	}
	ln, u, err := listenCallback(m.cfg.RedirectURI)
	if err != nil {
		log.Printf("auth: sign-in: bind callback: %v", err)
		return nil, err
	}
	// A caller that cancelled while we were binding must not receive a
	// live listener it will never Wait on — that port would stay bound for
	// the life of the process, and the next SignIn would fail with ErrBind
	// against ourselves (aria.fm-xzbk).
	if err := ctx.Err(); err != nil {
		_ = ln.Close()
		return nil, err
	}
	log.Printf("auth: sign-in: callback server listening on %s%s", u.Host, u.Path)
	return &SignInAttempt{
		m:            m,
		ln:           ln,
		path:         u.Path,
		state:        state,
		verifier:     verifier,
		authorizeURL: m.buildAuthorizeURL(verifier, state),
	}, nil
}

// AuthorizeURL is the Spotify consent URL bound to this attempt's PKCE pair
// and state. Valid until Wait returns.
func (a *SignInAttempt) AuthorizeURL() string { return a.authorizeURL }

// Addr is the address the loopback listener bound. Tests bind ":0" and read
// the port from here.
func (a *SignInAttempt) Addr() net.Addr { return a.ln.Addr() }

// Wait serves the callback until Spotify redirects back (or ctx ends),
// exchanges the code and installs the token. It closes the listener on
// every path and returns ctx.Err() when the caller cancelled — a cancel is
// not a failure and app renders it as a return to idle, not an error.
func (a *SignInAttempt) Wait(ctx context.Context) error {
	code, err := serveCallback(ctx, a.ln, a.path, a.state)
	if err != nil {
		log.Printf("auth: sign-in: callback failed: %v", err)
		return err
	}
	log.Printf("auth: sign-in: got authorization code, exchanging for token")

	tok, err := a.m.exchangeCode(ctx, code, a.verifier)
	if err != nil {
		// A cancel that lands mid-exchange comes back wrapped in a
		// *url.Error; surface the bare ctx.Err() so callers see one
		// cancellation shape regardless of where it struck.
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		log.Printf("auth: sign-in: token exchange failed: %v", err)
		return fmt.Errorf("%w: %w", ErrTokenExchange, err)
	}
	log.Printf("auth: sign-in: token exchange ok")
	return a.m.install(tok)
}

// SignIn drives the full interactive flow: bind, open the browser, wait.
// Blocks until the user completes or denies consent, or ctx ends. Safe to
// call when already signed in (replaces the token). The cmd/* probes use
// this; app uses BeginSignIn + Wait so it can publish the URL and cancel.
func (m *Manager) SignIn(ctx context.Context) error {
	att, err := m.BeginSignIn(ctx)
	if err != nil {
		return err
	}

	// Open the browser in the background. browser.OpenURL shells out to
	// xdg-open, which on some Linux desktops (Wayland + a browser that
	// doesn't detach cleanly) blocks until the browser process exits.
	// If we waited on it the callback server below would never start
	// serving, so the redirect would hit a bound-but-unserved socket
	// and hang. Fire-and-forget instead; the authorize URL is logged so
	// the user can paste it manually if the launch fails outright.
	authURL := att.AuthorizeURL()
	log.Printf("auth: sign-in: awaiting callback — if no browser opens, visit:\n%s", authURL)
	go func() {
		if err := openURL(authURL); err != nil {
			log.Printf("auth: sign-in: open browser failed (open the URL above manually): %v", err)
		}
	}()

	return att.Wait(ctx)
}

// install makes tok the live grant and persists it. Install and persist
// happen under one critical section so an in-flight refresh can neither
// interleave its own save between the two nor commit a stale result over
// the new grant (aria.fm-8bm). Shared by the browser flow (Wait) and the
// phone flow (PhoneLink's /callback) so the two cannot drift.
func (m *Manager) install(tok *Token) error {
	m.mu.Lock()
	m.token = tok
	m.authGen++
	err := m.store.save(tok)
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("auth: persist token: %w", err)
	}
	return nil
}

// SignOut clears the persisted token. Returns nil if no token was stored.
func (m *Manager) SignOut() error {
	// Clear memory and keyring under one critical section so an in-flight
	// refresh can't save its result between the two, resurrecting
	// credentials the user just cleared (aria.fm-8bm).
	m.mu.Lock()
	m.token = nil
	m.authGen++
	err := m.store.clear()
	m.mu.Unlock()
	return err
}

// GetAccessToken returns a non-expired access token, refreshing if needed.
// At most one refresh round-trip is in flight at a time; concurrent callers
// block on it and reuse its result.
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

	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	// Re-read under the refresh lock: a caller that held it before us may
	// have already refreshed (or signed out) while we waited.
	m.mu.RLock()
	t = m.token
	gen := m.authGen
	m.mu.RUnlock()
	if t == nil {
		return "", ErrNotSignedIn
	}
	if !t.expired() {
		return t.AccessToken, nil
	}

	// The keyring is shared with other processes (smoke tools, a second
	// app instance) that may have rotated the refresh token since this
	// process loaded it. Refresh from the persisted state so we never
	// present a consumed token; on a load error fall back to the
	// in-memory copy rather than failing a refresh that could work.
	if stored, err := m.store.load(); err == nil && stored.RefreshToken != "" {
		if !stored.expired() {
			m.mu.Lock()
			if m.authGen == gen {
				m.token = stored
			}
			m.mu.Unlock()
			return stored.AccessToken, nil
		}
		t = stored
	}

	// Detach from the caller's cancellation: aborting the POST after
	// Spotify has already rotated server-side would strand the new token
	// and the next attempt would present the consumed one.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	refreshed, err := m.refresh(rctx, t.RefreshToken)
	if err != nil {
		return "", err
	}

	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = t.RefreshToken
	}

	// Commit and persist under one critical section, and only if no
	// SignIn/SignOut landed while the refresh was in flight — the newer
	// credentials win over a stale refresh result.
	m.mu.Lock()
	if m.authGen != gen {
		cur := m.token
		m.mu.Unlock()
		if cur == nil {
			return "", ErrNotSignedIn
		}
		return cur.AccessToken, nil
	}
	m.token = refreshed
	err = m.store.save(refreshed)
	m.mu.Unlock()
	if err != nil {
		return "", fmt.Errorf("auth: persist refreshed token: %w", err)
	}
	return refreshed.AccessToken, nil
}

func (m *Manager) buildAuthorizeURL(verifier, state string) string {
	return authorizeURL(m.cfg.ClientID, m.cfg.RedirectURI, m.cfg.Scopes, verifier, state)
}

// authorizeURL builds the Spotify consent URL. A free function because the
// phone flow sends the same client and scopes to a different redirect URI
// (the aria.fm bounce page) than the loopback one in m.cfg (aria.fm-xzbk.2).
func authorizeURL(clientID, redirectURI string, scopes []string, verifier, state string) string {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", challengeFor(verifier))
	q.Set("state", state)
	q.Set("scope", strings.Join(scopes, " "))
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
	return m.exchangeCodeAt(ctx, code, verifier, m.cfg.RedirectURI)
}

// exchangeCodeAt redeems an authorization code. redirectURI must be the one
// the code was issued against — Spotify rejects the exchange otherwise — so
// the phone flow passes its site bounce URI rather than m.cfg.RedirectURI
// (aria.fm-xzbk.2).
func (m *Manager) exchangeCodeAt(ctx context.Context, code, verifier, redirectURI string) (*Token, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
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

// refreshTimeout bounds the detached refresh round-trip (all attempts).
const refreshTimeout = 60 * time.Second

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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.tokenURL, strings.NewReader(encodedForm))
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
