package window

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

func init() { registerOverlay("palette", (*Shell).commandPalette) }

// CommandPalette.tsx (Ctrl/⌘+K): a speed surface over the same
// backend.Search the Search page uses, plus a Commands group.
//
// "In your library" (aria.fm-6ze): matches from the listener's own library
// render FIRST, computed on the same keystroke from the library caches while
// the catalog search debounces. Row grammar (P9): header = section, thumb
// shape = species, subtitle = identity, trailing slot = verbs only.

const (
	paletteDebounce = 180 * time.Millisecond
	palettePerKind  = 5
	// palettePodcasts is how many podcasts and how many episodes it shows.
	palettePodcasts = 3
	// paletteLibCap is how many library hits the pinned group shows.
	paletteLibCap = 3
)

// paletteKinds is the order the palette asks in, which is its own.
var paletteKinds = []string{"track", "artist", "album", "playlist", "show", "episode"}

// paletteState is the palette's own. cmdk keeps the selection by VALUE, so
// every row carries one: library hits mounting above an early selection
// would otherwise leave Enter on the wrong row (P8).
type paletteState struct {
	// query is what the field holds, mirrored from its signal as it is
	// typed (aria.fm-gt8g).
	query string
	sel   string
	// userNav is true once the listener has arrowed through the list for
	// this query — after that, re-anchoring would steal a row they chose.
	userNav bool
	// anchorQuery and anchorHits are the query and the library hits the
	// selection was last anchored for. It is re-anchored when one of them
	// changes and at no other time, so a row the pointer picked keeps the
	// selection (aria.fm-i24e.19.15).
	anchorQuery, anchorHits string
	// reveal counts the asks to scroll the selected row into view: cmdk
	// does when the keyboard moves the selection or it falls to the first
	// row, and not when the pointer picks one. Each ask scrolls once, so
	// the listener can scroll the selection away after it.
	reveal int
	// typedAt is when the query last changed, which the debounce counts
	// from; timerAt the typedAt the debounce's timer was set for; sent is
	// the query asked of the backend, errKey the one already toasted, and
	// failed a failure still to be toasted.
	typedAt time.Time
	timerAt time.Time
	sent    string
	errKey  string
	failed  string
	results groupedResults
	have    bool
	loading bool
	// rows are the open palette's rows, built again after every write
	// (paletteRows).
	rows []paletteRow
	// open is whether the palette was open as of the last write, so the
	// write that opens it starts fresh.
	open bool
}

// paletteRow is one Command.Item. The rows are built before anything is
// drawn, so the keyboard can act on the selection without reaching into the
// view, as cmdk's own value lookup does.
type paletteRow struct {
	value string
	// group is the Command.Group heading drawn above this row, "" to carry
	// on under the one before.
	group string
	// icon is a command row's glyph; caps the chord it advertises.
	icon string
	caps shortcutID
	// thumb is the row's artwork, round for an artist (P9).
	thumb string
	round bool
	title string
	// emph emphasizes the query's match in the title: the library group
	// matches locally and says where, the catalog's rows don't.
	emph bool
	// subtitle is drawn before the artists, as "Album · " and "Playlist".
	subtitle string
	artists  []types.Artist
	menu     func() []menuItem
	onSelect func()
	// onPlay and onQueue are the trailing verbs of a track row; onPlay is
	// also what Ctrl/⌘+Enter runs.
	onPlay  func()
	onQueue func()
	// exit is the "See all results" row, pinned at the list's bottom.
	exit bool
}

// key is the row's place in the list: its value, and the heading it draws,
// which moves to another row of its group as the rows above it change.
func (r *paletteRow) key() string { return r.value + "\x00" + r.group }

// commandPalette is the palette while it is open. Opening starts it fresh,
// closing forgets it (aria.fm-gt8g).
func (s *Shell) commandPalette() {
	p := s.paletteState()
	ui.Watch(s.when(func() bool { return s.paletteOpen }), func(open, _ bool) {
		switch {
		case open && !p.open:
			// A fresh query each time it opens.
			p.open, p.typedAt = true, ui.Current().Now()
			s.closeMenu()
			s.touch()
		case !open && p.open:
			*p = paletteState{}
		}
	})
	ui.Show(s.when(func() bool { return s.paletteOpen }), func() { s.paletteView(p) })
}

// paletteSig is what the open palette shows, in brief: when it changes,
// the rows were built anew and what shows them follows.
type paletteSig struct {
	rows, sel, failed string
	loading, have     bool
	reveal            int
}

func (p *paletteState) sig() paletteSig {
	var keys strings.Builder
	for i := range p.rows {
		keys.WriteString(p.rows[i].key())
		keys.WriteByte(1)
	}
	return paletteSig{rows: keys.String(), sel: p.sel, failed: p.failed, loading: p.loading, have: p.have, reveal: p.reveal}
}

