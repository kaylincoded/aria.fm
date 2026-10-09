// Package nowplaying publishes playback metadata and receives media-key /
// Control Center commands on platforms with a system "Now Playing" surface.
//
// It is the macOS sibling of internal/mpris: MPNowPlayingInfoCenter and
// MPRemoteCommandCenter. The audio-producing process owns both surfaces, and
// on macOS that is the aria-server sidecar, so this lives in the Go core, not
// the Electron shell (aria.fm-npm).
//
// darwin uses purego/objc (no CGo, so the CGO_ENABLED=0 universal cross-build
// keeps working). Other platforms get a stub whose NewServer errors, which app
// startup logs and ignores.
package nowplaying

// Status is the coarse playback state the OS widget reflects.
type Status int

const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// Callbacks fires on incoming remote commands (media keys, Control Center,
// Bluetooth). nil callbacks are skipped — the command still reports success
// to the OS so the transport control stays enabled, it just does nothing.
// Mirrors mpris.Callbacks minus the D-Bus-specific window verbs.
type Callbacks struct {
	Play       func()
	Pause      func()
	TogglePlay func() // hardware play/pause keys send a single toggle
	Next       func()
	Previous   func()
	// Seek is an ABSOLUTE seek to positionMicros, from Control Center's
	// scrubber (changePlaybackPositionCommand).
	Seek func(positionMicros int64)
}

// State is a full snapshot pushed via Update. Callers provide a complete
// snapshot each push; the implementation diffs and only touches the OS when
// something changed.
type State struct {
	Status         Status
	Title          string
	Artist         string
	Album          string
	ArtURL         string // http(s) artwork URL; fetched + decoded lazily
	DurationMicros int64
	PositionMicros int64
}
