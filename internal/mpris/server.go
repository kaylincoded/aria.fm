//go:build linux

// D-Bus implementation of the MPRIS surface declared in types.go.
// linux-only: macOS has no session D-Bus, so darwin compiles the stub
// instead of a server that can never connect (bead aria.fm-tkl).
package mpris

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	objectPath  = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootIface   = "org.mpris.MediaPlayer2"
	playerIface = "org.mpris.MediaPlayer2.Player"
)

// Server owns the D-Bus connection + exported handlers. One per process.
type Server struct {
	conn  *dbus.Conn
	props *prop.Properties
	cbs   Callbacks
	mu    sync.Mutex
}

// Supported is whether this build has a bridge to publish.
const Supported = true

// NewServer connects to the session bus, requests the MPRIS bus name, and
// exports the MediaPlayer2 + .Player interfaces. identity is the
// human-readable name shown in MPRIS clients (e.g. "aria.fm"). busSuffix is
// appended after "org.mpris.MediaPlayer2." (e.g. "aria" →
// "org.mpris.MediaPlayer2.aria"). If the name is already owned, a
// ".instance<pid>" suffix is appended per the MPRIS spec.
func NewServer(busSuffix, identity string, initial State, cbs Callbacks) (*Server, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("mpris: connect session bus: %w", err)
	}

	primary := fmt.Sprintf("org.mpris.MediaPlayer2.%s", busSuffix)
	reply, err := conn.RequestName(primary, dbus.NameFlagDoNotQueue)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: request name %q: %w", primary, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		// Spec-compliant fallback for multi-instance: append .instance<pid>.
		fallback := fmt.Sprintf("%s.instance%d", primary, os.Getpid())
		reply, err = conn.RequestName(fallback, dbus.NameFlagDoNotQueue)
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("mpris: request name %q: %w", fallback, err)
		}
		if reply != dbus.RequestNameReplyPrimaryOwner {
			_ = conn.Close()
			return nil, errors.New("mpris: bus name unavailable even with instance suffix")
		}
	}

	props, err := prop.Export(conn, objectPath, propSpec(identity, initial, cbs))
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: export props: %w", err)
	}

	root := &rootHandler{cbs: cbs}
	player := &playerHandler{cbs: cbs}
	if err := conn.Export(root, objectPath, rootIface); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: export root: %w", err)
	}
	// A method table so the spec's "Seek" can map to seekRelative (see there).
	if err := conn.ExportMethodTable(map[string]any{
		"Next":        player.Next,
		"Previous":    player.Previous,
		"Pause":       player.Pause,
		"PlayPause":   player.PlayPause,
		"Stop":        player.Stop,
		"Play":        player.Play,
		"Seek":        player.seekRelative,
		"SetPosition": player.SetPosition,
		"OpenUri":     player.OpenUri,
	}, objectPath, playerIface); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: export player: %w", err)
	}

	node := &introspect.Node{
		Name: string(objectPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			rootIntrospect(),
			playerIntrospect(),
		},
	}
	if err := conn.Export(
		introspect.NewIntrospectable(node),
		objectPath,
		"org.freedesktop.DBus.Introspectable",
	); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: export introspect: %w", err)
	}

	return &Server{conn: conn, props: props, cbs: cbs}, nil
}

// Close releases the bus name and tears down the connection.
func (s *Server) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.Close()
}

// UpdateState pushes new property values. godbus emits PropertiesChanged
// for any value that actually differs from the cached one. Position is
// updated WITHOUT emitting PropertiesChanged (per MPRIS spec — clients
// poll Position or watch the Seeked signal).
func (s *Server) UpdateState(st State) {
	if s == nil || s.props == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.props.SetMust(playerIface, "PlaybackStatus", st.PlaybackStatus)
	s.props.SetMust(playerIface, "LoopStatus", st.LoopStatus)
	s.props.SetMust(playerIface, "Shuffle", st.Shuffle)
	s.props.SetMust(playerIface, "Volume", st.Volume)
	// Position is read-only + non-emitting per spec; SetMust still works
	// because we configured Emit: prop.EmitFalse in propSpec.
	s.props.SetMust(playerIface, "Position", st.PositionMicros)
	if st.Metadata != nil {
		s.props.SetMust(playerIface, "Metadata", st.Metadata)
	}
	s.props.SetMust(playerIface, "CanGoNext", st.CanGoNext)
	s.props.SetMust(playerIface, "CanGoPrevious", st.CanGoPrevious)
	s.props.SetMust(playerIface, "CanPlay", st.CanPlay)
	s.props.SetMust(playerIface, "CanPause", st.CanPause)
	s.props.SetMust(playerIface, "CanSeek", st.CanSeek)
}

