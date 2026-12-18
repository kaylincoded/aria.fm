package window

import (
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// trackRowOpts are TrackRow.tsx's props past the track.
type trackRowOpts struct {
	current, playing, pending bool
	dense                     bool
	trackNumber               int // 0: show the artwork
	hideArtists, hideAlbum    bool
	wrapTitle                 bool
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
	plays     string
}

// trackRow is TrackRow.tsx: artwork or the track number with the
// play/pause/equalizer overlay, the title linking to the album, the
// artists linking to theirs, the album from md, the heart, add-to-queue
// from md, the duration; right-click for the track menu.
func (s *Shell) trackRow(c *ui.Context, key string, t *types.Track, o trackRowOpts, w float32) {
	k := &s.k
	sm, md := w >= bpSM, w >= bpMD
	const padY = 6
	padX := float32(6)
	if sm {
		padX = 8
	}
	row := ui.ButtonBase(c.Key(key)).PaddingX(padX).PaddingY(padY).Radius(rounded).Label(t.Name)
	// A song that will not play is dimmed, and a press says why
	// (aria.fm-0hrx.14). The one playing is left as it is: App moves off it.
	if t.Explicit {
		// A row is one button to a screen reader, which reads its name and
		// nothing drawn inside it: the name carries the E.
		row.Label(t.Name + ", explicit")
	}
	why := playable
	if !o.current {
		why = s.blocked(t)
	}
	if why != playable {
		o.onPlay = nil
		row.Opacity(blockedDim).Cursor(ui.CursorPointer)
	}
	if o.onPlay != nil || o.current {
		row.Cursor(ui.CursorPointer)
	}
	hover := row.Hovered()
	switch {
	case o.current && hover:
		row.Background(theme.WithAlpha(k.Primary, 0.15))
	case o.current:
		row.Background(theme.WithAlpha(k.Primary, 0.10))
	case hover:
		row.Background(theme.WithAlpha(k.Secondary, 0.4))
	}
	if row.Clicked() {
		switch {
		case o.current:
			s.togglePlay()
		case why != playable:
			s.sayBlocked(t.Name, why)
		case o.onPlay != nil:
			s.askedTrack = t
			o.onPlay(t.URI)
		}
	}
	if row.RightClicked() {
		s.openTrackMenu(row, t)
	}
	row.Children(func() {
		gap := float32(8)
		if sm {
			gap = 12
		}
		size := float32(36)
		switch {
		case o.dense && sm:
			size = 36
		case o.dense:
			size = 32
		case sm:
			size = 40
		}
		dw := float32(40)
		if sm {
			dw = 48
		}
		// A numbered row's number sits centered in the lead square, a
		// glyph's margin inside the row's padding; the duration, flush to
		// the padding, sat a third as far from the right edge as the number
		// from the left, tight against the row's hover fill (aria.fm-kifv).
		// It keeps the number's margin on its side, on every row, so
		// durations end one distance from the edge wherever a track list
		// is: an artwork row's square starts at the padding, but a
		// picture's edge reads where text 8 DIPs from the fill reads
		// cramped.
		trail := (size - leadGlyph) / 2
		fit := s.rowFit(c, row, o, md, padX, gap, size, dw+trail, trail)
		o.wrapTitle = fit.wrap
		ui.Row(c).Grow(1).MinWidth(0).Gap(gap).AlignItems(ui.Center).Children(func() {
			if o.current {
				// `absolute left-0 top-1 bottom-1` on the ROW. This box is
				// placed from the row's content box, so the row's own
				// padding comes off each inset (aria.fm-i24e.19.48).
				ui.Box(c).Absolute().Left(-padX).Top(4 - padY).Bottom(4 - padY).Width(2).Radius(roundFull).Background(k.Primary)
			}
			s.rowLead(c, t, o, size, hover)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				titleInk := k.Foreground
				if o.current {
					titleInk = k.Primary
				}
				linked := !o.dense && !o.hideAlbum && t.Album.ID != ""
				// The title's line: the title, and an explicit song's E a small gap
				// after it, inside the title's cell, so no column after it moves with
				// it. The title gives way to the E when the cell is short
				// (aria.fm-0hrx.32).
				ui.Row(c).Key("title-line").MinWidth(0).AlignItems(ui.Start).Gap(explicitGap).Children(func() {
					// The E is centered on the title's first line: the line's own 20,
					// below the margin an inline title takes.
					eTop := float32(0)
					if linked {
						// NOT block: sized to its text, so its tooltip sits over the
						// title and the space beside a short one still plays the row.
						// A button keeps its size by default; this one shrinks, so
						// a long title is what gives way to the E.
						b := ui.ButtonBase(c.Key("title")).Justify(ui.Start).MinWidth(0).Shrink(1).Label(t.Name).Tooltip(t.Name)
						if !o.wrapTitle {
							// The button is inline in its column, so it sits in one of
							// the column's own lines: the body's 24px, with the 20px
							// title 2 under its top. That is what makes a linked row 52
							// tall under a 36px cover. A wrapping title is line-clamp's
							// box, a block, and has no line around it.
							above, below := textBase.holding(textSM)
							b.Margin(above, 0, below, 0)
							eTop = above
						}
						if b.Clicked() {
							// goTrack: the title leaves the hint that paints the album's
							// header and the one-shot hint the album page centers on, as
							// the palette's track rows do; the album column below
							// deliberately leaves only the first (aria.fm-i24e.19.23).
							s.hintAlbum(&t.Album)
							s.hintFocusTrack(t.Album.ID, t.URI)
							s.navAlbum(t.Album.ID)
						}
						if b.RightClicked() {
							s.openTrackMenu(b, t)
						}
						if b.Hovered() {
							s.warmAlbum(t.Album.ID)
						}
						b.Children(func() { s.rowTitle(c, t.Name, o, titleInk, b.Hovered()) })
					} else {
						s.rowTitle(c, t.Name, o, titleInk, false)
					}
					if t.Explicit {
						ui.Row(c).Key("explicit-line").Shrink(0).Height(textSM.line).Margin(eTop, 0, 0, 0).
							AlignItems(ui.Center).Children(func() { s.explicitTag(c) })
					}
				})
				if !o.hideArtists {
					// The row's menu, as a right-click on a link bubbles to the row.
					s.artistLinks(c, "artists", t.Artists, k.MutedForeground, o.highlight,
						func(el ui.Element, _ *types.Artist) { s.openTrackMenu(el, t) })
				}
			})
			if fit.album {
				ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
					// The button shrinks with its cell (truncate max-w-full):
					// a main-axis child that didn't would draw a long name
					// over the heart and the duration (aria.fm-i24e.19.14).
					b := ui.ButtonBase(c.Key("album")).Justify(ui.Start).MinWidth(0).Shrink(1).Label(t.Album.Name)
					if b.Clicked() {
						if t.Album.ID != "" {
							s.hintAlbum(&t.Album)
						}
						s.navAlbum(t.Album.ID)
					}
					if b.RightClicked() {
						s.openTrackMenu(b, t)
					}
					ink := k.MutedForeground
					if b.Hovered() {
						s.warmAlbum(t.Album.ID)
						ink = k.Foreground
					}
					b.Children(func() {
						l := textXS.on(emph(c, t.Album.Name, o.highlight, ink, true)).SingleLine().MinWidth(0)
						if b.Hovered() {
							l.Underline()
						}
					})
				})
			}
			// A right-click on the row's own buttons is the row's, as the
			// contextmenu event bubbles to it (aria.fm-i24e.19.48).
			if like := s.likeButton(c, "like", t.ID, 14, 6); like.RightClicked() {
				s.openTrackMenu(like, t)
			}
			if fit.queue {
				b := s.glyphPad(c, "add-queue", "list-plus", "Add to queue", 14, 6, theme.WithAlpha(k.MutedForeground, 0.8))
				b.Opacity(dim(!hover, 0))
				if b.Clicked() {
					o.onAddToQueue(t.URI)
				}
				if b.RightClicked() {
					s.openTrackMenu(b, t)
				}
			}
			if o.trailing != "" {
				textXS.on(ui.Text(c, o.trailing).Padding(0, trail, 0, 8).TextAlign(ui.End).Font(fontMono)).
					TextColor(k.MutedForeground).FontFeatures("tnum").Shrink(0).NoWrap()
				return
			}
			if fit.plays {
				// The room is the row's from the first frame, so a count
				// that lands moves neither the heart nor the title.
				ui.Row(c.Key("plays")).MinWidth(o.playsRoom).Shrink(0).Justify(ui.End).Children(func() {
					if o.plays != "" {
						textXS.on(ui.Text(c, o.plays).Font(fontMono)).TextColor(k.MutedForeground).FontFeatures("tnum").NoWrap()
					}
				})
			}
			textXS.on(ui.Text(c, fmtTime(t.DurationMs)).Width(dw+trail).Padding(0, trail, 0, 0).TextAlign(ui.End).Font(fontMono)).
				TextColor(k.MutedForeground).FontFeatures("tnum").Shrink(0)
		})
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

