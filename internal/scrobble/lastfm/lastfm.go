// Package lastfm is a Last.fm client for scrobbling: the desktop sign-in
// (auth.getToken, approval in the browser, auth.getSession),
// track.updateNowPlaying and track.scrobble, every call signed with the
// project's shared secret (aria.fm-becq.1).
package lastfm

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"aria.fm/internal/scrobble"
)

// apiKey and apiSecret are linked in by the release build:
//
//	-ldflags "-X aria.fm/internal/scrobble/lastfm.apiKey=… -X aria.fm/internal/scrobble/lastfm.apiSecret=…"
//
// The secret ships in the binary, as every desktop scrobbler's does.
// ARIA_LASTFM_API_KEY and ARIA_LASTFM_SECRET override both, for testing.
var apiKey, apiSecret string

// Credentials is the API account this build signs with, and whether it has
// one at all.
func Credentials() (key, secret string, ok bool) {
	key, secret = apiKey, apiSecret
	if v := os.Getenv("ARIA_LASTFM_API_KEY"); v != "" {
		key = v
	}
	if v := os.Getenv("ARIA_LASTFM_SECRET"); v != "" {
		secret = v
	}
	return key, secret, key != "" && secret != ""
}

// Endpoints.
const (
	DefaultAPI  = "https://ws.audioscrobbler.com/2.0/"
	DefaultAuth = "https://www.last.fm/api/auth/"
)

// Client talks to Last.fm. SessionKey is empty until the listener signs in.
type Client struct {
	API, AuthPage  string
	Key, Secret    string
	SessionKey     string
	HTTP           *http.Client
	UserAgent      string
	RequestTimeout time.Duration
}

// New returns a client for the given API account.
func New(key, secret string) *Client {
	return &Client{
		API: DefaultAPI, AuthPage: DefaultAuth, Key: key, Secret: secret,
		HTTP: http.DefaultClient, UserAgent: "aria.fm", RequestTimeout: 20 * time.Second,
	}
}

// Error is an error Last.fm answered with.
type Error struct {
	Code    int    `json:"error"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("last.fm error %d: %s", e.Code, e.Message) }

// Last.fm's error codes this client acts on.
const (
	codeAuthFailed       = 4
	codeInvalidSession   = 9
	codeInvalidAPIKey    = 10
	codeOffline          = 11
	codeTokenUnapproved  = 14
	codeTokenExpired     = 15
	codeTemporary        = 16
	codeSuspendedAPIKey  = 26
	codeRateLimit        = 29
	codeInvalidParameter = 6
)

// ErrNotApproved is a token the listener has not approved yet in the
// browser; ask again shortly.
var ErrNotApproved = errors.New("lastfm: waiting for approval in the browser")

// ErrTokenExpired is a token that can no longer be approved: start over.
var ErrTokenExpired = errors.New("lastfm: the approval link expired")

// Sign returns api_sig for params: every name and value but format and
// callback, sorted by name and run together, then the secret, as md5 hex.
func Sign(params url.Values, secret string) string {
	names := make([]string, 0, len(params))
	for k := range params {
		if k == "format" || k == "callback" {
			continue
		}
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, k := range names {
		b.WriteString(k)
		b.WriteString(params.Get(k))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// call makes a signed request and decodes the answer into out.
func (c *Client) call(method string, post bool, params url.Values, out any) error {
	params.Set("method", method)
	params.Set("api_key", c.Key)
	params.Set("api_sig", Sign(params, c.Secret))
	params.Set("format", "json")

	ctx, cancel := context.WithTimeout(context.Background(), c.RequestTimeout)
	defer cancel()
	var req *http.Request
	var err error
	if post {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, c.API, strings.NewReader(params.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.API+"?"+params.Encode(), nil)
	}
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &scrobble.RetryError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &scrobble.RetryError{Err: err}
	}
	var e Error
	if json.Unmarshal(body, &e) == nil && e.Code != 0 {
		return classify(&e, resp)
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return &scrobble.RetryError{Err: fmt.Errorf("last.fm answered %s", resp.Status), After: retryAfter(resp)}
	}
	if resp.StatusCode != http.StatusOK {
		return &scrobble.RefusedError{Reason: "Last.fm answered " + resp.Status + "."}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &scrobble.RetryError{Err: fmt.Errorf("last.fm: unreadable answer: %w", err)}
	}
	return nil
}

func classify(e *Error, resp *http.Response) error {
	switch e.Code {
	case codeInvalidSession, codeAuthFailed:
		return fmt.Errorf("%w: %v", scrobble.ErrAuth, e)
	case codeTokenUnapproved:
		return ErrNotApproved
	case codeTokenExpired:
		return ErrTokenExpired
	case codeOffline, codeTemporary, codeRateLimit:
		return &scrobble.RetryError{Err: e, After: retryAfter(resp)}
	case codeInvalidAPIKey, codeSuspendedAPIKey:
		// The build's key, not the listen: keep the queue and keep trying,
		// so a key put right in a later build sends it all.
		return &scrobble.RetryError{Err: e}
	case codeInvalidParameter:
		return &scrobble.RefusedError{Reason: "Last.fm turned it down: " + e.Message}
	}
	return &scrobble.RetryError{Err: e}
}

func retryAfter(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 0
}

// Token asks for a request token for the desktop sign-in.
func (c *Client) Token() (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := c.call("auth.getToken", false, url.Values{}, &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errors.New("lastfm: no token in the answer")
	}
	return out.Token, nil
}

// AuthURL is the page where the listener approves token.
func (c *Client) AuthURL(token string) string {
	return c.AuthPage + "?" + url.Values{"api_key": {c.Key}, "token": {token}}.Encode()
}

// Session trades an approved token for a session key, and the name of the
// account that approved it. ErrNotApproved means ask again shortly.
func (c *Client) Session(token string) (key, user string, err error) {
	var out struct {
		Session struct {
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"session"`
	}
	if err := c.call("auth.getSession", false, url.Values{"token": {token}}, &out); err != nil {
		return "", "", err
	}
	if out.Session.Key == "" {
		return "", "", errors.New("lastfm: no session in the answer")
	}
	return out.Session.Key, out.Session.Name, nil
}

