package window

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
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
// in once, when it lands, so a long list costs a frame nothing. end is a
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
			// What is in hand stays; the failure is said once.
			if p.moreErr != key {
				p.moreErr = key
				s.toast(formatError(err, "Could not load more results"), toastError, "")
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
func searchCardLine(c *ui.Context, cols, n int, card func(i int)) {
	ui.Row(c).Gap(cardGap).AlignItems(ui.Start).Children(func() {
		for col := range cols {
			ui.Column(c).Key(col).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if col < n {
					card(col)
				}
			})
		}
	})
}

// searchCard is the i-th result of kind as its card.
func (s *Shell) searchCard(c *ui.Context, g *groupedResults, kind string, i int) {
	switch kind {
	case "album":
		s.albumCard(c, &g.albums[i], "")
	case "artist":
		s.artistCard(c, &g.artists[i], "")
	default:
		// Ownership arrives with the result (ownedByListener), which the
		// card's menu reads off the owner to offer Edit and Delete.
		s.playlistCard(c, &g.playlists[i], "")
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

// searchAllView is the All tab: the top result with the first tracks
// beside it, then a line each of artists, albums and playlists. A kind
// with nothing is left out, and a heading ends in "Show all" only where
// its tab has more than is shown here.
func (s *Shell) searchAllView(c *ui.Context, p *searchState, g *groupedResults, query string, w float32) {
	if searchTopKind(g, query) == "" {
		s.noResults(c, "results", query)
		return
	}
	room := s.pageWidth(w) - 48 - scrollGutter
	cols := cardsAcross(room, cardGap)
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	top := func() {
		ui.Column(c.Key("search-top")).Gap(12).Children(func() {
			s.searchHeading(c, p, "Top result", "", false)
			s.searchTopCard(c, g, query)
		})
	}
	// beside is the tracks next to the card, where they take the room the
	// card leaves; under it they are as high as their rows.
	tracks := func(w float32, beside bool) {
		n := min(len(g.tracks), searchTopTracks)
		if n == 0 {
			return
		}
		col := ui.Column(c.Key("search-tracks")).Gap(12).MinWidth(0)
		if beside {
			col.Grow(1).Basis(0)
		}
		col.Children(func() {
			s.searchHeading(c, p, "Tracks", "track", len(g.tracks) > n)
			ui.Column(c.Key("rows")).Gap(listGap).Children(func() {
				for i := range n {
					t := &g.tracks[i]
					s.trackRow(c, "search-all-"+itoa(i), t, trackRowOpts{
						current:      cur == t.URI,
						playing:      cur == t.URI && s.st.playing,
						pending:      s.pendingPlayURI == t.URI,
						onPlay:       func(uri string) { s.playTrack(uri, t.Album.URI) },
						onAddToQueue: s.addToQueue,
					}, w)
				}
			})
		})
	}
	ui.Column(c.Key("search-all")).Gap(28).Children(func() {
		if room >= searchBeside {
			ui.Row(c.Key("search-lead")).Gap(32).AlignItems(ui.Start).Children(func() {
				ui.Column(c.Key("search-top-col")).Width(searchTopWidth).Shrink(0).Children(top)
				// The rows have the page less the card: what they show
				// goes by the room they have, not the window's.
				tracks(w-searchTopWidth-32, true)
			})
		} else {
			top()
			tracks(w, false)
		}
		for _, shelf := range [][2]string{{"artist", "Artists"}, {"album", "Albums"}, {"playlist", "Playlists"}} {
			kind := shelf[0]
			total := g.count(kind)
			n := min(total, cols)
			if n == 0 {
				continue
			}
			ui.Column(c.Key("search-shelf-" + kind)).Gap(14).Children(func() {
				s.searchHeading(c, p, shelf[1], kind, total > n)
				searchCardLine(c, cols, n, func(i int) { s.searchCard(c, g, kind, i) })
			})
		}
	})
}

// searchHeading is the heading of one of All's parts. With more of the
// kind than All shows, it ends in "Show all", which is that kind's tab.
func (s *Shell) searchHeading(c *ui.Context, p *searchState, title, kind string, more bool) {
	k := &s.k
	ui.Row(c.Key("search-heading")).Height(textLG.line).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		textLG.on(ui.Text(c, title)).SingleLine().MinWidth(0)
		if !more {
			return
		}
		// The link says of what, for whoever cannot see where it stands.
		b := ui.ButtonBase(c.Key("search-all-" + kind)).Shrink(0).Height(textLG.line).Justify(ui.Center).AlignItems(ui.Center).
			Label("Show all " + strings.ToLower(title)).Cursor(ui.CursorPointer)
		ink := k.MutedForeground
		if b.Hovered() {
			ink = k.Foreground
		}
		b.Children(func() { text13.on(ui.Text(c, "Show all")).TextColor(ink).NoWrap() })
		if b.Clicked() {
			p.kind = kind
		}
	})
}

// searchTopCard is the top result: its picture, its name, and what it is
// in the small capitals the page's labels are in. It opens as its own
// card would, and has that card's menu.
func (s *Shell) searchTopCard(c *ui.Context, g *groupedResults, query string) {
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
	b := ui.ButtonBase(c.Key("search-top-card")).FillWidth().Padding(20).Radius(rounded).Justify(ui.Start).
		BorderWidth(1).BorderColor(k.Border).Label("Top result: " + name).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(theme.WithAlpha(k.Secondary, 0.4))
	}
	if b.Clicked() {
		s.openTopResult(g, query)
	}
	if b.RightClicked() {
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
	}
	// The playing color is the playing track's, here as on its row.
	ink := k.Foreground
	if kind == "track" && s.st.track != nil && s.st.track.URI == g.tracks[0].URI {
		ink = k.Primary
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(14).Children(func() {
			radius := float32(roundSM)
			if round {
				radius = roundFull
			}
			ui.Box(c.Key("cover")).Size(96, 96).Shrink(0).Radius(radius).Background(k.Secondary).Clip().Children(func() {
				if bmp := s.art.sized(art, 96); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Label(name)
				}
			})
			text2XL.on(ui.Text(c.Key("name"), name)).FontWeight(300).TextColor(ink).SingleLine().MinWidth(0)
			text10.on(ui.Text(c.Key("what"), strings.ToUpper(what))).Height(12).Font(fontMono).
				LetterSpacing(0.1 * text10.px).TextColor(k.MutedForeground).SingleLine().MinWidth(0)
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