func (s *Shell) paletteView(p *paletteState) {
	c := ui.Current()
	k := &s.k
	size := c.Size()
	query := ui.NewSignal(p.query)
	// The rows are built again after every write, as v0.11 built them on
	// every frame: opening also warms the library caches, so the first
	// keystroke already has data to match. A change in them is shown by
	// the revision the apply asks for; the first build is in place before
	// anything below reads it.
	first := true
	ui.Watch(bind(s, func() paletteSig {
		defer s.asking("palette")()
		s.warmLibrary()
		p.rows = s.paletteRows(p)
		return p.sig()
	}), func(_, _ paletteSig) {
		toast := p.failed
		p.failed = ""
		if first {
			first = false
			if toast != "" {
				c.Post(s.act(func() { s.toast(toast, toastError, "") }))
			}
			return
		}
		if toast != "" {
			s.toast(toast, toastError, "")
		}
		s.touch()
	})

	ui.Overlay(func() {
		s.opened(overToasts)
		// The scrim: bg-scrim/70 over a backdrop-blur-sm, which is 8px in
		// Tailwind v4 (backdropblur.go).
		back := s.body(ui.Column()).Key("palette").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Modal()
		backdropBlur(back, 8, theme.WithAlpha(k.Scrim, 0.7), 0)
		back.Children(func() {
			// Centered on its own left, not by a transform: a transformed
			// ancestor would anchor the row context menu to this box.
			width := func() float32 { return min(size.Get().Width*0.92, 576) }
			panel := ui.Column().Key("panel").Style(style.Position(style.Absolute),
				style.Top(func() float32 { return size.Get().Height * 0.14 }),
				style.Left(func() float32 { return (size.Get().Width - width()) / 2 }),
				style.Width(width), style.Radius(roundXL),
				style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1),
				style.BorderColor(s.color(func() style.Color { return k.Border })), style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Role(ui.RoleDialog).Label("Command palette")
			// The chords that fire wherever the keyboard is, three of which
			// this list advertises: inside the modal the window's shortcuts
			// wait, so the palette asks for them itself. They fire over an
			// open row menu as well, which only swallows the keys it uses
			// (MENU_KEYS).
			s.overlayChords(onElement(panel))
			// Escape closes the palette — but the menu, built after it, is
			// the overlay on top and takes the key first, so one press never
			// closes both.
			panel.OverlayShortcut(0, ui.KeyEscape, s.act(func() {
				s.paletteOpen = false
			}))
			// A press on the scrim closes it, as Radix's Dialog does on a
			// pointer down outside its content. Not while a row's menu is
			// open: that menu is its own overlay, and a press in it would
			// read as outside the panel.
			panel.OnPressOutside(s.act(func() {
				if !s.menu.open {
					s.paletteOpen = false
				}
			}))
			panel.Children(func() {
				s.paletteInput(p, query)
				s.paletteList(p)
			})
		})
	})
}

func (s *Shell) paletteState() *paletteState {
	return featureState(s, "palette", func() *paletteState { return &paletteState{} })
}

// pointerSelects is cmdk's onPointerMove on a Command.Item: the row under
// the pointer takes the selection when the pointer moves over it, and not
// while it rests there, which is what a pointer move is.
func (s *Shell) pointerSelects(p *paletteState, row ui.Element, value string) {
	row.OnPointerMove(func(_, _ float32) {
		if s.menu.open || p.sel == value {
			return
		}
		s.act(func() { p.sel = value })()
	})
}

// paletteInput is Command.Input: the field with the clear × over it. The
// field edits query; what is typed is mirrored into p.query, which the
// rows are built from (aria.fm-gt8g).
func (s *Shell) paletteInput(p *paletteState, query *ui.Signal[string]) {
	c := ui.Current()
	k := &s.k
	ui.Row().Style(style.NoShrink(true), style.Padding(14, 16, 14, 16), style.Gap(8), style.Align(style.Center),
		style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		in := ui.TextInput(query).Placeholder("Search music and podcasts, or paste a link…")
		in.OnChange(s.act(func() {
			p.query = query.Peek()
			p.typedAt, p.userNav = c.Now(), false
			s.closeMenu()
		}))
		// The list's keys, which the field would otherwise take: cmdk's
		// arrows, Enter, and Ctrl/⌘+Enter to play the selected track.
		in.OnTextKey(func(key ui.TextKey) bool {
			took := false
			s.act(func() { took = s.paletteKey(p, p.rows, key) })()
			return took
		})
		field := textSM.on(in.Key("palette-query").
			Label("Command palette").
			// The dialog's visually hidden Description (aria.fm-135s).
			Description("Search tracks, artists, albums, playlists and podcasts, paste a link, or jump to a page.").
			Style(style.Grow(1), style.MinWidth(0))).Style(style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0), style.MinHeight(0)).AutoFocus()
		ui.Show(s.when(func() bool { return p.query != "" }), func() {
			// right-2.5 against the field's pr-10, and absolute: its 22px
			// are over the field's 20px line, not a reason for the band to
			// grow by the difference.
			s.glyphPad("palette-clear", "x", "Clear search", 14, 4, s.tokenOf(&k.MutedForeground)).Style(style.Margin(-1, -6, -1, 0)).OnClick(s.act(func() {
				query.Set("")
				p.query, p.typedAt, p.userNav = "", c.Now(), false
				field.Focus()
			}))
		})
	})
}

