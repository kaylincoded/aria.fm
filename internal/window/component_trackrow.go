package window

import (
	"math"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// trackRowOpts are TrackRow.tsx's props past the track. current, playing,
// pending and plays are read in bindings, so a row follows the player
// without being made anew; nil is false, or no count (aria.fm-gt8g).
type trackRowOpts struct {
	current, playing, pending func() bool
	dense                     bool
	trackNumber               int // 0: show the artwork
	hideArtists, hideAlbum    bool
	wrapTitle                 bool
	// namesOnly is a row of its picture and names, with no heart and no
	// duration: Now playing's next song, which has little room for more
	// than its title (aria.fm-kw5t.8). Its menu still saves it.
	namesOnly bool
	// onPlay plays the row; nil makes a row that doesn't play.
	onPlay func(uri string)
	// onAddToQueue shows the add-to-queue button from md.
	onAddToQueue func(uri string)
	// highlight emphasizes a filter's match (lib/libraryFilter's Emph).
	highlight string
	// trailing stands where the duration does, when set: the Stats page's
	// plays (aria.fm-wl67.4).
	trailing string
	// playsRoom is the room the row keeps before its duration for plays,
	// the listener's count of this track, which is blank for a track never
	// played (aria.fm-wl67.8). Zero is a row that shows no count.
	playsRoom float32
	plays     func() string
	// list makes the row an option of a track list under listKey: no stop
	// of Tab itself nor anything in it, chosen by a press, ringed while
	// the keys are on it (aria.fm-q8sq).
	list    *trackOptions
	listKey string
	// option is the row's place in list, which trackRow fills in.
	option *trackOption
	// onRemove takes the row out of the list it is in (the queue's,
	// aria.fm-0hrx.9): a cross over the duration while the row is
	// hovered, in the duration's place so nothing moves.
	onRemove func()
	// menuTop are items the row's menu starts with, above the track's own.
	menuTop func() []menuItem
	// dragRow, when set, makes the row's button a drag source, and its
	// title, which is one of its own inside it: the button,
	// not the list row around it, since a press finds the first source or
	// pointer handler above what it hit, and the button has the menu's.
	dragRow func(el ui.Element)
}

// pointerOnly makes el, inside a track list's row, the pointer's: no stop
// of Tab, and a press leaves the focus with the list (aria.fm-q8sq).
func (o trackRowOpts) pointerOnly(el ui.Element) ui.Element {
	if o.list == nil {
		return el
	}
	return el.TabStop(false).KeepFocus()
}

// is reads an optional condition: nil is false.
func is(f func() bool) bool { return f != nil && f() }

// durationRoom is the width of t's duration: dw, which holds the minutes of
// any song, or more for one past an hour, which counts the hours as the bar
// does (aria.fm-4ppe.5).
func durationRoom(t *types.Track, dw float32) float32 {
	if t.DurationMs < 3_600_000 {
		return dw
	}
	w := ui.ShapeText(fmtClock(t.DurationMs), style.Of(style.Font(fontMono), style.FontSize(textXS.px), style.FontFeatures("tnum")), 0).Width
	return max(dw, float32(math.Ceil(float64(w))))
}

// rowLayout is what a row is laid out by: the window's breakpoints, and
// the cells its width has room for.
type rowLayout struct {
	sm, md bool
	fit    rowCells
}

// rowMetrics are a row's measures at a breakpoint: its padding across, the
// gap between its cells, its lead square, the duration's width and the
// margin it keeps on its side.
func rowMetrics(o trackRowOpts, sm bool) (padX, gap, size, dw, trail float32) {
	padX, gap, dw = 6, 8, 40
	if sm {
		padX, gap, dw = 8, 12, 48
	}
	size = 36
	switch {
	case o.dense && sm:
		size = 36
	case o.dense:
		size = 32
	case sm:
		size = 40
	}
	// A numbered row's number sits centered in the lead square, a glyph's
	// margin inside the row's padding; the duration, flush to the padding,
	// sat a third as far from the right edge as the number from the left,
	// tight against the row's hover fill (aria.fm-kifv). It keeps the
	// number's margin on its side, on every row, so durations end one
	// distance from the edge wherever a track list is: an artwork row's
	// square starts at the padding, but a picture's edge reads where text
	// 8 DIPs from the fill reads cramped.
	trail = (size - leadGlyph) / 2
	return padX, gap, size, dw, trail
}

// trackRow is TrackRow.tsx: artwork or the track number with the
// play/pause/equalizer overlay, the title linking to the album, the
// artists linking to theirs, the album from md, the heart, add-to-queue
// from md, the duration; right-click for the track menu.
//
// The row is a group: what it draws differently under the pointer (its
// ground, the play glyph over the art, add-to-queue) is a Hover or
// GroupHover state, and its cells are made anew only as a breakpoint or
// the room for a cell changes (aria.fm-gt8g).
func (s *Shell) trackRow(key string, t *types.Track, o trackRowOpts) {
	k := &s.k
	const padY = 6
	row := ui.ButtonBase().Key(key).Group().Label(t.Name)
	s.anchorable("row:"+key, row)
	if t.Explicit {
		// A row is one button to a screen reader, which reads its name and
		// nothing drawn inside it: the name carries the E.
		row.Label(t.Name + ", explicit")
	}
	// A song that will not play is dimmed, and a press says why
	// (aria.fm-0hrx.14). The one playing is left as it is: App moves off it.
	why := bind(s, func() string {
		if is(o.current) {
			return playable
		}
		return s.blocked(t)
	})
	padX := func() float32 {
		s.follow()
		p, _, _, _, _ := rowMetrics(o, s.winW >= bpSM)
		return p
	}
	row.Style(style.PaddingTop(padY), style.PaddingBottom(padY), style.PaddingLeft(padX), style.PaddingRight(padX), style.Radius(rounded),
		ui.LiveOpacity(func() float32 { return dim(why() != playable, blockedDim) }),
		style.When(func() bool { return why() != playable || o.onPlay != nil || is(o.current) }, style.Cursor(style.CursorPointer)),
		s.themed(func() style.Attr {
			if is(o.current) {
				return style.Of(style.Background(theme.WithAlpha(k.Playing, 0.10)), style.Hover(style.Background(theme.WithAlpha(k.Playing, 0.15))))
			}
			return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
		}))
	play := s.act(func() {
		switch w := why(); {
		case is(o.current):
			s.togglePlay()
		case w != playable:
			s.sayBlocked(t.Name, w)
		case o.onPlay != nil:
			s.askedTrack = t
			o.onPlay(t.URI)
		}
	})
	menu := func(at ui.Point) { s.openTrackMenu(at, t) }
	if o.menuTop != nil {
		menu = func(at ui.Point) {
			tc := *t
			s.openMenu(at, func() []menuItem {
				top := o.menuTop()
				if len(top) == 0 {
					return s.trackMenu(&tc)
				}
				return append(append(top, menuSep()), s.trackMenu(&tc)...)
			})
		}
	}
	if o.list != nil {
		// One option of the list's, which a screen reader reads for the
		// row: the button is the pointer's.
		o.option = o.list.option(o.listKey, play, s.menuByKey(row, menu))
		o.pointerOnly(row).AccessHidden(true)
		row.OnClick(func() {
			o.option.choose()
			play()
		})
	} else {
		row.OnClick(play)
	}
	s.onRightClick(row, menu)
	if o.dragRow != nil {
		o.dragRow(row)
	}
	layout := bind(s, func() rowLayout {
		sm, md := s.winW >= bpSM, s.winW >= bpMD
		px, gap, size, dw, trail := rowMetrics(o, sm)
		dw = durationRoom(t, dw)
		return rowLayout{sm, md, rowFit(row.Size().Get().Width-2*px, o, md, gap, size, dw+trail, trail)}
	})
	row.Children(func() {
		ui.DynamicOn(layout, func(l rowLayout) {
			s.rowCells(t, o, l, why, menu)
		})
	})
}

// rowCells are a row's cells, laid out by l.
func (s *Shell) rowCells(t *types.Track, o trackRowOpts, l rowLayout, why func() string, menu func(at ui.Point)) {
	k := &s.k
	const padY = 6
	padX, gap, size, dw, trail := rowMetrics(o, l.sm)
	dw = durationRoom(t, dw)
	fit := l.fit
	o.wrapTitle = fit.wrap
	muted := s.color(func() style.Color { return k.MutedForeground })
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(gap), style.Align(style.Center)).Children(func() {
		ui.Show(s.when(func() bool { return is(o.current) }), func() {
			// `absolute left-0 top-1 bottom-1` on the ROW. This box is
			// placed from the row's content box, so the row's own padding
			// comes off each inset (aria.fm-i24e.19.48).
			ui.Box().Style(style.Position(style.Absolute), style.Left(-padX), style.Top(4-padY), style.Bottom(4-padY), style.Width(2), style.Radius(roundFull), style.Background(s.color(func() style.Color { return k.Primary })), style.Shadow(playingBoxShadow))
		})
		// The ring of the row the keys are on, over the row's edge, as the
		// menu's keyed row has it (aria.fm-q8sq).
		ui.Show(func() bool { return o.option.ring() }, func() {
			ui.Box().Key("ring").Style(style.Position(style.Absolute), style.Left(-padX), style.Right(-padX), style.Top(-padY), style.Bottom(-padY),
				style.BorderWidth(2), style.Radius(rounded), style.BorderColor(s.color(func() style.Color { return focusColor(k) })))
		})
		s.rowLead(t, o, size, why)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// The playing row's title is the page's own white, lifted by
			// playingShadow; the accent is the edge bar's and the eq bars'
			// to carry, which a rose title over a photo was not legible
			// enough to (aria.fm-ewbl).
			titleInk := s.color(func() style.Color { return k.Foreground })
			linked := !o.hideAlbum && t.Album.ID != ""
			// The title's line: the title, and an explicit song's E a small
			// gap after it, inside the title's cell, so no column after it
			// moves with it. The title gives way to the E when the cell is
			// short (aria.fm-0hrx.32).
			ui.Row().Key("title-line").Style(style.MinWidth(0), style.Align(style.Start), style.Gap(explicitGap)).Children(func() {
				// The E is centered on the title's first line: the line's own
				// 20, below the margin an inline title takes.
				eTop := float32(0)
				if linked {
					// NOT block: sized to its text, so its tooltip sits over the
					// title and the space beside a short one still plays the
					// row. A button keeps its size by default; this one
					// shrinks, so a long title is what gives way to the E.
					b := ui.ButtonBase().Key("title").Group().Style(style.Justify(style.Start), style.MinWidth(0), style.Shrink(1), style.Radius(linkRadius)).Label(t.Name).Tooltip(t.Name)
					o.pointerOnly(b)
					if !o.wrapTitle && !o.dense {
						// The button is inline in its column, so it sits in one
						// of the column's own lines: the body's 24px, with the
						// 20px title 2 under its top. That is what makes a
						// linked row 52 tall under a 36px cover. A wrapping
						// title is line-clamp's box, a block, and has no line
						// around it.
						above, below := textBase.holding(textSM)
						b.Style(style.Margin(above, 0, below, 0))
						eTop = above
					}
					b.OnClick(s.act(func() {
						// goTrack: the title leaves the hint that paints the
						// album's header and the one-shot hint the album page
						// centers on, as the palette's track rows do; the
						// album column below deliberately leaves only the
						// first (aria.fm-i24e.19.23).
						s.openTrack(t)
					}))
					s.onRightClick(b, menu)
					// The menu's handler keeps a press from the row's drag, so
					// a row that is dragged is dragged by its title too
					// (aria.fm-kw5t.9).
					if o.dragRow != nil {
						o.dragRow(b)
					}
					s.whileHovered(b, func() { s.warmTrack(t) })
					b.Children(func() {
						s.rowTitle(t.Name, o, titleInk, true)
					})
				} else if o.dense {
					// A side panel is too narrow for most names, so resting
					// on one shows it whole (aria.fm-g6ba).
					ui.Row().Key("title").Style(style.MinWidth(0), style.Shrink(1)).Tooltip(t.Name).Children(func() {
						s.rowTitle(t.Name, o, titleInk, false)
					})
				} else {
					s.rowTitle(t.Name, o, titleInk, false)
				}
				if t.Explicit {
					ui.Row().Key("explicit-line").Style(style.NoShrink(true), style.Height(textSM.line), style.Margin(eTop, 0, 0, 0), style.Align(style.Center)).Children(func() { s.explicitTag() })
				}
			})
			if !o.hideArtists {
				// The row's menu, as a right-click on a link bubbles to the row.
				s.artistLinks("artists", t.Artists, muted, o.highlight, o.dense,
					func(at ui.Point, _ *types.Artist) { menu(at) }, o.pointerOnly)
			}
		})
		if fit.album {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				// The button shrinks with its cell (truncate max-w-full): a
				// main-axis child that didn't would draw a long name over
				// the heart and the duration (aria.fm-i24e.19.14).
				b := ui.ButtonBase().Key("album").Group().Style(style.Justify(style.Start), style.MinWidth(0), style.Shrink(1), style.Radius(linkRadius)).Label(t.Album.Name)
				o.pointerOnly(b)
				b.OnClick(s.act(func() { s.openTrackAlbum(t) }))
				s.onRightClick(b, menu)
				s.whileHovered(b, func() { s.warmTrackAlbum(t) })
				b.Children(func() {
					ui.DynamicOn(muted, func(ink style.Color) {
						textXS.on(emph(t.Album.Name, o.highlight, ink, true)).Style(style.SingleLine(true), style.MinWidth(0),
							s.themed(func() style.Attr { return style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)) }))
					})
				})
			})
		}
		if o.namesOnly {
			return
		}
		// A right-click on the row's own buttons is the row's, as the
		// contextmenu event bubbles to it (aria.fm-i24e.19.48).
		s.onRightClick(o.pointerOnly(s.trackHeart("like", t, 14, 6)), menu)
		if fit.queue {
			// Shown as the row is hovered, and while the keyboard is on it
			// (aria.fm-upc2).
			ui.Row().Key("add-queue-box").Style(style.NoShrink(true), style.Opacity(0), style.GroupHover(style.Opacity(1)), style.FocusWithin(style.Opacity(1))).Children(func() {
				b := o.pointerOnly(s.glyphPad("add-queue", "list-plus", "Add to queue", 14, 6, s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })))
				b.OnClick(s.act(func() {
					o.onAddToQueue(t.URI)
				}))
				s.onRightClick(b, menu)
			})
		}
		if o.trailing != "" {
			textXS.on(ui.Text(o.trailing).Style(style.Padding(0, trail, 0, 8), style.TextAlign(style.End))).Style(style.Font(fontMono)).
				Style(style.TextColor(muted), style.FontFeatures("tnum"), style.NoShrink(true), style.NoWrap(true))
			return
		}
		if fit.plays {
			// The room is the row's from the first frame, so a count that
			// lands moves neither the heart nor the title.
			plays := bind(s, func() string {
				if o.plays == nil {
					return ""
				}
				return o.plays()
			})
			ui.Row().Key("plays").Style(style.MinWidth(o.playsRoom), style.NoShrink(true), style.Justify(style.End)).Children(func() {
				ui.Show(func() bool { return plays() != "" }, func() {
					textXS.on(ui.Text(plays)).Style(style.Font(fontMono)).Style(style.TextColor(muted), style.FontFeatures("tnum"), style.NoWrap(true))
				})
			})
		}
		clock := textXS.on(ui.Text(fmtClock(t.DurationMs)).Style(style.Width(dw+trail), style.Padding(0, trail, 0, 0), style.TextAlign(style.End))).Style(style.Font(fontMono)).
			Style(style.TextColor(muted), style.FontFeatures("tnum"), style.NoShrink(true))
		if o.onRemove != nil {
			s.removeOverClock(clock, t, o, trail)
		}
	})
}

