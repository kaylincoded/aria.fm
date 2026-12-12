//go:build !linux

package mpris

import "errors"

// Server is a no-op placeholder on platforms without a D-Bus session
// bus (incl. darwin — bead aria.fm-tkl); NewServer always errors and
// app startup degrades to "mpris: disabled" (bead aria.fm-hj7).
type Server struct{}

// Supported is whether this build has a bridge to publish.
const Supported = false

func NewServer(busSuffix, identity string, initial State, cbs Callbacks) (*Server, error) {
	return nil, errors.New("mpris: unsupported platform")
}

func (s *Server) Close() error { return nil }

func (s *Server) UpdateState(st State) {}

func (s *Server) EmitSeeked(positionMicros int64) {}
