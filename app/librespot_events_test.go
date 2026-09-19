package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"aria.fm/internal/librespot"
)

// Every FFI event constant must map to a topic, and every topic must be one
// the frontend actually listens for. Both halves have been wrong in this
// codebase's history, and neither was checked (aria.fm-2obp).

func TestLibrespotEventNames(t *testing.T) {
	cases := []struct {
		event int
		want  string
	}{
		{librespot.EventInitialized, "connect:initialized"},
		{librespot.EventCredentialsReceived, "connect:credentials"},
		{librespot.EventCredentialsStored, "connect:credentials-stored"},
		{librespot.EventDiscoveryStarted, "connect:discovery-started"},
		{librespot.EventDiscoveryStopped, "connect:discovery-stopped"},
		{librespot.EventSessionConnected, "connect:connected"},
		{librespot.EventPlaybackStarted, "connect:playing"},
		{librespot.EventPlaybackEnded, "connect:ended"},
		{librespot.EventSessionDisconnected, "connect:session-disconnected"},
		{librespot.EventPlayerPaused, "player:paused"},
		{librespot.EventPlayerPlaying, "player:playing"},
		{librespot.EventPlayerStopped, "player:stopped"},
		{librespot.EventPlayerEndOfTrack, "player:end-of-track"},
		{librespot.EventPlayerUnavailable, "player:unavailable"},
		{librespot.EventPlayerTrackChanged, "player:track-changed"},
		{librespot.EventPlayerOther, "player:other"},
		{librespot.EventError, "connect:error"},
	}
	for _, tc := range cases {
		if got := librespotEventName(tc.event); got != tc.want {
			t.Errorf("librespotEventName(%d) = %q, want %q", tc.event, got, tc.want)
		}
	}
}

// An unknown event must produce no topic at all. Inventing one would put a
// name on the wire no handler expects, and the caller's log line is the only
// evidence anyone would have.
func TestLibrespotEventUnknownHasNoName(t *testing.T) {
	// 2 and 4 are NOT in this list any more: they are discovery, bound since
	// aria.fm-d15g. Every tag the pinned FFI defines is bound, so the cases
	// left here are tags no version has ever emitted.
	for _, e := range []int{0, 17, 42, -1, 1000} {
		if got := librespotEventName(e); got != "" {
			t.Errorf("librespotEventName(%d) = %q, want \"\"", e, got)
		}
	}
}

// Two events mapping to the same topic would make them indistinguishable to
// the frontend — a silent aliasing bug.
func TestLibrespotEventNamesAreDistinct(t *testing.T) {
	seen := map[string]int{}
	for _, e := range allLibrespotEvents() {
		name := librespotEventName(e)
		if prev, dup := seen[name]; dup {
			t.Errorf("events %d and %d both map to %q", prev, e, name)
		}
		seen[name] = e
	}
}

// Every constant the bindings define must be handled. A new event added to
// the FFI and forgotten here arrives as "unknown" and is dropped silently.
func TestEveryLibrespotConstantIsMapped(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "internal", "librespot", "bindings.go"))
	if err != nil {
		t.Fatalf("read bindings: %v", err)
	}
	re := regexp.MustCompile(`(?m)^\s*(Event[A-Za-z]+)\s*=\s*(\d+)`)
	found := re.FindAllStringSubmatch(string(src), -1)
	if len(found) < 10 {
		t.Fatalf("parsed only %d event constants; the scan is broken", len(found))
	}
	for _, m := range found {
		var val int
		for _, c := range m[2] {
			val = val*10 + int(c-'0')
		}
		if librespotEventName(val) == "" {
			t.Errorf("%s (=%d) is defined in bindings.go but maps to no topic", m[1], val)
		}
	}
}

// The topics are one half of a contract whose other half is a string literal
// in the frontend. check-frontend-contract.sh walks it from the other
// direction; this catches a rename before the script runs.
func TestPlayerAndConnectTopicsAreNamespaced(t *testing.T) {
	for _, e := range allLibrespotEvents() {
		name := librespotEventName(e)
		if !strings.HasPrefix(name, "connect:") && !strings.HasPrefix(name, "player:") {
			t.Errorf("event %d maps to %q, which is in neither namespace", e, name)
		}
	}
}

func allLibrespotEvents() []int {
	return []int{
		librespot.EventInitialized,
		librespot.EventCredentialsReceived,
		librespot.EventCredentialsStored,
		librespot.EventDiscoveryStarted,
		librespot.EventDiscoveryStopped,
		librespot.EventSessionConnected,
		librespot.EventPlaybackStarted,
		librespot.EventPlaybackEnded,
		librespot.EventSessionDisconnected,
		librespot.EventPlayerPaused,
		librespot.EventPlayerPlaying,
		librespot.EventPlayerStopped,
		librespot.EventPlayerEndOfTrack,
		librespot.EventPlayerUnavailable,
		librespot.EventPlayerTrackChanged,
		librespot.EventPlayerOther,
		librespot.EventError,
	}
}

