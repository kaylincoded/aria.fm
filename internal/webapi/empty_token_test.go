package webapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// The last line of defense for aria.fm-9est. Even if a blank token somehow
// reaches the client, no request goes out without a bearer — Spotify answers
// those with "Access token missing", and 130 of them in a row read to the
// user as being signed out.

type staticToken string

func (s staticToken) GetAccessToken(context.Context) (string, error) { return string(s), nil }

// countingRT records whether any request was actually sent.
type countingRT struct{ n int }

func (rt *countingRT) RoundTrip(*http.Request) (*http.Response, error) {
	rt.n++
	return &http.Response{
		StatusCode: 200,
		Body:       http.NoBody,
		Header:     make(http.Header),
	}, nil
}

func TestDoOnce_EmptyTokenSendsNothing(t *testing.T) {
	rt := &countingRT{}
	c := New(staticToken(""))
	c.http = &http.Client{Transport: rt}

	status, _, err := c.doOnce(context.Background(), "GET", "/v1/me", nil, nil)
	if err == nil {
		t.Fatal("doOnce accepted an empty access token")
	}
	if !strings.Contains(err.Error(), "empty access token") {
		t.Errorf("error = %v, want it to name the empty access token", err)
	}
	if status != 0 {
		t.Errorf("status = %d, want 0", status)
	}
	// The point of the guard is the request that never leaves. An error
	// returned after the send would still have produced the 401.
	if rt.n != 0 {
		t.Errorf("sent %d request(s) with no bearer; want 0", rt.n)
	}
}

// A real token still goes out — the guard must reject blank, not everything.
func TestDoOnce_NonEmptyTokenIsSent(t *testing.T) {
	rt := &countingRT{}
	c := New(staticToken("AT"))
	c.http = &http.Client{Transport: rt}

	if _, _, err := c.doOnce(context.Background(), "GET", "/v1/me", nil, nil); err != nil {
		t.Fatalf("doOnce: %v", err)
	}
	if rt.n != 1 {
		t.Errorf("sent %d request(s), want 1", rt.n)
	}
}
