package imgproxy

import (
	"context"
	"io"
	"net/http"
	"strings"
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

// The client New builds is the SDK's safe transport (aria.fm-hl3n.4): non-https
// URLs and private addresses are refused before or at DNS, so this needs no
// network.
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
	if len(s.domains) == 0 {
		t.Error("New dropped its domains")
	}
}
