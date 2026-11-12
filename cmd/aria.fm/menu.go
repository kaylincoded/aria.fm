package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// menuItem is lib/contextMenu's ContextMenuItem: an action, or a separator
// when sep is set.
type menuItem struct {
	sep      bool
	label    string
	icon     string // a lucide name, or ""
	check    bool   // leading: "check"
	trailing string // "submenu" | "external" | ""
	disabled bool
	danger   bool
	onSelect func()
	submenu  []menuItem
}

func menuSep() menuItem { return menuItem{sep: true} }

// menuState is ContextMenuProvider's: one menu open at a time, at the
// pointer, its items built when it opens.
type menuState struct {
	open  bool
	x, y  float32
	items []menuItem
	// sub is the open submenu's parent row, -1 for none; subY its top.
	sub  int
	subY float32
	// active is the row the keyboard or pointer is on, -1 for none.
	active int
	opened time.Time
}

// openMenu opens items at the pointer over el, as ctxMenu.open does at the
// mouse event; an empty menu doesn't open.
func (s *shell) openMenu(el ui.Element, items []menuItem) {
	if len(items) == 0 {
		return
	}
	b := el.Bounds()
	px, py, _ := el.PointerPosition()
	s.menu = menuState{open: true, x: b.X + px, y: b.Y + py, items: items, sub: -1, active: -1, opened: time.Now()}
}

func (s *shell) closeMenu() { s.menu.open = false }

// drawMenu is ContextMenu.tsx: a card at the pointer, kept inside the
// window, with one level of submenus opening beside their row.
func (s *shell) drawMenu(c *ui.Context) {
	if !s.menu.open {
		return
	}
	m := &s.menu
	ww, wh := c.Size()
	ui.Overlay(c, func() {
		// A press anywhere else, a right-click, or Escape closes it.
		catcher := ui.ButtonBase(c.Key("menu-catcher")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Label("Close menu")
		if catcher.Clicked() || catcher.RightClicked() {
			s.closeMenu()
			return
		}
		c.OnShortcut(0, ui.KeyEscape, s.closeMenu)
		c.OnShortcut(0, ui.KeyDown, func() { m.active = s.menuStep(m.items, m.active, 1) })
		c.OnShortcut(0, ui.KeyUp, func() { m.active = s.menuStep(m.items, m.active, -1) })
		c.OnShortcut(0, ui.KeyEnter, func() {
			if m.active >= 0 {
				s.activate(m.items[m.active], m.active)
			}
		})
		const minW, maxW = 220, 280
		x, y := m.x, m.y
		h := menuHeight(m.items)
		if x+minW > ww-8 {
			x = max(8, ww-8-minW)
		}
		if y+h > wh-8 {
			y = max(8, wh-8-h)
		}
		panel := s.menuPanel(c, "menu", m.items, minW, maxW, false).Absolute().Left(x).Top(y)
		_ = panel
		if m.sub >= 0 && m.sub < len(m.items) && len(m.items[m.sub].submenu) > 0 {
			const subMin = 200
			sx := x + minW - 4
			if sx+subMin > ww-8 {
				sx = x - subMin + 4 // flip left
			}
			sy := y + m.subY
			sh := menuHeight(m.items[m.sub].submenu)
			if sy+sh > wh-8 {
				sy = max(8, wh-8-sh)
			}
			s.menuPanel(c, "submenu", m.items[m.sub].submenu, subMin, 260, true).Absolute().Left(sx).Top(sy)
		}
	})
}

// menuPanel is the menu's card and its rows.
func (s *shell) menuPanel(c *ui.Context, key string, items []menuItem, minW, maxW float32, nested bool) ui.Element {
	k := &s.k
	m := &s.menu
	return ui.Column(c).Key(key).MinWidth(minW).MaxWidth(maxW).Padding(6).Radius(roundMD).
		Background(k.card).BorderWidth(1).BorderColor(k.border).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).
		FontSize(textXS).TextColor(k.foreground).Children(func() {
		y := float32(6)
		for i, it := range items {
			if it.sep {
				ui.Box(c).Key(i).Height(1).Margin(4, -6, 4, -6).Background(withAlpha(k.border, 0.6))
				y += 9
				continue
			}
			rowY := y
			y += menuRowH
			row := ui.ButtonBase(c.Key(i)).Height(menuRowH).PaddingX(8).Radius(6).Label(it.label).Disabled(it.disabled)
			hot := !it.disabled && (row.Hovered() || (!nested && (m.active == i || m.sub == i)))
			if hot {
				row.Background(withAlpha(k.foreground, 0.1))
			}
			if it.disabled {
				row.Opacity(0.4)
			}
			if !nested && row.Hovered() && !it.disabled {
				m.active = i
				if len(it.submenu) > 0 {
					m.sub, m.subY = i, rowY-6
				} else {
					m.sub = -1
				}
			}
			if row.Clicked() && !it.disabled {
				s.activate(it, i)
			}
			ink := k.foreground
			if it.danger {
				ink = k.destructive
			}
			row.Children(func() {
				ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Width(14).Justify(ui.Center).Children(func() {
						if it.check {
							ui.Icon(c, icon("check")).FontSize(12).TextColor(k.success)
						}
					})
					if it.icon != "" {
						ui.Row(c).Width(14).Justify(ui.Center).Opacity(0.8).Children(func() {
							ui.Icon(c, icon(it.icon)).FontSize(14).TextColor(ink)
						})
					}
					ui.Text(c, it.label).TextColor(ink).Grow(1).MinWidth(0).SingleLine()
					switch {
					case it.trailing == "submenu" && !nested:
						ui.Icon(c, icon("chevron-right")).FontSize(12).TextColor(ink).Opacity(0.6)
					case it.trailing == "external":
						ui.Icon(c, icon("external-link")).FontSize(10).TextColor(ink).Opacity(0.6)
					}
				})
			})
		}
	})
}

const menuRowH = 28 // py-1.5 around text-xs

func menuHeight(items []menuItem) float32 {
	h := float32(12 + 2)
	for _, it := range items {
		if it.sep {
			h += 9
		} else {
			h += menuRowH
		}
	}
	return h
}

// activate runs an item: a submenu's parent opens it; anything else closes
// the menu and runs.
func (s *shell) activate(it menuItem, i int) {
	if it.disabled {
		return
	}
	if len(it.submenu) > 0 {
		s.menu.sub, s.menu.active = i, i
		return
	}
	s.closeMenu()
	if it.onSelect != nil {
		it.onSelect()
	}
}

// menuStep moves the keyboard's row by d, past separators and disabled
// rows, wrapping.
func (s *shell) menuStep(items []menuItem, from, d int) int {
	n := len(items)
	i := from
	for range n {
		i = ((i+d)%n + n) % n
		if !items[i].sep && !items[i].disabled {
			return i
		}
	}
	return from
}