// removeOverClock puts a row's remove button where its duration is,
// shown while the row is hovered with the duration hidden under it, so
// neither the title nor the heart moves (aria.fm-0hrx.9).
func (s *Shell) removeOverClock(clock ui.Element, t *types.Track, o trackRowOpts, trail float32) {
	k := &s.k
	clock.Style(style.GroupHover(style.Opacity(0)))
	ui.Row().Key("remove-box").Style(style.Position(style.Absolute), style.Right(trail-6), style.Top(0), style.Bottom(0), style.Align(style.Center),
		style.Opacity(0), style.GroupHover(style.Opacity(1))).Children(func() {
		b := o.pointerOnly(s.glyphPad("remove", "x", "Remove "+t.Name+" from the queue", 14, 6, s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.9) })))
		b.OnClick(s.act(o.onRemove))
	})
}

// whileHovered runs fn as the pointer enters el, and again each time Shell
// state moves while it stays: the warms (warm.go) were called on every
// hovered frame, so an album that lands under the pointer warms its cover.
func (s *Shell) whileHovered(el ui.Element, fn func()) {
	in := ui.NewSignal(false)
	el.OnHover(func(v bool) { in.Set(v) })
	ui.Watch(func() uint64 {
		if !in.Get() {
			return 0
		}
		s.follow()
		return s.rev.Peek() + 1
	}, func(v, _ uint64) {
		if v != 0 {
			fn()
		}
	})
}