// paletteKey is cmdk's keyboard over the rows. While a row's menu is open it
// owns these keys and the palette must not also act on them (MENU_KEYS).
func (s *Shell) paletteKey(p *paletteState, rows []paletteRow, key ui.TextKey) bool {
	if s.menu.open {
		return false
	}
	switch {
	case key.Key == ui.KeyDown:
		p.sel, p.userNav, p.reveal = step(rows, p.sel, 1), true, p.reveal+1
	case key.Key == ui.KeyUp:
		p.sel, p.userNav, p.reveal = step(rows, p.sel, -1), true, p.reveal+1
	case key.Key == ui.KeyHome && len(rows) > 0:
		p.sel, p.userNav, p.reveal = rows[0].value, true, p.reveal+1
	case key.Key == ui.KeyEnd && len(rows) > 0:
		p.sel, p.userNav, p.reveal = rows[len(rows)-1].value, true, p.reveal+1
	case key.Key == ui.KeyEnter:
		r := rowFor(rows, p.sel)
		if r == nil {
			return false
		}
		// Ctrl/⌘+Enter plays the selected track directly; plain Enter
		// navigates to it. A row with nothing to play is activated by
		// either, as cmdk's own Enter doesn't look at the modifiers.
		if key.Mods&ui.Cmd != 0 && r.onPlay != nil {
			s.runPalette(r.onPlay)
			return true
		}
		if r.onSelect == nil {
			return false
		}
		s.runPalette(r.onSelect)
	default:
		return false
	}
	return true
}

// runPalette is the palette's run(): anything that leaves it closes it.
// In-place verbs are the ones that don't call this. What a row's menu or an
// artist link does to leave (a navigation, the credits) closes the palette
// where it happens: shell.navigate and requestCredits.
func (s *Shell) runPalette(fn func()) {
	fn()
	s.paletteOpen = false
}

// step moves the selection by d, wrapping, as cmdk's loop does.
func step(rows []paletteRow, sel string, d int) string {
	if len(rows) == 0 {
		return ""
	}
	i := indexOfRow(rows, sel)
	if i < 0 {
		if d > 0 {
			return rows[0].value
		}
		return rows[len(rows)-1].value
	}
	return rows[((i+d)%len(rows)+len(rows))%len(rows)].value
}

func indexOfRow(rows []paletteRow, value string) int {
	for i := range rows {
		if rows[i].value == value {
			return i
		}
	}
	return -1
}

func rowFor(rows []paletteRow, value string) *paletteRow {
	if i := indexOfRow(rows, value); i >= 0 {
		return &rows[i]
	}
	return nil
}

// paletteExitRow is the exit row of rows, nil while there is none.
func paletteExitRow(rows []paletteRow) *paletteRow {
	if n := len(rows); n > 0 && rows[n-1].exit {
		return &rows[n-1]
	}
	return nil
}

// paletteRefs are the elements of the rows in view and of their headings,
// by value, which the selection is scrolled to.
type paletteRefs struct {
	rows, heads map[string]ui.Element
}

