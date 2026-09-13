package auth

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// aria.fm-x91: confirm no token material reaches the logs on the OAuth path,
// AND keep it that way.
//
// The audit's finding was that the path is careful today — sign-in logs "got
// authorization code" rather than the code, and "token exchange ok" rather
// than the token. Confirming that by reading the code is a statement about one
// afternoon; a log.Printf("%+v", tok) added next month would be just as
// careful-looking and would ship. So the confirmation is executable: run the
// real paths with sentinel credentials and fail if a sentinel appears in
// anything written to the log.
//
// Sentinels are deliberately unlike real tokens — a real-looking value could
// match some unrelated substring and make this pass or fail for the wrong
// reason.
const (
	sentinelAccess  = "SENTINEL-ACCESS-TOKEN-x91"
	sentinelRefresh = "SENTINEL-REFRESH-TOKEN-x91"
	sentinelCode    = "SENTINEL-AUTH-CODE-x91"
)

// captureLog redirects the standard logger for the duration of a test. The
// auth package logs through log.Printf, so this is the same sink the app's
// own logs go to.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	oldOut, oldFlags, oldPrefix := log.Writer(), log.Flags(), log.Prefix()
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
	})
	return &buf
}

func assertNoSecrets(t *testing.T, what string, text string) {
	t.Helper()
	for _, s := range []string{sentinelAccess, sentinelRefresh, sentinelCode} {
		if strings.Contains(text, s) {
			t.Errorf("%s contains %s:\n%s", what, s, text)
		}
	}
}

// The success path: a refresh that works. Nothing about the old token, the new
// token, or the refresh token may reach the log.
func TestRefreshSuccessLogsNoTokenMaterial(t *testing.T) {
	buf := captureLog(t)
	body := `{"access_token":"` + sentinelAccess + `","token_type":"Bearer",` +
		`"expires_in":3600,"refresh_token":"` + sentinelRefresh + `"}`
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		return stubResp(200, body), nil
	}))
	m.token = &Token{
		AccessToken:  "stale",
		RefreshToken: sentinelRefresh,
		ExpiresAt:    time.Now().Add(-time.Hour), // expired, so it refreshes
	}

	got, err := m.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("GetAccessToken: %v", err)
	}
	// The test is only meaningful if the sentinel actually went through the
	// path: a refresh that quietly did nothing would log nothing either.
	if got != sentinelAccess {
		t.Fatalf("token = %q; the refresh did not take, so this test proved nothing", got)
	}
	assertNoSecrets(t, "the log after a successful refresh", buf.String())
}

// The failure path. This is where the audit pointed: postTokenOnce folds the
// response body into the error, and app.go logs that error. OAuth error bodies
// carry no tokens, so this is not a leak — but the REQUEST carried our refresh
// token, and an error that echoed the request would leak it.
func TestRefreshFailureErrorCarriesNoTokenMaterial(t *testing.T) {
	buf := captureLog(t)
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		return stubResp(400, `{"error":"invalid_grant","error_description":"Refresh token revoked"}`), nil
	}))
	m.token = &Token{
		AccessToken:  sentinelAccess,
		RefreshToken: sentinelRefresh,
		ExpiresAt:    time.Now().Add(-time.Hour),
	}

	_, err := m.GetAccessToken(context.Background())
	if err == nil {
		t.Fatal("a 400 invalid_grant returned no error")
	}
	assertNoSecrets(t, "the error returned to the caller", err.Error())
	assertNoSecrets(t, "the log after a failed refresh", buf.String())
}

// A 5xx is retried, so this exercises the retry loop as well — every attempt
// re-sends the refresh token, and every attempt's failure is a chance to
// include it in an error.
func TestRefreshRetryPathCarriesNoTokenMaterial(t *testing.T) {
	buf := captureLog(t)
	m := testManager(rtFunc(func(*http.Request) (*http.Response, error) {
		return stubResp(500, `{"error":"server_error"}`), nil
	}))
	m.token = &Token{
		AccessToken:  sentinelAccess,
		RefreshToken: sentinelRefresh,
		ExpiresAt:    time.Now().Add(-time.Hour),
	}

	_, err := m.GetAccessToken(context.Background())
	if err == nil {
		t.Fatal("a persistent 500 returned no error")
	}
	assertNoSecrets(t, "the error after exhausting retries", err.Error())
	assertNoSecrets(t, "the log after exhausting retries", buf.String())
}

// The callback handler receives the authorization code in a query string —
// the one place a URL itself is a secret. It logs the path and whether a code
// was present, never the code. A "log the full URL for debugging" change would
// undo that in one line.
//
// Driven through the real serveCallback over a real loopback listener rather
// than by calling a handler directly: the logging happens inside the closure
// serveCallback builds, so a direct call would be testing a different thing
// from the one that runs.
func TestCallbackLogsNoAuthorizationCode(t *testing.T) {
	buf := captureLog(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		code string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		c, err := serveCallback(context.Background(), ln, "/auth/callback", "STATE")
		done <- result{c, err}
	}()

	url := "http://" + ln.Addr().String() + "/auth/callback?code=" + sentinelCode + "&state=STATE"
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET callback: %v", err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("serveCallback: %v", got.err)
		}
		// Prove the sentinel actually travelled the path, or its absence from
		// the log says nothing at all.
		if got.code != sentinelCode {
			t.Fatalf("serveCallback returned %q, want the sentinel", got.code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveCallback never returned")
	}

	assertNoSecrets(t, "the log after a callback", buf.String())
	assertNoSecrets(t, "the page returned to the browser", string(page))
}