// titleMin is the narrowest a row's title cell is let get: the album
// column, then the plays, then add-to-queue give way before it
// (aria.fm-0hrx.32).
const titleMin = 120

// rowCells are the cells a track row has room for.
type rowCells struct {
	album, plays, queue bool
	// wrap is a wrapping title that has the room to wrap: in a narrower
	// cell a title breaks its words letter by letter, so it stays on one
	// line and ends in an ellipsis.
	wrap bool
}

// rowFit is what a row inner wide inside its padding has room for: every
// cell its options ask for, less those that would squeeze the title below
// titleMin, the album column first, then the plays, then add-to-queue. A
// row not yet laid out (inner <= 0) has them all; the binding that asks
// reads the row's size, and runs again once it has one.
func rowFit(inner float32, o trackRowOpts, md bool, gap, lead, durW, trail float32) rowCells {
	f := rowCells{
		album: !o.dense && !o.hideAlbum && md,
		plays: o.playsRoom > 0 && o.trailing == "",
		queue: o.onAddToQueue != nil && md,
		wrap:  o.wrapTitle,
	}
	if inner <= 0 {
		return f
	}
	if o.trailing != "" {
		w := ui.ShapeText(o.trailing, style.Of(style.Font(fontMono), style.FontSize(textXS.px)), 0).Width
		durW = w + trail + 8
	}
	const heart = 14 + 2*6 // likeButton's glyph and padding; add-to-queue's too
	title := func() float32 {
		// The lead, the title, the heart and the duration, and the gaps
		// between them and whatever else the row shows.
		cells, fixed := 4, lead+heart+durW
		if f.queue {
			cells, fixed = cells+1, fixed+heart
		}
		if f.plays {
			cells, fixed = cells+1, fixed+o.playsRoom
		}
		if f.album {
			cells++
		}
		w := inner - fixed - gap*float32(cells-1)
		if f.album {
			// The title and the album share what is left alike.
			w /= 2
		}
		return w
	}
	for _, drop := range []*bool{&f.album, &f.plays, &f.queue} {
		if *drop && title() < titleMin {
			*drop = false
		}
	}
	if title() < 2*titleMin {
		f.wrap = false
	}
	return f
}

