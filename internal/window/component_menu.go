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
	// hover is the row the pointer is on and overSub whether it is on the
	// submenu, as of the last frame: a row is chosen as the pointer ENTERS
	// it (onMouseEnter), so a pointer at rest doesn't take the row back
	// from the arrow keys.
	hover   int
	overSub bool
	// seen is the row the pointer is on in the frame being built.
	seen int
	// timer is ContextMenu's one timerRef: a submenu waiting to open
	// (timerRow, after menuOpenDelay) or to close (timerRow -1, after
	// menuCloseDelay).
	timer    bool
	timerAt  time.Time
	timerRow int
	// ptrX, ptrAt and ptrDX are ptrRef: the pointer's horizontal travel
	// over the last sampling window, which tells a detour toward the open
	// submenu from a move to another row.
	ptrX  float32
	ptrAt time.Time
	ptrDX float32
	// frames counts the frames the menu has been drawn in.
	frames int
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

// openMenu opens the menu build makes at the pointer over el, as
// ctxMenu.open does at the mouse event; an empty menu doesn't open. build
// is kept and run again as what it reads changes (refreshMenu), so it must
// hold what it needs by value: the list its row came from may be replaced
// while the menu is open.
func (s *Shell) openMenu(el ui.Element, build func() []menuItem) {
	b := el.Bounds()
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	px, py, _ := el.PointerPosition()
	prev := s.menu
	// The new menu is in place before its first build, so the checks that
	// build starts are counted as this menu's.
	s.menu = menuState{open: true, x: b.X + px, y: b.Y + py, build: build, sub: -1, active: -1, hover: -1,
		opened: time.Now(), asked: map[string]bool{}}
	s.menu.items = build()
	s.menu.stamp = s.menuStamp()
	if len(s.menu.items) == 0 {
		s.menu = prev
	}
}