// paletteList is Command.List: the rows under their headings, with the exit
// row pinned at the bottom.
func (s *Shell) paletteList(p *paletteState) {
	c := ui.Current()
	k := &s.k
	size := c.Size()
	hasExit := s.when(func() bool { return paletteExitRow(p.rows) != nil })
	// The rows but the exit row.
	listed := func() []paletteRow {
		if paletteExitRow(p.rows) != nil {
			return p.rows[:len(p.rows)-1]
		}
		return p.rows
	}
	// max-h-[52vh] overflow-y-auto p-2. The exit row is an item of this
	// list, sticky at its bottom edge (`sticky bottom-[-8px] -mx-2 -mb-2
	// mt-1.5`): the 52vh holds it too, and the rows scroll in what is left
	// over it, ending 6 above it where its margin takes the place of the
	// list's bottom padding (aria.fm-i24e.23).
	list := ui.ScrollView()
	gutter := s.gutterWhileOverflowing("palette-list", list)
	list.Style(style.Dynamic(bind(s, func() style.Attr {
		h := size.Get().Height * 0.52
		end := 8 + gutter()
		if hasExit() {
			return style.Of(style.MaxHeight(h-paletteExitH), style.Padding(8, 8, 6, 8), style.PaddingEnd(end))
		}
		return style.Of(style.MaxHeight(h), style.Padding(8), style.PaddingEnd(end))
	})))
	refs := &paletteRefs{rows: map[string]ui.Element{}, heads: map[string]ui.Element{}}
	list.Children(func() {
		ui.Show(s.when(func() bool { return len(p.rows) == 0 }), func() {
			textSM.on(ui.Text(s.text(func() string {
				if p.loading {
					return "Searching…"
				}
				return "No results."
			})).Style(style.Padding(32, 0, 32, 0), style.Grow(1), style.TextAlign(style.Center))).
				Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		}, func() {
			// The catalog's in-flight state, shown while library hits are
			// already on screen: the empty line only covers the zero-row
			// case.
			ui.Show(s.when(func() bool { return p.loading && !p.have && len(listed()) > 0 }), func() {
				textXS.on(ui.Text("Searching…").Style(style.Padding(12, 0, 12, 0), style.Grow(1), style.TextAlign(style.Center))).
					Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
			})
			ui.For(bind(s, func() []string {
				rows := listed()
				keys := make([]string, len(rows))
				for i := range rows {
					keys[i] = rows[i].key()
				}
				return keys
			}), func(key string) string { return key }, func(key string) {
				for i := range p.rows {
					if p.rows[i].key() == key {
						s.paletteRow(p, p.rows[i], refs)
						return
					}
				}
			})
		})
	})
	// cmdk's scrollSelectedIntoView: the group's heading first when the
	// row is the group's first, then the row, each scrolled as little as
	// shows it (block: "nearest"). Once for each ask, after the rows it
	// may have brought are made.
	type revealAt struct {
		sel string
		n   int
	}
	ui.Watch(bind(s, func() revealAt { return revealAt{p.sel, p.reveal} }), func(v, prev revealAt) {
		if v.n == prev.n {
			return
		}
		c.Post(func() {
			if h, ok := refs.heads[v.sel]; ok && h.Valid() {
				h.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
			if r, ok := refs.rows[v.sel]; ok && r.Valid() {
				r.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		})
	})
	ui.Show(hasExit, func() { s.paletteExit(p) })
}

// paletteRow draws one row under its group's heading. A row is made for
// one value under one heading; what it shows of the selection and the
// query follows them.
func (s *Shell) paletteRow(p *paletteState, r paletteRow, refs *paletteRefs) {
	k := &s.k
	keep := func(m map[string]ui.Element, el ui.Element) {
		m[r.value] = el
		ui.OnCleanup(func() {
			if m[r.value] == el {
				delete(m, r.value)
			}
		})
	}
	if r.group != "" {
		heading := textPx(11).on(ui.Text(strings.ToUpper(r.group)).Key("h"+r.value).Style(style.Padding(8, 8, 4, 8))).
			Style(style.FontWeight(700), style.LetterSpacing(0.88), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		keep(refs.heads, heading)
	}
	selected := s.when(func() bool { return p.sel == r.value })
	py := float32(8)
	if r.icon != "" {
		py = 10 // a command row is py-2.5
	}
	row := ui.ButtonBase().Key(r.value).Style(style.Padding(py, 8, py, 8), style.Radius(roundMD), style.Cursor(style.CursorPointer),
		style.Background(s.color(func() style.Color {
			if selected() {
				return k.Accent
			}
			return style.Transparent
		}))).Label(r.title)
	keep(refs.rows, row)
	// cmdk selects the row the pointer moves over, as well as the one the
	// arrows land on.
	s.pointerSelects(p, row, r.value)
	row.OnClick(s.act(func() {
		if r.onSelect != nil {
			s.runPalette(r.onSelect)
		}
	}))
	if r.menu != nil {
		s.onRightClick(row, func(at ui.Point) { s.openMenu(at, r.menu) })
	}
	// The query the title emphasizes, which only the library group's rows
	// follow.
	emphFor := func() string {
		if !r.emph {
			return ""
		}
		return normQuery(linkQuery(p.query))
	}
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
			switch {
			case r.icon != "":
				ui.Icon(icon(r.icon)).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
			case r.thumb != "" || r.subtitle != "" || len(r.artists) > 0 || !r.exit:
				s.paletteThumb(&r)
			}
			ui.Column().Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
				ui.DynamicOn(bind(s, emphFor), func(q string) {
					s.paletteRowText(&r, q)
				})
			})
			if r.caps != "" {
				ui.Spacer()
				s.keyCaps("caps", r.caps)
			}
			if r.onPlay != nil || r.onQueue != nil {
				ui.Spacer()
			}
			// The verbs belong to the selected row alone (P9).
			shown := style.Opacity(func() float32 { return dim(!selected(), 0) })
			if r.onPlay != nil {
				s.glyphPad("play", "play", "Play ("+modKeyName()+"+Enter)", 15, 6, s.tokenOf(&k.MutedForeground)).Style(shown).
					OnClick(s.act(func() { s.runPalette(r.onPlay) }))
			}
			if r.onQueue != nil {
				s.glyphPad("queue", "list-plus", "Add to queue", 15, 6, s.tokenOf(&k.MutedForeground)).Style(shown).
					OnClick(s.act(func() { s.runPalette(r.onQueue) }))
			}
		})
	})
}

// paletteRowText is a row's title, with q's match emphasized, and the
// line under it.
func (s *Shell) paletteRowText(r *paletteRow, q string) {
	k := &s.k
	textSM.on(emph(r.title, q, k.Foreground, false)).Style(style.SingleLine(true), style.MinWidth(0))
	if r.subtitle == "" && len(r.artists) == 0 {
		return
	}
	ui.Row().Style(style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
		if r.subtitle != "" {
			// One line with the names after it. A text's trailing space
			// takes no width and is where "Album · " broke in two, so the
			// space is a margin, as it is after an artist's comma. Alone on
			// its line ("Playlist · 12 tracks") it is the `truncate` span
			// itself, and ends with an ellipsis where it doesn't fit
			// (aria.fm-i24e.33); ahead of the names it keeps its width and
			// they give way.
			sub := textXS.on(ui.Text(strings.TrimRight(r.subtitle, " "))).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true))
			if len(r.artists) == 0 {
				sub.Style(style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
			} else {
				sub.Style(style.NoShrink(true))
			}
			if strings.HasSuffix(r.subtitle, " ") {
				sub.Style(style.Margin(0, spaceWidth(textXS.px), 0, 0))
			}
		}
		// The same contract as a TrackRow's artists: each one a link, and
		// the row's own menu on a right-click. The line is `truncate`: it
		// takes the room the subtitle leaves and no more, so the names
		// that don't fit give way to an ellipsis (artistLinks) where the
		// row's edge used to cut them (aria.fm-i24e.23).
		ui.Column().Key("by").Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
			s.artistLinks("artists", r.artists, s.tokenOf(&k.MutedForeground), q, false,
				func(at ui.Point, _ *types.Artist) { s.openMenu(at, r.menu) })
		})
	})
}

