package report

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// DefaultBase is the report service (aria.fm-gxdu, docs/bug-reports.md).
const DefaultBase = "https://report.aria.fm"

// The service's limits (aria.fm-report, src/validate.ts LIMITS). Its lengths
// are JavaScript string lengths, UTF-16 code units, and so are these.
const (
	LimitWhatMin    = 10
	LimitWhat       = 5000
	LimitDoing      = 5000
	LimitLog        = 200_000
	LimitPlaying    = 20_000
	LimitScreenshot = 3_000_000 // bytes of PNG; 4,000,000 once in base64
	LimitEmail      = 254
)

// Categories the service accepts, in the order the form offers them.
var Categories = []string{"playback", "library", "signin", "looks", "other"}

var emailShape = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]{1,64}@[A-Za-z0-9-]{1,63}(\.[A-Za-z0-9-]{1,63})+$`)

// Report is one bug report as the listener approved it. Every optional field
// is left out of what is sent when it is empty.
type Report struct {
	Category   string
	What       string
	Doing      string
	Email      string
	Log        string
	Playing    string
	Screenshot []byte // PNG
	System     System
}

// Receipt is the service's answer to a filed report.
type Receipt struct {
	Reference string
	// EmailSaved is false when the report was filed but the address could
	// not be kept with it; the listener is told so.
	EmailSaved bool
}

// FailureKind says why a report was not filed, in the terms the window
// needs to tell the listener what to do next.
type FailureKind int

const (
	FailInvalid     FailureKind = iota // the report breaks a limit; fix and resend
	FailRateLimited                    // too many from this connection; wait a minute
	FailBusy                           // the day's cap is reached; try tomorrow
	FailRejected                       // the service refused it as malformed
	FailServer                         // the service or GitLab failed
	FailNetwork                        // the service could not be reached
)

// Failure is every error Send returns.
type Failure struct {
	Kind FailureKind
	// Field names the part of the report at fault, for FailInvalid.
	Field string
	// RetryAfter is the service's Retry-After, when it sent one.
	RetryAfter time.Duration
	Err        error
}

func (f *Failure) Error() string {
	if f.Err != nil {
		return fmt.Sprintf("report: %s: %v", f.kindName(), f.Err)
	}
	return "report: " + f.kindName()
}

func (f *Failure) Unwrap() error { return f.Err }

func (f *Failure) kindName() string {
	return [...]string{"invalid report", "rate limited", "service busy", "rejected", "server error", "network error"}[f.Kind]
}

// Message is the sentence the listener reads.
func (f *Failure) Message() string {
	switch f.Kind {
	case FailInvalid:
		switch f.Field {
		case "what":
			return fmt.Sprintf("Describe what happened in at least %d characters.", LimitWhatMin)
		case "email":
			return "That email address doesn't look right. Fix it or leave it empty."
		case "category":
			return "Choose what the problem is about."
		case "screenshot":
			return "The screenshot is too large to send."
		}
		return "Part of this report is too long to send."
	case FailRateLimited:
		return "Too many reports from this connection just now. Try again in a minute."
	case FailBusy:
		return "The report service has taken all the reports it can for today. Try again tomorrow."
	case FailRejected:
		return "The report service refused this report. Try sending it without the attachments."
	case FailServer:
		return "The report service had a problem filing this. Try again in a few minutes."
	default:
		return "Couldn't reach the report service. Check your connection and try again."
	}
}

// Client sends reports to the service.
type Client struct {
	Base string       // DefaultBase when empty
	HTTP *http.Client // a client with a 30 s timeout when nil
}

type wireReport struct {
	V          int    `json:"v"`
	Category   string `json:"category"`
	What       string `json:"what"`
	Doing      string `json:"doing,omitempty"`
	Email      string `json:"email,omitempty"`
	Log        string `json:"log,omitempty"`
	Playing    string `json:"playing,omitempty"`
	Screenshot string `json:"screenshot,omitempty"`
	System     System `json:"system"`
}

// Send checks r against the service's limits, does the proof of work and
// files it. Every error is a *Failure. It blocks for the work and the round
// trips, so it never runs on the window's thread.
func (c Client) Send(ctx context.Context, r Report) (Receipt, error) {
	w, err := prepare(r)
	if err != nil {
		return Receipt{}, err
	}
	body, err := json.Marshal(w)
	if err != nil {
		return Receipt{}, &Failure{Kind: FailInvalid, Err: err}
	}
	// A challenge spent or expired while the work ran (a slow machine, a
	// sleep) is worth one fresh try; a second refusal is the service's.
	for attempt := 0; ; attempt++ {
		rec, err := c.sendOnce(ctx, body)
		var f *Failure
		if attempt == 0 && errors.As(err, &f) && f.Kind == FailServer && errors.Is(f.Err, errChallenge) {
			continue
		}
		return rec, err
	}
}

var errChallenge = errors.New("challenge refused")

func prepare(r Report) (wireReport, error) {
	invalid := func(field string) error { return &Failure{Kind: FailInvalid, Field: field} }
	ok := false
	for _, c := range Categories {
		ok = ok || r.Category == c
	}
	if !ok {
		return wireReport{}, invalid("category")
	}
	w := wireReport{V: 1, Category: r.Category, System: CleanSystem(r.System)}
	w.What = strings.TrimSpace(r.What)
	if n := units(w.What); n < LimitWhatMin || n > LimitWhat {
		return wireReport{}, invalid("what")
	}
	w.Doing = strings.TrimSpace(r.Doing)
	if units(w.Doing) > LimitDoing {
		return wireReport{}, invalid("doing")
	}
	w.Email = strings.TrimSpace(r.Email)
	if w.Email != "" && (len(w.Email) > LimitEmail || !emailShape.MatchString(w.Email)) {
		return wireReport{}, invalid("email")
	}
	w.Playing = strings.TrimSpace(r.Playing)
	if units(w.Playing) > LimitPlaying {
		return wireReport{}, invalid("playing")
	}
	w.Log = trimLog(r.Log, LimitLog)
	if len(r.Screenshot) > 0 {
		if len(r.Screenshot) > LimitScreenshot {
			return wireReport{}, invalid("screenshot")
		}
		w.Screenshot = base64.StdEncoding.EncodeToString(r.Screenshot)
	}
	return w, nil
}

// units is a string's length as JavaScript counts it.
func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// trimLog keeps the end of a log within max bytes (bytes are never fewer
// than UTF-16 units, so the service's count fits too), starting on a line.
func trimLog(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	s = s[len(s)-max:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func (c Client) sendOnce(ctx context.Context, report []byte) (Receipt, error) {
	var ch struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/challenge", nil, http.StatusOK, &ch); err != nil {
		return Receipt{}, err
	}
	nonce, err := Solve(ctx, ch.Challenge, ch.Difficulty)
	if err != nil {
		if ctx.Err() != nil {
			return Receipt{}, &Failure{Kind: FailNetwork, Err: err}
		}
		return Receipt{}, &Failure{Kind: FailServer, Err: err}
	}
	body, err := json.Marshal(struct {
		Challenge string          `json:"challenge"`
		Nonce     string          `json:"nonce"`
		Report    json.RawMessage `json:"report"`
	}{ch.Challenge, nonce, report})
	if err != nil {
		return Receipt{}, &Failure{Kind: FailInvalid, Err: err}
	}
	var res struct {
		Reference  string `json:"reference"`
		EmailSaved *bool  `json:"emailSaved"`
	}
	if err := c.call(ctx, http.MethodPost, "/v1/reports", body, http.StatusCreated, &res); err != nil {
		return Receipt{}, err
	}
	if res.Reference == "" {
		return Receipt{}, &Failure{Kind: FailServer, Err: errors.New("no reference in the answer")}
	}
	return Receipt{Reference: res.Reference, EmailSaved: res.EmailSaved == nil || *res.EmailSaved}, nil
}

// call does one request and decodes a want-status answer into out. Any other
// status becomes a Failure; the body is read only as far as an error code,
// so a block page from Cloudflare classifies by its status alone.
func (c Client) call(ctx context.Context, method, path string, body []byte, want int, out any) error {
	base := c.Base
	if base == "" {
		base = DefaultBase
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, rd)
	if err != nil {
		return &Failure{Kind: FailNetwork, Err: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return &Failure{Kind: FailNetwork, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return &Failure{Kind: FailNetwork, Err: err}
	}
	if resp.StatusCode == want {
		if err := json.Unmarshal(data, out); err != nil {
			return &Failure{Kind: FailServer, Err: fmt.Errorf("unreadable answer: %w", err)}
		}
		return nil
	}
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(data, &e)
	f := &Failure{Err: fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, e.Error)}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		f.RetryAfter = time.Duration(s) * time.Second
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		f.Kind = FailRateLimited
	case resp.StatusCode == http.StatusServiceUnavailable && e.Error == "busy":
		f.Kind = FailBusy
	case resp.StatusCode == http.StatusForbidden && strings.HasPrefix(e.Error, "challenge_"):
		f.Kind = FailServer
		f.Err = fmt.Errorf("%w: %s", errChallenge, e.Error)
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusRequestEntityTooLarge || resp.StatusCode == http.StatusUnsupportedMediaType:
		f.Kind = FailRejected
	default:
		f.Kind = FailServer
	}
	return f
}