// explicitGap is the space between a title and its explicit E
// (aria.fm-0hrx.32).
const explicitGap = 6

// blockedDim is how far a row that will not play is dimmed.
const blockedDim = 0.45

// leadGlyph is the width of what a numbered row's lead square shows at
// rest: a track number, which the duration mirrors.
const leadGlyph = 8

// rowTitle is the row's title in ink, a color binding; linked is a title
// inside its own button, underlined while that button, its group, is
// hovered.
func (s *Shell) rowTitle(title string, o trackRowOpts, ink func() style.Color, linked bool) {
	ui.DynamicOn(ink, func(c style.Color) {
		l := emph(title, o.highlight, c, false)
		if readsRightToLeft(title) {
			// A title that reads right to left starts at the left of its
			// cell all the same, as in the TSX's left-to-right page. MyGo
			// starts such a paragraph at the right of a left-to-right
			// element; of an element laid out right to left, its end is the
			// left (aria.fm-i24e.19.48).
			l.Direction(ui.RightToLeft).Style(style.TextAlign(style.End))
		}
		textSM.on(l).Style(style.MinWidth(0))
		if o.current != nil {
			l.Style(style.When(s.when(o.current), style.Of(style.FontWeight(700))))
			// The lift is a dark ground's: on a light one a dark halo
			// smudges the title (aria.fm-feha).
			l.Style(style.When(s.when(func() bool { return o.current() && !s.lightGround() }), playingShadow))
		}
		if o.wrapTitle {
			l.Style(style.MaxLines(2), style.MaxWidth(style.Percent(100)))
		} else {
			l.Style(style.SingleLine(true))
		}
		if linked {
			l.Style(style.GroupHover(style.Underline(true)))
		}
	})
}

