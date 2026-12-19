package window

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// components/EntityCards.tsx, components/EmptyState.tsx and the card half
// of components/Skeleton.tsx: the grid and the album, artist and playlist
// cards the Library tabs and the Search results both show
// (aria.fm-epux.5).

// cardMin is the narrowest a card stands in any grid of them: a row holds
// as many as fit at cardMin or wider, and its cards share it equally, so
// a grid fills its page at every width with whole cards, rather than
// stretching five across a wide window (aria.fm-0hrx.34).
const cardMin = 210

// cardGap is the room between two cards of a grid, across and down, but
// for the Stats pages' rows (statsRowGap).
const cardGap = 16

// cardColumns is how many cards stand in a row of a page w wide whose grid
// is px in from either side, with the scrollbar's gutter at its right, the
// cards gap apart: as many as fit at cardMin or wider, and two at the
// least. Every card grid asks it (aria.fm-0hrx.34).
func (s *Shell) cardColumns(w, px, gap float32) int {
	return cardsAcross(s.pageWidth(w)-2*px-scrollGutter, gap)
}

// pageColumns is cardColumns of a grid px-4 sm:px-6 in from either side,
// cardGap apart: the Library's tabs, an artist page's sections and the
// row under an album's tracks.
func (s *Shell) pageColumns(w float32) int {
	return s.cardColumns(w, libraryPadX(w), cardGap)
}

// cardsAcross is cardColumns of a grid room wide.
func cardsAcross(room, gap float32) int {
	return max(2, int((room+gap)/(cardMin+gap)))
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// cardGrid is Grid, built as a list of rows so a library of thousands of
// albums costs only the rows in view. A ragged last row keeps its columns'
// width, as CSS grid's does, and whatever empty builds shows while there
// are no items at all — the tab's skeleton, its empty state, or the
// filter's NoMatches.
//
// A list that showed no row in the last frame has measured none, and takes
// each for 32 high until it has: on that one frame it builds some twenty
// rows of cards where three show, and every card built asked for its cover,
// a hundred fetched and decoded to open a tab. Those rows draw the covers
// already in hand and ask for none; the frame after, which the list builds
// because its rows changed, has the rows in view and asks for theirs
// (aria.fm-i24e.24, firstRows).
func (s *Shell) cardGrid(st *ui.ListState, w float32, n int, card func(i int), empty func()) {
	px := libraryPadX(w)
	cols := s.pageColumns(w)
	rows := (n + cols - 1) / cols
	st.Key = func(row int) any { return row * cols }
	ui.List(st, rows, s.art.firstRows(st, func(row int) {
		ui.Row().Style(style.Gap(cardGap), style.Align(style.Start)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for col := range cols {
				i := row*cols + col
				ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					if i < n {
						card(i)
					}
				})
			}
		})
	})).Style(style.Grow(1), style.Padding(4, px+scrollGutter, 24, px), style.Gap(cardGap)).Children(func() {
		if n == 0 && empty != nil {
			empty()
		}
	})
}

// cardRows is Grid for a page that holds its own scroll and knows its
// items are few — a search's page of twenty. The Library's tabs use
// cardGrid instead, which builds only the rows in view (aria.fm-epux.4).
func (s *Shell) cardRows(key string, cols, n int, card func(i int)) {
	ui.Column().Key(key).Style(style.Gap(cardGap)).Children(func() {
		for row := range (n + cols - 1) / cols {
			ui.Row().Key(row).Style(style.Gap(cardGap), style.Align(style.Start)).Children(func() {
				for col := range cols {
					i := row*cols + col
					ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						if i < n {
							card(i)
						}
					})
				}
			})
		}
	})
}

