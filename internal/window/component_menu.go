package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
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
// pointer. It keeps the factory that builds its items, not only the items:
// ContextMenu.tsx re-runs it whenever the library set or the user context
// changes, so a saved check, the listener's id or their playlists landing
// after the menu opened show in it (aria.fm-i24e.19.6).
type menuState struct {
	open  bool
	x, y  float32
	build func() []menuItem
	items []menuItem
	// ver counts the item lists built, which the drawn panel is made anew
	// for (drawMenu).
	ver int
	// stamp is what the items were last built from.
	stamp menuStamp
	// asked are the saved checks this menu has started (menuEnsure).
	asked map[string]bool
	// sub is the open submenu's parent row, -1 for none. Its panel hangs
	// off that row wherever it was opened from, the pointer or the keys.
	sub int
	// subFlip is whether the open submenu is drawn left of the menu.
	subFlip bool
	// active is the row the keyboard or the pointer last chose, -1 for
	// none (activeIdx).
	active int
	// keyed is whether the keyboard chose active, which then wears the
	// focus ring (aria.fm-sqdo); the pointer's choice takes it off.
	keyed bool
	// hover is the row the pointer is on: a row is chosen as the pointer
	// ENTERS it (onMouseEnter), so a pointer at rest doesn't take the row
	// back from the arrow keys.
	hover int
	// timer is ContextMenu's one timerRef: a submenu waiting to open
	// (timerRow, after menuOpenDelay) or to close (timerRow -1, after
	// menuCloseDelay); cancel stops it, and after is the window's clock
	// that runs it (ui.Context.After), which drawMenu hands over.
	timer    bool
	timerRow int
	cancel   func()
	after    func(time.Duration, func()) func()
	// ptrX, ptrAt and ptrDX are ptrRef: the pointer's horizontal travel
	// over the last sampling window, which tells a detour toward the open
	// submenu from a move to another row.
	ptrX   float32
	ptrAt  time.Time
	ptrDX  float32
	opened time.Time
}

// The submenu's hover timing and pointer sampling, as ContextMenu.tsx has
// them: eager to open, slow to close, so a diagonal move toward the submenu
// doesn't retract it.
const (
	menuOpenDelay  = 120 * time.Millisecond // SUBMENU_OPEN_MS
	menuCloseDelay = 220 * time.Millisecond // SUBMENU_CLOSE_MS
	menuPtrSample  = 60 * time.Millisecond  // PTR_SAMPLE_MS
	menuPtrToward  = 4                      // PTR_TOWARD_PX
)

// menuStamp is what librarySet's and userContext's subscribers are told
// about, as far as a menu reads it: the library set's revision, and whether
// the listener's id and their playlists have landed. A fetch that failed
// lands nothing, so it moves none of them and re-runs no factory.
type menuStamp struct {
	rev       int
	uid       string
	playlists int // how many are listed, -1 before the list lands
}

func (s *Shell) menuStamp() menuStamp {
	st := menuStamp{rev: s.lib.rev, playlists: -1}
	st.uid, _ = peek[string](s, "user:id")
	if lists, ok := peek[[]types.Playlist](s, "user:playlists"); ok {
		st.playlists = len(lists)
	}
	return st
}

// openMenu opens the menu build makes at at, the pointer's place in the
// window, as ctxMenu.open does at the mouse event; an empty menu doesn't
// open. build is kept and run again as what it reads changes
// (refreshMenu), so it must hold what it needs by value: the list its row
// came from may be replaced while the menu is open. Call it from a handler
// wrapped in s.act, as onRightClick's is.
func (s *Shell) openMenu(at ui.Point, build func() []menuItem) {
	prev := s.menu
	prev.stop()
	// The new menu is in place before its first build, so the checks that
	// build starts are counted as this menu's.
	s.menu = menuState{open: true, x: at.X, y: at.Y, build: build, sub: -1, active: -1, hover: -1,
		opened: time.Now(), asked: map[string]bool{}, ver: prev.ver + 1, after: prev.after}
	s.menu.items = build()
	s.menu.stamp = s.menuStamp()
	if len(s.menu.items) == 0 {
		s.menu = prev
	}
}

