// Package signinproof holds the two pieces of the C-2 recording rig that have
// a right answer and can therefore be tested without a credential: the
// redactor that stands between the app's log and the proof artifact, and the
// verdict that decides whether a completed run actually satisfies contract
// C-2 or only looks like it does.
//
// Everything else about C-2 — the browser consent, the cleared keyring, the
// playing track — is the human's run. See docs/verification/aria.fm-tdrn.md.
package signinproof

import (
	"regexp"
	"strconv"
	"strings"
)

// keyedSecret matches "<field><sep><value>" for wire-format field names whose
// value is credential material whatever its shape.
//
// Every field is an OAuth parameter name, never an English word, so the log's
// own error text ("get access token: context deadline exceeded") survives.
// code and state take "=" only because their bare words show up in prose; the
// rest take ":" or "=" to cover both JSON and form encoding.
var keyedSecret = regexp.MustCompile(
	`(?i)\b(access_token|refresh_token|id_token|code_verifier|code_challenge|client_secret)"?(\s*[:=]\s*)"?([A-Za-z0-9._~+/=\-]+)"?` +
		`|(?i)\b(code|state)"?(\s*=\s*)"?([A-Za-z0-9._~+/=\-]+)"?`)

// bearerToken catches the header echo form, where the separator is
// whitespace rather than ":" or "=" and the scheme word must survive so the
// line still reads as an Authorization header.
var bearerToken = regexp.MustCompile(`(?i)\b(bearer|basic)(\s+)([A-Za-z0-9._~+/=\-]+)`)

// opaqueRun matches a long run of base64url characters, the shape of every
// Spotify token and authorization code on this path.
//
// The threshold is 40 so the two 32-character client ids in the
// provider's auth/defaults.go survive: they are non-secret and are what tells
// grant 1 from grant 2 in a log. '/' and '.' are outside the class so paths
// and URLs stay readable.
var opaqueRun = regexp.MustCompile(`[A-Za-z0-9_\-]{40,}`)

// looksOpaque is the entropy gate on opaqueRun, so long ordinary identifiers
// survive. A real 40-char token lacks an uppercase letter with probability
// ~1e-9; anything 60+ characters is redacted regardless.
func looksOpaque(s string) bool {
	if len(s) >= 60 {
		return true
	}
	var upper, lower, digit bool
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	return upper && lower && digit
}

func mask(n int) string { return "[redacted len=" + strconv.Itoa(n) + "]" }

// Redact returns s with credential material replaced by a length-only
// placeholder. It errs toward over-redacting. The length is kept because it
// is not secret and "len=0" exposes the empty-grant bug (aria.fm-9est).
func Redact(s string) string {
	s = keyedSecret.ReplaceAllStringFunc(s, func(m string) string {
		sub := keyedSecret.FindStringSubmatch(m)
		// Exactly one alternation's group triple is populated. Keep the field
		// name and separator so the line says which field was withheld.
		if sub[1] != "" {
			return sub[1] + sub[2] + mask(len(sub[3]))
		}
		return sub[4] + sub[5] + mask(len(sub[6]))
	})
	s = bearerToken.ReplaceAllStringFunc(s, func(m string) string {
		sub := bearerToken.FindStringSubmatch(m)
		return sub[1] + sub[2] + mask(len(sub[3]))
	})
	return opaqueRun.ReplaceAllStringFunc(s, func(m string) string {
		if !looksOpaque(m) {
			return m
		}
		return mask(len(m))
	})
}

// RedactLines applies Redact to each line, preserving the line structure so
// the result can be diffed against the raw capture line for line.
func RedactLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = Redact(l)
	}
	return strings.Join(lines, "\n")
}

// Leaks reports the credential-shaped substrings still present in s. The run
// script checks redacted output with it and fails the run on any hit.
//
// Shape rule only: after redaction a keyed match would report its own
// placeholder.
func Leaks(s string) []string {
	var out []string
	for _, m := range opaqueRun.FindAllString(s, -1) {
		if looksOpaque(m) {
			out = append(out, m)
		}
	}
	return out
}