// paletteThumb is Thumb: a 32px square of artwork, round for an artist.
func (s *Shell) paletteThumb(r *paletteRow) {
	k := &s.k
	radius := float32(roundSM)
	if r.round {
		radius = roundFull
	}
	url := r.thumb
	ui.Box().Key("thumb").Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(radius),
		style.Background(s.color(func() style.Color { return k.Secondary })), style.Overflow(style.Clip)).Children(func() {
		// The artwork shows once its bytes are in.
		s.art.onScreen(url)
		ui.Show(s.when(func() bool { return s.art.sized(url, 32) != nil }), func() {
			ui.Image(s.art.sized(url, 32)).Fit(ui.Cover).Style(style.Width(32), style.Height(32))
		})
	})
}

// paletteExitH is the exit row's height: py-2.5 around a text-sm line,
// under its 1px rule.
const paletteExitH = 1 + 10 + 20 + 10

// paletteExit is the deep-dive exit (P10): a fast lane never dead-ends. It
// sits at the list's bottom edge, under the scrollport and inside the
// list's 52vh, and stays in the keyboard's order. Its query follows what
// is typed.
func (s *Shell) paletteExit(p *paletteState) {
	k := &s.k
	title := s.text(func() string {
		if r := paletteExitRow(p.rows); r != nil {
			return r.title
		}
		return ""
	})
	selected := s.when(func() bool {
		r := paletteExitRow(p.rows)
		return r != nil && p.sel == r.value
	})
	row := ui.ButtonBase().Key("see-all").Style(style.Padding(10, 16, 10, 16), style.NoShrink(true), style.Cursor(style.CursorPointer),
		style.Background(s.color(func() style.Color { return k.Card })),
		style.BorderColor(s.color(func() style.Color { return theme.WithAlpha(k.Border, 0.6) })), style.BorderWidth(1, 0, 0, 0)).Label(title)
	s.pointerSelects(p, row, "see-all-results")
	row.OnClick(s.act(func() {
		if r := paletteExitRow(p.rows); r != nil {
			s.runPalette(r.onSelect)
		}
	}))
	ink := s.color(func() style.Color {
		if selected() {
			return k.Foreground
		}
		return k.MutedForeground
	})
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("search")).Style(style.FontSize(15), style.TextColor(ink))
			textSM.on(ui.Text(title)).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			ui.Spacer()
			textSM.on(ui.Text("→")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
		})
	})
}

// warmLibrary is the four ensure* calls the palette makes as it opens: the
// caches are deduped, so asking after every write fetches once. They are the
// Library's own (lib/userContext holds one cache per kind for the grids,
// the filter and the palette), so a library the Library has loaded isn't
// fetched again here, nor the other way round (aria.fm-i24e.19.28).
func (s *Shell) warmLibrary() (tracks []types.SavedTrack, artists []types.Artist, albums []types.Album, playlists []types.Playlist) {
	tracks, _, _ = load(s, "user:tracks", func(b Backend) ([]types.SavedTrack, error) { return b.GetSavedTracksAll() })
	artists, _, _ = load(s, "user:artists", func(b Backend) ([]types.Artist, error) { return b.GetFollowedArtistsAll() })
	albums, _, _ = load(s, "user:albums", func(b Backend) ([]types.Album, error) { return b.GetSavedAlbumsAll() })
	playlists, _, _ = load(s, "user:playlists", func(b Backend) ([]types.Playlist, error) { return b.GetMyPlaylistsAll() })
	s.savedShows()
	// The playlist menu hides Save/Unsave and offers Edit/Delete for
	// playlists the listener owns — both need the signed-in listener's id.
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	return tracks, artists, albums, playlists
}

// paletteRows builds every row of the open palette, in the order the
// keyboard walks them: the library group, the commands, the catalog's four
// groups, and the exit row last.
func (s *Shell) paletteRows(p *paletteState) []paletteRow {
	if l, ok := s.linkOf(linkQuery(p.query)); ok {
		// A link is opened, not searched for (aria.fm-4ppe.2).
		p.have, p.sent, p.loading = false, "", false
		r := paletteRow{value: "link:" + l.sig(), group: "From your link", title: l.name, thumb: l.art, round: l.round, subtitle: l.what, onSelect: l.open, onPlay: l.play}
		if l.items != nil {
			r.menu = l.items
		}
		rows := []paletteRow{r}
		s.anchorSelection(p, rows, 0)
		return rows
	}
	q := strings.ToLower(linkQuery(p.query))
	lib, libIDs := s.libraryRows(q)
	rows := append(lib, s.commandRows(q)...)
	rows = append(rows, s.catalogRows(p, q, libIDs)...)
	// The exit row is gated until it has company: alone, it would take the
	// selection and Enter would navigate instead of play (P8).
	if utf16Len(q) >= 2 && (len(lib) > 0 || p.have) {
		query := linkQuery(p.query)
		rows = append(rows, paletteRow{
			value:    "see-all-results",
			title:    "See all results for " + quoted(query),
			exit:     true,
			onSelect: func() { s.seeAllResults(query) },
		})
	}
	s.anchorSelection(p, rows, len(lib))
	return rows
}

