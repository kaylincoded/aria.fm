package window

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// The Search page's All tab, and the reading on of a kind's own tab
// (aria.fm-0hrx.6).

const (
	// searchListKey begins the cache key of every page of a kind's own
	// list.
	searchListKey = "search:kind:"
	// searchAhead is how many rows from the end of what is in hand a tab
	// asks for its next page.
	searchAhead = 4
	// searchTopTracks is how many tracks All shows beside its top result.
	searchTopTracks = 4
	// searchTopWidth is the top result's card, and searchBeside the room
	// a page needs for the tracks to stand beside it.
	searchTopWidth = 360
	searchBeside   = 720
)

// count is how many results of kind g holds.
func (g *groupedResults) count(kind string) int {
	switch kind {
	case "track":
		return len(g.tracks)
	case "album":
		return len(g.albums)
	case "artist":
		return len(g.artists)
	case "playlist":
		return len(g.playlists)
	}
	return 0
}

// add puts o's results of kind after g's own.
func (g *groupedResults) add(o groupedResults, kind string) {
	switch kind {
	case "track":
		g.tracks = append(g.tracks, o.tracks...)
	case "album":
		g.albums = append(g.albums, o.albums...)
	case "artist":
		g.artists = append(g.artists, o.artists...)
	case "playlist":
		g.playlists = append(g.playlists, o.playlists...)
	}
}

// only is g's results of kind and no other.
func (g *groupedResults) only(kind string) groupedResults {
	switch kind {
	case "track":
		return groupedResults{tracks: g.tracks}
	case "album":
		return groupedResults{albums: g.albums}
	case "artist":
		return groupedResults{artists: g.artists}
	case "playlist":
		return groupedResults{playlists: g.playlists}
	}
	return groupedResults{}
}

// searchRead is what a tab has read of its kind's own list: the pages put
// together, how many they are, and where the next begins. A page is put
// in once, when it lands, so a long list costs a rebuild nothing. end is a
// page that named no next. uid is the listener the playlists' ownership
// was read for.
type searchRead struct {
	res   groupedResults
	pages int
	next  int
	end   bool
	uid   string
}

// searchList is one kind's results as its tab shows them: the pages of
// that kind's own search the tab has asked for, in order. Each page says
// where the next begins (the provider's cursor), so a provider that
// serves fewer to a page than it was asked for, or leaves entries out of
// one, is read on from the right place; a page that names no next is the
// last. Until the first page is in, the tab shows what the search of
// every kind found, which is that page's start.
//
// loading is a page on its way, and more that the list goes on past what
// was asked for.
func (s *Shell) searchList(p *searchState, q, kind string) (res groupedResults, loading, more bool) {
	if p.results.count(kind) == 0 {
		// A kind the search of every kind found nothing of has no list
		// to read.
		return res, false, false
	}
	uid, _ := peek[string](s, "user:id")
	rd := p.read[kind]
	if rd == nil || rd.uid != uid {
		// The pages in hand are put together again for a listener who
		// was not known when they were: they are still in the cache.
		rd = &searchRead{uid: uid}
		if p.read == nil {
			p.read = map[string]*searchRead{}
		}
		p.read[kind] = rd
	}
	failed := false
	for want := max(p.pages[kind], 1); rd.pages < want && !rd.end; {
		at := rd.next
		key := searchListKey + kind + ":" + itoa(at) + ":" + q
		r, done, err := load(s, key, func(b Backend) (*sdk.SearchResponse, error) {
			return b.Search(q, []string{kind}, searchPageSize, at)
		})
		if !done {
			// A page asked for again may fail again, and says so again.
			if p.moreErr == key {
				p.moreErr = ""
			}
			loading = true
			break
		}
		if err != nil {
			// What is in hand stays; the failure is said once, by the
			// page, which toasts what is left in p.failed.
			if p.moreErr != key {
				p.moreErr = key
				p.failed = formatError(err, "Could not load more results")
			}
			failed = true
			break
		}
		rd.res.add(groupResults(r, uid), kind)
		rd.pages++
		next, err := strconv.Atoi(r.GetPage().GetNextCursor())
		if err != nil || next <= at {
			rd.end = true
			break
		}
		rd.next = next
	}
	if rd.pages == 0 {
		return p.results.only(kind), loading, false
	}
	return rd.res, loading, !rd.end && !loading && !failed
}

// searchCardLine is one line of a grid of cards, cols wide: a line the
// results cannot fill keeps its columns' width, as cardRows' does.
func searchCardLine(cols, n int, card func(i int)) {
	ui.Row().Style(style.Gap(cardGap), style.Align(style.Start)).Children(func() {
		for col := range cols {
			ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if col < n {
					card(col)
				}
			})
		}
	})
}

// searchCard is the i-th result of kind as its card.
func (s *Shell) searchCard(g *groupedResults, kind string, i int) {
	switch kind {
	case "album":
		s.albumCard(&g.albums[i], "")
	case "artist":
		s.artistCard(&g.artists[i], "")
	default:
		// Ownership arrives with the result (ownedByListener), which the
		// card's menu reads off the owner to offer Edit and Delete.
		s.playlistCard(&g.playlists[i], "")
	}
}

