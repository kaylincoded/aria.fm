package main

import (
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// EntityCards.tsx: the grid and the three cards the Search results and the
// Library tabs both draw. Each card takes a click (navigate) and the menu a
// right-click opens.

// grid is Grid: two columns, three from sm, four from md, five from lg,
// gap-4.
func (s *shell) grid(c *ui.Context, key string, w float32, children func()) {
	cols := 2
	switch {
	case w >= bpLG:
		cols = 5
	case w >= bpMD:
		cols = 4
	case w >= bpSM:
		cols = 3
	}
	ui.Grid(c).Key(key).Columns(cols).Gap(16).Children(children)
}

// cardOpts are what every card takes past its entity.
type cardOpts struct {
	onClick func()
	menu    func() []menuItem
	// highlight emphasizes the Library filter's match, by weight
	// (aria.fm-m9v.7.7 D4).
	highlight string
}

// albumCard is AlbumCard: the cover, the title, and the artists with the
// release year. Its hover is a panel behind the tile, not a cover zoom
// (aria.fm-x8xt).
func (s *shell) albumCard(c *ui.Context, key string, a *types.Album, o cardOpts) {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Padding(8).Radius(rounded).Justify(ui.Start).AlignItems(ui.Stretch).
		Label(a.Name).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(withAlpha(k.secondary, 0.4))
	}
	if b.Clicked() && o.onClick != nil {
		o.onClick()
	}
	if b.RightClicked() && o.menu != nil {
		s.openMenu(b, o.menu())
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, a.Images, false, func() {
				ui.Icon(c, icon("disc-3")).FontSize(28).TextColor(withAlpha(k.mutedForeground, 0.4))
			})
			names := artistNames(a.Artists)
			if names == "" {
				names = "—"
			}
			if y := releaseYear(a.ReleaseDate); y > 0 {
				names += " · " + itoa(y)
			}
			emph(c, a.Name, o.highlight, k.foreground, false).FontSize(textSM).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			emph(c, names, o.highlight, withAlpha(k.mutedForeground, 0.8), true).FontSize(textXS).SingleLine().MinWidth(0)
		})
	})
}

// artistCard is ArtistCard: a round cover, the name and the word Artist,
// both centered.
func (s *shell) artistCard(c *ui.Context, key string, a *types.Artist, o cardOpts) {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Justify(ui.Start).AlignItems(ui.Stretch).Label(a.Name).Cursor(ui.CursorPointer)
	if b.Clicked() && o.onClick != nil {
		o.onClick()
	}
	if b.RightClicked() && o.menu != nil {
		s.openMenu(b, o.menu())
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, a.Images, true, nil)
			emph(c, a.Name, o.highlight, k.foreground, false).FontSize(textSM).TextAlign(ui.Center).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			ui.Text(c, "Artist").FontSize(textXS).TextAlign(ui.Center).TextColor(withAlpha(k.mutedForeground, 0.8)).SingleLine().MinWidth(0)
		})
	})
}

// playlistCard is PlaylistCard: the cover, the title and who owns it.
func (s *shell) playlistCard(c *ui.Context, key string, p *types.Playlist, o cardOpts) {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).Justify(ui.Start).AlignItems(ui.Stretch).Label(p.Name).Cursor(ui.CursorPointer)
	if b.Clicked() && o.onClick != nil {
		o.onClick()
	}
	if b.RightClicked() && o.menu != nil {
		s.openMenu(b, o.menu())
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, p.Images, false, nil)
			by := p.Owner.DisplayName
			if by == "" {
				by = "—"
			}
			emph(c, p.Name, o.highlight, k.foreground, false).FontSize(textSM).SingleLine().MinWidth(0).Margin(8, 0, 0, 0)
			ui.Text(c, "by "+by).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).SingleLine().MinWidth(0)
		})
	})
}

// cardCover is a card's square: the artwork, or the secondary fill with
// fallback over it while there is none.
func (s *shell) cardCover(c *ui.Context, imgs []types.Image, round bool, fallback func()) {
	k := &s.k
	radius := float32(rounded)
	if round {
		radius = roundFull
	}
	box := ui.Row(c).Key("cover").AspectRatio(1).Radius(radius).Background(k.secondary).Clip().
		Justify(ui.Center).AlignItems(ui.Center).Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1))
	box.Children(func() {
		if bmp := s.art.get(artURL(imgs, "large")); bmp != nil {
			ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
			return
		}
		if fallback != nil {
			fallback()
		}
	})
}
