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
// value is credential material by definition, whatever it happens to look
// like. This is the net that does not care about shape: a two-character
// access_token is still an access token, and a run that produced one is still
// a run that must not print it.
//
// The field list is deliberately narrow — every entry is an OAuth parameter
// name, never an English word. An earlier draft included bare "token" and
// "authorization" and turned the diagnostic line "get access token: context
// deadline exceeded" into "get access token: [redacted len=7] deadline
// exceeded". Redacting the log's own error text is not caution, it is a
// second way to lose the run.
//
// code and state take "=" only, because those two are URL and form
// parameters and their bare words show up in prose; the rest take ":" or "="
// so both the JSON token response and the form encoding are covered.
var keyedSecret = regexp.MustCompile(
	`(?i)\b(access_token|refresh_token|id_token|code_verifier|code_challenge|client_secret)"?(\s*[:=]\s*)"?([A-Za-z0-9._~+/=\-]+)"?` +
		`|(?i)\b(code|state)"?(\s*=\s*)"?([A-Za-z0-9._~+/=\-]+)"?`)

// bearerToken catches the header echo form, where the separator is
// whitespace rather than ":" or "=" and the scheme word must survive so the
// line still reads as an Authorization header.
var bearerToken = regexp.MustCompile(`(?i)\b(bearer|basic)(\s+)([A-Za-z0-9._~+/=\-]+)`)

// opaqueRun matches a long run of base64url characters — the shape every
// credential on this path actually has. Spotify's access tokens, refresh
// tokens and authorization codes are all opaque base64url strings of a few
// hundred characters; none of them is ever meant to be read by a human, so
// nothing is lost by destroying anything that looks like one.
//
// THE THRESHOLD IS CHOSEN, not arbitrary. It is 40 because the two client
// ids in internal/auth/defaults.go are 32 hex characters and MUST survive:
// they are documented as non-secret (PKCE has no client secret), and they are
// the only thing in a log that tells grant 1 apart from grant 2 by sight. A
// redactor that ate them would hide the very distinction contract C-2 exists
// to make visible.
//
// '/' and '.' are deliberately outside the class so that file paths, module
// paths and URLs do not dissolve into [redacted]; a log nobody can read is
// its own kind of failed artifact.
var opaqueRun = regexp.MustCompile(`[A-Za-z0-9_\-]{40,}`)

// looksOpaque is the entropy gate on opaqueRun. Without it the length rule
// alone eats ordinary long identifiers — `outage-2026-09-18-run3-with-audio`
// is 40+ characters of the same alphabet — and the artifact paths in the log
// are exactly what a reviewer follows.
//
// A real token is drawn from the full base64url alphabet, so requiring one
// upper, one lower and one digit costs essentially nothing: for a 40-char
// token the chance of containing no uppercase at all is about 1e-9. The
// length>=60 escape hatch is the second net for the case that never happens.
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
// placeholder. It is deliberately willing to over-redact: a log entry that is
// harder to read costs a reviewer a moment, and a leaked refresh token costs
// the user their account until they revoke it.
//
// The length is kept because it is not the secret and it is diagnostically
// useful — "len=0" is the empty-grant bug aria.fm-9est guards against, and a
// reviewer should be able to see that from the artifact.
func Redact(s string) string {
	s = keyedSecret.ReplaceAllStringFunc(s, func(m string) string {
		sub := keyedSecret.FindStringSubmatch(m)
		// One alternation or the other matched, so exactly one group triple
		// is populated. Rebuild the field name and separator verbatim so the
		// line still says WHICH field was withheld — "refresh_token=[redacted
		// len=131]" is evidence; "[redacted]" alone is not.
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

// Leaks reports the credential-shaped substrings still present in s. It is
// the redactor checked by something other than itself: the run script pipes
// the app through Redact and then asks Leaks whether anything survived, and a
// non-empty answer fails the run rather than producing a tidy artifact with a
// token in it.
//
// It intentionally uses only the shape rule, not the keyed rule: after
// redaction every keyed value has been replaced by "[redacted len=N]", so a
// keyed match would report its own placeholder forever.
func Leaks(s string) []string {
	var out []string
	for _, m := range opaqueRun.FindAllString(s, -1) {
		if looksOpaque(m) {
			out = append(out, m)
		}
	}
	return out
}
