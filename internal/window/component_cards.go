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

// cardColumns is how many cards stand in a row of the page whose grid is
// px in from either side, with the scrollbar's gutter at its right, the
// cards gap apart: as many as fit at cardMin or wider, and two at the
// least. Every card grid asks it (aria.fm-0hrx.34). It reads the window's
// width: call it in a binding to follow it.
func (s *Shell) cardColumns(px, gap float32) int {
	return cardsAcross(s.pageWidth()-2*px-scrollGutter, gap)
}

// pageColumns is cardColumns of a grid px-4 sm:px-6 in from either side,
// cardGap apart: the Library's tabs, an artist page's sections and the
// row under an album's tracks.
func (s *Shell) pageColumns() int {
	return s.cardColumns(libraryPadX(s.winW), cardGap)
}

// cardsAcross is cardColumns of a grid room wide.
func cardsAcross(room, gap float32) int {
	return max(2, int((room+gap)/(cardMin+gap)))
}

// cardGrid is Grid, built as a list of rows so a library of thousands of
// albums costs only the rows in view. A ragged last row keeps its columns'
// width, as CSS grid's does, and whatever empty builds shows while there
// are no items at all — the tab's skeleton, its empty state, or the
// filter's NoMatches.
//
// n and key follow the items, read in a binding: a row is made anew as the
// keys of its cards or the columns change, and card(i) makes the card of
// item i as the row is made (aria.fm-gt8g). Only the rows in view are
// made, so a tab opening asks for only their covers, which the v0.11 grid
// had to hold back on its first frame (aria.fm-i24e.24).
//
// st, when not nil, keeps the grid's place across its remakes. The grid
// takes the keyboard focus, as v0.11's list did, and is returned so the
// Library's Escape can hand it there (takeListFocus); the empty state is
// made inside it, as v0.11 made it, so the list stands whatever the count.
func (s *Shell) cardGrid(n func() int, key func(i int) string, card func(i int), empty func(), st *ui.ScrollState) ui.Element {
	type gridRow struct {
		start, cols, filled int
		keys                string
	}
	rows := bind(s, func() []gridRow {
		count, cols := n(), s.pageColumns()
		out := make([]gridRow, 0, (count+cols-1)/cols)
		for start := 0; start < count; start += cols {
			r := gridRow{start: start, cols: cols, filled: min(cols, count-start)}
			keys := make([]string, r.filled)
			for j := range keys {
				keys[j] = key(start + j)
			}
			r.keys = strings.Join(keys, "\x00")
			out = append(out, r)
		}
		return out
	})
	padX := func() float32 { s.follow(); return libraryPadX(s.winW) }
	pad := style.Of(style.PaddingTop(4), style.PaddingBottom(24),
		style.PaddingLeft(padX), style.PaddingRight(func() float32 { return padX() + scrollGutter }))
	list := ui.List(rows, func(r gridRow) string { return r.keys }, func(r gridRow, _ ui.ListRow) {
		ui.Row().Style(style.Gap(cardGap), style.Align(style.Start), style.Width(style.Fill)).Children(func() {
			for col := range r.cols {
				i := r.start + col
				ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					if col < r.filled {
						card(i)
					}
				})
			}
		})
	}).Style(style.Grow(1), pad, style.Gap(cardGap))
	if st != nil {
		list.TrackScroll(st)
		// A tab picked again mounts its grid before the old one's cleanup
		// runs: the cleanup takes the entry away only while it is still
		// this grid's.
		mine := &gridView{list.Visible}
		gridRows[st] = mine
		ui.OnCleanup(func() {
			if gridRows[st] == mine {
				delete(gridRows, st)
			}
		})
	}
	list.Focusable().Children(func() {
		if empty != nil {
			ui.Show(s.when(func() bool { return n() == 0 }), empty)
		}
	})
	return list.Element
}

// gridRows answers, for a grid's scroll state, the rows its list has in
// view, first to last: what v0.11's ui.ListState told of itself, which the
// tests of the covers a grid asks for read (aria.fm-gt8g). Main thread
// only, as the grids are.
var gridRows = map[*ui.ScrollState]*gridView{}

// gridView is one mounted grid's answer for gridRows.
type gridView struct{ visible func() (first, last int) }

