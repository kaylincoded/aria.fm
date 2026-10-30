package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

func init() { registerPage("artist", (*shell).artistPage) }

// ArtistPage.tsx's own constants.
const (
	albumPageSize   = 50
	topTracksShown  = 5
	artistNameTight = -0.025 // tracking-tight, as a share of the font size
	// text-6xl, which only the artist header uses.
	text6XL = 60
)

// artistState is what ArtistPage keeps between frames: the two Show all
// toggles, and whether a catalog fetch's failure has been toasted. The
// toasts are once each, as the TSX's catch arms are.
type artistState struct {
	showAllTop     bool
	showAllRelated bool
	toldTop        bool
	toldAlbums     bool
}

// artistPage is ArtistPage.tsx: the header over the hero backdrop, the
// popular tracks in their frost panel, the discography by release group,
// and the related artists last.
func (s *shell) artistPage(c *ui.Context, r route, w float32) {
	st := pageState(s, r, func() *artistState { return &artistState{} })
	id := r.id

	// The header commits as soon as the artist lands; the sections wait on
	// both catalog fetches, so the faster one can't render first and get
	// shoved down (aria.fm-2ew3). Related artists are fail-soft: empty means
	// the section doesn't render, and they never hold the catalog up.
	artist, artistDone, artistErr := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	top, topDone, topErr := load(s, "artist:top:"+id, func(b Backend) ([]types.Track, error) { return b.GetArtistTopTracks(id) })
	albums, albumsDone, albumsErr := load(s, "artist:albums:"+id, func(b Backend) ([]types.Album, error) {
		page, err := b.GetArtistAlbums(id, "album,single,compilation", albumPageSize, 0)
		if err != nil {
			return nil, err
		}
		return dedupeAlbums(page.Items), nil
	})
	related, _, _ := load(s, "artist:related:"+id, func(b Backend) ([]types.Artist, error) { return b.GetArtistRelated(id), nil })
	// Monthly listeners (never followers) come from the pathfinder GraphQL,
	// which needs a live librespot session; on failure the genres stand
	// alone, and the count stays hidden until a real value arrives.
	listeners, _, _ := load(s, "artist:listeners:"+id, func(b Backend) (int64, error) { return b.GetArtistMonthlyListeners(id) })
	if topDone && topErr != nil && !st.toldTop {
		st.toldTop = true
		s.toast(formatError(topErr, "Top tracks"), toastError, "")
	}
	if albumsDone && albumsErr != nil && !st.toldAlbums {
		st.toldAlbums = true
		s.toast(formatError(albumsErr, "Albums"), toastError, "")
	}

	// Feed this artist's photo to the shared backdrop behind the detail
	// stack, before the early returns: the layer holds the previous hero
	// until this one resolves.
	heroURL := ""
	if artist != nil {
		heroURL = artURL(artist.Images, "large")
	}
	s.registerHero(r.key(), heroURL)

	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		if artist == nil {
			if !artistDone {
				s.artistHeaderSkeleton(c, w)
				return
			}
			ui.Column(c).PaddingX(24).PaddingY(24).Children(func() {
				s.emptyState(c, "Couldn't load artist", formatError(artistErr, ""))
			})
			return
		}
		s.artistHeader(c, artist, listeners, w)
		if !topDone || !albumsDone {
			return
		}
		px := float32(16)
		if w >= bpSM {
			px = 24
		}
		ui.Column(c).PaddingX(px).PaddingY(24).Gap(40).Children(func() {
			if len(top) > 0 {
				s.popularSection(c, st, artist, top, heroURL, w)
			}
			g := groupAlbums(albums)
			for _, sec := range []struct {
				title  string
				albums []types.Album
			}{{"Albums", g.albums}, {"Singles & EPs", g.singles}, {"Compilations", g.compilations}} {
				if len(sec.albums) > 0 {
					s.albumSection(c, sec.title, sec.albums, w)
				}
			}
			// Discovery trailhead — deliberately the LAST section: the
			// "where next?" beat lands after the catalog.
			s.relatedArtistsSection(c, st, related, w)
		})
	})
}

