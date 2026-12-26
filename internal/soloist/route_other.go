//go:build !linux

package soloist

import (
	"context"
	"os/exec"
)

// Route is where the program's audio is shaped, which only Linux has yet.
type Route struct{}

// CanRoute is whether this computer can have one.
func CanRoute() bool { return false }

// OpenRoute makes none here.
func (h Home) OpenRoute(context.Context, Sound) (*Route, error) { return nil, nil }

// Set does nothing here.
func (r *Route) Set(Sound) {}

// Close does nothing here.
func (r *Route) Close() {}

func (r *Route) take(*exec.Cmd) {}