// searchTopKind is which kind All's top result is. The provider ranks
// each kind on its own and says nothing across them, so the choice is a
// rule and not its ranking: of each kind's first result, the one whose
// name is what was typed, an artist before a track before an album before
// a playlist; with none, the one whose name begins with it, in that
// order; with none, the first kind of those that has a result at all. ""
// when nothing was found.
func searchTopKind(g *groupedResults, query string) string {
	q := normQuery(strings.TrimSpace(query))
	type first struct{ kind, name string }
	var firsts []first
	if len(g.artists) > 0 {
		firsts = append(firsts, first{"artist", g.artists[0].Name})
	}
	if len(g.tracks) > 0 {
		firsts = append(firsts, first{"track", g.tracks[0].Name})
	}
	if len(g.albums) > 0 {
		firsts = append(firsts, first{"album", g.albums[0].Name})
	}
	if len(g.playlists) > 0 {
		firsts = append(firsts, first{"playlist", g.playlists[0].Name})
	}
	for _, f := range firsts {
		if normQuery(strings.TrimSpace(f.name)) == q {
			return f.kind
		}
	}
	for _, f := range firsts {
		if strings.HasPrefix(normQuery(f.name), q) {
			return f.kind
		}
	}
	if len(firsts) > 0 {
		return firsts[0].kind
	}
	return ""
}

// openTopResult is the top result's click, and Enter's in the field: a
// track plays, in its album; anything else opens.
func (s *Shell) openTopResult(g *groupedResults, query string) {
	switch searchTopKind(g, query) {
	case "artist":
		a := &g.artists[0]
		s.hintArtist(a)
		s.navArtist(a.ID)
	case "album":
		a := &g.albums[0]
		s.hintAlbum(a)
		s.navAlbum(a.ID)
	case "playlist":
		pl := &g.playlists[0]
		s.hintPlaylist(pl)
		s.navPlaylist(pl.ID)
	case "track":
		t := &g.tracks[0]
		if s.st.track != nil && s.st.track.URI == t.URI {
			s.togglePlay()
			return
		}
		s.playTrack(t.URI, t.Album.URI)
	}
}

// searchTrackRow is one of the search's track rows. What the row shows
// of the player (current, playing, pending) is followed by keying the
// row on it: a row is made anew when its own state changes, and no other
// row is (aria.fm-gt8g).
func (s *Shell) searchTrackRow(key string, t *types.Track) {
	type rowState struct{ current, playing, pending bool }
	ui.DynamicOn(bind(s, func() rowState {
		cur := s.st.track != nil && s.st.track.URI == t.URI
		return rowState{current: cur, playing: cur && s.st.playing, pending: s.pendingPlayURI == t.URI}
	}), func(st rowState) {
		s.trackRow(key, t, trackRowOpts{
			current:      st.current,
			playing:      st.playing,
			pending:      st.pending,
			onPlay:       func(uri string) { s.act(func() { s.playTrack(uri, t.Album.URI) })() },
			onAddToQueue: func(uri string) { s.act(func() { s.addToQueue(uri) })() },
		})
	})
}

// searchAllView is the All tab: the top result with the first tracks
// beside it, then a line each of artists, albums and playlists. A kind
// with nothing is left out, and a heading ends in "Show all" only where
// its tab has more than is shown here. It is made for one answer (g and
// query are fixed while it shows); what follows the window's width is
// keyed by how many cards fit and whether the tracks stand beside the
// card, so a resize only makes it anew when one of those changes.
func (s *Shell) searchAllView(p *searchState, g *groupedResults, query string) {
	if searchTopKind(g, query) == "" {
		s.noResults("results", query)
		return
	}
	type layout struct {
		cols   int
		beside bool
	}
	top := func() {
		ui.Column().Key("search-top").Style(style.Gap(12)).Children(func() {
			s.searchHeading(p, "Top result", "", false)
			s.searchTopCard(g, query)
		})
	}
	// beside is the tracks next to the card, where they take the room the
	// card leaves; under it they are as high as their rows.
	tracks := func(beside bool) {
		n := min(len(g.tracks), searchTopTracks)
		if n == 0 {
			return
		}
		col := ui.Column().Key("search-tracks").Style(style.Gap(12), style.MinWidth(0))
		if beside {
			col.Style(style.Grow(1), style.Basis(0))
		}
		col.Children(func() {
			s.searchHeading(p, "Tracks", "track", len(g.tracks) > n)
			ui.Column().Key("rows").Style(style.Gap(listGap)).Children(func() {
				for i := range n {
					s.searchTrackRow("search-all-"+itoa(i), &g.tracks[i])
				}
			})
		})
	}
	ui.DynamicOn(bind(s, func() layout {
		room := s.pageWidth() - 48 - scrollGutter
		return layout{cols: cardsAcross(room, cardGap), beside: room >= searchBeside}
	}), func(l layout) {
		cols := l.cols
		ui.Column().Key("search-all").Style(style.Gap(28)).Children(func() {
			if l.beside {
				ui.Row().Key("search-lead").Style(style.Gap(32), style.Align(style.Start)).Children(func() {
					ui.Column().Key("search-top-col").Style(style.Width(searchTopWidth), style.NoShrink(true)).Children(top)
					tracks(true)
				})
			} else {
				top()
				tracks(false)
			}
			for _, shelf := range [][2]string{{"artist", "Artists"}, {"album", "Albums"}, {"playlist", "Playlists"}} {
				kind := shelf[0]
				total := g.count(kind)
				n := min(total, cols)
				if n == 0 {
					continue
				}
				ui.Column().Key("search-shelf-" + kind).Style(style.Gap(14)).Children(func() {
					s.searchHeading(p, shelf[1], kind, total > n)
					searchCardLine(cols, n, func(i int) { s.searchCard(g, kind, i) })
				})
			}
		})
	})
}

