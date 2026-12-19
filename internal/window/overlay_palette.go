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
	// paletteLibCap is how many library hits the pinned group shows.
	paletteLibCap = 3
)

// paletteKinds is the order the palette asks in, which is its own.
var paletteKinds = []string{"track", "artist", "album", "playlist"}

// paletteState is the palette's own. cmdk keeps the selection by VALUE, so
// every row carries one: library hits mounting above an early selection
// would otherwise leave Enter on the wrong row (P8).
type paletteState struct {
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
	// ptrX and ptrY are where the pointer was on the last frame, in the
	// window, once ptrKnown; ptrMoved is whether it has moved since. cmdk
	// selects a row on pointermove, so a pointer at rest over the list
	// leaves the selection to the keyboard.
	ptrX, ptrY         float32
	ptrKnown, ptrMoved bool
	// reveal asks the list to scroll the selected row into view on this
	// frame: cmdk does when the keyboard moves the selection or it falls to
	// the first row, and not when the pointer picks one.
	reveal bool
	// typedAt is when the query last changed, which the debounce counts
	// from; sent is the query asked of the backend, errKey the one already
	// toasted.
	typedAt time.Time
	sent    string
	errKey  string
	results groupedResults
	have    bool
	loading bool
	// open is the palette's state as of the last frame, so the frame it
	// opens on starts fresh.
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

func (s *Shell) commandPalette(w float32) {
	c := ui.Current()
	if !s.paletteOpen {
		if p := s.paletteState(); p.open {
			*p = paletteState{}
		}
		return
	}
	k := &s.k
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	p := s.paletteState()
	// A fresh query each time it opens; opening also warms the library
	// caches, so the first keystroke already has data to match.
	if !p.open {
		p.open, p.typedAt = true, c.Now()
		s.closeMenu()
	}
	s.warmLibrary()
	rows := s.paletteRows(p)

	ui.Overlay(func() {
		// The scrim: bg-scrim/70 over a backdrop-blur-sm, which is 8px in
		// Tailwind v4 (backdropblur.go).
		back := s.body(ui.Column()).Key("palette").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Modal()
		backdropBlur(back, 8, theme.WithAlpha(k.Scrim, 0.7), 0)
		p.trackPointer(back)
		back.Children(func() {
			// Centered on its own left, not by a transform: a transformed
			// ancestor would anchor the row context menu to this box.
			width := min(w*0.92, 576)
			// TODO(mygo 1.0): .Top(h * 0.14) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Left((w - width) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Column().Key("panel").Style(style.Position(style.Absolute), style.Top(h*0.14), style.Left((w-width)/2), style.Width(width), style.Radius(roundXL), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Role(ui.RoleDialog).Label("Command palette")
			// The chords that fire wherever the keyboard is, three of which
			// this list advertises: inside the modal the window's shortcuts
			// wait, so the palette asks for them itself. They fire over an
			// open row menu as well, which only swallows the keys it uses
			// (MENU_KEYS).
			s.overlayChords(panel)
			// Escape closes the palette — but the menu, built after it, is
			// the overlay on top and takes the key first, so one press never
			// closes both.
			// TODO(mygo 1.0): this handler changes s.paletteOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			panel.OverlayShortcut(0, ui.KeyEscape, func() {
				s.paletteOpen = false
			})
			// A press on the scrim closes it, as Radix's Dialog does on a
			// pointer down outside its content. Not while a row's menu is
			// open: that menu is its own overlay, and a press in it would
			// read as outside the panel.
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() && !s.menu.open {
				s.paletteOpen = false
			}
			panel.Children(func() {
				s.paletteInput(p, rows)
				s.paletteList(p, rows, h)
			})
		})
	})
}

func (s *Shell) paletteState() *paletteState {
	return featureState(s, "palette", func() *paletteState { return &paletteState{} })
}

// trackPointer notes whether the pointer has moved since the last frame.
// The scrim covers the window from its origin, so the point it reports is
// the window's, and asking for it gets the palette a frame for every move.
// The frame the palette opens on only records where the pointer is: one that
// was already resting there has not moved.
func (p *paletteState) trackPointer(scrim ui.Element) {
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	x, y, _ := scrim.PointerPosition()
	if scrim.Bounds().W == 0 {
		// Not laid out yet, so the point isn't the window's.
		p.ptrMoved = false
		return
	}
	p.ptrMoved = p.ptrKnown && (x != p.ptrX || y != p.ptrY)
	p.ptrX, p.ptrY, p.ptrKnown = x, y, true
}