// artistHeader is ArtistPage's <header>: content-sized with matching
// top/bottom padding, so the gap above the title equals the gap below it
// and a two-line name stays balanced.
func (s *shell) artistHeader(c *ui.Context, a *types.Artist, listeners int64, w float32) {
	k := &s.k
	hdr := ui.Column(c.Key("header")).Padding(44, 24, 20, 24)
	if hdr.RightClicked() {
		s.openMenu(hdr, s.artistMenu(a))
	}
	hdr.Children(func() {
		ui.Text(c, "ARTIST").FontSize(text10).LetterSpacing(0.1 * text10).TextColor(withAlpha(k.foreground, 0.55))
		size := float32(text4XL)
		if w >= bpSM {
			size = text6XL
		}
		ui.Text(c, a.Name).FontSize(size).FontWeight(300).LineHeight(1.25).
			LetterSpacing(artistNameTight*size).Margin(4, 0, 0, 0)
		// The count fades in at the END of the line so nothing on screen
		// shifts (aria.fm-2ew3); the line always holds its height, which
		// a non-breaking space keeps when it would otherwise be empty.
		genres := strings.Join(a.Genres[:min(3, len(a.Genres))], ", ")
		line := genres
		switch {
		case listeners > 0 && genres != "":
			line += " · " + fmtFollowers(listeners) + " monthly listeners"
		case listeners > 0:
			line = fmtFollowers(listeners) + " monthly listeners"
		case genres == "":
			line = " "
		}
		ui.Text(c, line).FontSize(textXS).FontFeatures("tnum").
			TextColor(withAlpha(k.foreground, 0.65)).Margin(8, 0, 0, 0)
	})
}

// artistHeaderSkeleton mirrors the loaded header over the backdrop, not an
// opaque hero slab with no counterpart in the real layout (aria.fm-d7z).
// Each bar sits in a box the height of the real text line, so the block is
// as tall as the loaded header and nothing below it shifts when the name
// lands (aria.fm-2ew3).
func (s *shell) artistHeaderSkeleton(c *ui.Context, w float32) {
	k := &s.k
	nameH, barH, barW := float32(45), float32(28), float32(192)
	if w >= bpSM {
		nameH, barH, barW = 75, 44, 256
	}
	ui.Column(c.Key("artist-skeleton")).Padding(44, 24, 20, 24).Children(func() {
		ui.Row(c).Height(15).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(56, 10).Radius(rounded).Background(withAlpha(k.secondary, 0.5))
		})
		ui.Row(c).Height(nameH).AlignItems(ui.Center).Margin(4, 0, 0, 0).Children(func() {
			ui.Box(c).Size(barW, barH).Radius(rounded).Background(withAlpha(k.secondary, 0.5))
		})
		ui.Row(c).Height(16).AlignItems(ui.Center).Margin(8, 0, 0, 0).Children(func() {
			ui.Box(c).Size(160, 12).Radius(rounded).Background(withAlpha(k.secondary, 0.4))
		})
	})
}

