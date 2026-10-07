//go:build linux || freebsd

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
//
// On Linux go-keyring talks to the freedesktop Secret Service over D-Bus
// (gnome-keyring, kwallet, KeePassXC's integration, ...). That service is not
// guaranteed to exist: a minimal WM session, a headless-ish login, a container,
// and — the case that surfaced this — a Flatpak sandbox without
// --talk-name=org.freedesktop.secrets all leave the name unowned.
//
// Before this check, every such failure propagated out of store.load(), failed
// auth.New, and killed sidecar startup, so the app could not open at all. That
// presented as a broken build rather than a missing keyring, because the only
// visible symptom was the sidecar never binding its port.
//
// Classified by D-Bus error name rather than message text, since the messages
// are localised and vary between bus implementations.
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
			// The bus refused us the name outright. Distinct from a locked
			// keyring, which answers on the wire and is NOT treated as
			// unavailable — see below.
			"org.freedesktop.DBus.Error.AccessDenied",
			"org.freedesktop.DBus.Error.NotSupported":
			return true
		}
		return false
	}

	// No DBUS_SESSION_BUS_ADDRESS, so godbus falls back to autolaunching a bus
	// by exec'ing dbus-launch — which a minimal image simply does not have:
	//
	//   exec: "dbus-launch": executable file not found in $PATH
	//
	// godbus returns that raw *exec.Error unwrapped, so it carries neither a
	// D-Bus name nor a godbus message. Caught by type: the only subprocess the
	// keyring path ever spawns is the bus autolaunch, so an exec failure here
	// can only mean "no session bus is obtainable".
	//
	// This is not a corner case — it is the default state of any bare
	// container, and it is how aria.fm's own CI runs.
	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return true
	}

	// The bus address is set but nothing is listening there — a stale
	// DBUS_SESSION_BUS_ADDRESS, or a sandbox that did not bind the socket.
	// godbus surfaces the raw dial failure, so this arrives as *net.OpError
	// ("dial unix /run/user/1000/bus: connect: no such file or directory")
	// with no D-Bus name and no godbus message to match.
	//
	// Matched by type rather than on "no such file or directory", which as a
	// substring would also swallow unrelated I/O failures and silently present
	// a signed-in user as signed out.
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}

	// No bus address could be determined at all. godbus returns a plain
	// errors.New here, so the message is the only signal available. These are
	// the literal strings godbus v5 constructs (conn.go, conn_other.go).
	msg := err.Error()
	for _, s := range []string{
		// go-keyring's own Secret Service client, not godbus: it reports
		// "failed to unlock correct collection '<path>'" when the unlock step
		// leaves it without exactly one usable collection. On a host with no
		// Secret Service provider at all — FreeBSD's default, and any session
		// where D-Bus is up but nothing owns org.freedesktop.secrets — that is
		// the error the caller sees, and it carries no D-Bus name, no
		// *exec.Error and no *net.OpError for the checks above to match on.
		//
		// NOTE: a locked-but-present keyring can produce this too, so treating
		// it as unavailable means such a session degrades to the file store
		// instead of erroring. That is the better failure: the app still starts
		// and still persists, rather than refusing to run.
		"failed to unlock correct collection",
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