// onRightClick runs fn with the pointer's place in the window on a click
// of el with the secondary button, wrapped as s.act does, and returns el.
// It is v0.11's RightClicked: a secondary press of el released inside it,
// not canceled, while el is not disabled (aria.fm-gt8g).
//
// The keyboard has the same menu: Shift+F10 or the Menu key, on el or on
// what inside it has the focus, opens it at el's lower left, with its
// first row chosen, so the arrows and Enter act at once and the focus
// comes back to el as it closes (aria.fm-wqpx).
func (s *Shell) onRightClick(el ui.Element, fn func(at ui.Point)) ui.Element {
	byKey := s.menuByKey(el, fn)
	el.OnShortcut(ui.Shift, ui.KeyF10, byKey)
	el.OnShortcut(0, ui.KeyContextMenu, byKey)
	down := false
	return el.OnPointer(func(ev ui.PointerEvent) {
		switch {
		case ev.Kind == ui.PointerPress && ev.Button == 1:
			down = true
		case ev.Kind == ui.PointerCancel:
			down = false
		case ev.Kind == ui.PointerRelease && ev.Button == 1:
			was := down
			down = false
			b := el.Bounds()
			if was && ev.X >= 0 && ev.Y >= 0 && ev.X < b.W && ev.Y < b.H {
				s.act(func() { fn(ev.Window) })()
			}
		}
	})
}

// menuByKey opens fn's menu under el's top-left corner, as Shift+F10 or
// the Menu key does, its first row chosen and ringed.
func (s *Shell) menuByKey(el ui.Element, fn func(at ui.Point)) func() {
	return s.act(func() {
		b := el.Bounds()
		x, y := el.LocalToWindow(min(16, b.W/2), b.H)
		ver := s.menu.ver
		fn(ui.Point{X: x, Y: y})
		if s.menu.open && s.menu.ver != ver {
			s.menu.active = menuStep(s.menu.items, -1, 1)
			s.menu.keyed = true
		}
	})
}

func (s *Shell) closeMenu() {
	s.menu.open = false
	s.menu.stop()
}

// refreshMenu is ContextMenu's refresh: the open menu's factory runs again
// when the library set or the user context has changed since its items
// were built. The active row and the open submenu keep their index, as
// activeIdx and parentIdx do.
func (s *Shell) refreshMenu() {
	m := &s.menu
	if !m.open || m.build == nil {
		return
	}
	st := s.menuStamp()
	if st == m.stamp {
		return
	}
	m.stamp = st
	m.items = m.build()
	m.ver++
	if m.active >= len(m.items) {
		m.active = -1
	}
	if len(m.items) == 0 {
		s.closeMenu()
	}
}

// menuEnsure is a menu factory's lib.fetchSaved: it asks whether id is
// saved, once for the menu that is open. librarySet tells its subscribers
// about changes only, so a check that fails re-runs nothing there; here a
// failed check still moves the revision, and the factory it re-runs must
// not send the same check again for as long as it keeps failing.
func (s *Shell) menuEnsure(k libKind, id string) {
	if m := &s.menu; m.open && m.asked != nil {
		key := string(k) + ":" + id
		if m.asked[key] {
			return
		}
		m.asked[key] = true
	}
	s.ensureKnown(k, id)
}

// drawMenu is ContextMenu.tsx: a card at the pointer, kept inside the
// window, with one level of submenus opening beside their row. The shell
// calls it once; the overlay shows while a menu is open, and its panel is
// made anew for each list of items (menuState.ver).
func (s *Shell) drawMenu() {
	c := ui.Current()
	m := &s.menu
	m.after = c.After
	// ContextMenu re-runs its factory as the library set or the user
	// context changes under it.
	ui.Watch(bind(s, func() menuStamp {
		if !m.open {
			return m.stamp
		}
		return s.menuStamp()
	}), func(st, _ menuStamp) {
		if m.open && st != m.stamp {
			s.refreshMenu()
			s.touch()
		}
	})
	size := c.Size()
	ui.Show(s.when(func() bool { return m.open }), func() {
		ui.Overlay(func() {
			s.menuOverlay(size)
		})
	})
}

