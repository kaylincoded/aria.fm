package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A row's menu is the keyboard's too (aria.fm-wqpx): Shift+F10 or the
// Menu key on the row the keys are on opens its menu at the row, its first
// row chosen; Escape gives the focus back. Since aria.fm-q8sq a track list
// is one stop of Tab and the keys choose its row, so these tests Tab to
// the list and move to the row, where they tabbed to the row itself.

// tabTo presses Tab until label has the focus.
func tabTo(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for range 600 {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if tt.Focused(label) {
			settle(tt)
			return
		}
	}
	t.Fatalf("Tab never reaches %q", label)
}

// chooseRow moves the choice of the list labeled list, which has the
// focus, down to the row named name.
func chooseRow(t *testing.T, tt *ui.Tester, list, name string) {
	t.Helper()
	for range 50 {
		if chosenRow(tt, list) == name {
			return
		}
		press(tt, ui.KeyDown)
	}
	t.Fatalf("Down never chooses %q in %q (on %q)", name, list, chosenRow(tt, list))
}

func TestTheMenuKeyOpensARowsMenu(t *testing.T) {
	for _, c := range []struct {
		name string
		mods ui.Modifiers
		key  ui.Key
	}{
		{"Shift+F10", ui.Shift, ui.KeyF10},
		{"the Menu key", 0, ui.KeyContextMenu},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, tt, calls := newTestShell(t, 1280, 800, false)
			arrive(tt)
			tabsTo(t, tt, libraryListLabel, 60)
			chooseRow(t, tt, libraryListLabel, "Neon Grave")
			row := place(t, tt, "Neon Grave")
			tt.Key(c.mods, c.key)
			settle(tt)
			if !s.menu.open {
				t.Fatalf("%s on a focused row opens no menu", c.name)
			}
			shot(t, tt, "menukey-row")
			if s.menu.active != menuStep(s.menu.items, -1, 1) {
				t.Errorf("the menu opened with row %d chosen, want its first", s.menu.active)
			}
			if s.menu.y < row.Y || s.menu.y > row.Y+row.H+8 {
				t.Errorf("the menu opened at y=%v, away from the row at %+v", s.menu.y, row)
			}
			// The row's menu, not another's: Add to queue queues Neon Grave.
			queue := menuRowIndex(t, s, "Add to queue")
			for s.menu.active != queue {
				press(tt, ui.KeyDown)
			}
			drain(calls)
			press(tt, ui.KeyEnter)
			if got := next(t, calls); got != "queue" {
				t.Errorf("Enter on Add to queue called %q", got)
			}
			settle(tt)
			if s.menu.open || !tt.Focused(libraryListLabel) || chosenRow(tt, libraryListLabel) != "Neon Grave" {
				t.Errorf("after the menu: open=%v, the list has the focus=%v, on %q", s.menu.open, tt.Focused(libraryListLabel), chosenRow(tt, libraryListLabel))
			}
		})
	}
}

// The queue panel's rows take the same keys.
func TestTheMenuKeyOpensAQueueRowsMenu(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	edit(s, tt, func() { s.showPanel(panelQueue) })
	settle(tt)
	tabsTo(t, tt, queueListLabel, 60)
	chooseRow(t, tt, queueListLabel, "Hollow Static")
	tt.Key(ui.Shift, ui.KeyF10)
	settle(tt)
	if !s.menu.open {
		t.Fatal("Shift+F10 on a queue row opens no menu")
	}
	press(tt, ui.KeyEscape)
	if s.menu.open || !tt.Focused(queueListLabel) || chosenRow(tt, queueListLabel) != "Hollow Static" {
		t.Errorf("Escape: open=%v, the queue's list has the focus=%v, on %q", s.menu.open, tt.Focused(queueListLabel), chosenRow(tt, queueListLabel))
	}
}
