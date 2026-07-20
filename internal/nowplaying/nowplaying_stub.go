//go:build !darwin

package nowplaying

import "errors"

// Server is a no-op placeholder on platforms without an MPNowPlayingInfoCenter
// (everything but darwin). NewServer always errors and app startup degrades to
// "nowplaying: disabled", mirroring mpris on non-linux (bead aria.fm-npm).
type Server struct{}

func NewServer(identity string, cbs Callbacks) (*Server, error) {
	return nil, errors.New("nowplaying: unsupported platform")
}

func (s *Server) Update(State) {}

func (s *Server) Run() {}

func (s *Server) Close() error { return nil }
