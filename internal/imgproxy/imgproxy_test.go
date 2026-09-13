package imgproxy

import (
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

// newTestService builds a Service with a disk cache in a temp dir and a stub
// transport that records hits.
func newTestService(t *testing.T, rt http.RoundTripper) *Service {
	t.Helper()
	return &Service{dir: t.TempDir(), http: &http.Client{Transport: rt}}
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
	const raw = "https://i.scdn.co/image/abc123"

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
	const raw = "https://i.scdn.co/image/broken"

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
	cases := map[string]bool{
		"i.scdn.co":                   true,
		"mosaic.scdn.co":              true,
		"image-cdn-ak.spotifycdn.com": true,
		"i.scdn.co:443":               true,
		"evil.com":                    false,
		"scdn.co.evil.com":            false,
		"notspotifycdn.com":           false,
	}
	for host, want := range cases {
		if got := hostAllowed(host); got != want {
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
	srcs := CSPSources()
	if len(srcs) != len(allowedHostSuffixes) {
		t.Fatalf("%d source(s) for %d allowed suffix(es) — one of them is unrepresented",
			len(srcs), len(allowedHostSuffixes))
	}

	for _, suf := range allowedHostSuffixes {
		// A host the proxy would actually serve, built from the suffix itself
		// so this keeps working when the list changes.
		host := "i" + suf
		if !hostAllowed(host) {
			t.Fatalf("%q is built from the allowlist but hostAllowed says no", host)
		}
		want := "https://*" + suf
		if !slices.Contains(srcs, want) {
			t.Errorf("the proxy fetches %q but no source expression %q covers it:\n%v",
				host, want, srcs)
		}
	}
}

// Every expression must be one a browser will parse as a host source: scheme,
// wildcard label, dot, name. A malformed one can invalidate the directive it
// sits in, which fails open on the whole of img-src rather than on one host.
func TestCSPSourcesAreWellFormed(t *testing.T) {
	for _, src := range CSPSources() {
		if !strings.HasPrefix(src, "https://*.") {
			t.Errorf("%q is not a wildcard https host source", src)
		}
		if strings.ContainsAny(src, " ;,'\"") {
			t.Errorf("%q carries a character that would break the directive", src)
		}
		if strings.Count(src, "*") != 1 {
			t.Errorf("%q has more than one wildcard; CSP allows one leading label", src)
		}
	}
}
