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
// the UI actually listens for (aria.fm-2obp).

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

// An unknown event must produce no topic at all. Inventing one would emit an
// event no handler expects, and the caller's log line is the only
// evidence anyone would have.
func TestLibrespotEventUnknownHasNoName(t *testing.T) {
	// Every tag the pinned FFI defines is bound (2 and 4 are discovery,
	// aria.fm-d15g), so these are tags no version emits. 18 was one until it
	// became KEY_LEARNED (aria.fm-dpa4.9); 20 is the next free one.
	for _, e := range []int{0, 20, 42, -1, 1000} {
		if got := librespotEventName(e); got != "" {
			t.Errorf("librespotEventName(%d) = %q, want \"\"", e, got)
		}
	}
}

// Two events mapping to the same topic would make them indistinguishable to
// the UI — a silent aliasing bug.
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
// in cmd/aria.fm's emitter; this catches a rename that drops the namespace.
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
		keyLearned,
		keyForgotten,
		librespot.EventPlayerStopped,
		librespot.EventPlayerEndOfTrack,
		librespot.EventPlayerUnavailable,
		librespot.EventPlayerTrackChanged,
		librespot.EventPlayerOther,
		librespot.EventError,
	}
}

// The credential blob must not survive into a log line or an emitted event.
// librespot-ffi emits tag 16 after every successful login, carrying the
// STORED_SPOTIFY_CREDENTIALS blob (aria.fm-d15g).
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
		// Readable in a terminal: encoding/json escapes < and > by default
		// (aria.fm-d15g).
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

// An event no build binds is an event nobody has classified, so its payload
// is withheld whatever it contains.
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

// Nothing in the handler may reach a log line or an emitted event with the raw
// payload; one direct use of `payload` would undo the redaction above.
func TestHandlerNeverUsesTheRawPayload(t *testing.T) {
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	body := handleLibrespotEventBody(t, string(src))
	for _, forbidden := range []string{"log.Printf(\"librespot event: %s payload=%s\", name, payload)", "\"payload\", payload)", "a.emitEvent(name, payload)"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("handleLibrespotEvent passes the raw payload: %s", forbidden)
		}
	}
	// The part that survives a rewrite: payload may be passed only to
	// safePayload. Finding no safePayload calls means the scan is broken.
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
