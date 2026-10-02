package main

import (
	"strings"

	"github.com/kataras/iris/v12"
)

// cspReportRoute is where a browser posts what the policy would have blocked.
// Must match the sink registered in main (aria.fm-xix5).
const cspReportRoute = "/csp-report"

// candidateCSP builds the Content-Security-Policy for a server bound to addr.
//
// ENFORCING since aria.fm-isye. It shipped report-only first and at full
// strictness, because the point of that stage is to find what a strict policy
// would break and a policy pre-relaxed to avoid reports would find nothing.
// Both things it found are fixed rather than exempted:
//
//   - style-src: react-style-singleton, three deps behind Radix's dialog
//     scroll-lock, appended an un-nonced <style> on every dialog open. Fixed
//     with a per-request nonce, not with 'unsafe-inline' — the one relaxation
//     contract C-6 forbids by name (aria.fm-x1a1).
//   - img-src: the /img proxy's 302 fallback lands on a host 'self' does not
//     cover, so every cover would have been blocked the moment the proxy could
//     not serve. Fixed by naming the hosts the proxy can bounce to, derived
//     from its own allowlist (aria.fm-9mnj).
//
// The flip rests on two sweeps over every content surface, one fixture-backed
// and one against a real signed-in session, both clean: artifacts/csp-sweep-*.
// report-uri stays — enforcing mode still reports what it blocks, and that is
// how a regression on a surface no sweep covers would surface.
//
// The two directives that earned their strictness the hard way:
//
//   - style-src: carries a nonce, never 'unsafe-inline'. The one-token fix is
//     exactly what will be tempting the next time a dependency injects a
//     style; it is forbidden by contract C-6 and asserted against in tests and
//     in the surface probe.
//   - img-src: see the directive itself. The answer was measured, not reasoned
//     about, and it is not 'self'.
//
// connect-src names the socket explicitly rather than trusting that 'self'
// covers ws:// — it may, and the explicit form costs nothing to be sure.
func candidateCSP(addr, nonce string, imgSources []string) string {
	ws := "ws://" + addr
	// The nonce is what lets style-src stay strict. react-style-singleton
	// injects a <style> on every dialog open; labelling it is the fix, and
	// 'unsafe-inline' is the one contract C-6 forbids by name.
	script := "script-src 'self'"
	style := "style-src 'self'"
	if nonce != "" {
		script += " 'nonce-" + nonce + "'"
		style += " 'nonce-" + nonce + "'"
	}
	directives := []string{
		// Everything not named below is denied.
		"default-src 'none'",
		script,
		style,
		// 'self' is not sufficient, and the reason is a redirect.
		//
		// Every cover goes through the same-origin /img proxy, which answers
		// anything it will not or cannot serve with a 302 to the original CDN
		// URL — a non-allowlisted host, an upstream error, an offline machine
		// (internal/imgproxy). CSP matches a source list against the TARGET of
		// a redirect, not against the URL the page asked for: measured in
		// frontend/e2e/csp-redirect.spec.ts, where a same-origin /img request
		// that 302s away violates img-src 'self' and is reported with the
		// PRE-redirect URL. So a violation report names /img and cannot tell
		// you which host to allow, which is also why the report-only stage
		// never made this obvious.
		//
		// The consequence, had this shipped as 'self': the fallback that
		// exists so an image still appears when the proxy fails would be
		// blocked precisely when it fires. Not a degraded cover — no cover,
		// app-wide, exactly when the network is already having a bad day.
		//
		// The hosts come from the proxy's own allowlist rather than being
		// repeated here, so the two cannot drift: a host the proxy learns to
		// serve is named here by construction, and one it forgets stops being
		// allowed. Images only — no script, frame or connect implication.
		//
		// An image on any other host is blocked, and that is deliberate. The
		// sweep found none on a real account (artifacts/csp-sweep-live-*.txt);
		// if one ever appears — a profile avatar hosted off Spotify is the
		// plausible case — the fix is to teach the proxy that host, not to
		// widen this line (aria.fm-9mnj).
		"img-src 'self' " + strings.Join(imgSources, " "),
		"font-src 'self'",
		"connect-src 'self' " + ws,
		"media-src 'none'",
		"worker-src 'none'",
		"object-src 'none'",
		// A <base> tag could re-point every relative URL on the page.
		"base-uri 'none'",
		// Nothing may frame this app, and it frames nothing.
		"frame-src 'none'",
		"frame-ancestors 'none'",
		// The app posts no forms; a form action would be an exfiltration path.
		"form-action 'none'",
		"report-uri " + cspReportRoute,
	}
	return strings.Join(directives, "; ")
}

// securityHeaders sets the policy and two headers that cost nothing and close
// real gaps: nosniff stops a response being reinterpreted as script, and a
// no-referrer policy keeps local URLs out of any outbound request's Referer.
//
// Registered with UseRouter so it runs above the router and therefore covers
// the static frontend, /img, /health, /api and 404s alike. It does NOT cover
// /ws, which is diverted by WrapRouter before the router runs — correct, since
// CSP governs documents and workers, not socket upgrades.
//
// imgSources are the image proxy's own host sources (imgproxy.Service.CSPSources),
// passed in so the policy and the proxy cannot drift.
func securityHeaders(addr string, imgSources []string) iris.Handler {
	return func(ctx iris.Context) {
		// One nonce per request, generated here and handed to the index
		// handler through the context so the document and the header cannot
		// disagree about it.
		nonce := newNonce()
		ctx.Values().Set(nonceContextKey, nonce)
		policy := candidateCSP(addr, nonce, imgSources)

		h := ctx.ResponseWriter().Header()
		// ENFORCING: the browser blocks what the policy does not allow, and
		// still posts a report to report-uri when it does. Flipped on the
		// evidence of two clean sweeps, not on the policy looking right
		// (aria.fm-isye).
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		ctx.Next()
	}
}
