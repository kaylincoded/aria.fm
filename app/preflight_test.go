package app

import (
	"context"
	"errors"
	"testing"

	"aria.fm/internal/webapi"
)

// A client id on the Personal tier gets no plan or country from /v1/me
// (aria.fm-gq6v), so both come from the playback session's own grant.
func TestPreflightReadsThePlanWhereverItIs(t *testing.T) {
	for _, c := range []struct {
		name    string
		me      webapi.CurrentUser
		state   *webapi.AccountState
		asks    int
		want    SessionLifecycle
		ok      bool
		country string
	}{
		{"both from the profile", webapi.CurrentUser{ID: "u", Product: "premium", Country: "SE"}, nil, 0, SessionConnecting, true, "SE"},
		{"free in the profile", webapi.CurrentUser{ID: "u", Product: "free", Country: "SE"}, nil, 0, SessionPremiumRequired, false, "SE"},
		{"premium by the session", webapi.CurrentUser{ID: "u"}, &webapi.AccountState{Product: "premium", Country: "US"}, 1, SessionConnecting, true, "US"},
		{"free by the session", webapi.CurrentUser{ID: "u"}, &webapi.AccountState{Product: "free", Country: "US"}, 1, SessionPremiumRequired, false, "US"},
		// No answer is not a no: a listener who pays isn't turned away.
		{"neither says", webapi.CurrentUser{ID: "u"}, nil, 2, SessionConnecting, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			me := c.me
			a := libApp(newFakeAPI().returns("GetCurrentUser", &me))
			a.sessionAuth = &fakeAuth{signedIn: true, token: "session-token"}
			asks := 0
			a.askAccount = func(_ context.Context, token string) (*webapi.AccountState, error) {
				asks++
				if token != "session-token" {
					t.Errorf("asked with %q", token)
				}
				if c.state == nil {
					return nil, errors.New("offline")
				}
				return c.state, nil
			}
			if got, ok := a.preflightAccount(); got != c.want || ok != c.ok {
				t.Errorf("preflight = %v, %v; want %v, %v", got, ok, c.want, c.ok)
			}
			if asks != c.asks {
				t.Errorf("asked %d times, want %d", asks, c.asks)
			}
			if got := a.spotifyUserCountry; got != c.country {
				t.Errorf("country %q, want %q", got, c.country)
			}
		})
	}
}

// Before the second consent there is no session grant to ask with.
func TestPlanIsNotAskedForWithoutASessionGrant(t *testing.T) {
	a := libApp(newFakeAPI().returns("GetCurrentUser", &webapi.CurrentUser{ID: "u"}))
	a.sessionAuth = &fakeAuth{}
	a.askAccount = func(context.Context, string) (*webapi.AccountState, error) {
		t.Error("asked anyway")
		return nil, errors.New("no")
	}
	if u, err := a.GetAccountProfile(); err != nil || u.Product != "" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

// Said live to a Client ID made on a Free account (aria.fm-gwa7).
func TestPreflightStopsAtAnOwnerWithoutPremium(t *testing.T) {
	for said, want := range map[string]SessionLifecycle{
		"Active premium subscription required for the owner of the app. When the subscription status changes, it can take a few hours before requests are allowed again.": SessionOwnerNotPremium,
		"The user is not registered for this application.": SessionNotRegistered,
	} {
		a := libApp(newFakeAPI().fails("GetCurrentUser", &webapi.APIError{Status: 403, Message: said}))
		if got, ok := a.preflightAccount(); got != want || ok {
			t.Errorf("%q: %v, %v; want %v", said, got, ok, want)
		}
	}
}