// anchorSelection keeps the selection on a row that is there, and moves it
// when cmdk and the palette's own effect would:
//
//   - the query changed: cmdk takes the first row on every change of its
//     search, which is the first library hit when there is one;
//   - library hits appeared or changed for the query (a cache landed), unless
//     the listener has arrowed somewhere (P8);
//   - the selected row is gone: cmdk takes the first row then too.
//
// Between those it leaves the selection alone, whoever set it. The first
// lib rows are the library group. In the first and last cases cmdk scrolls
// the list to the row it took; the palette's own re-anchoring sets the value
// from outside, which doesn't scroll.
func (s *Shell) anchorSelection(p *paletteState, rows []paletteRow, lib int) {
	var hits strings.Builder
	for i := range rows[:lib] {
		hits.WriteString(rows[i].value)
		hits.WriteByte(0)
	}
	queryChanged, hitsChanged := p.query != p.anchorQuery, hits.String() != p.anchorHits
	p.anchorQuery, p.anchorHits = p.query, hits.String()
	switch {
	case len(rows) == 0:
		p.sel = ""
	case queryChanged, indexOfRow(rows, p.sel) < 0:
		// cmdk's selectFirstItem, which scrolls to the row it takes.
		p.sel, p.reveal = rows[0].value, p.reveal+1
	case hitsChanged && lib > 0 && !p.userNav:
		p.sel = rows[0].value
	}
}

// libraryRows is the pinned "In your library" group, matched over the
// library caches as the rows are built (P2). A just-unsaved track is dropped.
// It returns the ids it showed as well, which the catalog groups drop (P4).
func (s *Shell) libraryRows(q string) ([]paletteRow, map[string]bool) {
	if utf16Len(q) < 2 {
		return nil, nil
	}
	tracks, artists, albums, playlists := s.warmLibrary()
	saved := tracks[:0:0]
	for _, it := range tracks {
		if v, known := s.isSaved(libTrack, it.Track.ID); !known || v {
			saved = append(saved, it)
		}
	}
	hits := paletteLibraryHits(normQuery(q), saved, artists, albums, playlists, paletteLibCap)
	shows, _ := s.savedShows()
	hits = withPodcastHits(normQuery(q), hits, shows, paletteLibCap)
	rows := make([]paletteRow, 0, len(hits))
	ids := map[string]bool{}
	for _, h := range hits {
		r := paletteRow{emph: true}
		if len(rows) == 0 {
			r.group = "In your library"
		}
		switch {
		case h.track != nil:
			t := h.track.Track
			r.value, r.title, r.thumb, r.artists = "lib-track-"+t.ID, t.Name, artURL(t.Album.Images, "large"), t.Artists
			r.menu = func() []menuItem { return s.trackMenu(&t) }
			// Activating NAVIGATES to the track (its album page): a palette
			// row has no play-versus-navigate cue, so playing is the
			// explicit verb.
			r.onSelect = func() {
				s.hintAlbum(&t.Album)
				s.hintFocusTrack(t.Album.ID, t.URI)
				s.navAlbum(t.Album.ID)
			}
			// Library tracks play in the Liked Songs context, so Next keeps
			// advancing afterward — the Library page's rows do the same (P6).
			r.onPlay = func() { s.playURI(t.URI, func() error { return s.b.PlayFromLibrary(t.URI) }) }
			r.onQueue = func() { s.addToQueue(t.URI) }
			ids[t.ID] = true
		case h.artist != nil:
			a := *h.artist
			r.value, r.title, r.thumb, r.round = "lib-artist-"+a.ID, a.Name, artURL(a.Images, "large"), true
			r.menu = func() []menuItem { return s.artistMenu(&a) }
			r.onSelect = func() { s.hintArtist(&a); s.navArtist(a.ID) }
			ids[a.ID] = true
		case h.album != nil:
			al := *h.album
			r.value, r.title, r.thumb = "lib-album-"+al.ID, al.Name, artURL(al.Images, "large")
			// The type word: the mixed group has no per-kind header and
			// square thumbs collide with playlists — the one place the label
			// isn't redundant (P9).
			r.subtitle, r.artists = "Album · ", al.Artists
			r.menu = func() []menuItem { return s.paletteAlbumMenu(&al) }
			r.onSelect = func() { s.hintAlbum(&al); s.navAlbum(al.ID) }
			ids[al.ID] = true
		case h.show != nil:
			p := *h.show
			r.value, r.title, r.thumb, r.subtitle = "lib-show-"+p.ID, p.Name, artURL(p.Images, "large"), searchBy("Podcast", p.Publisher)
			r.menu = func() []menuItem { return s.showMenu(&p, nil) }
			r.onSelect = func() { s.openShow(&p) }
			ids[p.ID] = true
		default:
			pl := *h.playlist
			r.value, r.title, r.thumb = "lib-playlist-"+pl.ID, pl.Name, artURL(pl.Images, "large")
			r.subtitle = "Playlist"
			if pl.Tracks != nil {
				r.subtitle = "Playlist · " + plural(pl.Tracks.Total, "track")
			}
			r.menu = func() []menuItem {
				return s.playlistMenu(&pl, func() { s.runPalette(func() { s.editPlaylist(&pl) }) },
					func() { s.runPalette(func() { s.deletePlaylist(&pl) }) })
			}
			r.onSelect = func() { s.hintPlaylist(&pl); s.navPlaylist(pl.ID) }
			ids[pl.ID] = true
		}
		rows = append(rows, r)
	}
	return rows, ids
}