// Name is the service's name, for the listener.
func (c *Client) Name() string { return "Last.fm" }

// Batch is track.scrobble's limit.
func (c *Client) Batch() int { return 50 }

// Oldest is how far back track.scrobble accepts a timestamp.
func (c *Client) Oldest() time.Duration { return 14 * 24 * time.Hour }

// NowPlaying is track.updateNowPlaying.
func (c *Client) NowPlaying(l scrobble.Listen) error {
	if c.SessionKey == "" {
		return scrobble.ErrAuth
	}
	p := url.Values{"sk": {c.SessionKey}, "artist": {l.Artist()}, "track": {l.Track}}
	if l.Album != "" {
		p.Set("album", l.Album)
	}
	if l.DurationMs > 0 {
		p.Set("duration", strconv.FormatInt(l.DurationMs/1000, 10))
	}
	return c.call("track.updateNowPlaying", true, p, nil)
}

// Submit is track.scrobble, up to 50 at once.
func (c *Client) Submit(ls []scrobble.Listen) ([]scrobble.Refusal, error) {
	if c.SessionKey == "" {
		return nil, scrobble.ErrAuth
	}
	if len(ls) > c.Batch() {
		ls = ls[:c.Batch()]
	}
	p := url.Values{"sk": {c.SessionKey}}
	for i, l := range ls {
		n := "[" + strconv.Itoa(i) + "]"
		p.Set("artist"+n, l.Artist())
		p.Set("track"+n, l.Track)
		p.Set("timestamp"+n, strconv.FormatInt(l.StartedAtMs/1000, 10))
		if l.Album != "" {
			p.Set("album"+n, l.Album)
		}
		if l.DurationMs > 0 {
			p.Set("duration"+n, strconv.FormatInt(l.DurationMs/1000, 10))
		}
	}
	var out struct {
		Scrobbles struct {
			Scrobble json.RawMessage `json:"scrobble"`
		} `json:"scrobbles"`
	}
	if err := c.call("track.scrobble", true, p, &out); err != nil {
		return nil, err
	}
	return refusals(ls, out.Scrobbles.Scrobble), nil
}

type scrobbleResult struct {
	IgnoredMessage struct {
		Code string `json:"code"`
		Text string `json:"#text"`
	} `json:"ignoredMessage"`
}

// refusals reads the per-listen answers, which are an object for one
// listen and a list for more.
func refusals(ls []scrobble.Listen, raw json.RawMessage) []scrobble.Refusal {
	var results []scrobbleResult
	if err := json.Unmarshal(raw, &results); err != nil {
		var one scrobbleResult
		if json.Unmarshal(raw, &one) != nil {
			return nil
		}
		results = []scrobbleResult{one}
	}
	var out []scrobble.Refusal
	for i, r := range results {
		if i >= len(ls) || r.IgnoredMessage.Code == "" || r.IgnoredMessage.Code == "0" {
			continue
		}
		out = append(out, scrobble.Refusal{Key: ls[i].Key, Reason: ignoredReason(r.IgnoredMessage.Code, r.IgnoredMessage.Text)})
	}
	return out
}

// ignoredReason is why Last.fm ignored a scrobble, in a listener's words.
func ignoredReason(code, text string) string {
	switch code {
	case "1":
		return "Last.fm ignored a play: it doesn't accept that artist."
	case "2":
		return "Last.fm ignored a play: it doesn't accept that track."
	case "3":
		return "Last.fm ignored a play: it was too long ago."
	case "4":
		return "Last.fm ignored a play: its time was in the future."
	case "5":
		return "Last.fm ignored a play: the daily limit was reached."
	}
	if text != "" {
		return "Last.fm ignored a play: " + text
	}
	return "Last.fm ignored a play."
}