// readsRightToLeft reports whether MyGo lays s out as a right-to-left
// paragraph, which it decides as Unicode's bidirectional algorithm does by
// default: by the first letter.
func readsRightToLeft(s string) bool {
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic, unicode.Adlam):
			return true
		case unicode.IsLetter(r):
			return false
		}
	}
	return false
}

// leadState is what the lead square's layers are made for.
type leadState struct {
	pending, current, playing, plays bool
}

// rowLead is the row's leading square: the number or the artwork, and over
// it the spinner, the equalizer, or play/pause on hover. The hover layers
// are made with the state they stand for and shown by the row's GroupHover
// (aria.fm-gt8g); v0.11 made one only on the frames the row was hovered.
func (s *Shell) rowLead(t *types.Track, o trackRowOpts, size float32, why func() string) {
	k := &s.k
	numbered := o.trackNumber > 0
	lead := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
	lead.Children(func() {
		switch {
		case numbered:
			// The number column is centered in its square, as the row's
			// artwork is (aria.fm-epux.2): TextAlign alone leaves it at
			// the top of the box.
			ui.Row().Style(style.Width(size), style.Height(size), style.Justify(style.Center), style.Align(style.Center),
				s.themed(func() style.Attr {
					if is(o.current) || is(o.pending) {
						return style.Opacity(0)
					}
					return style.GroupHover(style.Opacity(0))
				})).Children(func() {
				textXS.on(ui.Text(itoa(o.trackNumber))).Style(style.Font(fontMono)).
					Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
			})
		default:
			url := artURL(t.Album.Images, "small")
			s.art.onScreen(url)
			bmp := bind(s, func() *ui.Bitmap { return s.art.get(url) })
			fade := imgFade(func() bool { return bmp() != nil })
			ui.Show(func() bool { return bmp() != nil }, func() {
				ui.Image(func() ui.ImageSource {
					if b := bmp(); b != nil {
						return b
					}
					return nil
				}).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(roundSM), ui.LiveOpacity(fade))
			}, func() {
				ui.Box().Style(style.Width(size), style.Height(size), style.Radius(roundSM), style.Background(s.color(func() style.Color { return k.Secondary })))
			})
		}
		layer := func(scrimA float32, shown style.Attr, fn func()) {
			l := ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center), shown)
			if !numbered {
				l.Style(style.Background(s.color(func() style.Color { return theme.WithAlpha(k.ScrimArtwork, scrimA) })))
			}
			l.Children(fn)
		}
		onArt := s.color(func() style.Color {
			if numbered {
				return k.Foreground
			}
			return k.OnArtwork
		})
		always := style.Attr{}
		onHover := style.Of(style.Opacity(0), style.GroupHover(style.Opacity(1)))
		offHover := style.GroupHover(style.Opacity(0))
		ui.DynamicOn(bind(s, func() leadState {
			return leadState{is(o.pending), is(o.current), is(o.playing), o.onPlay != nil && why() == playable}
		}), func(st leadState) {
			switch {
			case st.pending:
				layer(0.6, always, func() { loaderSpin(14, ui.Untrack(func() style.Color { return k.Primary })) })
			case st.current:
				layer(0.5, offHover, func() { s.eqGlyph(o.playing) })
				glyph := "play"
				if st.playing {
					glyph = "pause"
				}
				layer(0.6, onHover, func() {
					ui.Icon(solidIcon(glyph)).Style(style.FontSize(14), style.TextColor(onArt))
				})
			case st.plays:
				layer(0.6, onHover, func() {
					ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(onArt))
				})
			}
		})
	})
}

// The playing row's shadow: its title, its edge bar and its eq bars cast
// the same one, so the three sit on one plane over a photo-backed page
// (aria.fm-ewbl).
const (
	playingShadowX, playingShadowY, playingShadowBlur = 0, 1, 3
)

