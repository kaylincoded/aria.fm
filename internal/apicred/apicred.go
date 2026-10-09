// Package apicred is the per-launch credential every caller of the core's
// /api and /ws must present (aria.fm-hl3n.6). originGuard stops cross-site
// browser requests but passes any local program that sends no Origin header.
//
// The Electron shell mints a random credential per launch and hands it to the
// sidecar in its environment (never argv, which is world-readable) and to its
// renderer over IPC. /api requests carry it as "Authorization: Bearer <cred>";
// the WebSocket, which can't set headers from a browser, offers it as a
// subprotocol.
//
// It is not derived from the shell secret: /health?nonce= is an HMAC oracle
// for that secret (internal/shellauth). Unsandboxed code running as the same
// user can still read /proc/<pid>/environ; what this stops is sandboxed apps
// with loopback access, containers on the host network, and other users on a
// shared machine.
package apicred

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// EnvVar carries the credential to the sidecar. The shell sets it; tooling
// (probe-surface.sh, the e2e harness) sets it the same way.
const EnvVar = "ARIA_API_CREDENTIAL"

// Protocol is the WebSocket subprotocol the server selects. Clients offer it
// alongside ProtocolPrefix+credential; the credential-bearing one is never
// echoed back.
const Protocol = "aria.fm.v1"

// ProtocolPrefix marks the subprotocol that carries the credential.
const ProtocolPrefix = "aria.fm.credential."

// A credential is at least 128 bits, hex-encoded.
var format = regexp.MustCompile(`^[0-9a-f]{32,128}$`)

// Load returns the credential from the environment, or mints a fresh one
// when none was given (a hand-started dev server). minted tells the caller
// it has to show the dev URL, because nothing else will ever know it.
func Load(getenv func(string) string) (cred string, minted bool, err error) {
	if v := getenv(EnvVar); v != "" {
		if !format.MatchString(v) {
			return "", false, fmt.Errorf("%s must be 32-128 lowercase hex characters", EnvVar)
		}
		return v, false, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", false, fmt.Errorf("mint api credential: %w", err)
	}
	return hex.EncodeToString(b), true, nil
}

// Presented returns the credential a request carries, from the Authorization
// header or, for a WebSocket upgrade, from the subprotocol list. "" if none.
func Presented(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		if v, ok := strings.CutPrefix(h, "Bearer "); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	for _, p := range websocketProtocols(r) {
		if v, ok := strings.CutPrefix(p, ProtocolPrefix); ok {
			return v
		}
	}
	return ""
}

// Valid reports whether the request carries want, in constant time.
func Valid(r *http.Request, want string) bool {
	got := Presented(r)
	if want == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func websocketProtocols(r *http.Request) []string {
	var out []string
	for _, line := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, p := range strings.Split(line, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}
