//go:build linux

package secretstore

import (
	"errors"
	"net"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

// keyringUnavailable reports whether err means "there is no usable Secret
// Service on this session", as opposed to "the keyring worked and said no".
// A minimal WM session, a container, or a Flatpak without
// --talk-name=org.freedesktop.secrets all leave the name unowned.
//
// Classified by D-Bus error name rather than message text, since the messages
// are localized and vary between bus implementations.
func keyringUnavailable(err error) bool {
	if err == nil {
		return false
	}

	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) {
		switch dbusErr.Name {
		case
			// Nothing owns org.freedesktop.secrets and no .service file can
			// activate it — the Flatpak-without-permission case.
			"org.freedesktop.DBus.Error.ServiceUnknown",
			// A .service file exists but activation failed (not installed
			// properly, or the daemon died on start).
			"org.freedesktop.DBus.Error.Spawn.ServiceNotFound",
			"org.freedesktop.DBus.Error.Spawn.ExecFailed",
			"org.freedesktop.DBus.Error.Spawn.ChildExited",
			// The bus refused us the name outright. A locked keyring
			// answers on the wire and is NOT treated as unavailable.
			"org.freedesktop.DBus.Error.AccessDenied",
			"org.freedesktop.DBus.Error.NotSupported":
			return true
		}
		return false
	}

	// No DBUS_SESSION_BUS_ADDRESS and no dbus-launch to autolaunch one (any
	// bare container, including CI). godbus returns a raw *exec.Error, and the
	// bus autolaunch is the only subprocess this path spawns.
	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return true
	}

	// A stale bus address or unbound socket arrives as a raw *net.OpError.
	// Matched by type, not on "no such file or directory", which would also
	// swallow unrelated I/O failures.
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}

	// No bus address at all: godbus returns a plain errors.New, so match the
	// literal strings godbus v5 constructs (conn.go, conn_other.go).
	msg := err.Error()
	for _, s := range []string{
		"dbus: couldn't determine address of session bus",
		"dbus: invalid bus address (no transport)",
		"dbus: invalid bus address (invalid or unsupported transport)",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}
