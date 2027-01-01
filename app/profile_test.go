package app

import (
	"testing"

	"aria.fm/internal/mpris"
	"aria.fm/internal/profile"
)

// Two profiles on one machine are two devices: the engine derives the
// device id from the name (aria.fm-lvd1).
func TestTheDeviceNameCarriesTheProfile(t *testing.T) {
	for _, c := range []struct{ host, profile, want string }{
		{"nova", "", "aria.fm (nova)"},
		{"nova", "test", "aria.fm (nova, test)"},
		{"", "test", "aria.fm (test)"},
		{"", "", "aria.fm"},
	} {
		if got := deviceNameOf(c.host, c.profile); got != c.want {
			t.Errorf("%q, %q: %q, want %q", c.host, c.profile, got, c.want)
		}
	}
}

func TestTheMediaBridgeCarriesTheProfile(t *testing.T) {
	old := mprisOpen
	t.Cleanup(func() { mprisOpen = old })
	var bus, title string
	mprisOpen = func(b, n string, _ mpris.State, _ mpris.Callbacks) (*mpris.Server, error) {
		bus, title = b, n
		return &mpris.Server{}, nil
	}
	for name, want := range map[string][2]string{"": {"aria", "aria.fm"}, "test": {"aria_test", "aria.fm (test)"}} {
		t.Setenv(profile.Env, name)
		(&App{}).startMPRIS()
		if [2]string{bus, title} != want {
			t.Errorf("profile %q: %q, %q; want %q", name, bus, title, want)
		}
	}
}
