package app

import (
	"net/netip"
	"reflect"
	"runtime"
	"time"

	"aria.fm/internal/firewall"
)

// While Soloist waits to be chosen, another device has to reach it over the
// network, and a firewall that keeps it out shows nowhere: the setup waited
// for ever (aria.fm-4u56).

// SoloistFirewall is this computer's firewall keeping other devices from
// Soloist, or having let them in when the listener asked.
type SoloistFirewall struct {
	Port int
	Nets []netip.Prefix
	// Open is that the listener let them in, until the setup is done.
	Open bool
}

// portWatch is how often the firewall is looked at while Soloist waits.
var portWatch = 2 * time.Second

// firewalls is internal/firewall, or a test's.
type firewalls struct {
	blocked func(port int) []netip.Prefix
	open    func(nets []netip.Prefix, port int) (shut func(), done <-chan struct{}, err error)
}

var systemFirewall = firewalls{blocked: firewall.Blocked, open: firewall.Open}

// phoneOnly is whether the service has no desktop app for this kind of
// computer, so that Soloist can only be chosen from another device.
func phoneOnly(goos, goarch string) bool { return goos == "linux" && goarch != "amd64" }

var soloistPhoneOnly = phoneOnly(runtime.GOOS, runtime.GOARCH)

// watchFirewall keeps what the window says of the firewall true until done
// closes. port is asked each time: Soloist listens a moment after it starts.
func (a *App) watchFirewall(done <-chan struct{}, port func() int) {
	for {
		a.lookAtFirewall(port())
		select {
		case <-done:
			return
		case <-time.After(portWatch):
		}
	}
}

func (a *App) lookAtFirewall(port int) {
	a.mu.RLock()
	look := a.soloState.Stage == SoloistPairing && a.soloShut == nil
	a.mu.RUnlock()
	if !look {
		return
	}
	var wall *SoloistFirewall
	if port != 0 {
		if nets := a.firewall.blocked(port); len(nets) > 0 {
			wall = &SoloistFirewall{Port: port, Nets: nets}
		}
	}
	a.mu.Lock()
	// It may have been opened, or the setup be done, while it was read.
	same := a.soloState.Stage != SoloistPairing || a.soloShut != nil || reflect.DeepEqual(a.soloWall, wall)
	if !same {
		a.soloWall = wall
	}
	a.mu.Unlock()
	if !same {
		if wall != nil {
			playbackLog.Info("soloist: the firewall keeps other devices out", "port", port, "networks", wall.Nets)
		}
		a.emitEvent(SoloistChanged{a.Soloist()})
	}
}

// AllowSoloist lets other devices on this computer's network reach Soloist
// until it has been chosen, and returns once they can, or the listener has
// not given their password: firewall.ErrDeclined, firewall.ErrCannotAsk.
func (a *App) AllowSoloist() error {
	a.mu.RLock()
	wall := a.soloWall
	a.mu.RUnlock()
	if wall == nil || wall.Open {
		return nil
	}
	shut, done, err := a.firewall.open(wall.Nets, wall.Port)
	if err != nil {
		playbackLog.Warn("soloist: the firewall was not opened", "err", err)
		return err
	}
	a.mu.Lock()
	wanted := a.soloState.Stage == SoloistPairing && a.soloShut == nil && a.soloWall != nil && a.soloWall.Port == wall.Port
	if wanted {
		a.soloShut = shut
		a.soloWall = &SoloistFirewall{Port: wall.Port, Nets: wall.Nets, Open: true}
	}
	a.mu.Unlock()
	if !wanted {
		shut() // chosen or stopped while the password was typed
		return nil
	}
	playbackLog.Info("soloist: the firewall lets other devices in for the setup", "port", wall.Port, "networks", wall.Nets)
	a.emitEvent(SoloistChanged{a.Soloist()})
	go func() {
		<-done
		playbackLog.Info("soloist: the firewall is shut again", "port", wall.Port)
		a.mu.Lock()
		if w := a.soloWall; w != nil && w.Open && w.Port == wall.Port {
			// Its half hour ran out: the next look says it is in the way.
			a.soloShut, a.soloWall = nil, nil
		}
		a.mu.Unlock()
	}()
	return nil
}

// leaveFirewallLocked shuts what AllowSoloist opened. Called with mu held.
func (a *App) leaveFirewallLocked() {
	if a.soloShut != nil {
		a.soloShut()
	}
	a.soloShut, a.soloWall = nil, nil
}
