package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"aria.fm/internal/librespot"
)

// librespotEventName maps an FFI event constant to the event topic the UI
// handles (cmd/aria.fm's emitter switches on these names, aria.fm-2obp).
//
// An empty return means "unknown event": the caller logs the raw type and
// emits nothing rather than send an event no handler expects.
func librespotEventName(eventType int) string {
	switch eventType {
	case librespot.EventInitialized:
		return "connect:initialized"
	case librespot.EventCredentialsReceived:
		return "connect:credentials"
	case librespot.EventCredentialsStored:
		return "connect:credentials-stored"
	case librespot.EventDiscoveryStarted:
		return "connect:discovery-started"
	case librespot.EventDiscoveryStopped:
		return "connect:discovery-stopped"
	case librespot.EventSessionConnected:
		return "connect:connected"
	case librespot.EventPlaybackStarted:
		return "connect:playing"
	case librespot.EventPlaybackEnded:
		return "connect:ended"
	case librespot.EventSessionDisconnected:
		return "connect:session-disconnected"
	case librespot.EventPlayerPaused:
		return "player:paused"
	case librespot.EventPlayerPlaying:
		return "player:playing"
	case librespot.EventPlayerStopped:
		return "player:stopped"
	case librespot.EventPlayerEndOfTrack:
		return "player:end-of-track"
	case librespot.EventPlayerUnavailable:
		return "player:unavailable"
	case librespot.EventAccountRefused:
		return "player:refused"
	case librespot.EventPlayerTrackChanged:
		return "player:track-changed"
	case librespot.EventPlayerOther:
		return "player:other"
	case keyLearned:
		return "player:key-learned"
	case keyForgotten:
		return "player:key-forgotten"
	case librespot.EventError:
		return "connect:error"
	default:
		return ""
	}
}

// credentialBearing reports whether an event's payload can carry a reusable
// Spotify credential: the `auth_data` blob, which signs the account in on its
// own and is effectively a password.
//
// CREDENTIALS_RECEIVED carries `{}` on the token path but a full Credentials
// object after a zeroconf handoff (librespot-ffi/src/events.rs), so it is
// listed alongside CREDENTIALS_STORED.
func credentialBearing(eventType int) bool {
	switch eventType {
	case librespot.EventCredentialsStored, librespot.EventCredentialsReceived:
		return true
	}
	return false
}

// safePayload is what may be logged and emitted for an event.
//
// Deny-by-default: an unknown FFI tag once carried a live credential into the
// log (aria.fm-d15g), so an unknown event contributes only its size. For a
// credential-bearing event auth_data is replaced, never truncated (a prefix of
// a secret is still a disclosure); an unparseable one is reported by size.
func safePayload(eventType int, payload string) string {
	if librespotEventName(eventType) == "" {
		return fmt.Sprintf("<unknown event: %d byte(s) withheld>", len(payload))
	}
	if eventType == keyLearned {
		// The key itself (audio_keys.go); onEngineEvent keeps it from here.
		return fmt.Sprintf("<audio key: %d byte(s) withheld>", len(payload))
	}
	if !credentialBearing(eventType) {
		return payload
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		return fmt.Sprintf("<unparseable credential payload: %d byte(s) withheld>", len(payload))
	}
	if _, ok := fields["auth_data"]; !ok {
		return payload // the `{}` token-path case, and anything else with no secret in it
	}
	fields["auth_data"] = json.RawMessage(`"<redacted>"`)
	// Encoder with HTML escaping off: Marshal would log the marker as
	// "\u003credacted\u003e".
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(fields); err != nil {
		return fmt.Sprintf("<unmarshalable credential payload: %d byte(s) withheld>", len(payload))
	}
	return strings.TrimRight(buf.String(), "\n") // Encode appends a newline; a log line is not the place for it
}
