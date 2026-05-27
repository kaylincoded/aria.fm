package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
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
	return &Manager{cfg: Config{ClientID: "x"}, http: &http.Client{Transport: rt}}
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
