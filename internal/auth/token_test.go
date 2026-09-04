package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func stubResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func testManager(rt http.RoundTripper) *Manager {
	return &Manager{cfg: Config{ClientID: "x"}, http: &http.Client{Transport: rt}, store: &memStore{}, tokenURL: tokenEndpoint}
}

// memStore is an in-memory tokenStore standing in for the OS keyring.
type memStore struct {
	mu  sync.Mutex
	tok *Token
}

func (s *memStore) load() (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tok == nil {
		return nil, ErrNotSignedIn
	}
	cp := *s.tok
	return &cp, nil
}

func (s *memStore) save(t *Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *t
	s.tok = &cp
	return nil
}

func (s *memStore) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tok = nil
	return nil
}

const okTokenBody = `{"access_token":"AT","token_type":"Bearer","expires_in":3600,"refresh_token":"RT"}`

// A transient 5xx ("Failed to remove token") clears on retry — the user
// never sees it. This is the bug the retry exists to fix.
func TestPostToken_RetriesTransient5xx(t *testing.T) {
	tokenRetryDelay = 0
	var n int32
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		if atomic.AddInt32(&n, 1) < 3 {
			return stubResp(http.StatusInternalServerError,
				`{"error":"server_error","error_description":"Failed to remove token"}`), nil
		}
		return stubResp(http.StatusOK, okTokenBody), nil
	}))

	tok, err := m.postToken(context.Background(), url.Values{"grant_type": {"refresh_token"}})
	if err != nil {
		t.Fatalf("postToken: %v", err)
	}
	if tok.AccessToken != "AT" {
		t.Fatalf("access token = %q, want AT", tok.AccessToken)
	}
	if got := atomic.LoadInt32(&n); got != 3 {
		t.Errorf("attempts = %d, want 3 (two 5xx then success)", got)
	}
}

// 429 is transient too — retried like a 5xx.
func TestPostToken_Retries429(t *testing.T) {
	tokenRetryDelay = 0
	var n int32
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		if atomic.AddInt32(&n, 1) < 2 {
			return stubResp(http.StatusTooManyRequests, `{"error":"rate_limited"}`), nil
		}
		return stubResp(http.StatusOK, okTokenBody), nil
	}))

	if _, err := m.postToken(context.Background(), url.Values{}); err != nil {
		t.Fatalf("postToken: %v", err)
	}
	if got := atomic.LoadInt32(&n); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

// A persistent 5xx exhausts the retries and surfaces the last error — not
// ErrRefreshTokenRevoked (the token may well still be valid).
func TestPostToken_ExhaustsTransient(t *testing.T) {
	tokenRetryDelay = 0
	var n int32
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&n, 1)
		return stubResp(http.StatusBadGateway, `{"error":"server_error"}`), nil
	}))

	_, err := m.postToken(context.Background(), url.Values{})
	if err == nil {
		t.Fatal("want error after exhausting retries")
	}
	if errors.Is(err, ErrRefreshTokenRevoked) {
		t.Fatal("a 5xx must not be classified as revoked")
	}
	if got := atomic.LoadInt32(&n); got != tokenMaxAttempts {
		t.Errorf("attempts = %d, want %d", got, tokenMaxAttempts)
	}
}

// 400 invalid_grant means the refresh token is dead — surface
// ErrRefreshTokenRevoked immediately, no retry (retrying can't help).
func TestPostToken_InvalidGrantIsRevoked(t *testing.T) {
	tokenRetryDelay = 0
	var n int32
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&n, 1)
		return stubResp(http.StatusBadRequest,
			`{"error":"invalid_grant","error_description":"Refresh token revoked"}`), nil
	}))

	_, err := m.postToken(context.Background(), url.Values{})
	if !errors.Is(err, ErrRefreshTokenRevoked) {
		t.Fatalf("err = %v, want ErrRefreshTokenRevoked", err)
	}
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("attempts = %d, want 1 (invalid_grant is not retried)", got)
	}
}

// A non-invalid_grant 400 (e.g. invalid_request) is a genuine 400 — return
// it as-is, not revoked, and don't retry it.
func TestPostToken_Other400NotRevoked(t *testing.T) {
	tokenRetryDelay = 0
	var n int32
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&n, 1)
		return stubResp(http.StatusBadRequest, `{"error":"invalid_request"}`), nil
	}))

	_, err := m.postToken(context.Background(), url.Values{})
	if err == nil {
		t.Fatal("want error")
	}
	if errors.Is(err, ErrRefreshTokenRevoked) {
		t.Fatal("invalid_request must not be classified as revoked")
	}
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("attempts = %d, want 1 (a 400 is not retried)", got)
	}
}