// EmitSeeked fires the Player.Seeked signal — clients use it to refresh
// their progress indicator on out-of-band seeks. Call after any local
// seek that wasn't initiated via the MPRIS Seek/SetPosition methods.
func (s *Server) EmitSeeked(positionMicros int64) {
	if s == nil || s.conn == nil {
		return
	}
	_ = s.conn.Emit(objectPath, playerIface+".Seeked", positionMicros)
}

// === D-Bus method receivers ===

type rootHandler struct{ cbs Callbacks }

func (r *rootHandler) Raise() *dbus.Error {
	if r.cbs.Raise != nil {
		r.cbs.Raise()
	}
	return nil
}
func (r *rootHandler) Quit() *dbus.Error {
	if r.cbs.Quit != nil {
		r.cbs.Quit()
	}
	return nil
}

type playerHandler struct{ cbs Callbacks }

func (p *playerHandler) Next() *dbus.Error {
	if p.cbs.Next != nil {
		p.cbs.Next()
	}
	return nil
}
func (p *playerHandler) Previous() *dbus.Error {
	if p.cbs.Previous != nil {
		p.cbs.Previous()
	}
	return nil
}
func (p *playerHandler) Pause() *dbus.Error {
	if p.cbs.Pause != nil {
		p.cbs.Pause()
	}
	return nil
}
func (p *playerHandler) PlayPause() *dbus.Error {
	if p.cbs.PlayPause != nil {
		p.cbs.PlayPause()
	}
	return nil
}
func (p *playerHandler) Stop() *dbus.Error {
	if p.cbs.Stop != nil {
		p.cbs.Stop()
	}
	return nil
}
func (p *playerHandler) Play() *dbus.Error {
	if p.cbs.Play != nil {
		p.cbs.Play()
	}
	return nil
}

// seekRelative backs the MPRIS Player.Seek D-Bus method. Not named Seek, which
// would trip go vet's io.Seeker stdmethods check; NewServer's method table
// exports it as "Seek".
func (p *playerHandler) seekRelative(offset int64) *dbus.Error {
	if p.cbs.Seek != nil {
		p.cbs.Seek(offset)
	}
	return nil
}
func (p *playerHandler) SetPosition(trackPath dbus.ObjectPath, position int64) *dbus.Error {
	if p.cbs.SetPosition != nil {
		p.cbs.SetPosition(trackPath, position)
	}
	return nil
}
func (p *playerHandler) OpenUri(uri string) *dbus.Error {
	if p.cbs.OpenURI != nil {
		p.cbs.OpenURI(uri)
	}
	return nil
}

// === property spec ===

func propSpec(identity string, initial State, cbs Callbacks) map[string]map[string]*prop.Prop {
	// Root interface — mostly static descriptors.
	root := map[string]*prop.Prop{
		// What the host wired, not a promise: with no window to raise,
		// saying so would offer a click that does nothing.
		"CanQuit":      readOnlyProp(cbs.Quit != nil),
		"CanRaise":     readOnlyProp(cbs.Raise != nil),
		"HasTrackList": readOnlyProp(false),
		"Identity":     readOnlyProp(identity),
		"DesktopEntry": readOnlyProp(desktopEntry(os.Getenv)),
		// None: nothing acts on OpenUri yet, so advertising a scheme would
		// be a false promise. Schemes will come from the provider
		// (aria.fm-lf48.3.1).
		"SupportedUriSchemes": readOnlyProp([]string{}),
		"SupportedMimeTypes":  readOnlyProp([]string{}),
	}

	// Player interface — playback control + state.
	player := map[string]*prop.Prop{
		"PlaybackStatus": readOnlyProp(orDefault(initial.PlaybackStatus, "Stopped")),
		"LoopStatus": {
			Value:    orDefault(initial.LoopStatus, "None"),
			Writable: true,
			Emit:     prop.EmitTrue,
			Callback: func(c *prop.Change) *dbus.Error {
				if cbs.SetLoop != nil {
					if s, ok := c.Value.(string); ok {
						cbs.SetLoop(s)
					}
				}
				return nil
			},
		},
		"Rate": {
			Value:    1.0,
			Writable: true,
			Emit:     prop.EmitTrue,
			Callback: nil, // rate-change ignored; not supported
		},
		"Shuffle": {
			Value:    initial.Shuffle,
			Writable: true,
			Emit:     prop.EmitTrue,
			Callback: func(c *prop.Change) *dbus.Error {
				if cbs.SetShuffle != nil {
					if b, ok := c.Value.(bool); ok {
						cbs.SetShuffle(b)
					}
				}
				return nil
			},
		},
		"Metadata": readOnlyProp(coalesceMetadata(initial.Metadata)),
		"Volume": {
			Value:    initial.Volume,
			Writable: true,
			Emit:     prop.EmitTrue,
			Callback: func(c *prop.Change) *dbus.Error {
				if cbs.SetVolume != nil {
					if v, ok := c.Value.(float64); ok {
						cbs.SetVolume(v)
					}
				}
				return nil
			},
		},
		// Position: read-only, non-emitting per spec (would spam every tick).
		"Position": {
			Value:    initial.PositionMicros,
			Writable: false,
			Emit:     prop.EmitFalse,
		},
		"MinimumRate":   readOnlyProp(1.0),
		"MaximumRate":   readOnlyProp(1.0),
		"CanGoNext":     readOnlyProp(initial.CanGoNext),
		"CanGoPrevious": readOnlyProp(initial.CanGoPrevious),
		"CanPlay":       readOnlyProp(initial.CanPlay),
		"CanPause":      readOnlyProp(initial.CanPause),
		"CanSeek":       readOnlyProp(initial.CanSeek),
		"CanControl":    readOnlyProp(true),
	}

	return map[string]map[string]*prop.Prop{
		rootIface:   root,
		playerIface: player,
	}
}

