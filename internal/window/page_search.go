package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

func init() { registerPage("search", (*Shell).searchPage) }

// SearchPage.tsx: a field over four per-kind tabs, the results of one
// backend.Search under them. The query debounces; a response that is no
// longer the current query is never shown, which the cache's per-query key
// gives for free.

const (
	searchDebounce = 300 * time.Millisecond
	searchPageSize = 20
)

var searchTabs = [][2]string{{"track", "Tracks"}, {"album", "Albums"}, {"artist", "Artists"}, {"playlist", "Playlists"}}

// searchState is the page's own: what is typed, which tab, and the last
// results that landed — the previous ones stay on screen while a newer
// query is in flight, as they did in the 0.8.x app.
type searchState struct {
	query   string
	focused bool
	// shown is whether Search was the page in front on the last frame: the
	// field takes the focus on each return to it, which refocus asks its
	// row for.
	shown   bool
	refocus bool
	kind    string
	results groupedResults
	have    bool
	// loading is v0.8.2's flag: set when a request goes out, and cleared
	// by the answer to the current query or by a query under two characters.
	// A keystroke under a request that is still out leaves it set.
	loading bool
	// typedAt is when the query last changed, which the debounce counts
	// from; sent is the query the results came from, and errKey the one
	// already toasted, so a failure says so once.
	typedAt time.Time
	sent    string
	errKey  string
	// seed is the nonce of the query last handed over, so the same text can
	// be handed over twice (seedSearch).
	seed int
	// list is the page's place among its rows.
	list ui.ListState
}

// seedQuery is App.tsx's searchSeed: a query carried to the Search page
// from elsewhere — the palette's "See all results", the Library filter's
// "Search the catalog instead". The nonce distinguishes repeat hand-offs of
// the same text.
type seedQuery struct {
	q string
	n int
}

// seedSearch hands q to the Search page, as App.tsx's searchSeed state did;
// searchCatalog then resets the nav to "search".
func seedSearch(s *Shell, q string) {
	seed := featureState(s, "searchseed", func() *seedQuery { return &seedQuery{} })
	seed.q, seed.n = q, seed.n+1
	s.lyricsOpen = false
}

// seeAllResults is handleSearchCatalog, which the Library filter's escape
// hatch calls too.
func (s *Shell) seeAllResults(q string) { s.searchCatalog(q) }

func (s *Shell) searchPage(c *ui.Context, r route, w float32) {
	k := &s.k
	p := pageState(s, r, func() *searchState { return &searchState{kind: "track"} })
	// A handed-over query is applied wholesale, keyed on the nonce.
	if seed := featureState(s, "searchseed", func() *seedQuery { return &seedQuery{} }); seed.n != p.seed {
		p.seed, p.query, p.typedAt = seed.n, seed.q, c.Now()
	}
	trimmed := strings.TrimSpace(p.query)
	loading := s.runSearch(c, p, trimmed)
	// The skeleton is only the first wait: once results are on screen they
	// stay while the next query loads.
	showSkeleton := utf16Len(trimmed) >= 2 && loading && !p.have

	// The page is one windowed list (component_tracklist.go, aria.fm-i24e.19.9): the
	// field and the tabs as its first row, then a row for each track of the
	// Tracks tab, or one row holding whatever else the page shows.
	page := ui.Column(c).Grow(1).MinHeight(0)
	// The field takes the focus as the page appears, not each time the
	// list builds its row again after it was scrolled out of the window.
	fresh := ui.Local(page, "fresh", func() bool { return true })
	autoFocus := *fresh
	*fresh = false
	// And on every later return: the page stays built under a detail
	// page, so coming Back to it mounts nothing. The web focuses on each
	// edge of `visible`, which is the route in front being Search. The
	// edge is read here, not in the field: the field's row isn't built
	// while it is scrolled out of the window, and focusing an input brings
	// it into view.
	shown := s.nav.current().kind == "search"
	if shown && !p.shown {
		p.refocus = true
		if first, _ := p.list.Visible(); first > 0 {
			p.list.ScrollIntoView(0)
		}
	}
	p.shown = shown
	head := func() {
		ui.Column(c).Margin(0, 0, 24-listGap, 0).FillWidth().Children(func() {
			text2XL.on(ui.Text(c, "Search")).FontWeight(300).Margin(0, 0, 16, 0)
			s.searchField(c, p, autoFocus)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Margin(16, 0, 0, 0).Children(func() {
				for _, t := range searchTabs {
					s.searchTabButton(c, p, t[0], t[1])
				}
			})
		})
	}
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	var tracks []types.Track
	var tail func()
	switch {
	case trimmed == "":
		tail = func() {
			s.emptyState(c, "search", thinIcon("search", 1.25), 40, "Search Spotify",
				"Find tracks, albums, artists, or playlists. Results update as you type.", nil)
		}
	case showSkeleton && p.kind == "track":
		tail = func() { ui.Column(c).Key("skeleton").FillWidth().Children(func() { s.skeletonRows(c, 6) }) }
	case showSkeleton:
		tail = func() { s.skeletonGrid(c, w, 10, p.kind == "artist") }
	case p.have && p.kind == "track" && len(p.results.tracks) > 0:
		tracks = p.results.tracks
	case p.have:
		tail = func() { s.searchTab(c, p, trimmed, w) }
	}
	page.Children(func() {
		s.headedList(c, &p.list, len(tracks),
			func(i int) string { return tracks[i].URI },
			head,
			func(i int) {
				t := &tracks[i]
				s.trackRow(c, "search", t, trackRowOpts{
					current:      cur == t.URI,
					playing:      cur == t.URI && s.st.playing,
					pending:      s.pendingPlayURI == t.URI,
					onPlay:       func(uri string) { s.playTrack(uri, t.Album.URI) },
					onAddToQueue: s.addToQueue,
				}, w)
			}, tail).Grow(1).MinHeight(0).Padding(24, 24+scrollGutter, 24, 24).Gap(listGap)
	})
	_ = k
}