// pointerSelects is cmdk's onPointerMove on a Command.Item: the row under
// the pointer takes the selection when the pointer moves over it, and not
// while it rests there. The rows above were drawn with the old selection,
// so the frame after this one draws the highlight where it now is.
func (s *Shell) pointerSelects(p *paletteState, row ui.Element, value string) bool {
	c := ui.Current()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !p.ptrMoved || s.menu.open || !row.Hovered() {
		return false
	}
	if p.sel != value {
		p.sel = value
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
	return true
}

// paletteInput is Command.Input: the field with the clear × over it.
func (s *Shell) paletteInput(p *paletteState, rows []paletteRow) {
	c := ui.Current()
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.NoShrink(true), style.Padding(14, 16, 14, 16), style.Gap(8), style.Align(style.Center), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.query in a *ui.Signal and pass it
		in := textSM.on(ui.TextInput(&p.query).
			Placeholder("Search tracks, artists, albums — or jump to…").Key("palette-query").
			Label("Command palette").
			// The dialog's visually hidden Description (aria.fm-135s).
			Description("Search tracks, artists, albums and playlists, or jump to a page.").
			Style(style.Grow(1), style.MinWidth(0))).Style(style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0)).AutoFocus()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if in.Changed() {
			p.typedAt, p.userNav = c.Now(), false
			s.closeMenu()
		}
		// The list's keys, which the field would otherwise take: cmdk's
		// arrows, Enter, and Ctrl/⌘+Enter to play the selected track.
		in.OnTextKey(func(key ui.TextKey) bool { return s.paletteKey(p, rows, key) })
		if p.query != "" {
			// right-2.5 against the field's pr-10, and absolute: its 22px
			// are over the field's 20px line, not a reason for the band to
			// grow by the difference.
			// TODO(mygo 1.0): this handler changes p.query, p.typedAt, p.userNav, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.glyphPad("palette-clear", "x", "Clear search", 14, 4, k.MutedForeground).Style(style.Margin(-1, -6, -1, 0)).OnClick(func() {
				p.query, p.typedAt, p.userNav = "", c.Now(), false
				in.Focus()
			})
		}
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
		p.sel, p.userNav, p.reveal = step(rows, p.sel, 1), true, true
	case key.Key == ui.KeyUp:
		p.sel, p.userNav, p.reveal = step(rows, p.sel, -1), true, true
	case key.Key == ui.KeyHome && len(rows) > 0:
		p.sel, p.userNav, p.reveal = rows[0].value, true, true
	case key.Key == ui.KeyEnd && len(rows) > 0:
		p.sel, p.userNav, p.reveal = rows[len(rows)-1].value, true, true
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

// paletteList is Command.List: the rows under their headings, with the exit
// row pinned at the bottom.
func (s *Shell) paletteList(p *paletteState, rows []paletteRow, h float32) {
	k := &s.k
	var exit *paletteRow
	if n := len(rows); n > 0 && rows[n-1].exit {
		exit, rows = &rows[n-1], rows[:n-1]
	}
	// max-h-[52vh] overflow-y-auto p-2. The exit row is an item of this
	// list, sticky at its bottom edge (`sticky bottom-[-8px] -mx-2 -mb-2
	// mt-1.5`): the 52vh holds it too, and the rows scroll in what is left
	// over it, ending 6 above it where its margin takes the place of the
	// list's bottom padding (aria.fm-i24e.23).
	list := ui.ScrollView().Style(style.MaxHeight(h*0.52), style.Padding(8))
	if exit != nil {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		list.MaxHeight(h*0.52-paletteExitH).Padding(8, 8, 6, 8)
	}
	// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
	list.PaddingEnd(8 + s.gutterWhileOverflowing("palette-list", list))
	list.Children(func() {
		if len(rows) == 0 && exit == nil {
			msg := "No results."
			if p.loading {
				msg = "Searching…"
			}
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text(msg).Style(style.Padding(32, 0, 32, 0), style.Grow(1), style.TextAlign(style.Center))).Style(style.TextColor(k.MutedForeground))
			return
		}
		// The catalog's in-flight state, shown while library hits are
		// already on screen: the empty line only covers the zero-row case.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.loading && !p.have && len(rows) > 0 {
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Searching…").Style(style.Padding(12, 0, 12, 0), style.Grow(1), style.TextAlign(style.Center))).Style(style.TextColor(k.MutedForeground))
		}
		for i := range rows {
			s.paletteRow(p, &rows[i], i)
		}
	})
	// Asked for once: on every frame it would keep the listener from
	// scrolling the selection away.
	p.reveal = false
	if exit != nil {
		s.paletteExit(p, exit)
	}
}

