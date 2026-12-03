package platform

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
)

// electron/main.js's macOS menu (aria.fm-tkl), item for item: the app menu,
// Edit and Window, standard roles only, plus the website link. Elsewhere no
// menu bar, as Electron's setApplicationMenu(null).
func TestAppMenuMatchesElectron(t *testing.T) {
	if m := AppMenu("linux", "v1"); m != nil {
		t.Fatal("a menu bar on linux")
	}
	if m := AppMenu("windows", "v1"); m != nil {
		t.Fatal("a menu bar on windows")
	}
	m := AppMenu("darwin", "v1")
	if m == nil {
		t.Fatal("no menu on macOS")
	}
	// Each entry is a label, a role, or "-" for a separator.
	describe := func(items []*mygo.MenuItem) []string {
		var out []string
		for _, it := range items {
			switch {
			case it.Type == mygo.MenuItemSeparator:
				out = append(out, "-")
			case it.Role != "":
				out = append(out, string(it.Role))
			default:
				out = append(out, it.Label)
			}
		}
		return out
	}
	top := m.Items()
	if got := []string{top[0].Label, top[1].Label, top[2].Label}; len(top) != 3 || !slices.Equal(got, []string{"aria.fm", "Edit", "Window"}) {
		t.Fatalf("top level %v", describe(top))
	}
	want := [][]string{
		{"About aria.fm", "aria.fm Website", "-", "hide", "hideOthers", "unhide", "-", "quit"},
		{"undo", "redo", "-", "cut", "copy", "paste", "selectAll"},
		{"minimize", "close", "-", "front"},
	}
	for i, w := range want {
		if got := describe(top[i].Submenu); !slices.Equal(got, w) {
			t.Errorf("%s: %v, want %v", top[i].Label, got, w)
		}
	}
}

// The About panel says what Electron's setAboutPanelOptions did (aria.fm-air):
// project attribution, no copyright line beyond the license.
func TestAboutPanelOptions(t *testing.T) {
	o := aboutOptions("v1.2.3") // app.version is stamped vX.Y.Z; Electron showed package.json's X.Y.Z
	if o.ApplicationName != "aria.fm" || o.ApplicationVersion != "1.2.3" || o.Version != "" ||
		o.Credits != "https://aria.fm" || o.Copyright != "Cmdly — MIT License" {
		t.Fatalf("%+v", o)
	}
}
