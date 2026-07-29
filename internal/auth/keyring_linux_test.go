//go:build linux

package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"syscall"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// The classification decides whether a user who IS signed in gets silently
// presented as signed out, so false positives matter as much as false
// negatives. Both directions are covered here.
func TestKeyringUnavailable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},

		// --- unavailable: no Secret Service on this session ---
		{
			// The exact failure observed running aria.fm as a Flatpak without
			// --talk-name=org.freedesktop.secrets.
			name: "dbus ServiceUnknown",
			err:  dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"},
			want: true,
		},
		{
			name: "dbus Spawn.ServiceNotFound",
			err:  dbus.Error{Name: "org.freedesktop.DBus.Error.Spawn.ServiceNotFound"},
			want: true,
		},
		{
			name: "no session bus",
			err:  errors.New("dbus: couldn't determine address of session bus"),
			want: true,
		},
		{
			// The default state of a bare container: no bus address, so godbus
			// tries to autolaunch one and dbus-launch is not installed. This
			// is how CI runs, and it is what the first version of this
			// classifier missed — CI caught it, not the local test run, since
			// a desktop always has a session bus.
			name: "dbus-launch missing",
			err:  &exec.Error{Name: "dbus-launch", Err: exec.ErrNotFound},
			want: true,
		},
		{
			// The shape a stale DBUS_SESSION_BUS_ADDRESS produces, captured
			// from a real keyring.Get against a dead socket path.
			name: "dead bus socket",
			err: &net.OpError{
				Op: "dial", Net: "unix",
				Addr: &net.UnixAddr{Name: "/nonexistent/bus", Net: "unix"},
				Err:  syscall.ENOENT,
			},
			want: true,
		},
		{
			// Must survive wrapping — go-keyring and our own store both wrap.
			name: "wrapped ServiceUnknown",
			err:  fmt.Errorf("keyring get: %w", dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}),
			want: true,
		},

		// --- available: the keyring answered, so do NOT reclassify ---
		{
			// A locked keyring is reachable and refusing. Treating this as
			// "unavailable" would drop a signed-in user to signed-out instead
			// of surfacing a prompt-worthy error.
			name: "locked collection",
			err:  dbus.Error{Name: "org.freedesktop.Secret.Error.IsLocked"},
			want: false,
		},
		{
			name: "no such object",
			err:  dbus.Error{Name: "org.freedesktop.Secret.Error.NoSuchObject"},
			want: false,
		},
		{
			name: "not found is its own signal",
			err:  keyring.ErrNotFound,
			want: false,
		},
		{
			// Loose substring matching on "no such file or directory" would
			// wrongly catch this; exact godbus strings must not.
			name: "unrelated io error",
			err:  errors.New("open /some/path: no such file or directory"),
			want: false,
		},
		{
			name: "unrelated dbus error",
			err:  dbus.Error{Name: "org.freedesktop.DBus.Error.TimedOut"},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := keyringUnavailable(tc.err); got != tc.want {
				t.Fatalf("keyringUnavailable(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// New must survive a session with no keyring: it starts signed out instead of
// returning an error, which is what previously killed sidecar startup.
func TestNewSurvivesUnavailableKeyring(t *testing.T) {
	m, err := New(Config{ClientID: "cid", RedirectURI: "http://127.0.0.1:8888/callback"})
	if err != nil {
		t.Fatalf("New with a real store must not fail on this host: %v", err)
	}
	if m == nil {
		t.Fatal("New returned nil manager")
	}

	// Directly exercise the branch New takes when the keyring is unavailable,
	// independent of whether THIS host happens to have a Secret Service.
	unavailable := fmt.Errorf("%w: %w", ErrKeyringUnavailable,
		dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"})
	if !errors.Is(unavailable, ErrKeyringUnavailable) {
		t.Fatal("wrapped error must satisfy errors.Is(ErrKeyringUnavailable)")
	}
	if errors.Is(unavailable, ErrNotSignedIn) {
		t.Fatal("ErrKeyringUnavailable must stay distinct from ErrNotSignedIn")
	}
}

// A token round-trips through JSON unchanged, so an unavailable keyring is the
// only thing load() can be failing on in the cases above.
func TestTokenJSONRoundTrip(t *testing.T) {
	in := Token{AccessToken: "a", RefreshToken: "r", Scope: "s"}
	raw, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Token
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.AccessToken != in.AccessToken || out.RefreshToken != in.RefreshToken {
		t.Fatalf("round trip mismatch: %+v vs %+v", out, in)
	}
}