// popularSection is the artist's top tracks: the Play pill plays them as an
// explicit URI list, since tracks spanning albums have no single context.
func (s *shell) popularSection(c *ui.Context, st *artistState, a *types.Artist, top []types.Track, heroURL string, w float32) {
	k := &s.k
	uris := make([]string, 0, len(top))
	for i := range top {
		uris = append(uris, top[i].URI)
	}
	ui.Column(c.Key("popular")).Children(func() {
		ui.Row(c).Margin(0, 0, 16, 0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Popular").FontSize(textLG).FontWeight(300)
			b := ui.ButtonBase(c.Key("play-top")).PaddingX(16).PaddingY(6).Radius(roundFull).Label("Play").Cursor(ui.CursorPointer)
			bg := k.primary
			if b.Hovered() {
				bg = withAlpha(k.primary, 0.9)
			}
			if b.Clicked() {
				s.playTrackList(uris, "")
			}
			b.Background(bg).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					// playTrackList keys pending on uris[0] with no offset —
					// match that here.
					if s.pendingPlayURI != "" && s.pendingPlayURI == uris[0] {
						ui.Spinner(c).Size(12, 12).TextColor(k.primaryFg)
					} else {
						ui.Icon(c, solidIcon("play")).FontSize(12).TextColor(k.primaryFg)
					}
					ui.Text(c, "Play").FontSize(textXS).TextColor(k.primaryFg)
				})
			})
		})
		shown := top
		if !st.showAllTop && len(shown) > topTracksShown {
			shown = shown[:topTracksShown]
		}
		cur := ""
		if s.st.track != nil {
			cur = s.st.track.URI
		}
		s.frostPanel(c, "popular-panel", heroURL, 8, func() {
			ui.Column(c).Gap(2).Children(func() {
				for i := range shown {
					t := &shown[i]
					s.trackRow(c, "top-"+t.URI, t, trackRowOpts{
						wrapTitle:    true,
						trackNumber:  i + 1,
						hideArtists:  true,
						current:      cur == t.URI,
						playing:      cur == t.URI && s.st.playing,
						pending:      s.pendingPlayURI == t.URI,
						onPlay:       func(uri string) { s.playTrackList(uris, uri) },
						onAddToQueue: s.addToQueue,
					}, w)
				}
			})
		})
		if len(top) > topTracksShown {
			label := "Show all " + strconv.Itoa(len(top))
			if st.showAllTop {
				label = "Show less"
			}
			// Outline sibling of the Play pill above — a control that looks
			// like one, not bare text (aria.fm-6al). Filled like the track
			// panel so the border doesn't vanish when scroll carries it into
			// the bright zone of the hero backdrop.
			if s.outlinePill(c, "show-all-top", label).Margin(12, 0, 0, 0).Clicked() {
				st.showAllTop = !st.showAllTop
			}
		}
	})
}

// outlinePill is the outline sibling of the primary Play pill: the Show
// all / Show less control on this page.
func (s *shell) outlinePill(c *ui.Context, key, label string) ui.Element {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).AlignSelf(ui.Start).PaddingX(16).PaddingY(6).Radius(roundFull).
		BorderWidth(1).Background(withAlpha(k.card, 0.25)).Label(label).Cursor(ui.CursorPointer)
	ink, edge := k.mutedForeground, k.border
	if b.Hovered() {
		ink, edge = k.foreground, withAlpha(k.mutedForeground, 0.6)
	}
	b.BorderColor(edge).Children(func() { ui.Text(c, label).FontSize(textXS).TextColor(ink) })
	return b
}

// albumSection is one release group of the discography.
func (s *shell) albumSection(c *ui.Context, title string, albums []types.Album, w float32) {
	ui.Column(c.Key("section-" + title)).Children(func() {
		ui.Text(c, title).FontSize(textLG).FontWeight(300).Margin(0, 0, 16, 0)
		ui.Grid(c).Columns(gridColumns(w)).Gap(16).Children(func() {
			for i := range albums {
				s.albumCard(c, "album-"+albums[i].ID, &albums[i])
			}
		})
	})
}

