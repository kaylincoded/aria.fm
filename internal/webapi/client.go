// Package webapi is a minimal Spotify Web API client.
//
// Scope is intentionally narrow: only the endpoints Aria's M0 slice needs
// (track metadata + playback control). Endpoints get added as the
// surrounding milestones (M1 library, M2 search/playlists) come online.
package webapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"aria.fm/pkg/types"
)

const baseURL = "https://api.spotify.com"

// TokenSource hands out a fresh Spotify access token. auth.Manager
// satisfies this. Decoupling lets webapi be tested with a stub source.
type TokenSource interface {
	GetAccessToken(ctx context.Context) (string, error)
}

// ErrNoActiveDevice is returned when Spotify rejects a playback control
// call because no device is currently active. Frontend should prompt the
// user to start a device (or wait for the librespot engine to connect).
var ErrNoActiveDevice = errors.New("webapi: no active device")

// APIError surfaces a structured Spotify error response.
type APIError struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Reason  string `json:"reason,omitempty"` // e.g. "NO_ACTIVE_DEVICE"
}

func (e *APIError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("spotify %d: %s (%s)", e.Status, e.Message, e.Reason)
	}
	return fmt.Sprintf("spotify %d: %s", e.Status, e.Message)
}

// Client talks to the Spotify Web API on behalf of one signed-in user.
type Client struct {
	tokens TokenSource
	http   *http.Client
}

func New(tokens TokenSource) *Client {
	return &Client{
		tokens: tokens,
		http:   &http.Client{Timeout: 15 * time.Second},
	}
}

// GetTrack fetches a single track by Spotify ID (the bare ID, not the URI).
func (c *Client) GetTrack(ctx context.Context, id string) (*types.Track, error) {
	var t types.Track
	if err := c.do(ctx, http.MethodGet, "/v1/tracks/"+url.PathEscape(id), nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// GetPlaybackState returns the current player snapshot, or (nil, nil) if
// there is no active playback context.
func (c *Client) GetPlaybackState(ctx context.Context) (*types.PlaybackState, error) {
	var ps types.PlaybackState
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player", nil, &ps)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return &ps, nil
}

// GetCurrentlyPlaying returns the currently-playing track or (nil, nil) if
// nothing is playing.
func (c *Client) GetCurrentlyPlaying(ctx context.Context) (*types.Track, error) {
	var resp struct {
		Item *types.Track `json:"item"`
	}
	status, err := c.doRaw(ctx, http.MethodGet, "/v1/me/player/currently-playing", nil, &resp)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return resp.Item, nil
}

// Play starts (or resumes) playback. If uri is non-empty it must be a
// Spotify track/album/playlist URI; an empty uri resumes the current
// context. deviceID is optional; empty targets the active device.
func (c *Client) Play(ctx context.Context, uri, deviceID string) error {
	path := "/v1/me/player/play"
	if deviceID != "" {
		path += "?device_id=" + url.QueryEscape(deviceID)
	}

	var body any
	if uri != "" {
		body = map[string]any{"uris": []string{uri}}
	}
	return c.do(ctx, http.MethodPut, path, body, nil)
}

// Pause pauses playback on the active (or specified) device.
func (c *Client) Pause(ctx context.Context, deviceID string) error {
	path := "/v1/me/player/pause"
	if deviceID != "" {
		path += "?device_id=" + url.QueryEscape(deviceID)
	}
	return c.do(ctx, http.MethodPut, path, nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	_, err := c.doRaw(ctx, method, path, body, out)
	return err
}

func (c *Client) doRaw(ctx context.Context, method, path string, body, out any) (int, error) {
	token, err := c.tokens.GetAccessToken(ctx)
	if err != nil {
		return 0, fmt.Errorf("webapi: get token: %w", err)
	}

	var reqBody io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reqBody = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reqBody)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("webapi: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if out == nil || resp.StatusCode == http.StatusNoContent || len(raw) == 0 {
			return resp.StatusCode, nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("webapi: decode %s %s: %w", method, path, err)
		}
		return resp.StatusCode, nil
	}

	apiErr := parseError(raw, resp.StatusCode)
	if apiErr.Reason == "NO_ACTIVE_DEVICE" {
		return resp.StatusCode, ErrNoActiveDevice
	}
	return resp.StatusCode, apiErr
}

func parseError(raw []byte, status int) *APIError {
	var env struct {
		Error APIError `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.Error.Status == 0 {
		return &APIError{Status: status, Message: string(raw)}
	}
	return &env.Error
}