// searchHeading is the heading of one of All's parts. With more of the
// kind than All shows, it ends in "Show all", which is that kind's tab.
func (s *Shell) searchHeading(p *searchState, title, kind string, more bool) {
	k := &s.k
	ui.Row().Key("search-heading").Style(style.Height(textLG.line), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		textLG.on(ui.Text(title)).Style(style.SingleLine(true), style.MinWidth(0))
		if !more {
			return
		}
		// The link says of what, for whoever cannot see where it stands.
		ui.ButtonBase().Key("search-all-"+kind).Style(style.NoShrink(true), style.Height(textLG.line), style.Justify(style.Center), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label("Show all " + strings.ToLower(title)).
			OnClick(s.act(func() { p.kind = kind })).
			Children(func() {
				text13.on(ui.Text("Show all")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
					style.GroupHover(style.TextColor(k.Foreground)), style.NoWrap(true))
			}).Group()
	})
}

// searchTopCard is the top result: its picture, its name, and what it is
// in the small capitals the page's labels are in. It opens as its own
// card would, and has that card's menu.
func (s *Shell) searchTopCard(g *groupedResults, query string) {
	k := &s.k
	kind := searchTopKind(g, query)
	var name, art, what string
	round := false
	switch kind {
	case "artist":
		a := &g.artists[0]
		name, art, what, round = a.Name, artURL(a.Images, "large"), "Artist", true
	case "track":
		t := &g.tracks[0]
		name, art, what = t.Name, artURL(t.Album.Images, "large"), searchBy("Track", artistNames(t.Artists))
	case "album":
		a := &g.albums[0]
		name, art, what = a.Name, artURL(a.Images, "large"), searchBy("Album", artistNames(a.Artists))
	case "playlist":
		pl := &g.playlists[0]
		owner := pl.Owner.DisplayName
		if owner == "" {
			owner = pl.Owner.ID
		}
		name, art, what = pl.Name, artURL(pl.Images, "large"), searchBy("Playlist", owner)
	default:
		return
	}
	b := ui.ButtonBase().Key("search-top-card").Style(style.Width(style.Fill), style.Padding(20), style.Radius(rounded), style.Justify(style.Start), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return k.Border })), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))).Label("Top result: " + name)
	b.OnClick(s.act(func() {
		s.openTopResult(g, query)
	}))
	// A right-click opens the card's own menu.
	b.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 1 {
			return
		}
		s.act(func() {
			switch kind {
			case "artist":
				s.openArtistMenu(b, &g.artists[0])
			case "track":
				s.openTrackMenu(b, &g.tracks[0])
			case "album":
				s.openAlbumMenu(b, &g.albums[0])
			case "playlist":
				pl := &g.playlists[0]
				s.openMenu(b, func() []menuItem {
					return s.playlistMenu(pl, func() { s.editPlaylist(pl) }, func() { s.deletePlaylist(pl) })
				})
			}
		})()
	})
	// The playing color is the playing track's, here as on its row.
	ink := s.color(func() style.Color {
		if kind == "track" && s.st.track != nil && s.st.track.URI == g.tracks[0].URI {
			return k.Primary
		}
		return k.Foreground
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(14)).Children(func() {
			radius := float32(roundSM)
			if round {
				radius = roundFull
			}
			ui.Box().Key("cover").Style(style.Width(96), style.Height(96), style.NoShrink(true), style.Radius(radius),
				style.Background(s.color(func() style.Color { return k.Secondary })), style.Overflow(style.Clip)).Children(func() {
				// The picture shows once its bytes are in.
				ui.Show(s.when(func() bool { return s.art.sized(art, 96) != nil }), func() {
					ui.Image(s.art.sized(art, 96)).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label(name)
				})
			})
			text2XL.on(ui.Text(name).Key("name")).Style(style.FontWeight(300), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			text10.on(ui.Text(strings.ToUpper(what)).Key("what")).Style(style.Height(12), style.Font(fontMono), style.LetterSpacing(0.1*text10.px),
				style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// searchBy is a top result's line under its name: what it is, and whose.
func searchBy(what, whose string) string {
	if whose == "" {
		return what
	}
	return what + " · " + whose
}
