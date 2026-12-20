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
	// The keys on Neon Grave's row, its list being one stop of Tab
	// (aria.fm-q8sq).
	tabsTo(t, tt, libraryListLabel, 60)
	chooseRow(t, tt, libraryListLabel, "Neon Grave")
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

	// The card keeps the keyboard's focus; assistive technology follows
	// the row the arrows choose, as aria-activedescendant.
	for range 2 {
		press(tt, ui.KeyDown)
		want := s.menu.items[s.menu.active].label
		var got []string
		var at ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Focused {
				got = append(got, a.Name)
				at = a.Bounds
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("with %q chosen, assistive technology has the focus on %q", want, got)
			continue
		}
		// The row the arrows chose stands out from the card as a focus
		// indicator must, 3:1: its edge against the card's padding beside it.
		shot(t, tt, "menu-keyed-row")
		img := tt.Image()
		y := int(at.Y + at.H/2)
		edge, card := img.RGBAAt(int(at.X)+1, y), img.RGBAAt(int(at.X)-3, y)
		if c := contrastOf(edge, card); c < 3 {
			t.Errorf("the chosen row %q stands out from the card at %.2f:1, want 3:1", want, c)
		}
	}
}
