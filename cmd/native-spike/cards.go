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
func (s *shell) cardGrid(c *ui.Context, st *ui.ListState, w float32, n int, card func(i int), empty func()) {
	cols := gridColumns(w)
	rows := (n + cols - 1) / cols
	px := libraryPadX(w)
	st.Key = func(row int) any { return row * cols }
	ui.List(c, st, rows, func(row int) {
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
	}).Grow(1).Padding(4, px, 24, px).Gap(16).Children(func() {
		if n == 0 && empty != nil {
			empty()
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
		s.openMenu(b, s.albumMenu(a))
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(a.Images, "large"), a.Name, rounded, false, func() {
				ui.Icon(c, thinIcon("disc-3")).FontSize(28).TextColor(withAlpha(k.mutedForeground, 0.4))
			})
			emph(c, a.Name, q, k.foreground, false).FontSize(textSM).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			ui.RichText(c, albumLineSpans(a, q, withAlpha(k.mutedForeground, 0.8))...).
				FontSize(textXS).SingleLine().MinWidth(0)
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
	b := ui.ButtonBase(c.Key("artist-" + a.ID)).Justify(ui.Start).Label(a.Name).Cursor(ui.CursorPointer)
	if b.Clicked() {
		s.hintArtist(a)
		s.navArtist(a.ID)
	}
	if b.RightClicked() {
		s.openMenu(b, s.artistMenu(a))
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(a.Images, "large"), a.Name, roundFull, b.Hovered(), nil)
			emph(c, a.Name, q, k.foreground, false).FontSize(textSM).SingleLine().
				FillWidth().TextAlign(ui.Center).Margin(8, 0, 0, 0)
			ui.Text(c, "Artist").FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).
				SingleLine().FillWidth().TextAlign(ui.Center)
		})
	})
}

// playlistCard is PlaylistCard: the cover, the title, and who it is by.
func (s *shell) playlistCard(c *ui.Context, p *types.Playlist, q string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("playlist-" + p.ID)).Justify(ui.Start).Label(p.Name).Cursor(ui.CursorPointer)
	if b.Clicked() {
		s.hintPlaylist(p)
		s.navPlaylist(p.ID)
	}
	if b.RightClicked() {
		s.openMenu(b, s.playlistMenu(p, s.editPlaylist(p), s.deletePlaylist(p)))
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, artURL(p.Images, "large"), p.Name, rounded, b.Hovered(), nil)
			emph(c, p.Name, q, k.foreground, false).FontSize(textSM).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			owner := p.Owner.DisplayName
			if owner == "" {
				owner = "—"
			}
			ui.Text(c, "by "+owner).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).
				SingleLine().MinWidth(0)
		})
	})
}

// cardCover is a card's square: the artwork, or the secondary panel under
// whatever fallback draws. zoom is the cards whose cover scales on the
// card's hover (group-hover:scale-105).
func (s *shell) cardCover(c *ui.Context, url, alt string, radius float32, zoom bool, fallback func()) {
	k := &s.k
	box := ui.Box(c).Key("cover").AspectRatio(1).FillWidth().Radius(radius).Background(k.secondary).Clip().
		Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1)).Justify(ui.Center).AlignItems(ui.Center)
	box.Children(func() {
		if bmp := s.art.get(url); bmp != nil {
			img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Tooltip(alt)
			if zoom {
				img.Scale(1.05, 1.05)
			}
			return
		}
		if fallback != nil {
			fallback()
		}
	})
}

// emptyState is EmptyState.tsx.
func (s *shell) emptyState(c *ui.Context, glyph, title, hint string, action func()) {
	k := &s.k
	ui.Column(c).PaddingY(64).PaddingX(24).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if glyph != "" {
			ui.Icon(c, thinIcon(glyph)).FontSize(40).TextColor(withAlpha(k.mutedForeground, 0.4))
		}
		ui.Text(c, title).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.6)).
				MaxWidth(384).LineHeight(1.625).TextAlign(ui.Center)
		}
		if action != nil {
			ui.Box(c).Margin(4, 0, 0, 0).Children(action)
		}
	})
}

// skeletonGrid is Skeleton.tsx's SkeletonGrid: placeholder cards while a
// tab's whole-library fetch is out.
func (s *shell) skeletonGrid(c *ui.Context, w float32, n int, round bool) {
	k := &s.k
	cols := gridColumns(w)
	radius := float32(rounded)
	if round {
		radius = roundFull
	}
	ui.Column(c).Gap(16).Children(func() {
		for row := range (n + cols - 1) / cols {
			ui.Row(c).Key(row).Gap(16).AlignItems(ui.Start).Children(func() {
				for col := range cols {
					ui.Column(c).Key(col).Grow(1).Basis(0).MinWidth(0).Children(func() {
						if row*cols+col >= n {
							return
						}
						ui.Box(c).AspectRatio(1).FillWidth().Radius(radius).Background(k.secondary).
							Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1))
						ui.Box(c).Height(12).WidthPercent(75).Radius(roundSM).Background(k.secondary).Margin(8, 0, 0, 0)
						ui.Box(c).Height(10).WidthPercent(50).Radius(roundSM).Background(withAlpha(k.secondary, 0.6)).Margin(6, 0, 0, 0)
					})
				}
			})
		}
	})
}

// thinIcons are the glyphs lucide is asked for at strokeWidth={1.25} — the
// empty states' 40 and the album card's 28, which icons.go's stroke of 2
// would draw far too heavy at that size.
var thinIcons = map[string]*ui.SVG{}

func thinIcon(name string) *ui.SVG {
	if svg, ok := thinIcons[name]; ok {
		return svg
	}
	body, ok := lucideGen[name]
	if !ok {
		panic("native: no lucide glyph " + name + " (run tools/genicons.py after importing it in the frontend)")
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	thinIcons[name] = svg
	return svg
}

// quoted is the curly quotes the frontend's copy uses around a query.
func quoted(s string) string { return "“" + strings.TrimSpace(s) + "”" }
