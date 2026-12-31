// Package scrobble sends the listener's plays to the services that keep a
// public record of them (Last.fm, ListenBrainz), and is provider-agnostic:
// it knows a listen, a rule for when one counts, a queue that survives a
// restart and a sender that drains it (aria.fm-becq).
//
// It does not keep a record of its own. The app's play log (internal/history)
// is the record; what is here is only the part of it still owed to a service.
package scrobble

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Listen is one play as a scrobbling service wants it.
type Listen struct {
	// Key is stable for one stream of one track: the track's ref and the
	// millisecond it started. The queue holds a key once.
	Key        string   `json:"key"`
	Artists    []string `json:"artists"`
	Track      string   `json:"track"`
	Album      string   `json:"album,omitempty"`
	DurationMs int64    `json:"duration_ms,omitempty"`
	// StartedAtMs is when the stream started, unix milliseconds.
	StartedAtMs int64 `json:"started_at_ms"`
	// TrackRef is the music service's own ref for the track.
	TrackRef string `json:"track_ref,omitempty"`
	// ShareURL is the track's public page, which lets a service match it.
	ShareURL string `json:"share_url,omitempty"`
	ISRC     string `json:"isrc,omitempty"`
}

// KeyOf is the key of a stream of ref that started at startedAtMs.
func KeyOf(ref string, startedAtMs int64) string {
	return ref + "@" + strconv.FormatInt(startedAtMs, 10)
}

// Artist is the listen's artists as one credit, the way both services take
// a single artist name.
func (l Listen) Artist() string {
	switch len(l.Artists) {
	case 0:
		return ""
	case 1:
		return l.Artists[0]
	}
	out := l.Artists[0]
	for _, a := range l.Artists[1:] {
		out += ", " + a
	}
	return out
}

// The scrobble rule every service shares: a track longer than thirty
// seconds counts once half of it, or four minutes, has played, whichever
// comes first.
const (
	MinTrackMs = 30_000
	CapMs      = 240_000
)

// Threshold is how long a track of durationMs must play to count, and
// whether it can count at all. A duration that is not known holds to the
// four minutes alone.
func Threshold(durationMs int64) (ms int64, ok bool) {
	if durationMs <= 0 {
		return CapMs, true
	}
	if durationMs <= MinTrackMs {
		return 0, false
	}
	return min(durationMs/2, CapMs), true
}

// Counts reports whether playedMs of a track of durationMs is a scrobble.
func Counts(durationMs, playedMs int64) bool {
	t, ok := Threshold(durationMs)
	return ok && playedMs >= t
}

// Watcher follows the stream playing now and says when to send a
// now-playing update and when the stream has become a scrobble, once each.
// It is not safe for concurrent use.
type Watcher struct {
	key        string
	announced  bool
	scrobbled  bool
	lastPlayed int64
}

// Observe takes the stream in progress, how long it has played and whether
// it is playing now. announce is true the first time a stream is seen
// playing; scrobble the first time it meets the rule.
func (w *Watcher) Observe(l Listen, playedMs int64, playing bool) (announce, scrobble bool) {
	if l.Key != w.key {
		*w = Watcher{key: l.Key}
	}
	w.lastPlayed = max(w.lastPlayed, playedMs)
	if playing && !w.announced {
		w.announced = true
		announce = true
	}
	if !w.scrobbled && Counts(l.DurationMs, w.lastPlayed) {
		w.scrobbled = true
		scrobble = true
	}
	return announce, scrobble
}

// Finished takes a stream that has ended with playedMs heard, and says
// whether it is a scrobble not yet made: the last seconds before a track
// changes are only counted when it ends.
func (w *Watcher) Finished(l Listen, playedMs int64) bool {
	if l.Key == w.key {
		if w.scrobbled {
			return false
		}
		w.scrobbled = Counts(l.DurationMs, playedMs)
		return w.scrobbled
	}
	return Counts(l.DurationMs, playedMs)
}

// Why a service would not take a listen, in a form the sender acts on.
var (
	// ErrAuth: the service no longer accepts the credentials. The listener
	// has to connect again; nothing is sent until they do.
	ErrAuth = errors.New("scrobble: the service no longer accepts this sign-in")
	// ErrNotConfigured: this build or this listener has no way to reach the
	// service (no key, no token).
	ErrNotConfigured = errors.New("scrobble: not set up")
)

// RetryError is a failure worth trying again: offline, a timeout, the
// service busy or limiting the rate. After is the wait the service asked
// for, zero when it asked for none.
type RetryError struct {
	Err   error
	After time.Duration
}

func (e *RetryError) Error() string { return "scrobble: will retry: " + e.Err.Error() }
func (e *RetryError) Unwrap() error { return e.Err }

// RefusedError is the service refusing what was sent, for good: sending it
// again would be refused again.
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return "scrobble: refused: " + e.Reason }

// Refusal is one listen of a batch the service took but would not count,
// and why, in the service's words.
type Refusal struct {
	Key    string
	Reason string
}

// Service is one scrobbling service as the sender drives it.
type Service interface {
	// Name is the service's own name, as the listener knows it.
	Name() string
	// NowPlaying says what has just started. It may fail; nothing waits
	// on it.
	NowPlaying(l Listen) error
	// Submit sends listens, oldest first, no more than Batch at once. A nil
	// error means the service has them, less the ones refused.
	Submit(ls []Listen) (refused []Refusal, err error)
	// Batch is how many listens one Submit may carry.
	Batch() int
	// Oldest is the oldest start the service accepts, relative to now;
	// zero for no limit.
	Oldest() time.Duration
}

// describe is an error in a listener's words, for the line Preferences
// shows under a service.
func describe(err error) string {
	var r *RetryError
	var f *RefusedError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrAuth):
		return "Connect again to keep sending your plays."
	case errors.As(err, &f):
		return f.Reason
	case errors.As(err, &r):
		return "Can't reach it right now. Trying again shortly."
	}
	return fmt.Sprint(err)
}
