package signinproof

import (
	"os"
	"strings"
	"testing"
)

// The fixture is a real-shaped sign-in log plus the lines a regression would
// write: a %+v of the token struct, a token-endpoint body echoed on an error
// path, an authorize URL logged for debugging.
//
// The sentinels are token-SHAPED, unlike the provider's
// auth/no_token_logging_test.go, because this asks whether the redactor
// would catch a real token.
const (
	fakeAccess  = "BQDxLpKQrT7mVn2ZcW9aYbHsGf4eJdRu6XiNo1PvCkAtElOy3ZgMqSwBhUrIzTnFdVxJeKpCbLaYoQmWsRtUvNxZyAbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcdef"
	fakeRefresh = "AQCm3RtYuIoPaSdFgHjKlZxCvBnM1234567890QwErTyUiOpAsDfGhJkLzXcVbNm0987654321PlOkIjUhYgTfRdEsWaQ"
	fakeCode    = "AQBk9sLpQwErTyUiOpAsDfGhJkLzXcVbNm1234567890QwErTyUiOpAsDfGhJk"
)

// redactLines applies Redact to each line, preserving the line structure so
// the result can be diffed against the raw capture line for line.
func redactLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = Redact(l)
	}
	return strings.Join(lines, "\n")
}

func signInLogFixture() string {
	return strings.Join([]string{
		`2026/09/18 14:02:11 aria.fm: SignIn invoked`,
		`2026/09/18 14:02:11 auth: listening for callback on 127.0.0.1:8888`,
		`2026/09/18 14:02:11 auth: opening https://accounts.spotify.com/authorize?client_id=1c4416e8bb8a4a09979dd5d7638c83a6&code_challenge=` + fakeCode + `&response_type=code`,
		`2026/09/18 14:02:19 auth: got authorization code`,
		`2026/09/18 14:02:19 auth: callback hit /callback?code=` + fakeCode + `&state=7f3a9c`,
		`2026/09/18 14:02:20 auth: token exchange ok`,
		`2026/09/18 14:02:20 DEBUG tok=&auth.Token{AccessToken:"` + fakeAccess + `", RefreshToken:"` + fakeRefresh + `", Scope:"streaming"}`,
		`2026/09/18 14:02:20 aria.fm: SignIn: first consent done, opening the next`,
		`2026/09/18 14:02:20 auth: listening for callback on 127.0.0.1:5588`,
		`2026/09/18 14:02:31 aria.fm: SignIn succeeded`,
		`2026/09/18 14:02:31 auth: POST body grant_type=refresh_token&refresh_token=` + fakeRefresh,
		`2026/09/18 14:02:32 spclient: GET /connect-state Authorization: Bearer ` + fakeAccess,
		`2026/09/18 14:02:33 aria.fm: startSession: get access token: context deadline exceeded`,
		`2026/09/18 14:02:34 aria.fm: SignIn failed (librespot grant): auth: refresh token revoked`,
		`2026/09/18 14:02:35 librespot: Authenticated as 'kaylinaurora' !`,
		`2026/09/18 14:02:35 resolveAriaDeviceID: cached "aria.fm (nova)" (ba0ee19...)`,
		`2026/09/18 14:02:36 outage-2026-09-18-run3-with-audio-playing artifact written`,
	}, "\n")
}

// RED PROOF, half one: the fixture must actually contain the secrets, or the
// redaction test passes forever and proves nothing.
func TestFixtureReallyContainsTokens(t *testing.T) {
	raw := signInLogFixture()
	for name, secret := range map[string]string{
		"access token":       fakeAccess,
		"refresh token":      fakeRefresh,
		"authorization code": fakeCode,
	} {
		if !strings.Contains(raw, secret) {
			t.Fatalf("fixture does not contain the %s — the red half of this test is vacuous", name)
		}
	}
	if got := Leaks(raw); len(got) == 0 {
		t.Fatal("Leaks found nothing in the UNREDACTED fixture; the detector cannot fail, so it cannot pass")
	}
}

// RED PROOF, half two: after redaction none of it survives, by exact
// substring AND by the independent shape detector.
func TestRedactRemovesEveryToken(t *testing.T) {
	out := redactLines(signInLogFixture())
	for name, secret := range map[string]string{
		"access token":       fakeAccess,
		"refresh token":      fakeRefresh,
		"authorization code": fakeCode,
	} {
		if strings.Contains(out, secret) {
			t.Errorf("redacted output still contains the %s:\n%s", name, out)
		}
	}
	// Prefixes too: a redactor that truncated rather than replaced would
	// pass the whole-string check above while leaking the first 60 chars.
	for _, secret := range []string{fakeAccess, fakeRefresh, fakeCode} {
		if strings.Contains(out, secret[:32]) {
			t.Errorf("redacted output contains a 32-char prefix of a token:\n%s", out)
		}
	}
	if got := Leaks(out); len(got) != 0 {
		t.Errorf("Leaks still reports credential-shaped strings after redaction: %q", got)
	}
}

// The lines a reviewer reads to tell grant 1 from grant 2 must come through
// intact.
func TestRedactKeepsWhatTheReviewerNeeds(t *testing.T) {
	out := redactLines(signInLogFixture())
	for _, keep := range []string{
		MarkerWebAPIGrant,
		MarkerSessionGrant,
		// The two client ids are 32 hex chars and non-secret; the 40-char
		// threshold spares them.
		"1c4416e8bb8a4a09979dd5d7638c83a6",
		// Diagnostics whose words overlap the redactor's field list.
		"get access token: context deadline exceeded",
		"auth: refresh token revoked",
		// Ports, device name, and the librespot authentication marker.
		"127.0.0.1:8888", "127.0.0.1:5588", `"aria.fm (nova)"`, "Authenticated as",
		// Artifact filenames: long, same alphabet, not secrets.
		"outage-2026-09-18-run3-with-audio-playing",
	} {
		if !strings.Contains(out, keep) {
			t.Errorf("redaction destroyed a line the reviewer needs: %q\n%s", keep, out)
		}
	}
}

// The field name must survive even though its value does not.
func TestRedactNamesTheFieldItWithheld(t *testing.T) {
	out := redactLines(signInLogFixture())
	for _, want := range []string{"RefreshToken:", "AccessToken:", "refresh_token=", "Bearer [redacted", "code="} {
		if !strings.Contains(out, want) {
			t.Errorf("expected the withheld field to still be named: %q\n%s", want, out)
		}
	}
	if !strings.Contains(out, "len=") {
		t.Errorf("expected length-only placeholders in:\n%s", out)
	}
}

// A short token is still a token. The shape rule cannot see it; the field
// rule must.
func TestRedactCatchesShortKeyedValues(t *testing.T) {
	out := Redact(`{"access_token":"abc","refresh_token":"d3"}`)
	if strings.Contains(out, `"abc"`) || strings.Contains(out, `"d3"`) {
		t.Errorf("short keyed values survived: %s", out)
	}
}

// The binary must never offer a way to write the raw, unredacted capture to
// disk. Checked at the source level because it is a property of the code.
func TestRedactBinaryNeverWritesRawInput(t *testing.T) {
	src, err := os.ReadFile("../../cmd/signin-proof/redact.go")
	if err != nil {
		t.Skipf("redact subcommand not present: %v", err)
	}
	if strings.Contains(string(src), "io.Copy(") {
		t.Error("cmd/signin-proof/redact.go uses io.Copy — that is a path from raw input to output that bypasses Redact")
	}
}