// albumCard is ArtistPage's AlbumCard: the cover with a Play button that
// appears under the pointer, the name, and the year with the release type.
// Hover is a panel behind the tile, not a cover zoom (aria.fm-x8xt).
func (s *shell) albumCard(c *ui.Context, key string, a *types.Album) {
	k := &s.k
	card := ui.Column(c.Key(key)).Padding(8).Radius(rounded).Cursor(ui.CursorPointer)
	hover := card.Hovered()
	if hover {
		card.Background(withAlpha(k.secondary, 0.4))
		// Warm the entity and the high-res hero so the album page lands with
		// them cached. Not on mount: a 50-card grid of fetches starves the
		// visible thumbnails on cold navigations.
		id := a.ID
		load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
		s.art.get(artURL(a.Images, "large"))
	}
	if card.Clicked() {
		s.navAlbum(a.ID)
	}
	if card.RightClicked() {
		s.openMenu(card, s.albumMenu(a))
	}
	pending := s.pendingPlayURI != "" && s.pendingPlayURI == a.URI
	card.Children(func() {
		ui.Box(c.Key("cover")).AspectRatio(1).Radius(rounded).Clip().Background(k.secondary).
			Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1)).Shadow(0, 4, 6, -4, ui.RGBA(0, 0, 0, 0.1)).
			Margin(0, 0, 8, 0).Children(func() {
			if bmp := s.art.get(midArt(a.Images)); bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
			}
			b := ui.ButtonBase(c.Key("play")).Absolute().Right(8).Bottom(8).Size(36, 36).Radius(roundFull).
				Background(k.primary).Justify(ui.Center).AlignItems(ui.Center).
				Label("Play " + a.Name).Cursor(ui.CursorPointer).Opacity(dim(!hover && !pending, 0))
			if b.Clicked() {
				s.playInContext(a.URI, "")
			}
			b.Children(func() {
				if pending {
					ui.Spinner(c).Size(14, 14).TextColor(k.primaryFg)
				} else {
					ui.Icon(c, solidIcon("play")).FontSize(14).TextColor(k.primaryFg)
				}
			})
		})
		ui.Text(c, a.Name).FontSize(textSM).SingleLine()
		sub := releaseYear(a.ReleaseDate)
		switch a.AlbumType {
		case "single":
			sub += " · Single"
		case "compilation":
			sub += " · Compilation"
		}
		ui.Text(c, sub).FontSize(textXS).TextColor(withAlpha(k.mutedForeground, 0.8)).SingleLine()
	})
}

// relatedArtistsSection is "Fans also like": collapsed to exactly two
// complete rows, Show all revealing up to four, so no row is ever ragged at
// any width. Fail-soft — an empty list renders nothing.
func (s *shell) relatedArtistsSection(c *ui.Context, st *artistState, artists []types.Artist, w float32) {
	if len(artists) == 0 {
		return
	}
	cols := gridColumns(w)
	collapsed := cols * 2
	shown := artists
	if limit := cols * 4; st.showAllRelated && len(shown) > limit {
		shown = shown[:limit]
	} else if !st.showAllRelated && len(shown) > collapsed {
		shown = shown[:collapsed]
	}
	ui.Column(c.Key("related")).Children(func() {
		ui.Row(c).Margin(0, 0, 16, 0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "Fans also like").FontSize(textLG).FontWeight(300)
			if len(artists) > collapsed {
				label := "Show all"
				if st.showAllRelated {
					label = "Show less"
				}
				if s.outlinePill(c, "show-all-related", label).Clicked() {
					st.showAllRelated = !st.showAllRelated
				}
			}
		})
		ui.Grid(c).Columns(cols).Gap(16).Children(func() {
			for i := range shown {
				s.relatedArtistCard(c, "related-"+shown[i].ID, &shown[i])
			}
		})
	})
}

// relatedArtistCard is one circle in "Fans also like". Hover is wash and
// shadow only — deliberately no lift or scale (DESIGN.md: restraint on the
// hot path).
func (s *shell) relatedArtistCard(c *ui.Context, key string, a *types.Artist) {
	k := &s.k
	b := ui.ButtonBase(c.Key(key)).MinWidth(0).Padding(8).Radius(roundXL).Label(a.Name).Cursor(ui.CursorPointer)
	hover := b.Hovered()
	if hover {
		b.Background(withAlpha(k.secondary, 0.4))
		// Warm the entity and the hero during hover so the destination
		// artist page paints instantly, as the album cards do.
		id := a.ID
		load(s, "artist:"+id, func(bk Backend) (*types.Artist, error) { return bk.GetArtist(id) })
		s.art.get(artURL(a.Images, "large"))
	}
	if b.Clicked() {
		s.navArtist(a.ID)
	}
	if b.RightClicked() {
		s.openMenu(b, s.artistMenu(a))
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
			shadow := func(e ui.Element) ui.Element {
				if hover {
					return e.Shadow(0, 20, 25, -5, ui.RGBA(0, 0, 0, 0.1)).Shadow(0, 8, 10, -6, ui.RGBA(0, 0, 0, 0.1))
				}
				return e.Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1)).Shadow(0, 4, 6, -4, ui.RGBA(0, 0, 0, 0.1))
			}
			shadow(ui.Box(c.Key("avatar")).AspectRatio(1).Radius(roundFull).Clip().Background(k.secondary)).Children(func() {
				if bmp := s.art.get(midArt(a.Images)); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			})
			name := ui.Text(c, a.Name).FontSize(textSM).TextAlign(ui.Center).SingleLine().MinWidth(0).Margin(12, 0, 0, 0)
			if hover {
				name.Underline()
			}
		})
	})
}