// menuOverlay is the open menu: the press catcher, its keys, the card and
// the submenu.
func (s *Shell) menuOverlay(size ui.Reader[ui.Size]) {
	c := ui.Current()
	m := &s.menu
	// A press anywhere else or a right-click closes it.
	catcher := ui.ButtonBase().Key("menu-catcher").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label("Close menu").
		OnClick(s.act(s.closeMenu))
	s.onRightClick(catcher, func(ui.Point) { s.closeMenu() })
	// The menu takes the keyboard, as ContextMenu's document-level keydown
	// listener does wherever the focus is (aria.fm-i24e.19.16): its keys
	// are the overlay's, which get what the focused element leaves, and
	// the card takes the focus as it appears, so a row or a link that had
	// it doesn't answer Enter itself and the page doesn't scroll under the
	// arrows. MyGo hands the focus back as the menu closes.
	for _, key := range []ui.Key{ui.KeyEscape, ui.KeyDown, ui.KeyUp, ui.KeyEnter} {
		catcher.OverlayShortcut(0, key, s.act(func() { s.menuKey(key) }))
	}
	// ArrowRight and ArrowLeft are taken only while the menu has a use for
	// them (menuKeys).
	ui.Show(s.when(func() bool { cur := m.current(); return cur != nil && cur.submenu != nil }), func() {
		ui.Box().Key("menu-right").OverlayShortcut(0, ui.KeyRight, s.act(func() { s.menuKey(ui.KeyRight) }))
	})
	ui.Show(s.when(func() bool { return m.sub >= 0 }), func() {
		ui.Box().Key("menu-left").OverlayShortcut(0, ui.KeyLeft, s.act(func() { s.menuKey(ui.KeyLeft) }))
	})
	ui.DynamicOn(bind(s, func() int { return m.ver }), func(int) {
		items := m.items
		// Nudged into the window by its own size, 4 clear of the edge
		// (ContextMenu.tsx:113-124 measures the card it has painted
		// hidden). From its 220 minimum, a menu a long label had widened
		// was cut short at the window's edge and ran past it
		// (aria.fm-i24e.33).
		const minW, maxW = 220, 280
		w, h := s.menuWidth(items, minW, maxW, false), menuHeight(items)
		x0, y0 := m.x, m.y
		left := func() float32 {
			if ww := size.Get().Width; x0+w > ww-4 {
				return max(4, ww-w-4)
			}
			return x0
		}
		top := func() float32 {
			if wh := size.Get().Height; y0+h > wh-4 {
				return max(4, wh-h-4)
			}
			return y0
		}
		panel := s.menuPanel("menu", items, minW, maxW, false).
			Style(style.Position(style.Absolute), style.Left(left), style.Top(top)).
			Focusable().FocusRing(false).AutoFocus()
		// trackPointer: the pointer's travel, sampled.
		// On the window's clock, as v0.11 sampled it (c.Now): the wall clock
		// is not the one the tester runs, so no sample ever came 60ms after
		// the first and the travel stayed what it was (aria.fm-gt8g).
		panel.OnPointerMove(func(px, _ float32) {
			now := c.Now()
			if now.Sub(m.ptrAt) < menuPtrSample {
				return
			}
			px += panel.Bounds().X // clientX
			m.ptrDX, m.ptrX, m.ptrAt = px-m.ptrX, px, now
		})
		ui.DynamicOn(bind(s, func() int {
			if m.sub >= 0 && m.sub < len(items) && len(items[m.sub].submenu) > 0 && !items[m.sub].disabled {
				return m.sub
			}
			return -1
		}), func(sub int) {
			if sub < 0 {
				return
			}
			// The menu as it was laid out, which a long label widens past
			// its minimum (rootW; the minimum stands in before there is a
			// layout, as FALLBACK_W does). The submenu hangs 4 clear of it
			// at its parent row's top, the row being under the card's
			// border and p-1.5; with no room for a menu's width right of
			// that row it flips, its right edge 4 clear of the menu's
			// left, whatever its own width (ContextMenu.tsx:149 and
			// 284-288, aria.fm-i24e.23).
			const subMin, rowInset = 200, 1 + 6
			rootW := func() float32 {
				if pw := panel.Size().Get().Width; pw > 0 {
					return pw
				}
				return minW
			}
			sh := menuHeight(items[sub].submenu)
			subTop := func() float32 {
				wh := size.Get().Height
				sy := top() + rowInset + menuRowTop(items, sub)
				if sy+sh > wh-8 {
					sy = max(8, wh-8-sh)
				}
				return sy
			}
			// Taller than the window (a listener with many playlists), the
			// submenu keeps to it and scrolls; the 0.8.x app's ran off the
			// bottom, out of reach (aria.fm-i24e.19.48, PARITY.md).
			s.menuPanel("submenu", items[sub].submenu, subMin, 260, true).
				Style(style.Position(style.Absolute), style.Top(subTop),
					style.MaxHeight(func() float32 { return size.Get().Height - 16 }),
					style.Dynamic(func() style.Attr {
						ww, x, rw := size.Get().Width, left(), rootW()
						m.subFlip = x+rw-rowInset+minW+8 > ww-4
						if m.subFlip {
							return style.Right(ww - (x - 4))
						}
						return style.Left(x + rw + 4)
					})).
				// The submenu's onMouseEnter and onMouseLeave
				// (ContextMenu.tsx:366-367).
				OnHover(func(in bool) {
					s.act(func() {
						if in {
							m.stop()
						} else {
							s.menuSchedule(-1, menuCloseDelay)
						}
					})()
				})
		})
	})
}

