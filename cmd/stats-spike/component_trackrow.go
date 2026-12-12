package main

import (
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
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
	// highlight emphasizes a filter's match (lib/libraryFilter's Emph).
	highlight string
	// trailing stands where the duration does, when set: the Stats page's
	// plays (aria.fm-wl67.4).
	trailing string
}

// trackRow is TrackRow.tsx, as the Stats Overview uses it. In 1.0 the row
// is a group, and everything the old row drew differently under the
// pointer (its ground, the play glyph over the art, the underlines, the
// heart's ink) is a GroupHover or Hover state of its own style
// (aria.fm-gt8g.1). The spike has no player, no menus, no navigation and
// no blocked-track check: those handlers are left out.
func (s *Shell) trackRow(key string, t *types.Track, o trackRowOpts, w float32) {
	k := &s.k
	sm, md := w >= bpSM, w >= bpMD
	const padY = 6
	padX := float32(6)
	if sm {
		padX = 8
	}
	ground := style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
	if o.current {
		ground = style.Of(style.Background(theme.WithAlpha(k.Primary, 0.10)),
			style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.15))))
	}
	row := ui.ButtonBase().Key(key).Group().Style(style.Padding(padY, padX, padY, padX), style.Radius(rounded), ground).Label(t.Name)
	if t.Explicit {
		row = row.Label(t.Name + ", explicit")
	}
	if o.onPlay != nil || o.current {
		row = row.Style(style.Cursor(style.CursorPointer))
		row.OnClick(func() {
			if o.onPlay != nil {
				o.onPlay(t.URI)
			}
		})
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
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(gap), style.Align(style.Center)).Children(func() {
			if o.current {
				ui.Box().Style(style.Position(style.Absolute), style.Left(-padX), style.Top(4-padY), style.Bottom(4-padY), style.Width(2), style.Radius(roundFull), style.Background(k.Primary))
			}
			s.rowLead(t, o, size)
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				titleInk := k.Foreground
				if o.current {
					titleInk = k.Primary
				}
				linked := !o.dense && !o.hideAlbum && t.Album.ID != ""
				if linked {
					b := ui.ButtonBase().Key("title").Group().Style(style.AlignSelf(style.Start), style.Justify(style.Start), style.MinWidth(0), style.MaxWidth(style.Percent(100))).Label(t.Name).Tooltip(t.Name)
					if !o.wrapTitle {
						above, below := textBase.holding(textSM)
						b = b.Style(style.Margin(above, 0, below, 0))
					}
					b.Children(func() { s.rowTitle(t.Name, o, titleInk, true) })
				} else {
					s.rowTitle(t.Name, o, titleInk, false)
				}
				if !o.hideArtists {
					s.artistLinks("artists", t.Artists, k.MutedForeground, o.highlight)
				}
			})
			if !o.dense && !o.hideAlbum && md {
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					b := ui.ButtonBase().Key("album").Group().Style(style.Justify(style.Start), style.MinWidth(0), style.Shrink(1)).Label(t.Album.Name)
					b.Children(func() {
						textXS.on(emph(t.Album.Name, o.highlight, k.MutedForeground, true)).Style(style.SingleLine(true), style.MinWidth(0),
							style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
					})
				})
			}
			s.likeButton("like", t.ID, 14, 6)
			dw := float32(40)
			if sm {
				dw = 48
			}
			trail := (size - leadGlyph) / 2
			if o.trailing != "" {
				textXS.on(ui.Text(o.trailing).Style(style.Padding(0, trail, 0, 8), style.TextAlign(style.End), style.Font(fontMono))).
					Style(style.TextColor(k.MutedForeground), style.FontFeatures("tnum"), style.NoShrink(true), style.NoWrap(true))
				return
			}
			textXS.on(ui.Text(fmtTime(t.DurationMs)).Style(style.Width(dw+trail), style.Padding(0, trail, 0, 0), style.TextAlign(style.End), style.Font(fontMono))).
				Style(style.TextColor(k.MutedForeground), style.FontFeatures("tnum"), style.NoShrink(true))
		})
	})
}

// leadGlyph is the width of what a numbered row's lead square shows at
// rest: a track number, which the duration mirrors.
const leadGlyph = 8