// rowFit is what row, as wide as it was last frame, has room for: every
// cell its options ask for, less those that would squeeze the title below
// titleMin, the album column first, then the plays, then add-to-queue. A
// row not yet laid out asks for the frame that measures it.
func (s *Shell) rowFit(c *ui.Context, row ui.Element, o trackRowOpts, md bool, padX, gap, lead, durW, trail float32) rowCells {
	f := rowCells{
		album: !o.dense && !o.hideAlbum && md,
		plays: o.playsRoom > 0 && o.trailing == "",
		queue: o.onAddToQueue != nil && md,
		wrap:  o.wrapTitle,
	}
	inner := row.LayoutBounds().W - 2*padX
	if inner <= 0 {
		if asked := ui.Local(row, "measured", func() bool { return false }); !*asked {
			*asked = true
			c.Invalidate()
		}
		return f
	}
	if o.trailing != "" {
		w, _ := c.MeasureText(0, ui.Span{Text: o.trailing, Font: fontMono, Size: textXS.px})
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

func (s *Shell) rowTitle(c *ui.Context, title string, o trackRowOpts, ink ui.Color, hover bool) {
	l := emph(c, title, o.highlight, ink, false)
	if readsRightToLeft(title) {
		// A title that reads right to left starts at the left of its cell
		// all the same, as in the TSX's left-to-right page. MyGo starts
		// such a paragraph at the right of a left-to-right element; of an
		// element laid out right to left, its end is the left
		// (aria.fm-i24e.19.48).
		l.Direction(ui.RightToLeft).TextAlign(ui.End)
	}
	textSM.on(l).MinWidth(0)
	if o.current {
		l.FontWeight(700)
	}
	if o.wrapTitle {
		l.MaxLines(2).MaxWidthPercent(100)
	} else {
		l.SingleLine()
	}
	if hover {
		l.Underline()
	}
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

// rowLead is the row's leading square: the number or the artwork, and over
// it the spinner, the equalizer, or play/pause on hover.
func (s *Shell) rowLead(c *ui.Context, t *types.Track, o trackRowOpts, size float32, hover bool) {
	k := &s.k
	numbered := o.trackNumber > 0
	lead := ui.Box(c).Size(size, size).Shrink(0)
	lead.Children(func() {
		switch {
		case numbered:
			// The number column is centered in its square, as the row's
			// artwork is (aria.fm-epux.2): TextAlign alone leaves it at
			// the top of the box.
			ui.Row(c).Size(size, size).Justify(ui.Center).AlignItems(ui.Center).
				Opacity(dim(o.current || o.pending || hover, 0)).Children(func() {
				textXS.on(ui.Text(c, itoa(o.trackNumber)).Font(fontMono)).
					FontFeatures("tnum").TextColor(theme.WithAlpha(k.MutedForeground, 0.7))
			})
		default:
			bmp := s.art.get(artURL(t.Album.Images, "small"))
			o := imgFade(c, lead, bmp != nil)
			if bmp != nil {
				ui.Image(c, bmp).Size(size, size).Fit(ui.Cover).Radius(roundSM).Opacity(o)
			} else {
				ui.Box(c).Size(size, size).Radius(roundSM).Background(k.Secondary)
			}
		}
		layer := func(scrimA float32, fn func()) {
			l := ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(roundSM).Justify(ui.Center).AlignItems(ui.Center)
			if !numbered {
				l.Background(theme.WithAlpha(k.ScrimArtwork, scrimA))
			}
			l.Children(fn)
		}
		onArt := k.OnArtwork
		if numbered {
			onArt = k.Foreground
		}
		switch {
		case o.pending:
			layer(0.6, func() { loaderSpin(c, 14, k.Primary) })
		case o.current && !hover:
			layer(0.5, func() { s.eqGlyph(c, o.playing) })
		case o.current && o.playing:
			layer(0.6, func() { ui.Icon(c, solidIcon("pause")).FontSize(14).TextColor(onArt) })
		case o.current || (hover && o.onPlay != nil):
			layer(0.6, func() { ui.Icon(c, solidIcon("play")).FontSize(14).TextColor(onArt) })
		}
	})
}

// eqGlyph is TrackRow's EqGlyph: the row's non-color playing cue. The
// bars rest at staggered static heights (.eq-bar) so the paused state
// still reads as "this row is loaded" — its number is hidden — and
// .eq-bar-live bounces each of them a quarter-second behind the one
// before. Reduced motion falls back to the static bars, as the media
// query in globals.css does.
//
// Painted rather than laid out: .eq-bar-live animates scaleY only,
// composited, with no layout and no React render, and a drawing that moves
// from its own Draw paints without building the view (aria.fm-epux.9).
func (s *Shell) eqGlyph(c *ui.Context, playing bool) {
	k := &s.k
	live := playing && !reduceMotion(c)
	ui.Box(c).Size(eqW, eqH).Draw(func(p *ui.Painter, r ui.Rect) {
		for i := range 3 {
			g := eqRest[i]
			if live {
				g = eqBounce(p.Now(), time.Duration(i)*eqBeat)
			}
			h := eqH * g
			p.Fill(ui.Rect{X: r.X + float32(i)*(eqBar+eqGap), Y: r.Y + eqH - h, W: eqBar, H: h}, k.Primary, eqBar/2)
		}
		if live {
			p.AnimationFrame()
		}
	})
}

// artistLinks are a track's artists, comma separated, each a link to the
// artist; a right-click on one calls menu, which opens the menu it is to
// show at the pointer over the link.
//
// The TSX line is `truncate` over inline-block links: a link that doesn't
// fit whole is dropped and the line ends with an ellipsis ("…Forever, …"),
// while the first, when it alone is too long, is clipped. So the names
// that fit in the line's width are drawn and the rest are not
// (aria.fm-i24e.19.48).
func (s *Shell) artistLinks(c *ui.Context, key string, as []types.Artist, ink ui.Color, highlight string, menu func(el ui.Element, a *types.Artist)) {
	k := &s.k
	// One line of text in the TSX — names and ", " inline. Here each name
	// is its own button, so the row lines them up on their baselines (a
	// centered comma rode up into an apostrophe), and the space after the
	// comma is a margin of a space's width: a text element's trailing
	// space, plain or non-breaking, takes no width, which ran the names
	// together ("Ninth Key'Ekoh").
	space := spaceWidth(c, textXS.px)
	line := ui.Column(c).Key(key).MinWidth(0).Clip()
	shown, tail, full := s.artistsThatFit(c, line, as, ink, highlight, space)
	line.Children(func() {
		// As wide as every name, so the line asks for the room they all
		// need whatever it is showing, and is given what there is.
		ui.Box(c).Key("room").Width(full).Height(0)
		ui.Row(c).Key("names").AlignItems(ui.Baseline).Children(func() {
			for i := range as[:shown] {
				a := &as[i]
				if i > 0 {
					textXS.on(ui.Text(c, ",")).TextColor(ink).Shrink(0).Margin(0, space, 0, 0)
				}
				b := ui.ButtonBase(c.Key(i)).MinWidth(0).Label(a.Name)
				if b.Clicked() {
					s.hintArtist(a)
					s.navArtist(a.ID)
				}
				if b.RightClicked() {
					menu(b, a)
				}
				c2 := ink
				if b.Hovered() {
					c2 = k.Foreground
					s.warmArtist(a.ID)
				}
				b.Children(func() {
					l := textXS.on(emph(c, a.Name, highlight, c2, true)).SingleLine().MinWidth(0)
					if b.Hovered() {
						l.Underline()
					}
				})
			}
			switch tail {
			case artistsTailComma:
				textXS.on(ui.Text(c, ",")).TextColor(ink).Shrink(0).Margin(0, space, 0, 0)
				textXS.on(ui.Text(c, "…")).TextColor(ink).Shrink(0)
			case artistsTailBare:
				textXS.on(ui.Text(c, "…")).TextColor(ink).Shrink(0)
			}
		})
	})
}

// What ends an artist line that was cut: nothing, ", …" after the last
// name that fits, or "…" alone where that is all there is room for.
const (
	artistsTailNone = iota
	artistsTailComma
	artistsTailBare
)

// artistsThatFit is how many of as fit on line, what ends the line when
// that isn't all of them, and the width all of them would take. The line's
// width is the last frame's; a line that has none yet shows every name and
// asks for the frame that measures it.
func (s *Shell) artistsThatFit(c *ui.Context, line ui.Element, as []types.Artist, ink ui.Color, highlight string, space float32) (shown, tail int, full float32) {
	if len(as) < 2 {
		return len(as), artistsTailNone, 0
	}
	width := func(spans ...ui.Span) float32 {
		for i := range spans {
			spans[i].Font, spans[i].Size, spans[i].LetterSpacing = fontSans, textXS.px, bodyTracking
		}
		w, _ := c.MeasureText(0, spans...)
		return w
	}
	sep := width(ui.Span{Text: ","}) + space
	names := make([]float32, len(as))
	for i := range as {
		names[i] = width(emphSpans(as[i].Name, highlight, ink, true)...)
		full += names[i]
	}
	full += sep * float32(len(as)-1)
	avail := line.LayoutBounds().W
	if avail <= 0 {
		if asked := ui.Local(line, "measured", func() bool { return false }); !*asked {
			*asked = true
			c.Invalidate()
		}
		return len(as), artistsTailNone, full
	}
	// Half a DIP of slack: the line's width and the sum of its parts round
	// apart.
	const slack = 0.5
	if full <= avail+slack {
		return len(as), artistsTailNone, full
	}
	ell := width(ui.Span{Text: "…"})
	x := names[0]
	shown = 1
	for shown < len(as) && x+sep+names[shown]+sep+ell <= avail+slack {
		x += sep + names[shown]
		shown++
	}
	switch {
	case x+sep+ell <= avail+slack:
		tail = artistsTailComma
	case x+ell <= avail+slack:
		tail = artistsTailBare
	}
	return shown, tail, full
}

// likeButton is LikeButton.tsx: the heart, filled in the brand color when
// the track is in Liked Songs, known through the library set. It returns
// the button, for the caller whose right-click it is.
func (s *Shell) likeButton(c *ui.Context, key, trackID string, size, pad float32) ui.Element {
	k := &s.k
	s.ensureKnown(libTrack, trackID)
	saved, _ := s.isSaved(libTrack, trackID)
	label := "Save to Liked Songs"
	if saved {
		label = "Remove from Liked Songs"
	}
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Shrink(0).Label(label).Tooltip(label).KeepFocus()
	ink, glyph := theme.WithAlpha(k.MutedForeground, 0.8), icon("heart")
	switch {
	case saved && b.Hovered():
		ink, glyph = theme.WithAlpha(k.Primary, 0.9), solidIcon("heart")
	case saved:
		ink, glyph = k.Primary, solidIcon("heart")
	case b.Hovered():
		ink = k.Foreground
	}
	// A heart is a control you operate, so it springs (CONTROL_SPRING).
	controlSpring(c, b)
	if b.Clicked() {
		s.toggleSaved(libTrack, trackID, "Could not update Liked Songs")
	}
	b.Children(func() { ui.Icon(c, glyph).FontSize(size).TextColor(ink) })
	return b
}

// glyph is a bare icon button, brightening to the foreground under the
// pointer.
func (s *Shell) glyph(c *ui.Context, key, name, label string, size float32, ink ui.Color, filled bool) ui.Element {
	return s.glyphButton(c, key, name, label, size, 4, ink, filled)
}

func (s *Shell) glyphPad(c *ui.Context, key, name, label string, size, pad float32, ink ui.Color) ui.Element {
	return s.glyphButton(c, key, name, label, size, pad, ink, false)
}

func (s *Shell) glyphButton(c *ui.Context, key, name, label string, size, pad float32, ink ui.Color, filled bool) ui.Element {
	return s.glyphTip(c, key, name, label, size, pad, ink, filled, false)
}

// glyphInLine is an .icon-press button whose glyph is wrapped in `.press`
// and which is not a flex container: the glyph stands on the baseline of
// the body's line (textSize.standing), so the button is that line and its
// padding tall whatever the glyph's size.
func (s *Shell) glyphInLine(c *ui.Context, key, name, label string, size, pad float32, ink ui.Color, beside bool) ui.Element {
	above, below := textBase.standing(size)
	return s.glyphTip(c, key, name, label, size, pad, ink, false, beside).Padding(pad+above, pad, pad+below, pad)
}

// glyphTip is glyphButton with its tip beside it (tip) rather than above.
func (s *Shell) glyphTip(c *ui.Context, key, name, label string, size, pad float32, ink ui.Color, filled, beside bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Radius(rounded).Label(label).KeepFocus()
	s.tip(c, b, label, beside)
	if b.Hovered() {
		ink = k.Foreground
	}
	g := icon(name)
	if filled {
		g = solidIcon(name)
	}
	b.Children(func() { ui.Icon(c, g).FontSize(size).TextColor(ink) })
	return b
}

// toggle is shuffle's and repeat's button: the brand color when on. It
// returns the button rather than its click so the caller can hang motion
// on it — the transport's copies wear CONTROL_SPRING and the More sheet's
// do not (aria.fm-epux.9).
func (s *Shell) toggle(c *ui.Context, key, glyph, label string, on bool, size float32, disabled bool) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Padding(4).Label(label).Tooltip(label).Disabled(disabled).KeepFocus()
	ink := k.MutedForeground
	switch {
	case on && b.Hovered():
		ink = theme.WithAlpha(k.Primary, 0.9)
	case on:
		ink = k.Primary
	case b.Hovered():
		ink = k.Foreground
	}
	b.Opacity(dim(disabled, 0.4)).Children(func() { ui.Icon(c, icon(glyph)).FontSize(size).TextColor(ink) })
	return b
}
