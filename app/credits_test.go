package app

import (
	"errors"
	"strings"
	"testing"
)

// aria.fm-mtcj. GetTrackCredits is a thin wrapper, and the things worth
// testing are the three ways a thin wrapper goes wrong: it passes the wrong
// id, it turns "no credits" into an error, or it turns an error into silence.

func creditsApp(t *testing.T) (*App, *fakePlayer) {
	t.Helper()
	a, _, _, lrs := lifecycleApp(t)
	return a, lrs
}

func TestGetTrackCreditsPassesTheBareID(t *testing.T) {
	a, lrs := creditsApp(t)
	lrs.creditsJSON = []byte(`{"trackTitle":"T","sourceNames":["L"]}`)

	if _, err := a.GetTrackCredits("spotify:track:79RJg6MqIJlBuedcMqB9F0"); err != nil {
		t.Fatalf("GetTrackCredits: %v", err)
	}
	// The endpoint takes a base62 id. Handing it the whole URI produces a
	// 404 that looks exactly like "this track has no credits".
	if lrs.lastCreditsID != "79RJg6MqIJlBuedcMqB9F0" {
		t.Errorf("fetched id %q, want the bare base62 id", lrs.lastCreditsID)
	}
}

func TestGetTrackCreditsAcceptsABareID(t *testing.T) {
	a, lrs := creditsApp(t)
	lrs.creditsJSON = []byte(`{"sourceNames":["L"]}`)
	if _, err := a.GetTrackCredits("79RJg6MqIJlBuedcMqB9F0"); err != nil {
		t.Fatalf("GetTrackCredits: %v", err)
	}
	if lrs.lastCreditsID != "79RJg6MqIJlBuedcMqB9F0" {
		t.Errorf("fetched id %q", lrs.lastCreditsID)
	}
}

// Not an error, and not a fetch either: a malformed uri is caught before a
// round trip rather than after one.
func TestGetTrackCreditsRejectsABadURI(t *testing.T) {
	a, lrs := creditsApp(t)
	for _, uri := range []string{"", "spotify:track:", "spotify:album:abc"} {
		if _, err := a.GetTrackCredits(uri); err == nil {
			t.Errorf("%q was accepted", uri)
		}
	}
	if lrs.creditsCalls != 0 {
		t.Errorf("a bad uri still reached the network %d time(s)", lrs.creditsCalls)
	}
}

// "This track has no credits" must arrive as (nil, nil). As an error it would
// put a failure in front of the user for a track that is simply uncredited.
func TestGetTrackCreditsEmptyIsNotAnError(t *testing.T) {
	a, lrs := creditsApp(t)
	lrs.creditsJSON = []byte(`{}`)
	got, err := a.GetTrackCredits("spotify:track:x0000000000000000000000")
	if err != nil {
		t.Fatalf("empty credits reported as an error: %v", err)
	}
	if got != nil {
		t.Errorf("got %+v, want nil", got)
	}
}

// A real failure — the session is down, the endpoint moved — has to surface.
// Swallowing it would make an outage indistinguishable from an uncredited
// track, which is the failure mode this endpoint invites.
func TestGetTrackCreditsPropagatesAFetchError(t *testing.T) {
	a, lrs := creditsApp(t)
	lrs.creditsErr = errors.New("spclient: 503")
	_, err := a.GetTrackCredits("spotify:track:x0000000000000000000000")
	if err == nil {
		t.Fatal("a failed fetch was reported as success")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("error lost its cause: %v", err)
	}
}

func TestGetTrackCreditsWithoutLibrespot(t *testing.T) {
	a := &App{}
	if _, err := a.GetTrackCredits("spotify:track:x0000000000000000000000"); err == nil {
		t.Error("no librespot, but no error")
	}
}