// emptyState is EmptyState.tsx with the title and hint this page gives it.
func (s *shell) emptyState(c *ui.Context, title, hint string) {
	k := &s.k
	ui.Column(c.Key("empty")).PaddingX(24).PaddingY(64).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(textSM).TextColor(withAlpha(k.foreground, 0.8)).TextAlign(ui.Center)
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).LineHeight(1.625).MaxWidth(384).
				TextColor(withAlpha(k.mutedForeground, 0.6)).TextAlign(ui.Center)
		}
	})
}

// playInContext is App.tsx's handlePlayInContext: start at trackURI but keep
// the album or playlist context, so Next advances through it.
func (s *shell) playInContext(contextURI, trackURI string) {
	pending := trackURI
	if pending == "" {
		pending = contextURI
	}
	s.playURI(pending, func() error {
		return s.b.Play(types.PlayRequest{ContextURI: contextURI, OffsetURI: trackURI})
	})
}

// playTrackList is App.tsx's handlePlayTrackList, for a list with no context
// URI of its own (an artist's top tracks). A single URI would end with no
// successor and leave Spotify stuck, so the whole list is the context.
func (s *shell) playTrackList(uris []string, offsetURI string) {
	if len(uris) == 0 {
		return
	}
	pending := offsetURI
	if pending == "" {
		pending = uris[0]
	}
	s.playURI(pending, func() error {
		return s.b.Play(types.PlayRequest{URIs: uris, OffsetURI: offsetURI})
	})
}

// gridColumns is ArtistPage's GRID_BREAKPOINTS, mirrored off the window
// width so a grid renders complete rows only — never a ragged final row.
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

// midArt is the medium image a card shows: images[1], the medium avatar or
// cover, falling back to images[0]. The backend sorts its sources
// largest-first to match the Web API convention.
func midArt(imgs []types.Image) string {
	switch {
	case len(imgs) > 1:
		return imgs[1].URL
	case len(imgs) == 1:
		return imgs[0].URL
	}
	return ""
}

type albumGroups struct {
	albums, singles, compilations []types.Album
}

func groupAlbums(items []types.Album) albumGroups {
	var g albumGroups
	for _, a := range items {
		switch a.AlbumType {
		case "single":
			g.singles = append(g.singles, a)
		case "compilation":
			g.compilations = append(g.compilations, a)
		default:
			g.albums = append(g.albums, a)
		}
	}
	return g
}

// dedupeAlbums collapses the duplicate releases Spotify returns for albums
// available in several markets (same name, slightly different ids) by
// lowercase name, keeping the earliest release date.
func dedupeAlbums(items []types.Album) []types.Album {
	byName := map[string]types.Album{}
	order := make([]string, 0, len(items))
	for _, a := range items {
		key := strings.ToLower(a.Name)
		existing, ok := byName[key]
		if !ok {
			byName[key] = a
			order = append(order, key)
			continue
		}
		if a.ReleaseDate < existing.ReleaseDate {
			byName[key] = a
		}
	}
	out := make([]types.Album, 0, len(order))
	for _, key := range order {
		out = append(out, byName[key])
	}
	// Newest first, as the TSX sorts the collapsed list.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].ReleaseDate > out[j-1].ReleaseDate; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// releaseYear is lib/releaseDate.ts's: the year alone, for surfaces too
// small for more, and nothing at all for a string it cannot read.
func releaseYear(date string) string {
	if len(date) < 4 {
		return ""
	}
	year := date[:4]
	for _, r := range year {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return year
}

// fmtFollowers is ArtistPage's: the monthly-listener count, short.
func fmtFollowers(n int64) string {
	switch {
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64) + "M"
	case n >= 1_000:
		return strconv.FormatFloat(float64(n)/1_000, 'f', 1, 64) + "K"
	}
	return strconv.FormatInt(n, 10)
}