// current is the active row when it acts: not a separator, not disabled.
func (m *menuState) current() *menuItem {
	if m.active >= 0 && m.active < len(m.items) && !m.items[m.active].sep && !m.items[m.active].disabled {
		return &m.items[m.active]
	}
	return nil
}

// menuKey is ContextMenu's keydown handler (ContextMenu.tsx:224-272), for
// the key pressed. Escape closes the submenu first, then the menu; the
// arrows step through the rows that act; ArrowRight opens the active row's
// submenu and ArrowLeft closes it; Enter opens a submenu's row or runs any
// other.
//
// ArrowRight and ArrowLeft are taken only while the menu has a use for
// them (menuOverlay). The web handler leaves both to the global keymap
// after acting, so a press that opens or closes a submenu also seeks five
// seconds; here a key goes to one handler, and the menu's wins (PARITY.md).
func (s *Shell) menuKey(key ui.Key) {
	m := &s.menu
	cur := m.current()
	switch key {
	case ui.KeyEscape:
		if m.sub >= 0 {
			m.sub = -1
		} else {
			s.closeMenu()
		}
	case ui.KeyDown:
		m.active, m.keyed = menuStep(m.items, m.active, 1), true
	case ui.KeyUp:
		m.active, m.keyed = menuStep(m.items, m.active, -1), true
	case ui.KeyRight:
		if cur != nil && cur.submenu != nil {
			m.stop()
			s.openSubmenu(m.active)
		}
	case ui.KeyLeft:
		if m.sub >= 0 {
			m.sub = -1
		}
	case ui.KeyEnter:
		if cur == nil {
			return
		}
		if cur.submenu != nil {
			s.openSubmenu(m.active)
		} else {
			s.activate(*cur, m.active)
		}
	}
}

// openSubmenu is openSubmenuAt: row i's submenu, beside row i. An empty
// submenu draws no panel, so it doesn't open.
func (s *Shell) openSubmenu(i int) {
	m := &s.menu
	if i < 0 || i >= len(m.items) || m.items[i].disabled || len(m.items[i].submenu) == 0 {
		return
	}
	m.sub = i
}

// menuSchedule sets the one timer: row's submenu opens, or for -1 the open
// one closes, after d, unless something sets or stops it first.
func (s *Shell) menuSchedule(row int, d time.Duration) {
	m := &s.menu
	m.stop()
	if m.after == nil {
		return
	}
	m.timer, m.timerRow = true, row
	m.cancel = m.after(d, s.act(func() {
		if !m.timer || m.timerRow != row {
			return
		}
		m.timer, m.cancel = false, nil
		if row < 0 {
			m.sub = -1
		} else {
			s.openSubmenu(row)
		}
	}))
}

