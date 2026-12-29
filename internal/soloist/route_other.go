//go:build !linux && !darwin

package soloist

import (
	"context"
	"os/exec"
)

// Route is where the program's audio is shaped, which Windows has not yet.
type Route struct{}

// CanRoute is whether this computer can have one.
func CanRoute() bool { return false }

// OpenRoute makes none here.
func (h Home) OpenRoute(context.Context, Sound, func(bool), func(bool)) (*Route, error) {
	return nil, nil
}

// Set does nothing here.
func (r *Route) Set(Sound) {}

// Close does nothing here.
func (r *Route) Close() {}

// Playing does nothing here.
func (r *Route) Playing(bool) {}

// Volume does nothing here.
func (r *Route) Volume(int, int) {}

func (r *Route) follow(int) {}

func (r *Route) take(*exec.Cmd) {}
