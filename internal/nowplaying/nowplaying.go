// Package nowplaying publishes playback metadata and receives media-key /
// Control Center commands on platforms with a system "Now Playing" surface.
//
// It is the macOS sibling of the internal/mpris package: MPRIS covers the
// Linux D-Bus desktop, this covers macOS's MPNowPlayingInfoCenter (the
// Control Center / lock-screen widget) and MPRemoteCommandCenter (hardware
// media keys, AirPods, Bluetooth transport buttons). The audio-producing
// process owns both surfaces, and on macOS that is the aria-server sidecar
// (it drives CoreAudio via oto) — so this lives in the Go core, not the
// Electron shell (bead aria.fm-npm).
//
// darwin compiles nowplaying_darwin.go (a purego/objc implementation — no
// CGo, matching the librespot + oto approach so the CGO_ENABLED=0 universal
// cross-build keeps working). Every other platform compiles the no-op stub
// in nowplaying_stub.go, whose NewServer returns an error that app startup
// logs and ignores, exactly like mpris on non-linux.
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
