package imgproxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// rtFunc adapts a function to http.RoundTripper.
type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func resp(status int, ctype, body string) *http.Response {
	h := make(http.Header)
	if ctype != "" {
		h.Set("Content-Type", ctype)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// testDomains stand in for a provider's declared network domains.
var testDomains = []string{".img.example", "cdn.example.org"}

// newTestService builds a Service with a disk cache in a temp dir and a stub
// transport that records hits.
func newTestService(t *testing.T, rt http.RoundTripper) *Service {
	t.Helper()
	return &Service{dir: t.TempDir(), domains: testDomains, http: &http.Client{Transport: rt}}
}

func do(s *Service, rawURL string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/?u="+url.QueryEscape(rawURL), nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestServeHTTP_AllowedHostCachesAfterFirstFetch(t *testing.T) {
	var hits int32
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return resp(200, "image/png", "PNGBYTES"), nil
	}))
	const raw = "https://i.img.example/image/abc123"

	rec := do(s, raw)
	if rec.Code != 200 {
		t.Fatalf("first request code = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "PNGBYTES" {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=") {
		t.Errorf("Cache-Control = %q, want a max-age", cc)
	}

	// Second request must be served from disk — no second upstream fetch.
	rec2 := do(s, raw)
	if rec2.Code != 200 || rec2.Body.String() != "PNGBYTES" {
		t.Fatalf("second request code=%d body=%q", rec2.Code, rec2.Body.String())
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("upstream hit %d times, want 1 (disk cache miss)", n)
	}
}

func TestServeHTTP_DisallowedHostRedirects(t *testing.T) {
	var hits int32
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return resp(200, "image/png", "X"), nil
	}))
	const raw = "https://evil.example.com/steal"

	rec := do(s, raw)
	if rec.Code != http.StatusFound {
		t.Fatalf("code = %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != raw {
		t.Errorf("Location = %q, want %q", loc, raw)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Errorf("upstream was fetched %d times for a disallowed host, want 0 (SSRF guard)", n)
	}
}

func TestServeHTTP_UpstreamErrorFallsBackToRedirect(t *testing.T) {
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		return resp(503, "", "down"), nil
	}))
	const raw = "https://i.img.example/image/broken"

	rec := do(s, raw)
	if rec.Code != http.StatusFound {
		t.Fatalf("code = %d, want 302 (fallback to direct load)", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != raw {
		t.Errorf("Location = %q, want %q", loc, raw)
	}
}

func TestServeHTTP_MissingOrBadURL(t *testing.T) {
	s := newTestService(t, rtFunc(func(*http.Request) (*http.Response, error) {
		return resp(200, "image/png", "X"), nil
	}))
	// Missing u.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing u: code = %d, want 400", rec.Code)
	}
	// Non-http scheme.
	rec = do(s, "file:///etc/passwd")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("file scheme: code = %d, want 400", rec.Code)
	}
	// Host-less http URL must not become an open redirect (aria.fm-sh6):
	// reject it rather than 302 to a target with no host.
	rec = do(s, "http:///just/a/path")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("host-less url: code = %d, want 400 (no redirect)", rec.Code)
	}
}

func TestHostAllowed(t *testing.T) {
	s := &Service{domains: testDomains}
	cases := map[string]bool{
		"i.img.example":        true,
		"img.example":          true, // a leading "." covers the bare name too
		"deep.i.img.example":   true,
		"i.img.example:443":    true,
		"cdn.example.org":      true,
		"x.cdn.example.org":    false, // exact domain: no subdomains
		"evil.com":             false,
		"img.example.evil.com": false,
		"notimg.example":       false,
		"[::1]:443":            false,
	}
	for host, want := range cases {
		if got := s.hostAllowed(host); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

// The policy derives its img-src hosts from this, so the two cannot drift.
// What matters is not the string shape but the correspondence: every host the
// proxy will fetch — and therefore every host it can 302 a browser to — has a
// source expression that covers it. A host allowed here but not named there
// has a fallback that CSP blocks exactly when it fires (aria.fm-9mnj).
func TestCSPSourcesCoverEveryAllowedHost(t *testing.T) {
	s := &Service{domains: testDomains}
	srcs := s.CSPSources()
	want := []string{"https://img.example", "https://*.img.example", "https://cdn.example.org"}
	if !slices.Equal(srcs, want) {
		t.Fatalf("CSPSources = %v, want %v", srcs, want)
	}
	// Every host the proxy serves is covered by some source.
	for _, h := range []string{"img.example", "i.img.example", "cdn.example.org"} {
		if !s.hostAllowed(h) {
			t.Fatalf("%q should be served", h)
		}
		covered := false
		for _, src := range srcs {
			if src == "https://"+h || (strings.HasPrefix(src, "https://*.") && strings.HasSuffix(h, strings.TrimPrefix(src, "https://*"))) {
				covered = true
			}
		}
		if !covered {
			t.Errorf("the proxy fetches %q but no source covers it: %v", h, srcs)
		}
	}
}

// Every expression must be one a browser will parse as a host source. A
// malformed one can invalidate the directive it sits in, which fails open on
// the whole of img-src rather than on one host.
func TestCSPSourcesAreWellFormed(t *testing.T) {
	s := &Service{domains: testDomains}
	for _, src := range s.CSPSources() {
		if !strings.HasPrefix(src, "https://") {
			t.Errorf("%q is not an https host source", src)
		}
		if strings.ContainsAny(src, " ;,'\"") {
			t.Errorf("%q carries a character that would break the directive", src)
		}
		if strings.Count(src, "*") > 1 || (strings.Contains(src, "*") && !strings.HasPrefix(src, "https://*.")) {
			t.Errorf("%q: CSP allows one leading wildcard label only", src)
		}
	}
}

// The client New builds is the SDK's safe transport (aria.fm-hl3n.4): even a
// URL that passes the host check is refused when it isn't https, and a
// declared name that resolves to a private address is never dialed. Nothing
// here needs the network: the refusals happen before or at DNS.
func TestNewFetchesOnlyThroughTheSafeTransport(t *testing.T) {
	s := New("", []string{"localhost.test", ".img.example"})
	for _, raw := range []string{
		"http://i.img.example/x", // not https
		"https://evil.example/x", // undeclared
		"https://127.0.0.1/x",    // IP literal
	} {
		if _, _, err := s.fetch(context.Background(), raw); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s: want a refusal, got %v", raw, err)
		}
	}
	if len(s.CSPSources()) == 0 {
		t.Error("New dropped its domains")
	}
}
