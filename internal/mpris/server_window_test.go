//go:build linux

package mpris

import "testing"

func rootProp(t *testing.T, cbs Callbacks, name string) any {
	t.Helper()
	p, ok := propSpec("aria.fm", State{}, cbs)["org.mpris.MediaPlayer2"][name]
	if !ok {
		t.Fatalf("no root property %s", name)
	}
	return p.Value
}

// CanRaise and CanQuit say what the host can do. They were true whatever
// the callbacks, and the callbacks were empty: a media applet offered to
// bring the player forward and nothing happened (aria.fm-i24e.19.51).
func TestCanRaiseAndQuitFollowTheCallbacks(t *testing.T) {
	for _, name := range []string{"CanRaise", "CanQuit"} {
		if got := rootProp(t, Callbacks{}, name); got != false {
			t.Errorf("%s = %v with no callback to do it", name, got)
		}
		if got := rootProp(t, Callbacks{Raise: func() {}, Quit: func() {}}, name); got != true {
			t.Errorf("%s = %v with a callback wired", name, got)
		}
	}
}

// DesktopEntry is the desktop file's name without ".desktop", which a
// client uses to find the player's icon and launcher. It read "aria.fm",
// which is no desktop file: the packages install aria-fm.desktop, the
// Flatpak fm.aria.Client.desktop.
func TestDesktopEntryNamesTheDesktopFile(t *testing.T) {
	t.Setenv("FLATPAK_ID", "")
	if got := rootProp(t, Callbacks{}, "DesktopEntry"); got != "aria-fm" {
		t.Errorf("DesktopEntry = %q, want aria-fm (aria-fm.desktop)", got)
	}
	t.Setenv("FLATPAK_ID", "fm.aria.Client")
	if got := rootProp(t, Callbacks{}, "DesktopEntry"); got != "fm.aria.Client" {
		t.Errorf("DesktopEntry = %q under Flatpak, want the app id fm.aria.Client", got)
	}
}