// Spotify rotates the refresh token on every refresh and revokes the whole
// grant if a consumed token is presented again. Concurrent GetAccessToken
// callers at expiry must therefore share ONE refresh round-trip — unserialized
// refreshes are what forced a daily re-sign-in (aria.fm-8bm).
func TestGetAccessToken_SerializesConcurrentRefresh(t *testing.T) {
	var posts int32
	rt := rtFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if got := form.Get("grant_type"); got != "refresh_token" {
			t.Errorf("grant_type = %q, want refresh_token", got)
		}
		if got := form.Get("refresh_token"); got != "RT1" {
			t.Errorf("refresh_token = %q, want RT1", got)
		}
		// Reuse detection: only the first presentation of RT1 succeeds.
		if atomic.AddInt32(&posts, 1) > 1 {
			return stubResp(http.StatusBadRequest,
				`{"error":"invalid_grant","error_description":"Refresh token revoked"}`), nil
		}
		return stubResp(http.StatusOK,
			`{"access_token":"AT2","token_type":"Bearer","expires_in":3600,"refresh_token":"RT2"}`), nil
	})
	m := testManager(rt)
	m.token = &Token{AccessToken: "AT1", RefreshToken: "RT1", ExpiresAt: time.Now().Add(-time.Minute)}

	const callers = 16
	var wg sync.WaitGroup
	start := make(chan struct{})
	toks := make([]string, callers)
	errs := make([]error, callers)
	for i := range toks {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			toks[i], errs[i] = m.GetAccessToken(context.Background())
		}(i)
	}
	close(start)
	wg.Wait()

	for i := range toks {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if toks[i] != "AT2" {
			t.Fatalf("caller %d token = %q, want AT2", i, toks[i])
		}
	}
	if got := atomic.LoadInt32(&posts); got != 1 {
		t.Errorf("token POSTs = %d, want 1", got)
	}
	saved, err := m.store.load()
	if err != nil {
		t.Fatalf("load persisted token: %v", err)
	}
	if saved.RefreshToken != "RT2" {
		t.Errorf("persisted refresh token = %q, want RT2 (rotation must persist)", saved.RefreshToken)
	}
}

// A refresh whose response is empty of refresh_token keeps the old one —
// Spotify omits the field when it chooses not to rotate.
func TestGetAccessToken_KeepsRefreshTokenWhenNotRotated(t *testing.T) {
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		return stubResp(http.StatusOK,
			`{"access_token":"AT2","token_type":"Bearer","expires_in":3600}`), nil
	}))
	m.token = &Token{AccessToken: "AT1", RefreshToken: "RT1", ExpiresAt: time.Now().Add(-time.Minute)}

	if _, err := m.GetAccessToken(context.Background()); err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	saved, err := m.store.load()
	if err != nil {
		t.Fatalf("load persisted token: %v", err)
	}
	if saved.RefreshToken != "RT1" {
		t.Errorf("persisted refresh token = %q, want RT1 (kept when not rotated)", saved.RefreshToken)
	}
}

// The keyring is shared across processes. If another process already
// refreshed (stored token fresh), adopt it instead of refreshing again.
func TestGetAccessToken_AdoptsFreshTokenFromStore(t *testing.T) {
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected token POST — fresh stored token must be adopted without a refresh")
		return stubResp(http.StatusBadRequest, `{"error":"invalid_grant"}`), nil
	}))
	m.token = &Token{AccessToken: "AT1", RefreshToken: "RT1", ExpiresAt: time.Now().Add(-time.Minute)}
	if err := m.store.save(&Token{AccessToken: "AT9", RefreshToken: "RT9", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	tok, err := m.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	if tok != "AT9" {
		t.Fatalf("token = %q, want AT9 (adopted from store)", tok)
	}
}

// If another process rotated the refresh token but its access token has
// since expired too, the refresh must present the STORED (newest) refresh
// token — presenting the stale in-memory one trips reuse detection.
func TestGetAccessToken_RefreshesWithStoredRefreshToken(t *testing.T) {
	m := testManager(rtFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if got := form.Get("refresh_token"); got != "RT5" {
			t.Errorf("refresh_token = %q, want RT5 (the stored one, not stale in-memory RT1)", got)
		}
		return stubResp(http.StatusOK, okTokenBody), nil
	}))
	m.token = &Token{AccessToken: "AT1", RefreshToken: "RT1", ExpiresAt: time.Now().Add(-time.Hour)}
	if err := m.store.save(&Token{AccessToken: "AT5", RefreshToken: "RT5", ExpiresAt: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}

	if _, err := m.GetAccessToken(context.Background()); err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
}

// SignOut while a refresh round-trip is in flight must win: the late refresh
// result may not be persisted or restored, or the keyring resurrects
// credentials the user just cleared.
func TestGetAccessToken_SignOutDuringRefresh(t *testing.T) {
	refreshStarted := make(chan struct{})
	release := make(chan struct{})
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		close(refreshStarted)
		<-release
		return stubResp(http.StatusOK, okTokenBody), nil
	}))
	m.token = &Token{AccessToken: "AT1", RefreshToken: "RT1", ExpiresAt: time.Now().Add(-time.Minute)}
	if err := m.store.save(m.token); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var gotErr error
	go func() {
		defer close(done)
		_, gotErr = m.GetAccessToken(context.Background())
	}()

	<-refreshStarted
	if err := m.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	close(release)
	<-done

	if !errors.Is(gotErr, ErrNotSignedIn) {
		t.Fatalf("GetAccessToken after sign-out = %v, want ErrNotSignedIn", gotErr)
	}
	if _, err := m.store.load(); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("store after sign-out: %v, want ErrNotSignedIn (token must stay cleared)", err)
	}
	if m.IsSignedIn() {
		t.Fatal("IsSignedIn = true after sign-out during refresh")
	}
}

func TestTokenErrorCode(t *testing.T) {
	cases := map[string]string{
		`{"error":"invalid_grant"}`:      "invalid_grant",
		`{"error":"server_error","x":1}`: "server_error",
		`not json`:                       "",
		`{"message":"no error field"}`:   "",
	}
	for body, want := range cases {
		if got := tokenErrorCode([]byte(body)); got != want {
			t.Errorf("tokenErrorCode(%q) = %q, want %q", body, got, want)
		}
	}
}