func (s *Shell) closeMenu() { s.menu.open = false }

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
// window, with one level of submenus opening beside their row.
func (s *Shell) drawMenu() {
	c := ui.Current()
	s.refreshMenu()
	if !s.menu.open {
		return
	}
	m := &s.menu
	now := c.Now()
	s.menuTimer(now)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	ww, wh := c.Size()
	ui.Overlay(func() {
		// A press anywhere else or a right-click closes it.
		catcher := ui.ButtonBase().Key("menu-catcher").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label("Close menu")
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
		if catcher.Clicked() || catcher.RightClicked() {
			s.closeMenu()
			return
		}
		// Nudged into the window by its own size, 4 clear of the edge
		// (ContextMenu.tsx:113-124 measures the card it has painted hidden).
		// From its 220 minimum, a menu a long label had widened was cut
		// short at the window's edge and ran past it (aria.fm-i24e.33).
		const minW, maxW = 220, 280
		x, y := m.x, m.y
		w, h := s.menuWidth(m.items, minW, maxW, false), menuHeight(m.items)
		if x+w > ww-4 {
			x = max(4, ww-w-4)
		}
		if y+h > wh-4 {
			y = max(4, wh-h-4)
		}
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := s.menuPanel("menu", m.items, minW, maxW, false).Style(style.Position(style.Absolute), style.Left(x), style.Top(y)).FocusRing(false)
		// The menu takes the keyboard, as ContextMenu's document-level
		// keydown listener does wherever the focus is (aria.fm-i24e.19.16).
		// Its keys are the panel's shortcuts, so the panel holds the focus
		// while the menu is open: a row or a link that had it would
		// otherwise answer Enter itself and the page would scroll under the
		// arrows. It takes the focus a frame after it appears, once MyGo
		// has noted who had it, and MyGo hands it back as the menu closes.
		switch m.frames {
		case 0:
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		case 1:
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			panel.Focus()
		}
		m.frames++
		// With the focus moved off the panel (Tab), the keys still reach
		// the menu as the overlay on top.
		key := func(k ui.Key) bool {
			// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
			return panel.Shortcut(0, k) || catcher.OverlayShortcut(0, k)
		}
		s.menuKeys(key)
		if !m.open {
			return
		}
		overSub := false
		if m.sub >= 0 && m.sub < len(m.items) && len(m.items[m.sub].submenu) > 0 && !m.items[m.sub].disabled {
			// The menu as it was measured, which a long label widens past
			// its minimum (rootW; the minimum stands in on the frame before
			// there is a measure, as FALLBACK_W does). The submenu hangs 4
			// clear of it at its parent row's top, the row being under the
			// card's border and p-1.5; with no room for a menu's width
			// right of that row it flips, its right edge 4 clear of the
			// menu's left, whatever its own width (ContextMenu.tsx:149 and
			// 284-288, aria.fm-i24e.23).
			const subMin, rowInset = 200, 1 + 6
			rootW := float32(minW)
			if b := panel.Bounds(); b.W > 0 {
				rootW = b.W
			}
			m.subFlip = x+rootW-rowInset+minW+8 > ww-4
			sy := y + rowInset + menuRowTop(m.items, m.sub)
			sh := menuHeight(m.items[m.sub].submenu)
			if sy+sh > wh-8 {
				sy = max(8, wh-8-sh)
			}
			// Taller than the window (a listener with many playlists), the
			// submenu keeps to it and scrolls; the 0.8.x app's ran off the
			// bottom, out of reach (aria.fm-i24e.19.48, PARITY.md).
			// TODO(mygo 1.0): .Top(sy) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MaxHeight(wh - 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			sub := s.menuPanel("submenu", m.items[m.sub].submenu, subMin, 260, true).Style(style.Position(style.Absolute), style.Top(sy), style.MaxHeight(wh-16))
			if m.subFlip {
				// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
				sub.Right(ww - (x - 4))
			} else {
				// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
				sub.Left(x + rootW + 4)
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			overSub = sub.Hovered()
		}
		s.menuPointer(panel, m.seen, overSub, now)
	})
}

// menuKeys is ContextMenu's keydown handler (ContextMenu.tsx:224-272).
// Escape closes the submenu first, then the menu; the arrows step through
// the rows that act; ArrowRight opens the active row's submenu and
// ArrowLeft closes it; Enter opens a submenu's row or runs any other.
//
// ArrowRight and ArrowLeft are asked for only while the menu has a use for
// them. The web handler leaves both to the global keymap after acting, so a
// press that opens or closes a submenu also seeks five seconds; here a key
// goes to one handler, and the menu's wins (PARITY.md).
func (s *Shell) menuKeys(pressed func(ui.Key) bool) {
	m := &s.menu
	if pressed(ui.KeyEscape) {
		if m.sub >= 0 {
			m.sub = -1
		} else {
			s.closeMenu()
		}
		return
	}
	if pressed(ui.KeyDown) {
		m.active = menuStep(m.items, m.active, 1)
	}
	if pressed(ui.KeyUp) {
		m.active = menuStep(m.items, m.active, -1)
	}
	var cur *menuItem
	if m.active >= 0 && m.active < len(m.items) && !m.items[m.active].sep && !m.items[m.active].disabled {
		cur = &m.items[m.active]
	}
	if cur != nil && cur.submenu != nil && pressed(ui.KeyRight) {
		m.timer = false
		s.openSubmenu(m.active)
	}
	if m.sub >= 0 && pressed(ui.KeyLeft) {
		m.sub = -1
	}
	if pressed(ui.KeyEnter) && cur != nil {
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

// menuTimer runs the pending submenu open or close once it is due.
func (s *Shell) menuTimer(now time.Time) {
	c := ui.Current()
	m := &s.menu
	if !m.timer {
		return
	}
	if left := m.timerAt.Sub(now); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return
	}
	m.timer = false
	if m.timerRow < 0 {
		m.sub = -1
	} else {
		s.openSubmenu(m.timerRow)
	}
}

func (m *menuState) schedule(row int, at time.Time) { m.timer, m.timerRow, m.timerAt = true, row, at }

// menuPointer is the rows' onMouseEnter and onMouseLeave and the submenu's
// (ContextMenu.tsx:336-352, 366-367), from where the pointer was last frame
// and where it is now: the leaves first, then the enters, as a browser
// sends them.
func (s *Shell) menuPointer(panel ui.Element, hover int, overSub bool, now time.Time) {
	c := ui.Current()
	m := &s.menu
	was := *m
	hasSub := func(i int) bool { return i >= 0 && i < len(m.items) && m.items[i].submenu != nil }
	if hover != m.hover && hasSub(m.hover) {
		m.schedule(-1, now.Add(menuCloseDelay)) // onLeave of a submenu's row
	}
	if m.overSub && !overSub {
		m.schedule(-1, now.Add(menuCloseDelay)) // the submenu's onMouseLeave
	}
	if overSub && !m.overSub {
		m.timer = false // the submenu's onMouseEnter
	}
	if hover != m.hover && hover >= 0 {
		// onHover: the row is the active one; its submenu opens after a
		// beat. Over a row without one, an open submenu closes at once,
		// unless the pointer is on its way to it.
		m.active = hover
		switch {
		case hasSub(hover):
			m.schedule(hover, now.Add(menuOpenDelay))
		case m.sub < 0:
		case m.heading():
			m.schedule(-1, now.Add(menuCloseDelay))
		default:
			m.timer, m.sub = false, -1
		}
	}
	m.hover, m.overSub = hover, overSub
	// trackPointer, after the handlers: they read the travel up to this
	// move, as an enter is sent ahead of the move it comes with.
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	if px, _, over := panel.PointerPosition(); over && now.Sub(m.ptrAt) >= menuPtrSample {
		px += panel.Bounds().X // clientX
		m.ptrDX, m.ptrX, m.ptrAt = px-m.ptrX, px, now
	}
	if m.timer {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(max(m.timerAt.Sub(now), time.Millisecond))
	}
	if m.active != was.active || m.sub != was.sub {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate() // drawn before the handlers ran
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

// menuPanel is the menu's card and its rows. Building the root panel notes
// the row the pointer is on in seen, -1 for none.
func (s *Shell) menuPanel(key string, items []menuItem, minW, maxW float32, nested bool) ui.Element {
	k := &s.k
	m := &s.menu
	if !nested {
		m.seen = -1
	}
	// The submenu is a scroller, for when it is taller than the window.
	card := ui.Column()
	if nested {
		card = ui.ScrollView()
	}
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return textXS.on(s.body(card).Key(key).Style(style.MinWidth(minW), style.MaxWidth(maxW), style.Padding(6), style.Radius(roundMD), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}))).Children(func() {
		for i, it := range items {
			if it.sep {
				// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Border, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(i).Style(style.Height(1), style.Margin(4, -6, 4, -6), style.Background(theme.WithAlpha(k.Border, 0.6)))
				continue
			}
			row := ui.ButtonBase().Key(i).Style(style.Height(menuRowH), style.Padding(0, 8, 0, 8), style.Radius(6)).Label(it.label).Disabled(it.disabled)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := !it.disabled && row.Hovered()
			switch {
			case it.disabled:
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				row.Style(ui.LiveOpacity(0.4))
			case nested && hovered:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(theme.WithAlpha(k.Foreground, 0.1))
			case !nested && (m.active == i || m.sub == i):
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(theme.WithAlpha(k.Foreground, 0.1))
			case hovered:
				// The pointer rests here and the arrows have moved on
				// (hover:bg-foreground/5).
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(theme.WithAlpha(k.Foreground, 0.05))
			}
			if !nested && hovered {
				m.seen = i
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if row.Clicked() && !it.disabled {
				s.activate(it, i)
			}
			ink := k.Foreground
			if it.danger {
				ink = k.Destructive
			}
			row.Children(func() {
				ui.Row().Style(style.Grow(1), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Width(14), style.Justify(style.Center)).Children(func() {
						if it.check {
							// TODO(mygo 1.0): .TextColor(k.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(icon("check")).Style(style.FontSize(12), style.TextColor(k.Success))
						}
					})
					if it.icon != "" {
						ui.Row().Style(style.Width(14), style.Justify(style.Center), style.Opacity(0.8)).Children(func() {
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(icon(it.icon)).Style(style.FontSize(14), style.TextColor(ink))
						})
					}
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(it.label).Style(style.TextColor(ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					switch {
					case it.trailing == "submenu" && !nested:
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("chevron-right")).Style(style.FontSize(12), style.TextColor(ink), style.Opacity(0.6))
					case it.trailing == "external":
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("external-link")).Style(style.FontSize(10), style.TextColor(ink), style.Opacity(0.6))
					}
				})
			})
		}
	})
}

const menuRowH = 28 // py-1.5 around text-xs

// menuWidth is how wide menuPanel lays the card out with nothing in its
// way: its widest row in the card's border and p-1.5, between min-w and
// max-w. The menu is placed by it before it is laid out, where the 0.8.x
// app measured the card it had painted hidden; a card already against the
// window's edge is laid out narrower, so its own box can't be asked.
func (s *Shell) menuWidth(items []menuItem, minW, maxW float32, nested bool) float32 {
	c := ui.Current()
	var widest float32
	for _, it := range items {
		if it.sep {
			continue
		}
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: it.label, Style: style.Of(style.Font(fontSans), style.FontSize(textXS.px), style.LetterSpacing(bodyTracking))})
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
