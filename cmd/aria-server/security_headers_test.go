package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kataras/iris/v12"
)

// The policy is shipped report-only at full strictness on purpose: the stage
// exists to find what a strict policy breaks, and one pre-relaxed to avoid
// reports finds nothing (aria.fm-3mqe).

func TestCandidateCSPBindsTheSocketToTheActualAddress(t *testing.T) {
	// The allowlist must follow the bound address, or a probe on a scratch
	// port tests a policy that names the wrong socket.
	got := candidateCSP("127.0.0.1:34199")
	if !strings.Contains(got, "connect-src 'self' ws://127.0.0.1:34199") {
		t.Fatalf("connect-src does not name the bound socket:\n%s", got)
	}
	if strings.Contains(got, "34115") {
		t.Error("the policy hardcodes the default port")
	}
}

func TestCandidateCSPDeniesByDefault(t *testing.T) {
	got := candidateCSP("127.0.0.1:34115")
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
	got := candidateCSP("127.0.0.1:34115")
	for _, forbidden := range []string{"unsafe-inline", "unsafe-eval", "unsafe-hashes"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("policy contains %q — fix the bundle, not the policy", forbidden)
		}
	}
}

// Without a sink the report-only stage collects nothing, which makes the
// whole stage decorative.
func TestCandidateCSPReportsSomewhere(t *testing.T) {
	if !strings.Contains(candidateCSP("127.0.0.1:34115"), "report-uri "+cspReportRoute) {
		t.Fatal("no report-uri; report-only would collect nothing")
	}
}

// Report-only, not enforcing. The flip is an evidence-led decision
// (aria.fm-isye), and shipping it enforcing by accident would break the app
// for the style-src injection that is known to be there.
func TestSecurityHeadersShipReportOnly(t *testing.T) {
	app := iris.New()
	app.UseRouter(securityHeaders("127.0.0.1:34115"))
	app.Get("/", func(ctx iris.Context) { ctx.WriteString("ok") })
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/", nil))

	if got := w.Header().Get("Content-Security-Policy-Report-Only"); got == "" {
		t.Fatal("no report-only header")
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "" {
		t.Fatalf("shipped an ENFORCING policy: %q", got)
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
	app.UseRouter(securityHeaders("127.0.0.1:34115"))
	app.Get("/", func(ctx iris.Context) { ctx.WriteString("ok") })
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:34115/nope", nil))

	if w.Header().Get("Content-Security-Policy-Report-Only") == "" {
		t.Fatal("a 404 was served with no policy")
	}
}