// runSearch is the page's debounce and fetch. The timer is the frame clock:
// the frame the debounce comes due is asked for, and the query's own cache
// key means a response that arrives for an older query is never read.
func (s *Shell) runSearch(c *ui.Context, p *searchState, trimmed string) (loading bool) {
	if utf16Len(trimmed) < 2 {
		p.have, p.sent, p.results, p.loading = false, "", groupedResults{}, false
		return false
	}
	if wait := searchDebounce - c.Now().Sub(p.typedAt); wait > 0 && trimmed != p.sent {
		// The web sets its flag inside the timer, so the first skeleton
		// waits out the debounce; a request already out keeps the flag
		// through this one, since only the current query's answer clears it.
		c.After(wait)
		return p.loading
	}
	key := "search:" + itoa(searchPageSize) + ":" + trimmed
	if trimmed != p.sent {
		// Every debounce asks the backend, as SearchPage's effect does: a
		// query typed again is sent again, whatever its last answer was,
		// and says so again if it fails (aria.fm-i24e.19.1).
		s.forget(key)
		p.sent, p.errKey = trimmed, ""
	}
	uid, _ := peek[string](s, "user:id")
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	r, done, err := load(s, key, func(b Backend) (*sdk.SearchResponse, error) {
		return b.Search(trimmed, searchKinds, searchPageSize, 0)
	})
	if !done {
		p.loading = true
		return true
	}
	p.loading = false
	if err != nil {
		if p.errKey != key {
			p.errKey = key
			s.toast(formatError(err, ""), toastError, "")
		}
		return false
	}
	p.results, p.have = groupResults(r, uid), true
	return false
}

