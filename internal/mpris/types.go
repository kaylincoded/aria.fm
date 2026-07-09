// Package mpris publishes an org.mpris.MediaPlayer2 D-Bus service so the
// Linux desktop environment can control Aria via media keys, lockscreen
// widgets, Bluetooth play buttons, and other MPRIS-aware tooling.
//
// Hand-rolled on top of godbus/dbus — no third-party MPRIS wrapper. The
// surface is intentionally small: we expose the bare org.mpris.MediaPlayer2
// + .Player interfaces with the properties that the GNOME / KDE / waybar
// shell widgets actually read. Tracklist + Playlists interfaces are not
// implemented (Aria's tracklist semantics don't map cleanly to MPRIS, and
// nothing in practice consumes them).
//
// The D-Bus server is linux-only (server.go); other platforms compile a
// stub (server_stub.go) whose NewServer returns an error that app startup
// logs and ignores (bead aria.fm-hj7). Windows SMTC + macOS
// MPNowPlayingInfoCenter live behind separate platform packages in the
// future (M5 finish).
package mpris

import (
	"github.com/godbus/dbus/v5"
)

// Callbacks fires on incoming MPRIS method calls + on writable-property
// changes. nil callbacks are skipped silently — the matching D-Bus call
// still succeeds but does nothing, which keeps the iface advertising the
// capability without crashing if Aria starts before its handlers wire up.
type Callbacks struct {
	Play        func()
	Pause       func()
	PlayPause   func()
	Stop        func()
	Next        func()
	Previous    func()
	Seek        func(offsetMicros int64)
	SetPosition func(trackPath dbus.ObjectPath, micros int64)
	SetVolume   func(volume float64) // 0.0-1.0
	SetShuffle  func(on bool)
	SetLoop     func(status string) // "None"|"Track"|"Playlist"
	OpenURI     func(uri string)
	Raise       func()
	Quit        func()
}

// State is the snapshot pushed via UpdateState to refresh exported props.
// Any field set to its zero value still writes — callers should provide
// a full snapshot every push (cheap; godbus only emits PropertiesChanged
// for values that actually changed).
type State struct {
	PlaybackStatus string // "Playing"|"Paused"|"Stopped"
	LoopStatus     string // "None"|"Track"|"Playlist"
	Shuffle        bool
	Volume         float64                 // 0.0-1.0
	PositionMicros int64                   // current track position in microseconds
	Metadata       map[string]dbus.Variant // build via BuildMetadata
	CanGoNext      bool
	CanGoPrevious  bool
	CanPlay        bool
	CanPause       bool
	CanSeek        bool
}

// BuildMetadata builds the Metadata dict in the shape MPRIS clients
// expect. trackID is used to construct the mpris:trackid object path —
// pass the Spotify URI's bare ID portion. artists is the list of artist
// names; albumArtists falls back to artists when nil.
func BuildMetadata(trackID, title, album string, artists, albumArtists []string, durationMicros int64, artURL string) map[string]dbus.Variant {
	if albumArtists == nil {
		albumArtists = artists
	}
	// trackid must be a valid D-Bus object path — replace anything
	// outside [A-Za-z0-9_/] with underscores so colons/dashes don't blow
	// up the parse.
	safeID := safeObjectPathSegment(trackID)
	path := dbus.ObjectPath("/aria/track/" + safeID)
	m := map[string]dbus.Variant{
		"mpris:trackid":     dbus.MakeVariant(path),
		"mpris:length":      dbus.MakeVariant(durationMicros),
		"xesam:title":       dbus.MakeVariant(title),
		"xesam:album":       dbus.MakeVariant(album),
		"xesam:artist":      dbus.MakeVariant(artists),
		"xesam:albumArtist": dbus.MakeVariant(albumArtists),
	}
	if artURL != "" {
		m["mpris:artUrl"] = dbus.MakeVariant(artURL)
	}
	return m
}

func safeObjectPathSegment(s string) string {
	if s == "" {
		return "unknown"
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "unknown"
	}
	return string(out)
}