// paletteRow draws one row under its group's heading.
func (s *Shell) paletteRow(p *paletteState, r *paletteRow, i int) {
	k := &s.k
	var heading ui.Element
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if r.group != "" {
		heading = textPx(11).on(ui.Text(strings.ToUpper(r.group)).Key("h" + r.value).Style(style.Padding(8, 8, 4, 8))).
			FontWeight(700).LetterSpacing(0.88).TextColor(k.MutedForeground)
	}
	selected := p.sel == r.value
	py := float32(8)
	if r.icon != "" {
		py = 10 // a command row is py-2.5
	}
	row := ui.ButtonBase().Key(i).Style(style.Padding(py, 8, py, 8), style.Radius(roundMD), style.Cursor(style.CursorPointer)).Label(r.title)
	// cmdk selects the row the pointer moves over, as well as the one the
	// arrows land on.
	if selected && p.reveal {
		// cmdk's scrollSelectedIntoView: the group's heading first when the
		// row is the group's first, then the row, each scrolled as little as
		// shows it (block: "nearest").
		if r.group != "" {
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			heading.ScrollIntoView()
		}
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		row.ScrollIntoView()
	}
	if s.pointerSelects(p, row, r.value) {
		selected = true
	}
	if selected {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.Accent)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row.Clicked() && r.onSelect != nil {
		s.runPalette(r.onSelect)
	}
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if row.RightClicked() && r.menu != nil {
		s.openMenu(row, r.menu)
	}
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case r.icon != "":
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon(r.icon)).Style(style.FontSize(16), style.TextColor(k.MutedForeground))
			case r.thumb != "" || r.subtitle != "" || len(r.artists) > 0 || !r.exit:
				s.paletteThumb(r)
			}
			ui.Column().Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
				q := ""
				if r.emph {
					q = normQuery(strings.TrimSpace(p.query))
				}
				textSM.on(emph(r.title, q, k.Foreground, false)).Style(style.SingleLine(true), style.MinWidth(0))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if r.subtitle != "" || len(r.artists) > 0 {
					ui.Row().Style(style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
						if r.subtitle != "" {
							// One line with the names after it. A text's
							// trailing space takes no width and is where
							// "Album · " broke in two, so the space is a
							// margin, as it is after an artist's comma.
							// Alone on its line ("Playlist · 12 tracks") it
							// is the `truncate` span itself, and ends with an
							// ellipsis where it doesn't fit (aria.fm-i24e.33);
							// ahead of the names it keeps its width and they
							// give way.
							// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							sub := textXS.on(ui.Text(strings.TrimRight(r.subtitle, " "))).Style(style.TextColor(k.MutedForeground), style.SingleLine(true), style.NoShrink(true))
							if len(r.artists) == 0 {
								// TODO(mygo 1.0): .Ellipsis is an attribute now: put s.Ellipsis(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
								sub.Shrink(1).MinWidth(0).Ellipsis("…")
							}
							if strings.HasSuffix(r.subtitle, " ") {
								// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
								sub.Margin(0, spaceWidth(textXS.px), 0, 0)
							}
						}
						// The same contract as a TrackRow's artists: each
						// one a link, and the row's own menu on a
						// right-click. The line is `truncate`: it takes
						// the room the subtitle leaves and no more, so the
						// names that don't fit give way to an ellipsis
						// (artistLinks) where the row's edge used to cut
						// them (aria.fm-i24e.23).
						ui.Column().Key("by").Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
							s.artistLinks("artists", r.artists, k.MutedForeground, q,
								func(el ui.Element, _ *types.Artist) { s.openMenu(el, r.menu) })
						})
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if r.caps != "" {
				ui.Spacer()
				s.keyCaps("caps", r.caps)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if r.onPlay != nil || r.onQueue != nil {
				ui.Spacer()
			}
			// The verbs belong to the selected row alone (P9).
			if r.onPlay != nil {
				b := s.glyphPad("play", "play", "Play ("+modKeyName()+"+Enter)", 15, 6, k.MutedForeground)
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(dim(!selected, 0)))
				b.OnClick(func() {
					s.runPalette(r.onPlay)
				})
			}
			if r.onQueue != nil {
				b := s.glyphPad("queue", "list-plus", "Add to queue", 15, 6, k.MutedForeground)
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(dim(!selected, 0)))
				b.OnClick(func() {
					s.runPalette(r.onQueue)
				})
			}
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
	// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("thumb").Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(radius), style.Background(k.Secondary), style.Overflow(style.Clip))
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bmp := s.art.sized(r.thumb, 32); bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(32), style.Height(32))
		}
	})
}

