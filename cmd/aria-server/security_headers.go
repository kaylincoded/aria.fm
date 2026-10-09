package main

import (
	"strings"

	"github.com/kataras/iris/v12"
)

// cspReportRoute is where a browser posts what the policy would have blocked.
// Must match the sink registered in main (aria.fm-xix5).
const cspReportRoute = "/csp-report"

// candidateCSP builds the Content-Security-Policy for a server bound to addr.
// Enforcing since aria.fm-isye. report-uri stays so a regression on a surface
// no sweep covers still gets reported. connect-src names the socket rather
// than trusting that 'self' covers ws://.
func candidateCSP(addr, nonce string, imgSources []string) string {
	ws := "ws://" + addr
	// The nonce lets style-src stay strict: react-style-singleton (behind
	// Radix's dialog scroll-lock) injects a <style> on every dialog open, and
	// contract C-6 forbids 'unsafe-inline' (aria.fm-x1a1).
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
		// 'self' is not sufficient: the /img proxy answers anything it cannot
		// serve with a 302 to the original CDN URL, and CSP matches the
		// redirect TARGET (measured in frontend/e2e/csp-redirect.spec.ts;
		// reports name the pre-redirect URL). Hosts come from the proxy's own
		// allowlist so the two cannot drift. A new image host belongs in the
		// proxy, not in this line (aria.fm-9mnj).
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
// Registered with UseRouter so it covers every route and 404s. It does NOT
// cover /ws (diverted by WrapRouter), which is fine: CSP does not govern
// socket upgrades. imgSources come from imgproxy.Service.CSPSources.
func securityHeaders(addr string, imgSources []string) iris.Handler {
	return func(ctx iris.Context) {
		// Handed to the index handler through the context so the document and
		// the header cannot disagree.
		nonce := newNonce()
		ctx.Values().Set(nonceContextKey, nonce)
		policy := candidateCSP(addr, nonce, imgSources)

		h := ctx.ResponseWriter().Header()
		// Enforcing, not report-only (aria.fm-isye).
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		ctx.Next()
	}
}