// searchField is the page's input: the glyph inside it, and the clear ×
// which shows while the field is focused as well as while it holds text.
func (s *Shell) searchField(c *ui.Context, p *searchState, autoFocus bool) {
	k := &s.k
	// focus:border-muted-foreground/40, as the Library filter's pill.
	border := k.Border
	if p.focused {
		border = theme.WithAlpha(k.MutedForeground, 0.4)
	}
	ui.Row(c).Height(38).Radius(rounded).Background(k.Card).BorderWidth(1).BorderColor(border).
		PaddingX(12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon("search")).FontSize(16).TextColor(theme.WithAlpha(k.MutedForeground, 0.8)).Shrink(0)
		in := textSM.on(ui.TextInput(c.Key("search-query"), &p.query).
			Placeholder("Artists, albums, tracks, playlists…").Label("Search").
			Grow(1).MinWidth(0)).Background(ui.Color{}).BorderWidth(0).Padding(0)
		// autoFocus couldn't do this in the 0.8.x app, where the page
		// never unmounted; here the page is built afresh on every return
		// to the tab, so the field is type-ready as it appears.
		if autoFocus {
			in.AutoFocus()
		}
		// And on every later return (searchPage's refocus).
		if p.refocus {
			p.refocus = false
			in.Focus()
		}
		if in.Changed() {
			p.typedAt = c.Now()
		}
		if f := in.Focused(); f != p.focused {
			// The border above was drawn for the frame before.
			p.focused = f
			c.AnimationFrame()
		}
		if p.focused || p.query != "" {
			// right-2 against the field's own pl-9/pr-9 inset.
			if s.glyphPad(c, "clear-search", "x", "Clear search", 14, 4, k.MutedForeground).Margin(0, -4, 0, 0).Clicked() {
				p.query, p.typedAt = "", c.Now()
				in.Focus()
			}
		}
	})
}

func (s *Shell) searchTabButton(c *ui.Context, p *searchState, id, label string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("search-tab-" + id)).PaddingX(12).PaddingY(4).Radius(rounded).Label(label)
	ink := theme.WithAlpha(k.MutedForeground, 0.8)
	switch {
	case p.kind == id:
		b.Background(k.Secondary)
		ink = k.Foreground
	case b.Hovered():
		ink = theme.WithAlpha(k.Foreground, 0.9)
	}
	if b.Clicked() {
		p.kind = id
	}
	b.Children(func() {
		textXS.on(ui.Text(c, strings.ToUpper(label))).LetterSpacing(1.2).TextColor(ink)
	})
}

// searchTab is SearchTab: the active kind's results, or the empty state
// naming the kind that has none. The Tracks tab's rows are the page list's
// own (searchPage); what is left of it here is its empty state.
func (s *Shell) searchTab(c *ui.Context, p *searchState, query string, w float32) {
	switch p.kind {
	case "track":
		s.noResults(c, "tracks", query)
	case "album":
		if len(p.results.albums) == 0 {
			s.noResults(c, "albums", query)
			return
		}
		// The cards carry their own click, hint and menu, as EntityCards'
		// do on the Library's tabs (aria.fm-epux.5).
		s.cardRows(c, "search-albums", w, len(p.results.albums), func(i int) {
			s.albumCard(c, &p.results.albums[i], "")
		})
	case "artist":
		if len(p.results.artists) == 0 {
			s.noResults(c, "artists", query)
			return
		}
		s.cardRows(c, "search-artists", w, len(p.results.artists), func(i int) {
			s.artistCard(c, &p.results.artists[i], "")
		})
	default:
		if len(p.results.playlists) == 0 {
			s.noResults(c, "playlists", query)
			return
		}
		// Ownership arrives with the result (ownedByListener), which the
		// card's menu reads off the owner to offer Edit and Delete.
		s.cardRows(c, "search-playlists", w, len(p.results.playlists), func(i int) {
			s.playlistCard(c, &p.results.playlists[i], "")
		})
	}
}

// playTrack plays one track picked out of the catalog. App.tsx's
// handlePlayTrack sent it alone, with no context; the player refuses that
// on a session with nothing loaded yet, so the palette's play did nothing
// on a fresh launch. With its album known it plays in that album, starting
// at the track (aria.fm-dcvh); App.Play makes the same replay when the
// album isn't.
func (s *Shell) playTrack(uri, albumURI string) {
	req := types.PlayRequest{URIs: []string{uri}}
	if albumURI != "" {
		req = types.PlayRequest{ContextURI: albumURI, OffsetURI: uri}
	}
	s.playURI(uri, func() error { return s.b.Play(req) })
}

// noResults is SearchPage's NoResults.
func (s *Shell) noResults(c *ui.Context, kind, query string) {
	s.emptyState(c, "search-x", thinIcon("search-x", 1.25), 40, "No "+kind+" for "+quoted(query),
		"Try a different spelling, or switch tabs to look in another category.", nil)
}