// commandRows is the Commands group, filtered locally. No Play/Pause (Space
// is faster) and no Go to Search (the palette is search).
func (s *Shell) commandRows(q string) []paletteRow {
	all := []paletteRow{
		// Asking for a page closes lyrics, as the chord and the sidebar's
		// row do (PARITY.md, "Navigating while lyrics are open").
		{value: "cmd-go-library", title: "Go to Library", icon: "library", caps: scLibrary,
			onSelect: func() { s.lyricsOpen = false; s.nav.reset("library") }},
		{value: "cmd-open-queue", title: "Open Queue", icon: "list-music", caps: scQueue,
			onSelect: func() { s.showPanel(panelQueue) }},
		{value: "cmd-shuffle", title: "Shuffle Library", icon: "shuffle",
			onSelect: func() { s.do("shuffle", "Could not shuffle", s.b.ShuffleLibrary) }},
		{value: "cmd-preferences", title: "Open Preferences", icon: "settings", caps: scPreferences,
			onSelect: func() { s.preferencesOpen = true }},
		{value: "cmd-sign-out", title: "Sign out", icon: "log-out",
			onSelect: func() { s.confirmSignOut = true }},
	}
	rows := all[:0]
	for _, r := range all {
		if q == "" || strings.Contains(strings.ToLower(r.title), q) {
			rows = append(rows, r)
		}
	}
	if len(rows) > 0 {
		rows[0].group = "Commands"
	}
	return rows
}

// catalogRows is the four groups of the debounced catalog search. Rows
// already in the library group are dropped (P4), as are the blank entries
// Spotify's search can return.
func (s *Shell) catalogRows(p *paletteState, q string, inLibrary map[string]bool) []paletteRow {
	s.runPaletteSearch(p, linkQuery(p.query))
	if !p.have {
		return nil
	}
	var rows []paletteRow
	group := func(heading string) string {
		for i := range rows {
			if rows[i].group == heading {
				return ""
			}
		}
		return heading
	}
	for i := range p.results.tracks {
		t := p.results.tracks[i]
		if t.ID == "" || inLibrary[t.ID] {
			continue
		}
		rows = append(rows, paletteRow{
			value: "track-" + t.ID, group: group("Tracks"), title: t.Name,
			thumb: artURL(t.Album.Images, "large"), artists: t.Artists,
			menu: func() []menuItem { return s.trackMenu(&t) },
			onSelect: func() {
				s.hintAlbum(&t.Album)
				s.hintFocusTrack(t.Album.ID, t.URI)
				s.navAlbum(t.Album.ID)
			},
			onPlay:  func() { s.playTrack(t.URI, t.Album.URI) },
			onQueue: func() { s.addToQueue(t.URI) },
		})
	}
	for i := range p.results.artists {
		a := p.results.artists[i]
		if a.ID == "" || inLibrary[a.ID] {
			continue
		}
		// No trailing type glyph (P9): the heading says Artists and the
		// round thumb says person; the right edge is for verbs only.
		rows = append(rows, paletteRow{
			value: "artist-" + a.ID, group: group("Artists"), title: a.Name,
			thumb: artURL(a.Images, "large"), round: true,
			menu:     func() []menuItem { return s.artistMenu(&a) },
			onSelect: func() { s.hintArtist(&a); s.navArtist(a.ID) },
		})
	}
	for i := range p.results.albums {
		al := p.results.albums[i]
		if al.ID == "" || inLibrary[al.ID] {
			continue
		}
		// The artists, no type word: the heading says Albums, and a title
		// alone names nothing findable.
		rows = append(rows, paletteRow{
			value: "album-" + al.ID, group: group("Albums"), title: al.Name,
			thumb: artURL(al.Images, "large"), artists: al.Artists,
			menu:     func() []menuItem { return s.paletteAlbumMenu(&al) },
			onSelect: func() { s.hintAlbum(&al); s.navAlbum(al.ID) },
		})
	}
	for i := range p.results.playlists {
		pl := p.results.playlists[i]
		if pl.ID == "" || inLibrary[pl.ID] {
			continue
		}
		rows = append(rows, paletteRow{
			value: "playlist-" + pl.ID, group: group("Playlists"), title: pl.Name,
			thumb: artURL(pl.Images, "large"),
			// Edit and delete open a dialog at the app's root, so the
			// palette has to get out of the way first.
			menu: func() []menuItem {
				return s.playlistMenu(&pl, func() { s.runPalette(func() { s.editPlaylist(&pl) }) },
					func() { s.runPalette(func() { s.deletePlaylist(&pl) }) })
			},
			onSelect: func() { s.hintPlaylist(&pl); s.navPlaylist(pl.ID) },
		})
	}
	podcasts := s.podcastRows(&p.results, inLibrary)
	if top := s.searchTop(&p.results, linkQuery(p.query)); top == "show" || top == "episode" {
		// What was typed names a podcast or an episode: those come first.
		return append(podcasts, rows...)
	}
	return append(rows, podcasts...)
}

