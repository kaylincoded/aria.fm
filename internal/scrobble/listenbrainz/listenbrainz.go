// Package listenbrainz is a ListenBrainz client for scrobbling: a user token
// checked with /1/validate-token, and /1/submit-listens for now-playing
// updates, single listens and backlogs (aria.fm-becq.2). ListenBrainz is open
// source, so the server can be one the listener hosts.
package listenbrainz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"aria.fm/internal/scrobble"
)

// DefaultServer is ListenBrainz's own API.
const DefaultServer = "https://api.listenbrainz.org"

// Client talks to one ListenBrainz server with one user token.
type Client struct {
	Server         string
	Token          string
	Version        string // aria.fm's, sent as submission_client_version
	HTTP           *http.Client
	RequestTimeout time.Duration
}

// New returns a client for server ("" for ListenBrainz's own) and token.
func New(server, token, version string) *Client {
	return &Client{Server: NormalizeServer(server), Token: strings.TrimSpace(token), Version: version,
		HTTP: http.DefaultClient, RequestTimeout: 20 * time.Second}
}

// NormalizeServer is the server as the client calls it: ListenBrainz's own
// when empty, https when no scheme was typed, no trailing slash.
func NormalizeServer(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return DefaultServer
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	return strings.TrimRight(s, "/")
}

// ValidServer reports whether s can be called at all: an http(s) address
// with a host.
func ValidServer(s string) bool {
	u, err := url.Parse(NormalizeServer(s))
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// ErrBadToken is a token the server does not know.
var ErrBadToken = errors.New("listenbrainz: that token wasn't accepted")

// Validate checks the token and returns the name of its account.
func (c *Client) Validate() (string, error) {
	var out struct {
		Valid    bool   `json:"valid"`
		UserName string `json:"user_name"`
		Message  string `json:"message"`
	}
	if err := c.do(http.MethodGet, "/1/validate-token", nil, &out); err != nil {
		if errors.Is(err, scrobble.ErrAuth) {
			return "", ErrBadToken
		}
		return "", err
	}
	if !out.Valid {
		return "", ErrBadToken
	}
	return out.UserName, nil
}

// Name is the service's name, for the listener.
func (c *Client) Name() string { return "ListenBrainz" }

// Batch is how many listens one import carries; a single listen is sent
// as "single".
func (c *Client) Batch() int { return 100 }

// Oldest is zero: ListenBrainz takes listens of any age.
func (c *Client) Oldest() time.Duration { return 0 }

// NowPlaying is a playing_now submission.
func (c *Client) NowPlaying(l scrobble.Listen) error {
	return c.submit("playing_now", []scrobble.Listen{l})
}

// Submit sends one listen as "single" and more as "import".
func (c *Client) Submit(ls []scrobble.Listen) ([]scrobble.Refusal, error) {
	if len(ls) > c.Batch() {
		ls = ls[:c.Batch()]
	}
	kind := "import"
	if len(ls) == 1 {
		kind = "single"
	}
	return nil, c.submit(kind, ls)
}

type submission struct {
	ListenType string    `json:"listen_type"`
	Payload    []payload `json:"payload"`
}

type payload struct {
	ListenedAt int64    `json:"listened_at,omitempty"`
	Track      metadata `json:"track_metadata"`
}

type metadata struct {
	Artist  string         `json:"artist_name"`
	Track   string         `json:"track_name"`
	Release string         `json:"release_name,omitempty"`
	Info    map[string]any `json:"additional_info"`
}

func (c *Client) submit(kind string, ls []scrobble.Listen) error {
	if c.Token == "" {
		return scrobble.ErrAuth
	}
	sub := submission{ListenType: kind}
	for _, l := range ls {
		p := payload{Track: metadata{Artist: l.Artist(), Track: l.Track, Release: l.Album, Info: c.info(l)}}
		if kind != "playing_now" {
			p.ListenedAt = l.StartedAtMs / 1000
		}
		sub.Payload = append(sub.Payload, p)
	}
	return c.do(http.MethodPost, "/1/submit-listens", sub, nil)
}

// info is additional_info: what lets ListenBrainz match the recording and
// say where the listen came from.
func (c *Client) info(l scrobble.Listen) map[string]any {
	m := map[string]any{
		"submission_client":         "aria.fm",
		"submission_client_version": c.Version,
		"media_player":              "aria.fm",
	}
	if len(l.Artists) > 1 {
		m["artist_names"] = l.Artists
	}
	if l.DurationMs > 0 {
		m["duration_ms"] = l.DurationMs
	}
	if l.ISRC != "" {
		m["isrc"] = l.ISRC
	}
	if l.ShareURL != "" {
		m["origin_url"] = l.ShareURL
		if svc := MusicService(l.ShareURL); svc != "" {
			m["music_service"] = svc
		}
	}
	return m
}

// MusicService is the domain ListenBrainz names a service by, read from a
// track's share link: its host without "open." or "www.".
func MusicService(share string) string {
	u, err := url.Parse(share)
	if err != nil || u.Host == "" {
		return ""
	}
	h := strings.TrimPrefix(u.Hostname(), "www.")
	return strings.TrimPrefix(h, "open.")
}

func (c *Client) do(method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.RequestTimeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+path, rd)
	if err != nil {
		return &scrobble.RefusedError{Reason: "The server address isn't one aria.fm can reach."}
	}
	req.Header.Set("Authorization", "Token "+c.Token)
	req.Header.Set("User-Agent", "aria.fm/"+c.Version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &scrobble.RetryError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &scrobble.RetryError{Err: err}
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: %s", scrobble.ErrAuth, message(raw))
	case resp.StatusCode == http.StatusTooManyRequests:
		return &scrobble.RetryError{Err: errors.New("rate limited"), After: resetIn(resp)}
	case resp.StatusCode >= 500:
		return &scrobble.RetryError{Err: fmt.Errorf("listenbrainz answered %s", resp.Status)}
	case resp.StatusCode == http.StatusBadRequest:
		return &scrobble.RefusedError{Reason: "ListenBrainz turned it down: " + message(raw)}
	case resp.StatusCode != http.StatusOK:
		return &scrobble.RetryError{Err: fmt.Errorf("listenbrainz answered %s", resp.Status)}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return &scrobble.RetryError{Err: fmt.Errorf("listenbrainz: unreadable answer: %w", err)}
		}
	}
	return nil
}

func message(raw []byte) string {
	var e struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		if e.Error != "" {
			return e.Error
		}
		if e.Message != "" {
			return e.Message
		}
	}
	return strings.TrimSpace(string(raw))
}

func resetIn(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Reset-In")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 0
}
