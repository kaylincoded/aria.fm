package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"aria.fm/internal/librespot"
)

// librespotEventName maps an FFI event constant to the WebSocket topic the
// frontend subscribes to.
//
// Split out of handleLibrespotEvent, which is 97 statements of name-mapping
// tangled with side effects — goroutines, audio draining, MPRIS pushes — and
// sat at 0% coverage as a result. The mapping is the part with a right
// answer, and it is the part the frontend depends on: every name here is a
// string literal on the other side of the wire, matched by
// scripts/check-frontend-contract.sh (aria.fm-2obp).
//
// An empty return means "unknown event": the caller logs the raw type and
// emits nothing, because inventing a topic for an event we do not understand
// would put a name on the wire that no handler expects.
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
	case librespot.EventPlayerTrackChanged:
		return "player:track-changed"
	case librespot.EventPlayerOther:
		return "player:other"
	case librespot.EventError:
		return "connect:error"
	default:
		return ""
	}
}

// credentialBearing reports whether an event's payload can carry a reusable
// Spotify credential — the `auth_data` blob the Access Point hands back at
// login, which signs the account in on its own, with no OAuth token and no
// second consent. It is a password in every way that matters.
//
// Two tags can carry one. CREDENTIALS_STORED always does. CREDENTIALS_RECEIVED
// carries `{}` on the token path but a full Credentials object when the
// zeroconf handoff produced it (librespot-ffi/src/events.rs), so it cannot be
// judged by its tag alone and is listed here too.
func credentialBearing(eventType int) bool {
	switch eventType {
	case librespot.EventCredentialsStored, librespot.EventCredentialsReceived:
		return true
	}
	return false
}

// safePayload is what may be logged and broadcast for an event. Everything
// that reaches it has already been decided to be safe, or is reduced here
// until it is.
//
// The rule is deny-by-default, and it is a rule rather than a list because
// the failure it prevents already happened: an FFI tag this build had never
// heard of (16) arrived with a live credential in it and the unknown branch
// printed the payload verbatim, into the terminal and into whatever collects
// it (aria.fm-d15g). A payload nobody has classified is a payload nobody has
// read, so an unknown event contributes its size and nothing else.
//
// For a credential-bearing event the non-secret fields survive — the account
// name and auth_type are the parts that make the line worth reading — and
// auth_data is replaced, never truncated: a prefix of a secret is still a
// disclosure. A payload that will not parse is reported by size for the same
// reason.
func safePayload(eventType int, payload string) string {
	if librespotEventName(eventType) == "" {
		return fmt.Sprintf("<unknown event: %d byte(s) withheld>", len(payload))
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
	// Encoder rather than Marshal, with escaping off: Marshal rewrites < and
	// > as \u003c/\u003e for safe embedding in HTML, which turned the marker
	// into "\u003credacted\u003e" in the log of the very run that proved this
	// works. Nothing here is ever interpolated into a page, and a redaction
	// notice has to be readable by the person reading the log.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(fields); err != nil {
		return fmt.Sprintf("<unmarshalable credential payload: %d byte(s) withheld>", len(payload))
	}
	return strings.TrimRight(buf.String(), "\n") // Encode appends a newline; a log line is not the place for it
}