// stop clears the pending submenu open or close.
func (m *menuState) stop() {
	if m.cancel != nil {
		m.cancel()
	}
	m.timer, m.cancel = false, nil
}

// menuEnter is a root row's onMouseEnter (ContextMenu.tsx:336-352): the
// row is the active one; its submenu opens after a beat. Over a row
// without one, an open submenu closes at once, unless the pointer is on
// its way to it.
func (s *Shell) menuEnter(i int) {
	m := &s.menu
	m.active, m.hover, m.keyed = i, i, false
	switch {
	case i < len(m.items) && m.items[i].submenu != nil:
		s.menuSchedule(i, menuOpenDelay)
	case m.sub < 0:
	case m.heading():
		s.menuSchedule(-1, menuCloseDelay)
	default:
		m.stop()
		m.sub = -1
	}
}

// menuLeave is a root row's onMouseLeave: a submenu's row closes it after
// a beat, which the submenu's own enter or another row's cancels.
func (s *Shell) menuLeave(i int) {
	m := &s.menu
	if m.hover == i {
		m.hover = -1
	}
	if i < len(m.items) && m.items[i].submenu != nil {
		s.menuSchedule(-1, menuCloseDelay)
	}
}

// heading is headingForSubmenu: the pointer's last sampled travel was
// toward the side the submenu is on.
func (m *menuState) heading() bool {
	if m.subFlip {
		return m.ptrDX <= -menuPtrToward
	}
	return m.ptrDX >= menuPtrToward
}

// menuPanel is the menu's card and its rows, made once for items.
func (s *Shell) menuPanel(key string, items []menuItem, minW, maxW float32, nested bool) ui.Element {
	k := &s.k
	m := &s.menu
	// The submenu is a scroller, for when it is taller than the window.
	card := ui.Column()
	if nested {
		card = ui.ScrollView()
	}
	// The card is a menu and its rows its items, a row with a check mark
	// a checkable one that says whether it is on (aria.fm-sqdo).
	rows := make([]ui.Element, len(items))
	panel := textXS.on(s.body(card).Key(key).Role(ui.RoleMenu).Style(style.MinWidth(minW), style.MaxWidth(maxW), style.Padding(6), style.Radius(roundMD),
		style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}))).Children(func() {
		for i, it := range items {
			if it.sep {
				ui.Box().Key(i).Role(ui.RoleSeparator).Style(style.Height(1), style.Margin(4, -6, 4, -6), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Border, 0.6) })))
				continue
			}
			row := ui.ButtonBase().Key(i).Style(style.Height(menuRowH), style.Padding(0, 8, 0, 8), style.Radius(6)).Label(it.label).Disabled(it.disabled).DimDisabled(false)
			rows[i] = row
			if !nested {
				// The arrows' row wears the focus ring, the background alone
				// being 1.3:1 on the card (aria.fm-sqdo). The ring is taken
				// out of the row's padding, so the row is as wide as
				// menuWidth measures it.
				row.Style(style.Padding(0, 8-menuRingW, 0, 8-menuRingW), style.BorderWidth(menuRingW), style.BorderColor(s.color(func() style.Color {
					if m.keyed && m.active == i {
						return focusColor(k)
					}
					return style.RGBA(0, 0, 0, 0)
				})))
			}
			if it.check {
				row.Role(ui.RoleMenuItemCheckBox).Checked(true)
			} else {
				row.Role(ui.RoleMenuItem)
			}
			switch {
			case it.disabled:
				row.Style(ui.LiveOpacity(0.4))
			case nested:
				row.Style(s.themed(func() style.Attr { return style.Hover(style.Background(theme.WithAlpha(k.Foreground, 0.1))) }))
			default:
				row.Style(s.themed(func() style.Attr {
					if m.active == i || m.sub == i {
						return style.Background(theme.WithAlpha(k.Foreground, 0.1))
					}
					// The pointer rests here and the arrows have moved on
					// (hover:bg-foreground/5).
					return style.Hover(style.Background(theme.WithAlpha(k.Foreground, 0.05)))
				}))
			}
			if !it.disabled {
				row.OnClick(s.act(func() { s.activate(it, i) }))
				if !nested {
					row.OnHover(func(in bool) {
						s.act(func() {
							if in {
								s.menuEnter(i)
							} else {
								s.menuLeave(i)
							}
						})()
					})
				}
			}
			ink := s.color(func() style.Color {
				if it.danger {
					return k.Destructive
				}
				return k.Foreground
			})
			row.Children(func() {
				ui.Row().Style(style.Grow(1), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Width(14), style.Justify(style.Center)).Children(func() {
						if it.check {
							ui.Icon(icon("check")).Style(style.FontSize(12), style.TextColor(s.color(func() style.Color { return k.Success })))
						}
					})
					if it.icon != "" {
						ui.Row().Style(style.Width(14), style.Justify(style.Center), style.Opacity(0.8)).Children(func() {
							ui.Icon(icon(it.icon)).Style(style.FontSize(14), style.TextColor(ink))
						})
					}
					ui.Text(it.label).Style(style.TextColor(ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					switch {
					case it.trailing == "submenu" && !nested:
						ui.Icon(icon("chevron-right")).Style(style.FontSize(12), style.TextColor(ink), style.Opacity(0.6))
					case it.trailing == "external":
						ui.Icon(icon("external-link")).Style(style.FontSize(10), style.TextColor(ink), style.Opacity(0.6))
					}
				})
			})
		}
	})
	if !nested {
		// The card keeps the keyboard's focus while the arrows choose a
		// row; assistive technology is told which (aria-activedescendant).
		ui.Effect(func() {
			s.follow()
			if a := m.active; a >= 0 && a < len(rows) {
				panel.ActiveDescendant(rows[a])
			} else {
				panel.ActiveDescendant(ui.Element{})
			}
		})
	}
	return panel
}