func readOnlyProp(value any) *prop.Prop {
	return &prop.Prop{
		Value:    value,
		Writable: false,
		Emit:     prop.EmitTrue,
	}
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func coalesceMetadata(m map[string]dbus.Variant) map[string]dbus.Variant {
	if m == nil {
		// Empty Metadata dict must still have a valid trackid path or
		// some clients (gnome-shell) trip on the prop type. Use a
		// placeholder "no track" path.
		return map[string]dbus.Variant{
			"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/aria/track/none")),
		}
	}
	return m
}

// === introspection XML ===

func rootIntrospect() introspect.Interface {
	return introspect.Interface{
		Name: rootIface,
		Methods: []introspect.Method{
			{Name: "Raise"},
			{Name: "Quit"},
		},
		Properties: []introspect.Property{
			{Name: "CanQuit", Type: "b", Access: "read"},
			{Name: "CanRaise", Type: "b", Access: "read"},
			{Name: "HasTrackList", Type: "b", Access: "read"},
			{Name: "Identity", Type: "s", Access: "read"},
			{Name: "DesktopEntry", Type: "s", Access: "read"},
			{Name: "SupportedUriSchemes", Type: "as", Access: "read"},
			{Name: "SupportedMimeTypes", Type: "as", Access: "read"},
		},
	}
}

func playerIntrospect() introspect.Interface {
	return introspect.Interface{
		Name: playerIface,
		Methods: []introspect.Method{
			{Name: "Next"},
			{Name: "Previous"},
			{Name: "Pause"},
			{Name: "PlayPause"},
			{Name: "Stop"},
			{Name: "Play"},
			{Name: "Seek", Args: []introspect.Arg{{Name: "Offset", Type: "x", Direction: "in"}}},
			{Name: "SetPosition", Args: []introspect.Arg{
				{Name: "TrackId", Type: "o", Direction: "in"},
				{Name: "Position", Type: "x", Direction: "in"},
			}},
			{Name: "OpenUri", Args: []introspect.Arg{{Name: "Uri", Type: "s", Direction: "in"}}},
		},
		Signals: []introspect.Signal{
			{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}},
		},
		Properties: []introspect.Property{
			{Name: "PlaybackStatus", Type: "s", Access: "read"},
			{Name: "LoopStatus", Type: "s", Access: "readwrite"},
			{Name: "Rate", Type: "d", Access: "readwrite"},
			{Name: "Shuffle", Type: "b", Access: "readwrite"},
			{Name: "Metadata", Type: "a{sv}", Access: "read"},
			{Name: "Volume", Type: "d", Access: "readwrite"},
			{Name: "Position", Type: "x", Access: "read"},
			{Name: "MinimumRate", Type: "d", Access: "read"},
			{Name: "MaximumRate", Type: "d", Access: "read"},
			{Name: "CanGoNext", Type: "b", Access: "read"},
			{Name: "CanGoPrevious", Type: "b", Access: "read"},
			{Name: "CanPlay", Type: "b", Access: "read"},
			{Name: "CanPause", Type: "b", Access: "read"},
			{Name: "CanSeek", Type: "b", Access: "read"},
			{Name: "CanControl", Type: "b", Access: "read"},
		},
	}
}

// desktopEntry is the app's desktop file without ".desktop", which an MPRIS
// client uses to find the player's icon and launcher: aria-fm.desktop from
// the packages and the AppImage, and under Flatpak the app id, which is
// what its desktop file is named.
func desktopEntry(getenv func(string) string) string {
	if id := getenv("FLATPAK_ID"); id != "" {
		return id
	}
	return "aria-fm"
}