// visibleRows is the rows the grid kept by st has in view, first to last;
// last < first while it shows none or is not mounted.
func visibleRows(st *ui.ScrollState) (first, last int) {
	if r := gridRows[st]; r != nil {
		return r.visible()
	}
	return 0, -1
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
	b := ui.ButtonBase().Key("album-"+a.ID).Style(style.Padding(8), style.Radius(rounded), style.Justify(style.Start), style.Cursor(style.CursorPointer),
		s.hoverFill(nil, func() style.Color { return theme.WithAlpha(k.Secondary, 0.4) })).Label(a.Name)
	s.anchorable("album:"+a.ID, b)
	b.OnClick(s.act(func() {
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	}))
	s.onRightClick(b, func(at ui.Point) { s.openAlbumMenu(at, a) })
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(artURL(a.Images, "large"), a.Name, rounded, false, func() {
				ui.Icon(thinIcon("disc-3", 1.25)).Style(style.FontSize(28), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
			})
			ui.DynamicOn(bind(s, func() style.Color { return k.Foreground }), func(ink style.Color) {
				textSM.on(emph(a.Name, q, ink, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Margin(8, 0, 0, 0))
			})
			ui.DynamicOn(bind(s, func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }), func(ink style.Color) {
				textXS.on(ui.Spans(albumLineSpans(a, q, ink))).Style(style.SingleLine(true), style.MinWidth(0))
			})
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
	b := ui.ButtonBase().Key("artist-" + a.ID).Style(style.Justify(style.Start)).Label(a.Name).Group()
	s.anchorable("artist:"+a.ID, b)
	b.OnClick(s.act(func() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	}))
	s.onRightClick(b, func(at ui.Point) { s.openArtistMenu(at, a) })
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(artURL(a.Images, "large"), a.Name, roundFull, true, nil)
			ui.DynamicOn(bind(s, func() style.Color { return k.Foreground }), func(ink style.Color) {
				textSM.on(emph(a.Name, q, ink, false)).Style(style.SingleLine(true), style.Width(style.Fill), style.TextAlign(style.Center), style.Margin(8, 0, 0, 0))
			})
			textXS.on(ui.Text("Artist")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.SingleLine(true), style.Width(style.Fill), style.TextAlign(style.Center))
		})
	})
}

// playlistCard is PlaylistCard: the cover, the title, and who it is by.
func (s *Shell) playlistCard(p *types.Playlist, q string) {
	k := &s.k
	b := ui.ButtonBase().Key("playlist-" + p.ID).Style(style.Justify(style.Start)).Label(p.Name).Group()
	s.anchorable("playlist:"+p.ID, b)
	b.OnClick(s.act(func() {
		s.hintPlaylist(p)
		s.navPlaylist(p.ID)
	}))
	s.onRightClick(b, func(at ui.Point) {
		s.openMenu(at, func() []menuItem {
			return s.playlistMenu(p, func() { s.editPlaylist(p) }, func() { s.deletePlaylist(p) })
		})
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(artURL(p.Images, "large"), p.Name, rounded, true, nil)
			ui.DynamicOn(bind(s, func() style.Color { return k.Foreground }), func(ink style.Color) {
				textSM.on(emph(p.Name, q, ink, false)).Style(style.SingleLine(true), style.MinWidth(0), style.Margin(8, 0, 0, 0))
			})
			// display_name || id (lib/legacy.ts), then the dash.
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			textXS.on(ui.Text("by "+owner)).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// cardCover is a card's square: the artwork, or the secondary panel under
// whatever fallback draws. zooms is the cards whose cover scales on the
// card's hover (group-hover:scale-105): the card is the group (Group). The
// cover is decoded for the square as the hover shows it, so the pointer
// finds it sharp and decodes nothing (aria.fm-i24e.32). url is fixed for
// the element's life: the cover holds it on screen until it goes (art.go).
func (s *Shell) cardCover(url, alt string, radius float32, zooms bool, fallback func()) {
	k := &s.k
	box := ui.Box().Key("cover").Style(style.AspectRatio(1), style.Width(style.Fill), style.Radius(radius), style.Background(s.color(func() style.Color { return k.Secondary })), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}), style.Justify(style.Center), style.Align(style.Center))
	box.Children(func() {
		s.art.onScreen(url)
		bmp := bind(s, func() *ui.Bitmap {
			side := box.Size().Get().Width
			if zooms {
				side *= cardZoom
			}
			return s.art.sized(url, side)
		})
		ui.Show(func() bool { return bmp() != nil }, func() {
			// alt is the image's accessible name, not a tooltip: a browser
			// shows no alt text on hover (aria.fm-i24e.19.48).
			img := ui.Image(func() ui.ImageSource {
				if b := bmp(); b != nil {
					return b
				}
				return nil
			}).Fit(ui.Cover)
			img.Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
			if zooms {
				img.Style(style.GroupHover(style.Scale(cardZoom)))
			}
			img.Label(alt)
		}, func() {
			if fallback != nil {
				fallback()
			}
		})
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
		ui.Box().Style(style.AspectRatio(1), style.Width(style.Fill), style.Radius(radius), style.Background(s.color(func() style.Color { return k.Secondary })), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 15, Spread: -3, Color: style.RGBA(0, 0, 0, 0.1)}))
		ui.Box().Style(style.Height(12), style.Width(style.Percent(75)), style.Radius(roundSM), style.Background(s.color(func() style.Color { return k.Secondary })), style.Margin(8, 0, 0, 0))
		ui.Box().Style(style.Height(10), style.Width(style.Percent(50)), style.Radius(roundSM), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Secondary, 0.6) })), style.Margin(6, 0, 0, 0))
	})
}

// quoted puts a query in the curly quotes the 0.8.x app's copy used.
func quoted(s string) string { return "“" + strings.TrimSpace(s) + "”" }
