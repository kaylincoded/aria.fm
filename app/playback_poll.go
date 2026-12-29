package app

import (
	"errors"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// pollPlayback, at the pace poll_pace.go sets, turns Spotify's view into what the
// now-playing bar shows. Its decisions live here, free of side effects, so
// they can be asserted; several exist because of a filed bug (aria.fm-3a7s).

// pollDecision is what a single poll concluded.
type pollDecision int

const (
	// pollSkip: do nothing at all. Not signed in, mid-reconnect, or the
	// request failed.
	pollSkip pollDecision = iota
	// pollFreeze: the cloud reports nothing playing while we still hold
	// track metadata — the silent-stop shape (aria.fm-2ve). Pin the last
	// snapshot as paused rather than blanking the bar.
	pollFreeze
	// pollBlankRemote: playback is real, but on another device. Showing it
	// would run the progress bar here while the sound comes out elsewhere.
	pollBlankRemote
	// pollBlankEnded: the list is over and nothing has loaded since. The
	// cloud goes on reporting the finished track, so its account is ignored
	// outright (aria.fm-bq4w).
	pollBlankEnded
	// pollBlankExhausted: the list just ran out. The cloud's cursor reset is
	// not something to show or resume; the bar goes to its idle strip.
	pollBlankExhausted
	// pollPublish: a normal poll. Mark the session live, flush anything
	// parked, top up radio, and emit if the state actually changed.
	pollPublish
)

func (d pollDecision) String() string {
	switch d {
	case pollSkip:
		return "skip"
	case pollFreeze:
		return "freeze"
	case pollBlankRemote:
		return "blank(remote device)"
	case pollBlankEnded:
		return "blank(list ended)"
	case pollBlankExhausted:
		return "blank(queue exhausted)"
	case pollPublish:
		return "publish"
	}
	return "unknown"
}

// pollInputs is everything the decision depends on, read once under the lock
// so the decision itself sees a consistent snapshot.
type pollInputs struct {
	signedIn     bool
	sessionState SessionLifecycle
	fetchErr     error
	ps           *types.PlaybackState

	// hasLocalPlayer is false for a pure-controller build with no librespot.
	// Such a build keeps mirroring remote state, because that is all it can do.
	hasLocalPlayer bool
	ariaDeviceID   string

	listEnded     bool
	playerStopped bool
	stoppedURI    string

	// settling is a player on its way back after it stopped by itself.
	settling bool
}

// decidePoll is pollPlayback's whole policy, with no side effects.
//
// Order matters: the remote-device check must precede the list-ended checks,
// or a finished list on another device blanks for the wrong reason and the
// log says so.
func decidePoll(in pollInputs) pollDecision {
	if !in.signedIn {
		return pollSkip
	}
	// During reconnect the device is gone from Spotify's view. Reading and
	// emitting through that window blanks the UI and snaps back on
	// reconnect; holding the last-known state is what keeps the bar steady
	// across a dropout.
	if in.sessionState != SessionConnected {
		return pollSkip
	}
	if in.fetchErr != nil {
		return pollSkip
	}
	if in.ps == nil {
		return pollFreeze
	}
	// Not the end of the music: this device's new id is yet to be read, or
	// its song to load.
	if in.settling && (in.ariaDeviceID == "" || in.ps.Device.ID == in.ariaDeviceID && in.ps.Item == nil) {
		return pollSkip
	}
	if in.hasLocalPlayer {
		if in.ariaDeviceID == "" || in.ps.Device.ID != in.ariaDeviceID {
			return pollBlankRemote
		}
	}
	if in.listEnded {
		return pollBlankEnded
	}
	if queueExhausted(in.playerStopped, in.stoppedURI, in.ps) {
		return pollBlankExhausted
	}
	return pollPublish
}

// shouldLogFetchError reports whether a failed poll is worth a log line. A
// device that has dropped out of Spotify's registry and a signed-out manager
// are both expected and would otherwise print every two seconds forever.
func shouldLogFetchError(err error) bool {
	if err == nil {
		return false
	}
	return !errors.Is(err, webapi.ErrNoActiveDevice) && !errors.Is(err, auth.ErrNotSignedIn)
}