const menuRowH = 28 // py-1.5 around text-xs

// menuRingW is the focus ring's width on the row the arrows chose.
const menuRingW = 2

// menuWidth is how wide menuPanel lays the card out with nothing in its
// way: its widest row in the card's border and p-1.5, between min-w and
// max-w. The menu is placed by it before it is laid out, where the 0.8.x
// app measured the card it had painted hidden; a card already against the
// window's edge is laid out narrower, so its own box can't be asked.
func (s *Shell) menuWidth(items []menuItem, minW, maxW float32, nested bool) float32 {
	var widest float32
	for _, it := range items {
		if it.sep {
			continue
		}
		w := ui.ShapeText(it.label, style.Of(style.Font(fontFor(textXS.px)), style.FontSize(textXS.px), style.LetterSpacing(bodyTracking)), 0).Width
		w += 8 + 14 + 8 + 8 // px-2 around the check's column, gap-2, the label
		if it.icon != "" {
			w += 14 + 8
		}
		switch {
		case it.trailing == "submenu" && !nested:
			w += 8 + 12
		case it.trailing == "external":
			w += 8 + 10
		}
		widest = max(widest, w)
	}
	return min(max(widest+12+2, minW), maxW)
}

func menuHeight(items []menuItem) float32 {
	return menuRowTop(items, len(items)) + 12 + 2
}

// menuRowTop is how far row i's top is below the first row's, which is
// where its submenu hangs: the same for a row opened by the pointer, by
// ArrowRight or by Enter.
func menuRowTop(items []menuItem, i int) float32 {
	var y float32
	for _, it := range items[:min(i, len(items))] {
		if it.sep {
			y += 9
		} else {
			y += menuRowH
		}
	}
	return y
}

// activate runs an item: a submenu's parent opens it; anything else closes
// the menu and runs.
func (s *Shell) activate(it menuItem, i int) {
	if it.disabled {
		return
	}
	if it.submenu != nil {
		s.menu.active = i
		s.openSubmenu(i)
		return
	}
	s.closeMenu()
	if it.onSelect != nil {
		it.onSelect()
	}
}

// menuStep is stepActionable: the keyboard's row moved by d, past
// separators and disabled rows, wrapping. From no row at all, down lands on
// the first and up on the last.
func menuStep(items []menuItem, from, d int) int {
	n := len(items)
	i := from
	if from < 0 && d < 0 {
		i = n
	}
	for range n {
		i = ((i+d)%n + n) % n
		if !items[i].sep && !items[i].disabled {
			return i
		}
	}
	return from
}
