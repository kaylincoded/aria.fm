package app

import (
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
	for _, e := range []int{0, 2, 4, 42, -1, 1000} {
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
