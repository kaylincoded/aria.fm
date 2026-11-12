package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// components/EntityCards.tsx, components/EmptyState.tsx and the card half
// of components/Skeleton.tsx: the grid and the album, artist and playlist
// cards the Library tabs and the Search results both show
// (aria.fm-epux.5).

// gridColumns is EntityCards' Grid: grid-cols-2 sm:grid-cols-3
// md:grid-cols-4 lg:grid-cols-5.
func gridColumns(w float32) int {
	switch {
	case w >= bpLG:
		return 5
	case w >= bpMD:
		return 4
	case w >= bpSM:
		return 3
	}
	return 2
}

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
// (aria.fm-i24e.24).
func (s *shell) cardGrid(c *ui.Context, st *ui.ListState, w float32, n int, card func(i int), empty func()) {
	cols := gridColumns(w)
	rows := (n + cols - 1) / cols
	px := libraryPadX(w)
	st.Key = func(row int) any { return row * cols }
	first, last := st.Visible()
	unmeasured := last < first
	ui.List(c, st, rows, func(row int) {
		if unmeasured {
			s.art.hold = true
			defer func() { s.art.hold = false }()
		}
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			for col := range cols {
				i := row*cols + col
				ui.Column(c).Key(col).Grow(1).Basis(0).MinWidth(0).Children(func() {
					if i < n {
						card(i)
					}
				})
			}
		})
	}).Grow(1).Padding(4, px+scrollGutter, 24, px).Gap(16).Children(func() {
		if n == 0 && empty != nil {
			empty()
		}
	})
}

// cardRows is Grid for a page that holds its own scroll and knows its
// items are few — a search's page of twenty. The Library's tabs use
// cardGrid instead, which builds only the rows in view (aria.fm-epux.4).
func (s *shell) cardRows(c *ui.Context, key string, w float32, n int, card func(i int)) {
	cols := gridColumns(w)
	ui.Column(c.Key(key)).Gap(16).Children(func() {
		for row := range (n + cols - 1) / cols {
			ui.Row(c).Key(row).Gap(16).AlignItems(ui.Start).Children(func() {
				for col := range cols {
					i := row*cols + col
					ui.Column(c).Key(col).Grow(1).Basis(0).MinWidth(0).Children(func() {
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
func (s *shell) albumCard(c *ui.Context, a *types.Album, q string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("album-" + a.ID)).Padding(8).Radius(rounded).Justify(ui.Start).
		Label(a.Name).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(withAlpha(k.secondary, 0.4))
	}
	if b.Clicked() {
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	}
	if b.RightClicked() {
		s.openAlbumMenu(b, a)
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(a.Images, "large"), a.Name, rounded, false, false, func() {
				ui.Icon(c, thinIcon("disc-3", 1.25)).FontSize(28).TextColor(withAlpha(k.mutedForeground, 0.4))
			})
			textSM.on(emph(c, a.Name, q, k.foreground, false)).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			textXS.on(ui.RichText(c, albumLineSpans(a, q, withAlpha(k.mutedForeground, 0.8))...)).SingleLine().MinWidth(0)
		})
	})
}

// albumLineSpans is AlbumCard's second line: the artists emphasized, then
// the release year, in one truncating line.
func albumLineSpans(a *types.Album, q string, ink ui.Color) []ui.Span {
	names := artistNames(a.Artists)
	if names == "" {
		names = "—"
	}
	spans := emphSpans(names, q, ink, true)
	if year := releaseYearOf(a.ReleaseDate); year != "" {
		spans = append(spans, ui.Span{Text: " · " + year, Color: ink})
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
func (s *shell) artistCard(c *ui.Context, a *types.Artist, q string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("artist-" + a.ID)).Justify(ui.Start).Label(a.Name)
	if b.Clicked() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	}
	if b.RightClicked() {
		s.openArtistMenu(b, a)
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(a.Images, "large"), a.Name, roundFull, true, b.Hovered(), nil)
			textSM.on(emph(c, a.Name, q, k.foreground, false)).SingleLine().
				FillWidth().TextAlign(ui.Center).Margin(8, 0, 0, 0)
			textXS.on(ui.Text(c, "Artist")).TextColor(withAlpha(k.mutedForeground, 0.8)).
				SingleLine().FillWidth().TextAlign(ui.Center)
		})
	})
}

// playlistCard is PlaylistCard: the cover, the title, and who it is by.
func (s *shell) playlistCard(c *ui.Context, p *types.Playlist, q string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("playlist-" + p.ID)).Justify(ui.Start).Label(p.Name)
	if b.Clicked() {
		s.hintPlaylist(p)
		s.navPlaylist(p.ID)
	}
	if b.RightClicked() {
		s.openMenu(b, func() []menuItem {
			return s.playlistMenu(p, func() { s.editPlaylist(p) }, func() { s.deletePlaylist(p) })
		})
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(p.Images, "large"), p.Name, rounded, true, b.Hovered(), nil)
			textSM.on(emph(c, p.Name, q, k.foreground, false)).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			// display_name || id (lib/legacy.ts), then the dash.
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = p.Owner.ID
			}
			if owner == "" {
				owner = "—"
			}
			textXS.on(ui.Text(c, "by "+owner)).TextColor(withAlpha(k.mutedForeground, 0.8)).
				SingleLine().MinWidth(0)
		})
	})
}

// cardCover is a card's square: the artwork, or the secondary panel under
// whatever fallback draws. zooms is the cards whose cover scales on the
// card's hover (group-hover:scale-105), and hover whether it is hovered: the
// cover is decoded for the square as the hover shows it, so the pointer finds
// it sharp and decodes nothing (aria.fm-i24e.32).
func (s *shell) cardCover(c *ui.Context, url, alt string, radius float32, zooms, hover bool, fallback func()) {
	k := &s.k
	box := ui.Box(c).Key("cover").AspectRatio(1).FillWidth().Radius(radius).Background(k.secondary).Clip().
		Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1)).Justify(ui.Center).AlignItems(ui.Center)
	box.Children(func() {
		side := box.LayoutBounds().W
		if zooms {
			side *= cardZoom
		}
		if bmp := s.art.sized(url, side); bmp != nil {
			// alt is the image's accessible name, not a tooltip: a browser
			// shows no alt text on hover (aria.fm-i24e.19.48).
			img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Label(alt)
			if zooms && hover {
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
// tab's whole-library fetch is out.
func (s *shell) skeletonGrid(c *ui.Context, w float32, n int, round bool) {
	k := &s.k
	radius := float32(rounded)
	if round {
		radius = roundFull
	}
	s.cardRows(c, "skeleton", w, n, func(int) {
		ui.Box(c).AspectRatio(1).FillWidth().Radius(radius).Background(k.secondary).
			Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1))
		ui.Box(c).Height(12).WidthPercent(75).Radius(roundSM).Background(k.secondary).Margin(8, 0, 0, 0)
		ui.Box(c).Height(10).WidthPercent(50).Radius(roundSM).Background(withAlpha(k.secondary, 0.6)).Margin(6, 0, 0, 0)
	})
}

// quoted is the curly quotes the frontend's copy uses around a query.
func quoted(s string) string { return "“" + strings.TrimSpace(s) + "”" }