var (
	playingShadowColor = style.RGBA(0, 0, 0, 0.5)
	playingShadow      = ui.TextShadow(playingShadowX, playingShadowY, playingShadowBlur, playingShadowColor)
	playingBoxShadow   = style.BoxShadow{X: playingShadowX, Y: playingShadowY, Blur: playingShadowBlur, Color: playingShadowColor}
)

// eqGlyph is TrackRow's EqGlyph: the row's non-color playing cue. The
// bars rest at staggered static heights (.eq-bar) so the paused state
// still reads as "this row is loaded" — its number is hidden — and
// .eq-bar-live bounces each of them a quarter-second behind the one
// before. Reduced motion falls back to the static bars, as the media
// query in globals.css does.
//
// Painted rather than laid out: .eq-bar-live animates scaleY only,
// composited, with no layout and no React render, and a drawing that moves
// from its own Draw paints without building the view (aria.fm-epux.9):
// p.RepaintNext asks for the next paint while it moves, and playing
// starting or stopping asks for one (aria.fm-gt8g).
func (s *Shell) eqGlyph(playing func() bool) {
	k := &s.k
	on := s.when(func() bool { return is(playing) })
	box := ui.Box().Style(style.Width(eqW), style.Height(eqH))
	ui.Effect(func() {
		on()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		live := on() && !reduceMotion()
		for i := range 3 {
			g := eqRest[i]
			if live {
				g = eqBounce(p.Now(), time.Duration(i)*eqBeat)
			}
			h := eqH * g
			bar := ui.Rect{X: r.X + float32(i)*(eqBar+eqGap), Y: r.Y + eqH - h, W: eqBar, H: h}
			p.Shadow(bar, eqBar/2, playingShadowX, playingShadowY, playingShadowBlur, 0, playingShadowColor)
			p.Fill(bar, k.Primary, eqBar/2)
		}
		if live {
			p.RepaintNext()
		}
	})
}

// artistLinks are a track's artists, comma separated, each a link to the
// artist; a right-click on one calls menu with the pointer's place in the
// window. ink is a color binding.
//
// The names that fit in the line's width are drawn, the next is cut with an
// ellipsis, and the rest are not drawn. The TSX line, `truncate` over
// inline-block links, dropped the next one whole: one long name left
// "Justice, …" on a line with room for twenty letters more
// (aria.fm-kw5t.10). It still goes where only a letter or two would fit.
// The line's width is a reader, and the names are made anew as how many
// fit, or the ink, changes (aria.fm-gt8g).
//
// tip has the names show every artist, comma separated, as the pointer
// rests on any of them or on the ellipsis: the side panels', which are
// narrow enough to drop most of a line (aria.fm-g6ba).
//
// own, given, is applied to each name's button: a track list's row makes
// them the pointer's (aria.fm-q8sq).
func (s *Shell) artistLinks(key string, as []types.Artist, ink func() style.Color, highlight string, tip bool, menu func(at ui.Point, a *types.Artist), own ...func(ui.Element) ui.Element) {
	k := &s.k
	// One line of text in the TSX — names and ", " inline. Here each name
	// is its own button, so the row lines them up on their baselines (a
	// centered comma rode up into an apostrophe), and the space after the
	// comma is a margin of a space's width: a text element's trailing
	// space, plain or non-breaking, takes no width, which ran the names
	// together ("Ninth Key'Ekoh").
	space := spaceWidth(textXS.px)
	widths, full := artistWidths(as, highlight, space)
	// The line clips a name it cannot fit, and room of a focus ring's
	// reach around the names, taken back by a margin, keeps a focused
	// link's ring from being clipped with it (aria.fm-sqdo).
	line := ui.Column().Key(key).Style(style.MinWidth(0), style.Overflow(style.Clip), style.Padding(linkRingRoom), style.Margin(-linkRingRoom))
	type linksKey struct {
		fit artistsFit
		ink style.Color
	}
	shape := func() linksKey {
		f := artistsFit{len(as), artistsTailNone}
		if len(as) >= 2 {
			f = artistsThatFit(widths, line.Size().Get().Width-2*linkRingRoom, space)
		}
		return linksKey{f, ink()}
	}
	line.Children(func() {
		// As wide as every name, so the line asks for the room they all
		// need whatever it is showing, and is given what there is.
		ui.Box().Key("room").Style(style.Width(full), style.Height(0))
		ui.DynamicOn(shape, func(lk linksKey) {
			f, c := lk.fit, lk.ink
			names := ui.Row().Key("names").Style(style.Align(style.Baseline))
			if tip {
				// As wide as the names, no wider: the space beside a short
				// line is the row's.
				names.Style(style.AlignSelf(style.Start), style.MaxWidth(style.Percent(100))).Tooltip(artistNames(as))
			}
			names.Children(func() {
				n := f.shown
				if f.tail == artistsTailCut {
					n++
				}
				for i := range as[:n] {
					a := &as[i]
					if i > 0 {
						textXS.on(ui.Text(",")).Style(style.TextColor(c), style.NoShrink(true), style.Margin(0, space, 0, 0))
					}
					b := ui.ButtonBase().Key(i).Group().Style(style.MinWidth(0), style.Radius(linkRadius)).Label(a.Name)
					switch f.tail {
					case artistsTailUnmeasured:
						b.Style(style.NoShrink(true))
					case artistsTailCut:
						b.Style(style.NoShrink(i < f.shown))
						if i == f.shown {
							// Never whole: where the name fits and the ones
							// after it do not, its ellipsis says so.
							b.Style(style.Shrink(1), style.MaxWidth(widths[i]-1))
						}
					}
					for _, fn := range own {
						fn(b)
					}
					b.OnClick(s.act(func() { s.openArtist(a) }))
					if menu != nil {
						s.onRightClick(b, func(at ui.Point) { menu(at, a) })
					}
					s.whileHovered(b, func() { s.warmArtist(a.ID) })
					b.Children(func() {
						textXS.on(emph(a.Name, highlight, c, true)).Style(style.SingleLine(true), style.MinWidth(0),
							s.themed(func() style.Attr { return style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)) }))
					})
				}
				switch f.tail {
				case artistsTailComma:
					textXS.on(ui.Text(",")).Style(style.TextColor(c), style.NoShrink(true), style.Margin(0, space, 0, 0))
					textXS.on(ui.Text("…")).Style(style.TextColor(c), style.NoShrink(true))
				case artistsTailBare:
					textXS.on(ui.Text("…")).Style(style.TextColor(c), style.NoShrink(true))
				}
			})
		})
	})
}

