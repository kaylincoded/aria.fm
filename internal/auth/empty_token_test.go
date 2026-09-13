package auth

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// The incident this file guards (aria.fm-9est): a keyring entry holding a
// blank access token with an unexpired-looking expiry passed the freshness
// fast-path, and every request that followed went out bearer-less — 130
// consecutive "Access token missing" 401s in one session.
//
// The fix was written once and lived only on a branch that never merged, so
// these tests exist as much to keep it on main as to prove it works.

// A blank access token that still looks fresh must not be served. It must
// force a refresh instead.
func TestGetAccessToken_EmptyStoredTokenForcesRefresh(t *testing.T) {
	var refreshed bool
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		refreshed = true
		return stubResp(200, okTokenBody), nil
	}))
	m.token = &Token{
		AccessToken:  "",
		RefreshToken: "RT",
		ExpiresAt:    time.Now().Add(time.Hour), // not expired
	}

	got, err := m.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	if !refreshed {
		t.Error("served the empty in-memory token without refreshing")
	}
	if got != "AT" {
		t.Errorf("token = %q, want %q", got, "AT")
	}
}

// Same shape, but the blank token is the one the keyring hands back. The
// store is only consulted once the in-memory copy has already failed the
// freshness check, so both have to be blank to reach that branch.
func TestGetAccessToken_EmptyTokenFromStoreForcesRefresh(t *testing.T) {
	var refreshed bool
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		refreshed = true
		return stubResp(200, okTokenBody), nil
	}))
	m.token = &Token{AccessToken: "", RefreshToken: "RT", ExpiresAt: time.Now().Add(time.Hour)}
	if err := m.store.save(&Token{
		AccessToken:  "",
		RefreshToken: "RT",
		ExpiresAt:    time.Now().Add(time.Hour), // fresh-looking, and blank
	}); err != nil {
		t.Fatal(err)
	}

	got, err := m.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	if !refreshed {
		t.Error("served the empty stored token without refreshing")
	}
	if got != "AT" {
		t.Errorf("token = %q, want %q", got, "AT")
	}
}

// A non-blank stored token is still adopted — the guard must not have cost us
// the keyring-sharing behaviour it sits inside.
func TestGetAccessToken_NonEmptyStoredTokenIsStillAdopted(t *testing.T) {
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		t.Error("refreshed despite a usable stored token")
		return stubResp(200, okTokenBody), nil
	}))
	m.token = &Token{AccessToken: "stale", RefreshToken: "RT", ExpiresAt: time.Now().Add(-time.Hour)}
	if err := m.store.save(&Token{
		AccessToken:  "FROM_STORE",
		RefreshToken: "RT",
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	got, err := m.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	if got != "FROM_STORE" {
		t.Errorf("token = %q, want %q", got, "FROM_STORE")
	}
}

// A refresh that answers 200 with a blank access token is a failed refresh
// wearing a success. Returning it verbatim reintroduces the bearer-less send.
func TestGetAccessToken_EmptyRefreshResultIsAnError(t *testing.T) {
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		return stubResp(200, `{"access_token":"","token_type":"Bearer","expires_in":3600,"refresh_token":"RT"}`), nil
	}))
	m.token = &Token{
		AccessToken:  "stale",
		RefreshToken: "RT",
		ExpiresAt:    time.Now().Add(-time.Hour), // expired, so it refreshes
	}

	got, err := m.GetAccessToken(context.Background())
	if err == nil {
		t.Fatalf("GetAccessToken returned %q, want an error", got)
	}
	if got != "" {
		t.Errorf("token = %q, want empty alongside the error", got)
	}
}

// Every return path out of GetAccessToken either yields a non-empty token or
// an error. This is the property the incident violated; the table is here so a
// new return site cannot quietly opt out of it.
func TestGetAccessToken_NeverReturnsEmptyTokenWithNilError(t *testing.T) {
	fresh := func() *Token {
		return &Token{AccessToken: "", RefreshToken: "RT", ExpiresAt: time.Now().Add(time.Hour)}
	}
	expired := func() *Token {
		return &Token{AccessToken: "", RefreshToken: "RT", ExpiresAt: time.Now().Add(-time.Hour)}
	}

	cases := []struct {
		name    string
		mem     *Token
		stored  *Token
		refresh string
	}{
		{"empty in memory, refresh works", fresh(), nil, okTokenBody},
		{"empty in memory and store, refresh works", fresh(), fresh(), okTokenBody},
		{"empty everywhere, refresh also empty", fresh(), fresh(), `{"access_token":"","expires_in":3600}`},
		{"expired and empty, refresh also empty", expired(), nil, `{"access_token":"","expires_in":3600}`},
		{"no token at all", nil, nil, okTokenBody},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
				return stubResp(200, tc.refresh), nil
			}))
			m.token = tc.mem
			if tc.stored != nil {
				if err := m.store.save(tc.stored); err != nil {
					t.Fatal(err)
				}
			}

			got, err := m.GetAccessToken(context.Background())
			if err == nil && got == "" {
				t.Fatal("returned an empty access token with a nil error — this is the bearer-less send")
			}
		})
	}
}

// The gap this file had until aria.fm-htrv: the race branch.
//
// If a SignIn or SignOut lands while a refresh is in flight, the refresh
// result is discarded and the newer credentials win. Those newer credentials
// can themselves be blank — SignOut clears the token, and a half-persisted
// SignIn can leave one empty — and that path returns m.token directly rather
// than going back through the freshness fast-path that the tests above cover.
//
// Deleting the `cur.AccessToken == ""` guard used to break nothing: the whole
// suite stayed green while GetAccessToken returned "" with a nil error, which
// is precisely the bearer-less send this file exists to prevent. That is the
// failure mode of aria.fm-9est repeating in a branch nobody was watching.
func TestGetAccessToken_RaceWinnerWithEmptyTokenIsNotServed(t *testing.T) {
	var m *Manager
	// The round-tripper is the seam: the refresh releases the lock for the
	// HTTP call, so this runs at exactly the moment the race branch is about
	// to be taken. No production hook is needed to reach it.
	m = testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		m.mu.Lock()
		m.authGen++ // a SignIn/SignOut landed mid-flight
		m.token = &Token{AccessToken: "", RefreshToken: "", ExpiresAt: time.Now().Add(time.Hour)}
		m.mu.Unlock()
		return stubResp(200, okTokenBody), nil
	}))
	m.token = &Token{
		AccessToken:  "",
		RefreshToken: "RT",
		ExpiresAt:    time.Now().Add(-time.Hour), // expired, so a refresh runs
	}

	got, err := m.GetAccessToken(context.Background())
	if got != "" {
		t.Fatalf("served %q from the race branch; a blank token must never be served", got)
	}
	if err == nil {
		t.Fatal("returned an empty access token with a nil error — this is the bearer-less send")
	}
}
