package app

import (
	"errors"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
)

// pollPlayback is the 2s heartbeat that turns Spotify's view of the world
// into what the now-playing bar shows. It was the single largest uncovered
// function in the repo — 99 statements at 0% — and it is almost entirely
// decisions: eight of them, each with a guard and an action, interleaved with
// mutex handling, HTTP and goroutines.
//
// Splitting the decisions out makes them assertable. Four of the eight exist
// because of a specific filed bug, and the comments explaining them were the
// only thing standing between the next reader and re-breaking one
// (aria.fm-3a7s).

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
}

// decidePoll is pollPlayback's whole policy, with no side effects.
//
// Order matters and is not arbitrary: the remote-device check must precede
// the list-ended checks, or a finished list on someone else's device blanks
// for the wrong reason and the log says so.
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