// rowTitle is the row's title; linked is a title inside its own button,
// underlined while that button is hovered.
func (s *Shell) rowTitle(title string, o trackRowOpts, ink style.Color, linked bool) {
	l := emph(title, o.highlight, ink, false)
	if readsRightToLeft(title) {
		l = l.Direction(ui.RightToLeft).Style(style.TextAlign(style.End))
	}
	l = textSM.on(l).Style(style.MinWidth(0))
	if o.current {
		l = l.Style(style.FontWeight(700))
	}
	if o.wrapTitle {
		l = l.Style(style.MaxLines(2), style.MaxWidth(style.Percent(100)))
	} else {
		l = l.Style(style.SingleLine(true))
	}
	if linked {
		l.Style(style.GroupHover(style.Underline(true)))
	}
}

// readsRightToLeft reports whether MyGo lays s out as a right-to-left
// paragraph: by the first letter.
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
// it the equalizer, or play on hover. The hover layer is always made and
// shown by the row's GroupHover (aria.fm-gt8g.1); the old code made it
// only on the frames the row was hovered.
func (s *Shell) rowLead(t *types.Track, o trackRowOpts, size float32) {
	k := &s.k
	numbered := o.trackNumber > 0
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Children(func() {
		switch {
		case numbered:
			ui.Row().Style(style.Width(size), style.Height(size), style.Justify(style.Center), style.Align(style.Center),
				style.GroupHover(style.Opacity(0))).Children(func() {
				textXS.on(ui.Text(itoa(o.trackNumber)).Style(style.Font(fontMono))).
					Style(style.FontFeatures("tnum"), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
			})
		default:
			// No art cache in the spike: the square the app shows while a
			// cover loads.
			ui.Box().Style(style.Width(size), style.Height(size), style.Radius(roundSM), style.Background(k.Secondary))
		}
		layer := func(scrimA float32, shown style.Attr, fn func()) {
			l := ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center), shown)
			if !numbered {
				l = l.Style(style.Background(theme.WithAlpha(k.ScrimArtwork, scrimA)))
			}
			l.Children(fn)
		}
		onArt := k.OnArtwork
		if numbered {
			onArt = k.Foreground
		}
		switch {
		case o.current && o.playing:
			layer(0.5, style.GroupHover(style.Opacity(0)), func() { s.eqGlyph(o.playing) })
			layer(0.6, style.Of(style.Opacity(0), style.GroupHover(style.Opacity(1))), func() {
				ui.Icon(solidIcon("pause")).Style(style.FontSize(14), style.TextColor(onArt))
			})
		case o.current || o.onPlay != nil:
			layer(0.6, style.Of(style.Opacity(0), style.GroupHover(style.Opacity(1))), func() {
				ui.Icon(solidIcon("play")).Style(style.FontSize(14), style.TextColor(onArt))
			})
		}
	})
}

// eqGlyph is TrackRow's EqGlyph, painted. Draw no longer runs on every
// frame: p.RepaintNext() asks for the next while it moves.
func (s *Shell) eqGlyph(playing bool) {
	k := &s.k
	live := playing && !reduceMotion()
	ui.Box().Style(style.Width(eqW), style.Height(eqH)).Draw(func(p *ui.Painter, r ui.Rect) {
		for i := range 3 {
			g := eqRest[i]
			if live {
				g = eqBounce(p.Now(), time.Duration(i)*eqBeat)
			}
			h := eqH * g
			p.Fill(ui.Rect{X: r.X + float32(i)*(eqBar+eqGap), Y: r.Y + eqH - h, W: eqBar, H: h}, k.Primary, eqBar/2)
		}
		if live {
			p.RepaintNext()
		}
	})
}