// albumCard is AlbumCard: the cover over the title and the artists, with
// the release year after them. Its hover is a panel behind the tile, not a
// cover zoom, as the artist page's album grid is (aria.fm-x8xt).
func (s *Shell) albumCard(a *types.Album, q string) {
	k := &s.k
	b := ui.ButtonBase().Key("album-"+a.ID).Style(style.Padding(8), style.Radius(rounded), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(a.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.WithAlpha(k.Secondary, 0.4))
	}
	b.OnClick(func() {
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if b.RightClicked() {
		s.openAlbumMenu(b, a)
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(artURL(a.Images, "large"), a.Name, rounded, false, false, func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(thinIcon("disc-3", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			})
			textSM.on(emph(a.Name, q, k.Foreground, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Margin(8, 0, 0, 0))
			textXS.on(ui.Spans(albumLineSpans(a, q, theme.WithAlpha(k.MutedForeground, 0.8)))).Style(style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// albumLineSpans is AlbumCard's second line: the artists emphasized, then
// the release year, in one truncating line.
func albumLineSpans(a *types.Album, q string, ink style.Color) []ui.Span {
	names := artistNames(a.Artists)
	if names == "" {
		names = "—"
	}
	spans := emphSpans(names, q, ink, true)
	if year := releaseYearOf(a.ReleaseDate); year != "" {
		spans = append(spans, ui.Span{Text: " · " + year, Style: style.TextColor(ink)})
	}
	return spans
}

// releaseYearOf is lib/entity.ts's: the year, where the release date has
// one. The legacy shape carries it as the first field of the date string.
func releaseYearOf(d string) string {
	if len(d) < 4 {
		return ""
	}
	y := d[:4]
	for i := range len(y) {
		if y[i] < '0' || y[i] > '9' {
			return ""
		}
	}
	if y == "0000" {
		return ""
	}
	return y
}

// artistCard is ArtistCard: a round cover, the name centered under it, and
// "Artist" under that. It has no fallback glyph — an artist without a
// photo shows the empty circle.
func (s *Shell) artistCard(a *types.Artist, q string) {
	k := &s.k
	b := ui.ButtonBase().Key("artist-" + a.ID).Style(style.Justify(style.Start)).Label(a.Name)
	b.OnClick(func() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if b.RightClicked() {
		s.openArtistMenu(b, a)
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			s.cardCover(artURL(a.Images, "large"), a.Name, roundFull, true, b.Hovered(), nil)
			textSM.on(emph(a.Name, q, k.Foreground, false)).Style(style.SingleLine(true), style.Width(style.Fill), style.TextAlign(style.Center), style.Margin(8, 0, 0, 0))
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Artist")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.SingleLine(true), style.Width(style.Fill), style.TextAlign(style.Center))
		})
	})
}

// playlistCard is PlaylistCard: the cover, the title, and who it is by.
func (s *Shell) playlistCard(p *types.Playlist, q string) {
	k := &s.k
	b := ui.ButtonBase().Key("playlist-" + p.ID).Style(style.Justify(style.Start)).Label(p.Name)
	b.OnClick(func() {
		s.hintPlaylist(p)
		s.navPlaylist(p.ID)
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if b.RightClicked() {
		s.openMenu(b, func() []menuItem {
			return s.playlistMenu(p, func() { s.editPlaylist(p) }, func() { s.deletePlaylist(p) })
		})
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			s.cardCover(artURL(p.Images, "large"), p.Name, rounded, true, b.Hovered(), nil)
			textSM.on(emph(p.Name, q, k.Foreground, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Margin(8, 0, 0, 0))
			// display_name || id (lib/legacy.ts), then the dash.
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("by "+owner)).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// cardCover is a card's square: the artwork, or the secondary panel under
// whatever fallback draws. zooms is the cards whose cover scales on the
// card's hover (group-hover:scale-105), and hover whether it is hovered: the
// cover is decoded for the square as the hover shows it, so the pointer finds
// it sharp and decodes nothing (aria.fm-i24e.32).
func (s *Shell) cardCover(url, alt string, radius float32, zooms, hover bool, fallback func()) {
	k := &s.k
	// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("cover").Style(style.AspectRatio(1), style.Width(style.Fill), style.Radius(radius), style.Background(k.Secondary), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}), style.Justify(style.Center), style.Align(style.Center))
	box.Children(func() {
		side := box.LayoutBounds().W
		if zooms {
			side *= cardZoom
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bmp := s.art.sized(url, side); bmp != nil {
			// alt is the image's accessible name, not a tooltip: a browser
			// shows no alt text on hover (aria.fm-i24e.19.48).
			img := ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label(alt)
			if zooms && hover {
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				img.Scale(cardZoom, cardZoom)
			}
			return
		}
		if fallback != nil {
			fallback()
		}
	})
}

// cardZoom is group-hover:scale-105.
const cardZoom = 1.05

// skeletonGrid is Skeleton.tsx's SkeletonGrid: placeholder cards while a
// tab's whole-library fetch is out, n of them cols to a row.
func (s *Shell) skeletonGrid(cols, n int, round bool) {
	k := &s.k
	radius := float32(rounded)
	if round {
		radius = roundFull
	}
	s.cardRows("skeleton", cols, n, func(int) {
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.AspectRatio(1), style.Width(style.Fill), style.Radius(radius), style.Background(k.Secondary), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}))
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(12), style.Width(style.Percent(75)), style.Radius(roundSM), style.Background(k.Secondary), style.Margin(8, 0, 0, 0))
		// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Secondary, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(10), style.Width(style.Percent(50)), style.Radius(roundSM), style.Background(theme.WithAlpha(k.Secondary, 0.6)), style.Margin(6, 0, 0, 0))
	})
}

// quoted puts a query in the curly quotes the 0.8.x app's copy used.
func quoted(s string) string { return "“" + strings.TrimSpace(s) + "”" }