// podcastRows are the podcasts and the episodes a search found.
func (s *Shell) podcastRows(g *groupedResults, inLibrary map[string]bool) []paletteRow {
	var rows []paletteRow
	n := 0
	for i := range g.shows {
		p := g.shows[i]
		if p.ID == "" || inLibrary[p.ID] || n == palettePodcasts {
			continue
		}
		r := paletteRow{
			value: "show-" + p.ID, title: p.Name, thumb: artURL(p.Images, "large"), subtitle: p.Publisher,
			menu:     func() []menuItem { return s.showMenu(&p, nil) },
			onSelect: func() { s.openShow(&p) },
		}
		if n == 0 {
			r.group = "Podcasts"
		}
		rows = append(rows, r)
		n++
	}
	n = 0
	for i := range g.episodes {
		e := g.episodes[i]
		if e.ID == "" || n == palettePodcasts {
			continue
		}
		r := paletteRow{
			value: "episode-" + e.ID, title: e.Name, thumb: artURL(e.Images, "large"), subtitle: s.episodeDate(&e),
			menu:     func() []menuItem { return s.episodeMenu(&e) },
			onSelect: func() { s.openEpisode(&e) },
			onPlay:   func() { s.playEpisode(&e) },
			onQueue:  func() { s.queueEpisode(&e) },
		}
		if n == 0 {
			r.group = "Episodes"
		}
		rows = append(rows, r)
		n++
	}
	return rows
}

// runPaletteSearch mirrors the Search page's debounce, at the palette's own
// 180ms. Unlike the page it shows its loading state through the debounce,
// as the 0.8.x app set the flag before arming the timer. The results on screen
// stay until the next ones land: only a query under two characters clears
// them. The debounce is a timer, set once for each change of the query,
// whose write builds the rows again once it is due; a failure is left in
// p.failed for the palette to toast.
func (s *Shell) runPaletteSearch(p *paletteState, q string) {
	c := ui.Current()
	if utf16Len(q) < 2 {
		p.have, p.loading, p.sent, p.results = false, false, "", groupedResults{}
		return
	}
	if q != p.sent {
		p.loading = true
		if wait := paletteDebounce - c.Now().Sub(p.typedAt); wait > 0 {
			if p.timerAt != p.typedAt {
				p.timerAt = p.typedAt
				c.After(wait, s.act(func() {}))
			}
			return
		}
		p.sent = q
		// Asked again each time, as the Search page does (aria.fm-i24e.19.1).
		s.forget("search:" + itoa(palettePerKind) + ":" + q)
		p.errKey = ""
	}
	uid, _ := peek[string](s, "user:id")
	key := "search:" + itoa(palettePerKind) + ":" + q
	r, done, err := load(s, key, func(b Backend) (*sdk.SearchResponse, error) {
		return b.Search(q, paletteKinds, palettePerKind, 0)
	})
	if !done {
		return
	}
	p.loading = false
	if err != nil {
		if p.errKey != key {
			p.errKey = key
			p.failed = formatError(err, "")
		}
		return
	}
	p.results, p.have = groupResults(r, uid), true
}

// libraryHit is lib/libraryFilter's LibraryHit: one ranked match from the
// listener's own library, exactly one field set.
type libraryHit struct {
	track    *types.SavedTrack
	artist   *types.Artist
	album    *types.Album
	playlist *types.Playlist
	show     *types.Show
}

// withPodcastHits puts followed podcasts among the
// library's hits: one whose name is what was typed first, any other after
// the rest, as far as there is room.
func withPodcastHits(q string, hits []libraryHit, shows []types.Show, limit int) []libraryHit {
	var first, last []libraryHit
	put := func(name string, h libraryHit) {
		switch {
		case normQuery(name) == q:
			first = append(first, h)
		case has(name, q):
			last = append(last, h)
		}
	}
	for i := range shows {
		put(shows[i].Name, libraryHit{show: &shows[i]})
	}
	out := append(append(first, hits...), last...)
	return out[:min(len(out), limit)]
}

// paletteLibraryHits ranks library matches for the pinned group: kind
// priority (tracks, then artists, albums, playlists), then prefix before
// substring within a kind, capped. q is already normalized.
//
// The matching is lib/libraryFilter's: a plain case-insensitive substring
// over the fields the listener can see — a filter, not a search, predictable
// enough to trust at 120ms.
func paletteLibraryHits(q string, tracks []types.SavedTrack, artists []types.Artist, albums []types.Album, playlists []types.Playlist, limit int) []libraryHit {
	type ranked struct {
		hit libraryHit
		k   float64
	}
	var out []ranked
	prefix := func(name string) float64 {
		if strings.HasPrefix(normQuery(name), q) {
			return 0
		}
		return 0.5
	}
	has := func(hay string) bool { return hay != "" && strings.Contains(normQuery(hay), q) }
	for i := range tracks {
		t := &tracks[i].Track
		hit := has(t.Name) || has(t.Album.Name)
		for _, a := range t.Artists {
			hit = hit || has(a.Name)
		}
		if hit {
			out = append(out, ranked{libraryHit{track: &tracks[i]}, 0 + prefix(t.Name)})
		}
	}
	for i := range artists {
		if has(artists[i].Name) {
			out = append(out, ranked{libraryHit{artist: &artists[i]}, 1 + prefix(artists[i].Name)})
		}
	}
	for i := range albums {
		al := &albums[i]
		hit := has(al.Name)
		for _, a := range al.Artists {
			hit = hit || has(a.Name)
		}
		if hit {
			out = append(out, ranked{libraryHit{album: al}, 2 + prefix(al.Name)})
		}
	}
	for i := range playlists {
		if has(playlists[i].Name) {
			out = append(out, ranked{libraryHit{playlist: &playlists[i]}, 3 + prefix(playlists[i].Name)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].k < out[j].k })
	hits := make([]libraryHit, 0, limit)
	for i := 0; i < len(out) && i < limit; i++ {
		hits = append(hits, out[i].hit)
	}
	return hits
}
