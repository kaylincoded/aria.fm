package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The menu reads as a menu (aria.fm-sqdo): the card is a menu, its rows
// menu items, and a row with a check mark a checkable item that says
// whether it is on, where the mark alone was only drawn.
func TestTheMenuReadsAsAMenu(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabTo(t, tt, "Neon Grave")
	tt.Key(ui.Shift, ui.KeyF10)
	settle(tt)
	if !s.menu.open {
		t.Fatal("Shift+F10 on a focused row opens no menu")
	}
	// By name among the menu's items: the row's own heart button is
	// named as the menu's Liked Songs row is.
	menus := 0
	items := map[string]ui.AccessInfo{}
	for _, a := range tt.AccessAll() {
		switch a.Role {
		case ui.RoleMenu:
			menus++
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox:
			items[a.Name] = a
		}
	}
	if menus != 1 {
		t.Errorf("%d elements read as a menu while the row's menu is open, want 1", menus)
	}
	checks := 0
	for _, it := range s.menu.items {
		if it.sep {
			continue
		}
		a, ok := items[it.label]
		if !ok {
			t.Errorf("menu row %q does not read as a menu item", it.label)
			continue
		}
		want := ui.RoleMenuItem
		if it.check {
			want = ui.RoleMenuItemCheckBox
			checks++
			if !a.Checked {
				t.Errorf("menu row %q is checked but does not read as checked", it.label)
			}
		}
		if a.Role != want {
			t.Errorf("menu row %q reads as role %v, want %v", it.label, a.Role, want)
		}
	}
	if checks == 0 {
		t.Fatal("the fixture row's menu has no checked row; the test checks nothing")
	}
}
