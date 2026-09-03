package webapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// errRT answers every request with one fixed status + Spotify error body,
// so the classification under test sees exactly the shape doOnce parses.
type errRT struct {
	status int
	body   string
}

func (rt errRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: rt.status,
		Body:       io.NopCloser(strings.NewReader(rt.body)),
		Header:     make(http.Header),
	}, nil
}

// A bare 404 on a device-scoped player call is the device dropping out of
// Spotify's registry (dealer reconnect), not missing content, and must
// surface as ErrDeviceNotFound so playWithRetry can recover (aria.fm-siet).
// The same status on a content path — or on a player path with no
// device_id — stays a plain *APIError.
func TestClassifyError_DeviceScoped404(t *testing.T) {
	notFound := &APIError{Status: 404, Message: "Not found."}
	cases := []struct {
		name string
		path string
		err  *APIError
		want error // sentinel, or nil to expect the *APIError back unchanged
	}{
		{"play with device_id", "/v1/me/player/play?device_id=f661bfd9", notFound, ErrDeviceNotFound},
		{"seek with device_id", "/v1/me/player/seek?device_id=f661bfd9&position_ms=10", notFound, ErrDeviceNotFound},
		{"play without device_id", "/v1/me/player/play", notFound, nil},
		{"empty device_id", "/v1/me/player/play?device_id=", notFound, nil},
		{"content 404", "/v1/tracks/doesnotexist", notFound, nil},
		{"prefix collision", "/v1/me/playerx?device_id=f661bfd9", notFound, nil},
		{"device-scoped non-404", "/v1/me/player/play?device_id=f661bfd9", &APIError{Status: 403, Message: "Restriction violated"}, nil},
		{"NO_ACTIVE_DEVICE wins", "/v1/me/player/play?device_id=f661bfd9",
			&APIError{Status: 404, Message: "Player command failed", Reason: "NO_ACTIVE_DEVICE"}, ErrNoActiveDevice},
		{"NO_ACTIVE_DEVICE on a bare path", "/v1/me/player/queue",
			&APIError{Status: 404, Message: "Player command failed", Reason: "NO_ACTIVE_DEVICE"}, ErrNoActiveDevice},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := classifyError(c.path, c.err)
			if c.want != nil {
				if !errors.Is(got, c.want) {
					t.Fatalf("classifyError(%q) = %v, want %v", c.path, got, c.want)
				}
				return
			}
			var apiErr *APIError
			if !errors.As(got, &apiErr) || apiErr != c.err {
				t.Fatalf("classifyError(%q) = %v, want the original *APIError back", c.path, got)
			}
			if errors.Is(got, ErrDeviceNotFound) || errors.Is(got, ErrNoActiveDevice) {
				t.Fatalf("classifyError(%q) matched a device sentinel it must not", c.path)
			}
		})
	}
}

// End to end through doOnce: Play with a DeviceID maps a 404 to the
// sentinel; GetTrack does not. Guards against the classification being
// wired into the wrong layer.
func TestPlay_DeviceScoped404IsErrDeviceNotFound(t *testing.T) {
	c := newStubClient(errRT{status: 404, body: `{"error":{"status":404,"message":"Not found."}}`})

	err := c.Play(context.Background(), PlayOptions{DeviceID: "f661bfd9"})
	if !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("Play with device_id → %v, want ErrDeviceNotFound", err)
	}

	_, err = c.GetTrack(context.Background(), "doesnotexist")
	if errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("GetTrack 404 → ErrDeviceNotFound; content 404s must stay plain")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 {
		t.Fatalf("GetTrack 404 → %v, want *APIError{Status:404}", err)
	}
}

func TestErrorCode(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{ErrNoActiveDevice, CodeNoActiveDevice},
		{ErrDeviceNotFound, CodeDeviceNotFound},
		{&APIError{Status: 404, Message: "Not found."}, ""},
		{errors.New("something else"), ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := ErrorCode(c.err); got != c.want {
			t.Errorf("ErrorCode(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
