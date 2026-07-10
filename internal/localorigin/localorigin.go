// Package localorigin holds the same-origin policy for the aria-server local
// HTTP+WebSocket surface. The server binds loopback, but loopback binding only
// stops remote attackers — any web page in a browser on the same machine can
// still issue cross-origin requests to 127.0.0.1. This policy rejects those,
// closing the CSRF/DNS-rebinding hole on the state-changing /api surface and
// the /ws event stream.
package localorigin

import (
	"net/http"
	"net/url"
	"strings"
)

// Allowed reports whether a request may proceed under the local-server
// same-origin policy.
//
// An absent Origin header is allowed: browsers always send Origin on the
// cross-origin (and same-origin POST) requests we care about, so an empty
// Origin means a non-browser client — curl, a health check, or the packaged
// shell — which cannot be driven by a malicious web page.
//
// A present Origin must have a host (host:port) matching one of allowedHosts
// case-insensitively; anything else is rejected.
func Allowed(r *http.Request, allowedHosts ...string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	for _, h := range allowedHosts {
		if strings.EqualFold(u.Host, h) {
			return true
		}
	}
	return false
}