// artistLinks are a track's artists, comma separated, each a link. The
// names that fit the line's width are drawn and the rest are not, which
// the old code read off the line's bounds in the last frame and asked a
// second frame for. In 1.0 the line's width is a reader, Size(), and the
// names a DynamicOn keyed by how many fit (aria.fm-gt8g.1).
func (s *Shell) artistLinks(key string, as []types.Artist, ink style.Color, highlight string) {
	k := &s.k
	space := spaceWidth(textXS.px)
	widths, full := artistWidths(as, space)
	var line ui.Element
	line = ui.Column().Key(key).Ref(&line).Style(style.MinWidth(0), style.Overflow(style.Clip))
	fit := func() artistsFit {
		if len(as) < 2 {
			return artistsFit{len(as), artistsTailNone}
		}
		return artistsThatFit(widths, line.Size().Get().Width, space)
	}
	line.Children(func() {
		// As wide as every name, so the line asks for the room they all
		// need whatever it is showing, and is given what there is.
		ui.Box().Key("room").Style(style.Width(full), style.Height(0))
		ui.DynamicOn(fit, func(f artistsFit) {
			ui.Row().Key("names").Style(style.Align(style.Baseline)).Children(func() {
				for i := range as[:f.shown] {
					a := &as[i]
					if i > 0 {
						textXS.on(ui.Text(",")).Style(style.TextColor(ink), style.NoShrink(true), style.Margin(0, space, 0, 0))
					}
					ui.ButtonBase().Key(i).Group().Style(style.MinWidth(0)).Label(a.Name).Children(func() {
						textXS.on(emph(a.Name, highlight, ink, true)).Style(style.SingleLine(true), style.MinWidth(0),
							style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
					})
				}
				switch f.tail {
				case artistsTailComma:
					textXS.on(ui.Text(",")).Style(style.TextColor(ink), style.NoShrink(true), style.Margin(0, space, 0, 0))
					textXS.on(ui.Text("…")).Style(style.TextColor(ink), style.NoShrink(true))
				case artistsTailBare:
					textXS.on(ui.Text("…")).Style(style.TextColor(ink), style.NoShrink(true))
				}
			})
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

type artistsFit struct{ shown, tail int }

// artistWidths are the names' widths, and the width of all of them.
func artistWidths(as []types.Artist, space float32) (names []float32, full float32) {
	if len(as) < 2 {
		return nil, 0
	}
	sep := measure(",", textXS.px, 0) + space
	names = make([]float32, len(as))
	for i := range as {
		names[i] = measure(as[i].Name, textXS.px, 0)
		full += names[i]
	}
	return names, full + sep*float32(len(as)-1)
}

// artistsThatFit is how many names fit in avail, and what ends the line
// when that isn't all of them. A line not laid out yet shows every name.
func artistsThatFit(names []float32, avail, space float32) artistsFit {
	sep := measure(",", textXS.px, 0) + space
	var full float32
	for i, n := range names {
		if i > 0 {
			full += sep
		}
		full += n
	}
	const slack = 0.5
	if avail <= 0 || full <= avail+slack {
		return artistsFit{len(names), artistsTailNone}
	}
	ell := measure("…", textXS.px, 0)
	x := names[0]
	shown := 1
	for shown < len(names) && x+sep+names[shown]+sep+ell <= avail+slack {
		x += sep + names[shown]
		shown++
	}
	tail := artistsTailNone
	switch {
	case x+sep+ell <= avail+slack:
		tail = artistsTailComma
	case x+ell <= avail+slack:
		tail = artistsTailBare
	}
	return artistsFit{shown, tail}
}

// likeButton is LikeButton.tsx: the heart. The spike keeps the saved state
// in a signal of the row's own (no library set); the glyph, its ink and
// the tooltip follow it as bindings, and the hover is a state.
func (s *Shell) likeButton(key, trackID string, size, pad float32) ui.Element {
	k := &s.k
	saved := ui.NewSignal(len(trackID)%3 == 0) // a few rows start saved, as in the fixture
	label := func() string {
		if saved.Get() {
			return "Remove from Liked Songs"
		}
		return "Save to Liked Songs"
	}
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(pad), style.NoShrink(true), controlSpring).Label(label).Tooltip(label).KeepFocus()
	b.OnClick(func() { saved.Set(!saved.Peek()) })
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if saved.Get() {
				return solidIcon("heart")
			}
			return icon("heart")
		}).Style(style.FontSize(size), style.Dynamic(func() style.Attr {
			if saved.Get() {
				return style.Of(style.TextColor(k.Primary), style.GroupHover(style.TextColor(theme.WithAlpha(k.Primary, 0.9))))
			}
			return style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.GroupHover(style.TextColor(k.Foreground)))
		}))
	})
	return b
}