// paletteExitH is the exit row's height: py-2.5 around a text-sm line,
// under its 1px rule.
const paletteExitH = 1 + 10 + 20 + 10

// paletteExit is the deep-dive exit (P10): a fast lane never dead-ends. It
// sits at the list's bottom edge, under the scrollport and inside the
// list's 52vh, and stays in the keyboard's order.
func (s *Shell) paletteExit(p *paletteState, r *paletteRow) {
	k := &s.k
	selected := p.sel == r.value
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(theme.WithAlpha(k.Border, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.ButtonBase().Key("see-all").Style(style.Padding(10, 16, 10, 16), style.NoShrink(true), style.Cursor(style.CursorPointer), style.Background(k.Card), style.BorderColor(theme.WithAlpha(k.Border, 0.6)), style.BorderWidth(1, 0, 0, 0)).Label(r.title)

	if s.pointerSelects(p, row, r.value) {
		selected = true
	}
	row.OnClick(func() {
		s.runPalette(r.onSelect)
	})
	ink := k.MutedForeground
	if selected {
		ink = k.Foreground
	}
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("search")).Style(style.FontSize(15), style.TextColor(ink))
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text(r.title)).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			ui.Spacer()
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("→")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
		})
	})
}

// warmLibrary is the four ensure* calls the palette makes as it opens: the
// caches are deduped, so asking each frame fetches once. They are the
// Library's own (lib/userContext holds one cache per kind for the grids,
// the filter and the palette), so a library the Library has loaded isn't
// fetched again here, nor the other way round (aria.fm-i24e.19.28).
func (s *Shell) warmLibrary() (tracks []types.SavedTrack, artists []types.Artist, albums []types.Album, playlists []types.Playlist) {
	tracks, _, _ = load(s, "user:tracks", func(b Backend) ([]types.SavedTrack, error) { return b.GetSavedTracksAll() })
	artists, _, _ = load(s, "user:artists", func(b Backend) ([]types.Artist, error) { return b.GetFollowedArtistsAll() })
	albums, _, _ = load(s, "user:albums", func(b Backend) ([]types.Album, error) { return b.GetSavedAlbumsAll() })
	playlists, _, _ = load(s, "user:playlists", func(b Backend) ([]types.Playlist, error) { return b.GetMyPlaylistsAll() })
	// The playlist menu hides Save/Unsave and offers Edit/Delete for
	// playlists the listener owns — both need the signed-in listener's id.
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	return tracks, artists, albums, playlists
}

// paletteRows builds every row of the open palette, in the order the
// keyboard walks them: the library group, the commands, the catalog's four
// groups, and the exit row last.
func (s *Shell) paletteRows(p *paletteState) []paletteRow {
	q := strings.ToLower(strings.TrimSpace(p.query))
	lib, libIDs := s.libraryRows(q)
	rows := append(lib, s.commandRows(q)...)
	rows = append(rows, s.catalogRows(p, q, libIDs)...)
	// The exit row is gated until it has company: alone, it would take the
	// selection and Enter would navigate instead of play (P8).
	if utf16Len(q) >= 2 && (len(lib) > 0 || p.have) {
		query := strings.TrimSpace(p.query)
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
		p.sel, p.reveal = rows[0].value, true
	case hitsChanged && lib > 0 && !p.userNav:
		p.sel = rows[0].value
	}
}

// libraryRows is the pinned "In your library" group, matched over the
// library caches on this frame (P2). A just-unsaved track is dropped.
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
	s.runPaletteSearch(p, strings.TrimSpace(p.query))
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
	return rows
}

// runPaletteSearch mirrors the Search page's debounce, at the palette's own
// 180ms. Unlike the page it shows its loading state through the debounce,
// as the 0.8.x app set the flag before arming the timer. The results on screen
// stay until the next ones land: only a query under two characters clears
// them.
func (s *Shell) runPaletteSearch(p *paletteState, q string) {
	c := ui.Current()
	if utf16Len(q) < 2 {
		p.have, p.loading, p.sent, p.results = false, false, "", groupedResults{}
		return
	}
	if q != p.sent {
		p.loading = true
		if wait := paletteDebounce - c.Now().Sub(p.typedAt); wait > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wait)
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
			s.toast(formatError(err, ""), toastError, "")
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
