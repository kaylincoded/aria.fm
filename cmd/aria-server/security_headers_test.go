package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kataras/iris/v12"

	"aria.fm/internal/imgproxy"
)

// The policy is shipped report-only at full strictness on purpose: the stage
// exists to find what a strict policy breaks, and one pre-relaxed to avoid
// reports finds nothing (aria.fm-3mqe).

func TestCandidateCSPBindsTheSocketToTheActualAddress(t *testing.T) {
	// The allowlist must follow the bound address, or a probe on a scratch
	// port tests a policy that names the wrong socket.
	got := candidateCSP("127.0.0.1:34199", "", testImgSources)
	if !strings.Contains(got, "connect-src 'self' ws://127.0.0.1:34199") {
		t.Fatalf("connect-src does not name the bound socket:\n%s", got)
	}
	if strings.Contains(got, "34115") {
		t.Error("the policy hardcodes the default port")
	}
}

func TestCandidateCSPDeniesByDefault(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115", "", testImgSources)
	for _, want := range []string{
		"default-src 'none'",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
		"form-action 'none'",
		"worker-src 'none'",
		"media-src 'none'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// Contract C-6 forbids relaxing the policy to make the existing bundle load.
// These are the two tokens that would do it, and the one-token fix is exactly
// what will be tempting when style-src starts reporting.
func TestCandidateCSPCarriesNoUnsafeTokens(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115", "", testImgSources)
	for _, forbidden := range []string{"unsafe-inline", "unsafe-eval", "unsafe-hashes"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("policy contains %q — fix the bundle, not the policy", forbidden)
		}
	}
}

// Without a sink the report-only stage collects nothing, which makes the
// whole stage decorative.
func TestCandidateCSPReportsSomewhere(t *testing.T) {
	if !strings.Contains(candidateCSP("127.0.0.1:34115", "", testImgSources), "report-uri "+cspReportRoute) {
		t.Fatal("no report-uri; report-only would collect nothing")
	}
}

// Enforcing, not report-only. Both of the violations the report-only stage
// found are fixed rather than exempted (aria.fm-x1a1, aria.fm-9mnj), and the
// flip rests on two clean sweeps over every content surface. Slipping back to
// report-only would leave a policy that looks identical in a header dump and
// blocks nothing at all (aria.fm-isye).
func TestSecurityHeadersEnforce(t *testing.T) {
	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115", testImgSources))
	app.Get("/", func(ctx iris.Context) { ctx.WriteString("ok") })
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/", nil))

	if got := w.Header().Get("Content-Security-Policy"); got == "" {
		t.Fatal("no enforcing header")
	}
	if got := w.Header().Get("Content-Security-Policy-Report-Only"); got != "" {
		t.Fatalf("shipped report-only, which blocks nothing: %q", got)
	}
	// Enforcing still reports. Losing the sink would make a regression on a
	// surface no sweep covers invisible until a user noticed.
	if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "report-uri") {
		t.Error("enforcing policy carries no report-uri")
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
}

// UseRouter runs above the router, so a 404 gets the headers too. A policy
// that only covers matched routes leaves the error pages uncovered.
func TestSecurityHeadersCoverA404(t *testing.T) {
	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115", testImgSources))
	app.Get("/", func(ctx iris.Context) { ctx.WriteString("ok") })
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/nope", nil))

	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("a 404 was served with no policy")
	}
}

// The nonce is what lets style-src stay strict instead of taking the
// 'unsafe-inline' shortcut C-6 forbids (aria.fm-x1a1).
func TestCandidateCSPCarriesTheNonce(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115", "abc123", testImgSources)
	if !strings.Contains(got, "script-src 'self' 'nonce-abc123'") {
		t.Errorf("script-src does not carry the nonce:\n%s", got)
	}
	if !strings.Contains(got, "style-src 'self' 'nonce-abc123'") {
		t.Errorf("style-src does not carry the nonce:\n%s", got)
	}
	// Adding a nonce must not smuggle the relaxation back in.
	if strings.Contains(got, "unsafe-inline") {
		t.Error("policy carries 'unsafe-inline'")
	}
}

