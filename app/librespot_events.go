package app

import "aria.fm/internal/librespot"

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