// linkRingRoom is a focus ring's reach past its element, the theme's
// offset and width; linkRadius rounds an inline link, which its ring's
// corners follow (aria.fm-sqdo).
const (
	linkRingRoom = 3
	linkRadius   = 3
)

// What ends an artist line: nothing when every name is shown, else the next
// name, cut; ", …" after the last name that fits where there is no room for
// that, or "…" alone where that is all there is room for. A line's first
// frame does not know its width yet: its names run past the edge, where
// shrinking to it would flash every one of them cut (aria.fm-kw5t.10).
const (
	artistsTailNone = iota
	artistsTailComma
	artistsTailBare
	artistsTailCut
	artistsTailUnmeasured
)

// artistCutMin is the least of a name worth showing: about four letters and
// the ellipsis.
const artistCutMin = 36

// artistsFit is how many names a line shows, and what ends it.
type artistsFit struct{ shown, tail int }

// artistWidth is the width of spans in an artist line's text.
func artistWidth(spans ...ui.Span) float32 {
	return ui.ShapeRichText(spans, style.Of(style.Font(fontFor(textXS.px)), style.FontSize(textXS.px), style.LetterSpacing(bodyTracking)), 0).Width
}

// artistWidths are the names' widths, as emphasized for highlight, and the
// width all of them take with their separators. A line of one name needs
// neither.
func artistWidths(as []types.Artist, highlight string, space float32) (names []float32, full float32) {
	if len(as) < 2 {
		return nil, 0
	}
	sep := artistWidth(ui.Span{Text: ","}) + space
	names = make([]float32, len(as))
	for i := range as {
		// The ink takes no room: any color measures the same.
		names[i] = artistWidth(emphSpans(as[i].Name, highlight, style.Color{}, true)...)
		full += names[i]
	}
	return names, full + sep*float32(len(as)-1)
}

// artistsThatFit is how many names fit in avail, and what ends the line
// when that isn't all of them. A line not laid out yet shows every name.
func artistsThatFit(names []float32, avail, space float32) artistsFit {
	sep := artistWidth(ui.Span{Text: ","}) + space
	var full float32
	for i, n := range names {
		if i > 0 {
			full += sep
		}
		full += n
	}
	// Half a DIP of slack: the line's width and the sum of its parts round
	// apart.
	const slack = 0.5
	if avail <= 0 {
		return artistsFit{len(names), artistsTailUnmeasured}
	}
	if full <= avail+slack {
		return artistsFit{len(names), artistsTailNone}
	}
	ell := artistWidth(ui.Span{Text: "…"})
	x := names[0]
	shown := 1
	for shown < len(names) && x+sep+names[shown]+sep+ell <= avail+slack {
		x += sep + names[shown]
		shown++
	}
	// A line that was cut always says so: where the first name leaves no
	// room even for "…", the name gives up its end to it, as it shrinks
	// (aria.fm-5ne8: wider word spaces made "Somewhere Far Away Forever"
	// fill a palette row's line exactly, and the cut went unmarked).
	tail := artistsTailBare
	switch {
	case shown < len(names) && x+sep+min(names[shown], artistCutMin) <= avail:
		tail = artistsTailCut
	case x+sep+ell <= avail+slack:
		tail = artistsTailComma
	}
	return artistsFit{shown, tail}
}

// trackHeart is t's heart: an episode is kept with the listener's episodes,
// a song in Liked Songs.
func (s *Shell) trackHeart(key string, t *types.Track, size, pad float32) ui.Element {
	return s.saveHeart(key, likeKind(t), t.ID, size, pad)
}