// An empty nonce must not produce 'nonce-' — a malformed source expression
// that a browser may treat as unparseable, taking the whole directive with it.
func TestCandidateCSPOmitsAnEmptyNonce(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115", "", testImgSources)
	if strings.Contains(got, "nonce-") {
		t.Fatalf("empty nonce produced a source expression:\n%s", got)
	}
	if !strings.Contains(got, "script-src 'self'") {
		t.Errorf("script-src lost its host source:\n%s", got)
	}
}

// Nonces must be unpredictable and per-request. A value reused across
// requests is worth nothing: it ships in a header the page can read, so an
// injected script could carry it.
func TestNoncesAreUniquePerCall(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		n := newNonce()
		if n == "" {
			t.Fatal("newNonce returned empty")
		}
		if len(n) < 16 {
			t.Fatalf("nonce %q is too short to be unguessable", n)
		}
		if seen[n] {
			t.Fatalf("nonce %q repeated within 200 calls", n)
		}
		seen[n] = true
	}
}

// The header middleware and the document must agree, or the inline script is
// refused and the app comes up with no __webpack_nonce__ at all.
func TestServedIndexNonceMatchesTheHeader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"),
		[]byte(`<script nonce="`+noncePlaceholder+`">window.__webpack_nonce__="`+noncePlaceholder+`";</script>`), 0o644); err != nil {
		t.Fatal(err)
	}

	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115", testImgSources))
	app.Get("/", serveIndex(os.DirFS(dir)))
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/", nil))

	policy := w.Header().Get("Content-Security-Policy")
	body := w.Body.String()

	if strings.Contains(body, noncePlaceholder) {
		t.Fatal("the placeholder was served verbatim — no substitution happened")
	}
	m := regexp.MustCompile(`nonce="([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no nonce attribute in the served document:\n%s", body)
	}
	if !strings.Contains(policy, "'nonce-"+m[1]+"'") {
		t.Fatalf("document nonce %q is not in the policy:\n%s", m[1], policy)
	}
}

// Two requests must not share a nonce.
func TestServedIndexNonceChangesPerRequest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"),
		[]byte(`<script nonce="`+noncePlaceholder+`"></script>`), 0o644); err != nil {
		t.Fatal(err)
	}
	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115", testImgSources))
	app.Get("/", serveIndex(os.DirFS(dir)))
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	get := func() string {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/", nil))
		return regexp.MustCompile(`nonce="([^"]+)"`).FindStringSubmatch(w.Body.String())[1]
	}
	if a, b := get(), get(); a == b {
		t.Fatalf("two requests shared the nonce %q", a)
	}
}

// A cached document would carry a nonce the next policy no longer names.
func TestServedIndexIsNotCacheable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115", testImgSources))
	app.Get("/", serveIndex(os.DirFS(dir)))
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/", nil))
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

// img-src has to name every host the /img proxy can bounce to, because the
// proxy answers anything it cannot serve with a 302 to the original URL and
// CSP matches the source list against the TARGET of a redirect. A host the
// proxy will fetch but the policy does not name has a fallback that is
// blocked exactly when it fires — which, under an enforcing policy, is no
// cover at all on every page the moment the proxy has a bad day.
//
// The policy takes these from the proxy (imgproxy.Service.CSPSources) rather
// than repeating them, so this asserts they all reach the policy.
func TestCandidateCSPNamesEveryProxyFallbackHost(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115", "", testImgSources)
	sources := testImgSources
	if len(sources) == 0 {
		t.Fatal("the proxy allows no hosts at all — either it stopped proxying or CSPSources broke")
	}
	for _, src := range sources {
		if !strings.Contains(got, src) {
			t.Errorf("img-src does not name %q, which the proxy will redirect to", src)
		}
	}
	if !strings.Contains(got, "img-src 'self' ") {
		t.Error("img-src no longer starts from 'self'; the proxy's own same-origin responses need it")
	}
}

// testImgSources stands in for the image proxy's sources.
var testImgSources = imgproxy.New("", []string{".img.example"}).CSPSources()