// The credential blob must not survive into a log line or onto the wire.
//
// This is the regression: librespot-ffi 0.1.7 emits tag 16 after every
// successful login, carrying the STORED_SPOTIFY_CREDENTIALS blob, and every
// `task dev` run wrote it to the terminal in full (aria.fm-d15g).
func TestSafePayloadRedactsCredentials(t *testing.T) {
	const secret = "QWdEZHEwVFZhaGlkZTdLcGtRclhTdmdXSnJKQWpJX0ZLWmRs"
	payload := `{"username":"31fakeuseridforscrubtests000","auth_type":1,"auth_data":"` + secret + `"}`

	for _, e := range []int{librespot.EventCredentialsStored, librespot.EventCredentialsReceived} {
		got := safePayload(e, payload)
		if strings.Contains(got, secret) {
			t.Errorf("event %d: safePayload leaked the credential: %s", e, got)
		}
		// A prefix of a secret is still a disclosure, so no part of it may
		// appear — not even the first few characters a truncation would keep.
		if strings.Contains(got, secret[:8]) {
			t.Errorf("event %d: safePayload leaked a credential prefix: %s", e, got)
		}
		// The fields that make the line worth logging must survive.
		if !strings.Contains(got, "31fakeuseridforscrubtests000") {
			t.Errorf("event %d: safePayload dropped the username: %s", e, got)
		}
		var fields map[string]any
		if err := json.Unmarshal([]byte(got), &fields); err != nil {
			t.Errorf("event %d: safePayload produced invalid JSON %q: %v", e, got, err)
		}
		// Readable in a terminal, not HTML-escaped. The first live run of
		// this fix logged "\u003credacted\u003e", because encoding/json
		// escapes < and > by default (aria.fm-d15g).
		if !strings.Contains(got, "<redacted>") {
			t.Errorf("event %d: want a readable <redacted> marker, got %s", e, got)
		}
		if strings.ContainsAny(got, "\n") {
			t.Errorf("event %d: safePayload ended a log line early: %q", e, got)
		}
	}
}

// The token path emits `{}` for CREDENTIALS_RECEIVED, and a payload with no
// secret in it must come through unchanged — redaction that mangles ordinary
// events teaches people to ignore it.
func TestSafePayloadPassesNonSecrets(t *testing.T) {
	cases := []struct {
		event   int
		payload string
	}{
		{librespot.EventCredentialsReceived, "{}"},
		{librespot.EventCredentialsStored, `{"username":"someone","auth_type":1}`},
		{librespot.EventPlaybackStarted, `{"format":"s16le_44k1_stereo"}`},
		{librespot.EventPlayerOther, `{"kind":"Preloading"}`},
		{librespot.EventError, `{"err":"boom"}`},
	}
	for _, tc := range cases {
		if got := safePayload(tc.event, tc.payload); got != tc.payload {
			t.Errorf("event %d: safePayload(%q) = %q, want it unchanged", tc.event, tc.payload, got)
		}
	}
}

// An event no build binds is an event nobody has read. Its payload is
// withheld whatever it contains — which is the only rule that would have
// stopped tag 16 leaking before anyone knew tag 16 existed.
func TestSafePayloadWithholdsUnknownEventPayloads(t *testing.T) {
	const secret = "auth_data_that_no_one_classified"
	got := safePayload(31337, `{"auth_data":"`+secret+`"}`)
	if strings.Contains(got, secret) {
		t.Errorf("unknown event payload was printed: %s", got)
	}
	if !strings.Contains(got, "withheld") {
		t.Errorf("unknown event payload = %q, want it to say what happened", got)
	}
}

// A credential-bearing payload that will not parse cannot be redacted
// field-by-field, so it is reported by size rather than passed through.
func TestSafePayloadWithholdsUnparseableCredentials(t *testing.T) {
	const secret = "not-json-but-still-a-secret"
	got := safePayload(librespot.EventCredentialsStored, secret)
	if strings.Contains(got, secret) {
		t.Errorf("unparseable credential payload was printed: %s", got)
	}
}

// Nothing in the handler may reach a log line or the WebSocket with the raw
// payload. The redaction above is only worth as much as this: one direct use
// of `payload` puts the blob back in the log, and it would read like every
// other logging call in the file.
func TestHandlerNeverUsesTheRawPayload(t *testing.T) {
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	body := handleLibrespotEventBody(t, string(src))
	for _, forbidden := range []string{"log.Printf(\"librespot event: %s payload=%s\", name, payload)", "a.emitEvent(name, payload)"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("handleLibrespotEvent passes the raw payload: %s", forbidden)
		}
	}
	// Stronger than the two literals above, and the part that survives a
	// rewrite: the parameter may be passed to exactly one function. Any
	// other call handed `payload` — a new log line, a metric, a crash
	// reporter — fails here. The scan is only honest if it finds the
	// safePayload calls at all.
	safeCalls := strings.Count(body, "safePayload(eventType, payload)")
	if safeCalls < 2 {
		t.Fatalf("found %d safePayload calls in handleLibrespotEvent; the scan is broken", safeCalls)
	}
	if passed := strings.Count(body, ", payload)"); passed != safeCalls {
		t.Errorf("handleLibrespotEvent passes payload to %d call(s), %d of them safePayload — the rest print or forward it raw", passed, safeCalls)
	}
}

// handleLibrespotEventBody returns the source of the handler alone, so the
// scan above cannot be satisfied or broken by unrelated code elsewhere in
// app.go.
func handleLibrespotEventBody(t *testing.T, src string) string {
	t.Helper()
	const sig = "func (a *App) handleLibrespotEvent(eventType int, payload string) {"
	start := strings.Index(src, sig)
	if start < 0 {
		t.Fatalf("handleLibrespotEvent not found in app.go")
	}
	rest := src[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("could not find the end of handleLibrespotEvent")
	}
	return rest[:end]
}