// likeKind is where a track is kept.
func likeKind(t *types.Track) libKind {
	if t.IsEpisode() {
		return libEpisode
	}
	return libTrack
}

// saveHeart is LikeButton.tsx: the heart, filled in the brand color when
// what it stands by is in the listener's library, known through the library
// set. The glyph, its ink and the label follow the set as bindings. It
// returns the button, for the caller whose right-click it is.
func (s *Shell) saveHeart(key string, kind libKind, id string, size, pad float32) ui.Element {
	k := &s.k
	// LikeButton's effect: ask whether the track is saved as the heart
	// mounts, and again whenever its state goes unknown under it (a
	// failed check, invalidateSaved), under the asker it mounted under
	// (aria.fm-gt8g).
	asker := s.asker
	ui.Watch(s.when(func() bool { _, known := s.isSaved(kind, id); return known }), func(known, _ bool) {
		if known {
			return
		}
		defer s.asking(asker)()
		s.ensureKnown(kind, id)
	})
	saved := s.when(func() bool { v, _ := s.isSaved(kind, id); return v })
	place, failMsg := "Liked Songs", "Could not update Liked Songs"
	switch kind {
	case libTrack:
	case libEpisode:
		place, failMsg = "your episodes", "Could not update your episodes"
	default:
		place, failMsg = "your library", "Could not update library"
	}
	label := func() string {
		if saved() {
			return "Remove from " + place
		}
		return "Save to " + place
	}
	// A heart is a control you operate, so it springs (CONTROL_SPRING).
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.NoShrink(true), controlSpring()).Label(label).Tooltip(label).KeepFocus()
	b.OnClick(s.act(func() {
		s.toggleSaved(kind, id, failMsg)
	}))
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if saved() {
				return solidIcon("heart")
			}
			return icon("heart")
		}).Style(style.FontSize(size), s.themed(func() style.Attr {
			if saved() {
				return style.Of(style.TextColor(k.Primary), style.GroupHover(style.TextColor(theme.WithAlpha(k.Primary, 0.9))))
			}
			return style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.GroupHover(style.TextColor(k.Foreground)))
		}))
	})
	return b
}

// glyph is a bare icon button, brightening to the foreground under the
// pointer. ink is a color binding.
func (s *Shell) glyph(key, name, label string, size float32, ink func() style.Color, filled bool) ui.Element {
	return s.glyphButton(key, name, label, size, 4, ink, filled)
}

func (s *Shell) glyphPad(key, name, label string, size, pad float32, ink func() style.Color) ui.Element {
	return s.glyphButton(key, name, label, size, pad, ink, false)
}

func (s *Shell) glyphButton(key, name, label string, size, pad float32, ink func() style.Color, filled bool) ui.Element {
	return s.glyphTip(key, name, label, size, pad, ink, filled, false)
}

// glyphInLine is an .icon-press button whose glyph is wrapped in `.press`
// and which is not a flex container: the glyph stands on the baseline of
// the body's line (textSize.standing), so the button is that line and its
// padding tall whatever the glyph's size.
func (s *Shell) glyphInLine(key, name, label string, size, pad float32, ink func() style.Color, beside bool) ui.Element {
	above, below := textBase.standing(size)
	return s.glyphTip(key, name, label, size, pad, ink, false, beside).Style(style.Padding(pad+above, pad, pad+below, pad))
}

// glyphTip is glyphButton with its tip beside it (tip) rather than above.
func (s *Shell) glyphTip(key, name, label string, size, pad float32, ink func() style.Color, filled, beside bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.Radius(rounded)).Label(label).KeepFocus()
	s.tip(b, label, beside)
	g := icon(name)
	if filled {
		g = solidIcon(name)
	}
	b.Children(func() {
		ui.Icon(g).Style(style.FontSize(size), s.themed(func() style.Attr {
			return style.Of(style.TextColor(ink()), style.GroupHover(style.TextColor(k.Foreground)))
		}))
	})
	return b
}

// toggle is shuffle's and repeat's button: the brand color when on. It
// returns the button rather than its click so the caller can hang motion
// on it — the transport's copies wear CONTROL_SPRING and the More sheet's
// do not (aria.fm-epux.9). The glyph, the label, on and disabled are read
// in bindings (aria.fm-gt8g).
func (s *Shell) toggle(key string, glyph, label func() string, on func() bool, size float32, disabled func() bool) ui.Element {
	k := &s.k
	label = s.text(label)
	off := s.when(func() bool { return is(disabled) })
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(4)).Label(label).Tooltip(label).Disabled(off).DimDisabled(false).KeepFocus()
	b.Style(ui.LiveOpacity(func() float32 { return dim(off(), 0.4) })).Children(func() {
		ui.Icon(bind(s, func() *ui.SVG { return icon(glyph()) })).Style(style.FontSize(size), s.themed(func() style.Attr {
			if is(on) {
				return style.Of(style.TextColor(k.Primary), style.GroupHover(style.TextColor(theme.WithAlpha(k.Primary, 0.9))))
			}
			return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
		}))
	})
	return b
}
