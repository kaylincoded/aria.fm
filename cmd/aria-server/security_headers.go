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
// Shipped REPORT-ONLY first, and deliberately at full strictness: the point of
// the report-only stage is to find what a strict policy would break, and a
// policy pre-relaxed to avoid reports would find nothing. Every directive here
// is what the evidence says the bundle can already satisfy — the built bundle
// has no eval, no new Function, no WebAssembly, no Worker, no inline script,
// and all five fonts are self-hosted under /assets (aria.fm-3mqe).
//
// Two directives are expected to produce reports, and that is why they are
// written strict rather than guessed generous:
//
//   - style-src: react-style-singleton, three deps deep behind Radix's dialog
//     scroll-lock, appends an un-nonced <style> on every dialog open. Widening
//     this to 'unsafe-inline' is the relaxation contract C-6 forbids by name;
//     the fix is a nonce or dropping the scroll-lock (aria.fm-x1a1).
//   - img-src: every cover goes through the same-origin /img proxy, but that
//     proxy 302s a non-allowlisted host to the original URL, and one sink
//     (StationPage's station.image_url) loads a remote host directly. Whether
//     CSP matches a source list against the TARGET of a redirect decides
//     whether 'self' is sufficient (aria.fm-9mnj).
//
// connect-src names the socket explicitly rather than trusting that 'self'
// covers ws:// — it may, and the explicit form costs nothing to be sure.
func candidateCSP(addr, nonce string) string {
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
		"img-src 'self'",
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
func securityHeaders(addr string) iris.Handler {
	return func(ctx iris.Context) {
		// One nonce per request, generated here and handed to the index
		// handler through the context so the document and the header cannot
		// disagree about it.
		nonce := newNonce()
		ctx.Values().Set(nonceContextKey, nonce)
		policy := candidateCSP(addr, nonce)

		h := ctx.ResponseWriter().Header()
		// REPORT-ONLY: the browser reports violations and blocks nothing.
		// Flipping to Content-Security-Policy is a separate, evidence-led
		// decision (aria.fm-isye), not a rename.
		h.Set("Content-Security-Policy-Report-Only", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		ctx.Next()
	}
}
