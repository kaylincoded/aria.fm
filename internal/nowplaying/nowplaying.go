// Package nowplaying decides what the system's "Now Playing" surface shows
// and when it has to be told: macOS's Control Center and menu bar entry,
// and with it the media keys and headset buttons (MPNowPlayingInfoCenter,
// MPRemoteCommandCenter). It is the macOS sibling of internal/mpris.
//
// The package is pure Go and talks to the system through Center. The app's
// window toolkit owns the macOS side (MyGo's NowPlaying, wired up in
// cmd/aria.fm): it registers the remote commands on the main thread and
// AppKit's own loop delivers them. An earlier implementation here pumped a
// CFRunLoop of its own and turned the process into a UI element
// (TransformProcessType), which was right for a windowless helper and would
// take the Dock icon from an app (aria.fm-i24e.19.12).
package nowplaying

import "time"

// Status is the coarse playback state the OS widget reflects.
type Status int

const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// Callbacks are what the system's media controls ask for: the media keys,
// Control Center, a headset. They arrive on the main thread, so each one
// returns at once and does its work elsewhere. A nil callback is skipped.
type Callbacks struct {
	Play     func()
	Pause    func()
	Next     func()
	Previous func()
	// Seek is an ABSOLUTE seek to positionMicros, from Control Center's
	// scrubber.
	Seek func(positionMicros int64)
}

// State is a full snapshot pushed via Presenter.Update. Callers provide a
// complete snapshot each push; the Presenter diffs and only touches the OS
// when something changed. A State with no Title is nothing playing here.
type State struct {
	Status         Status
	Title          string
	Artist         string
	Album          string
	ArtURL         string // http(s) artwork URL; fetched once per URL
	DurationMicros int64
	PositionMicros int64
}

// Info is what Center.Set shows: a track, where playback is in it, and its
// cover once that has been fetched.
type Info struct {
	Title, Artist, Album string
	// Artwork is the cover's bytes, PNG or JPEG; nil until fetched.
	Artwork  []byte
	Duration time.Duration
	Position time.Duration
	Status   Status
}

// Center is the system's Now Playing surface. The system advances the
// position itself while Status is StatusPlaying, so it is told again only
// when playback jumps or its status changes.
type Center interface {
	// Set shows info, replacing what was shown.
	Set(info Info)
	// SetPlayback changes the status and position of what is shown.
	SetPlayback(status Status, position time.Duration)
	// Clear removes the entry: the controls no longer show the app and
	// the media keys go to other apps.
	Clear()
}
