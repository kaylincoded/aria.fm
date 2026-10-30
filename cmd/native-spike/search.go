package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

func init() { registerPage("search", (*shell).searchPage) }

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
// results that landed — kept while a newer query is in flight, as the
// frontend keeps the previous ones on screen.
type searchState struct {
	query   string
	focused bool
	kind    string
	results groupedResults
	have    bool
	// typedAt is when the query last changed, which the debounce counts
	// from; sent is the query the results came from, and errKey the one
	// already toasted, so a failure says so once.
	typedAt time.Time
	sent    string
	errKey  string
	// seed is the nonce of the query last handed over, so the same text can
	// be handed over twice (searchSeed).
	seed int
}

// searchSeed is App.tsx's: a query carried to the Search page from
// elsewhere — the palette's "See all results", the Library filter's "Search
// the catalog instead". The nonce distinguishes repeat hand-offs of the
// same text.
type searchSeed struct {
	q string
	n int
}

// seeAllResults is handleSearchCatalog: carry the query over, then go to the
// Search page, dropping every detail page.
func (s *shell) seeAllResults(q string) {
	seed := featureState(s, "searchseed", func() *searchSeed { return &searchSeed{} })
	seed.q, seed.n = q, seed.n+1
	s.lyricsOpen = false
	s.nav.reset("search")
}

func (s *shell) searchPage(c *ui.Context, r route, w float32) {
	k := &s.k
	p := pageState(s, r, func() *searchState { return &searchState{kind: "track"} })
	// A handed-over query is applied wholesale, keyed on the nonce.
	if seed := featureState(s, "searchseed", func() *searchSeed { return &searchSeed{} }); seed.n != p.seed {
		p.seed, p.query, p.typedAt = seed.n, seed.q, c.Now()
	}
	trimmed := strings.TrimSpace(p.query)
	loading := s.runSearch(c, p, trimmed)
	// The skeleton is only the first wait: once results are on screen they
	// stay while the next query loads.
	showSkeleton := len(trimmed) >= 2 && loading && !p.have

	ui.Scroll(c).Grow(1).PaddingX(24).PaddingY(24).Children(func() {
		ui.Column(c).Margin(0, 0, 24, 0).Children(func() {
			ui.Text(c, "Search").FontSize(text2XL).FontWeight(300).Margin(0, 0, 16, 0)
			s.searchField(c, p)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Margin(16, 0, 0, 0).Children(func() {
				for _, t := range searchTabs {
					s.searchTabButton(c, p, t[0], t[1])
				}
			})
		})
		switch {
		case trimmed == "":
			s.emptyState(c, "search", "Search Spotify",
				"Find tracks, albums, artists, or playlists. Results update as you type.")
		case showSkeleton && p.kind == "track":
			s.skeletonRows(c, 6)
		case showSkeleton:
			s.skeletonGrid(c, 10, p.kind == "artist", w)
		case p.have:
			s.searchTab(c, p, trimmed, w)
		}
	})
	_ = k
}

// runSearch is the page's debounce and fetch. The timer is the frame clock:
// the frame the debounce comes due is asked for, and the query's own cache
// key means a response that arrives for an older query is never read.
func (s *shell) runSearch(c *ui.Context, p *searchState, trimmed string) (loading bool) {
	if len(trimmed) < 2 {
		p.have, p.sent, p.results = false, "", groupedResults{}
		return false
	}
	if wait := searchDebounce - c.Now().Sub(p.typedAt); wait > 0 && trimmed != p.sent {
		// Not loading yet: the web sets that flag inside the timer, so the
		// skeleton waits out the debounce as well.
		c.After(wait)
		return false
	}
	p.sent = trimmed
	uid, _ := peek[string](s, "user:id")
	load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	key := "search:" + itoa(searchPageSize) + ":" + trimmed
	r, done, err := load(s, key, func(b Backend) (*sdk.SearchResponse, error) {
		return b.Search(trimmed, searchKinds, searchPageSize, 0)
	})
	if !done {
		return true
	}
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
func (s *shell) searchField(c *ui.Context, p *searchState) {
	k := &s.k
	ui.Row(c).Height(38).Radius(rounded).Background(k.card).BorderWidth(1).BorderColor(k.border).
		PaddingX(12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon("search")).FontSize(16).TextColor(withAlpha(k.mutedForeground, 0.8)).Shrink(0)
		in := ui.TextInput(c.Key("search-query"), &p.query).
			Placeholder("Artists, albums, tracks, playlists…").Label("Search").
			Grow(1).MinWidth(0).FontSize(textSM).Background(ui.Color{}).BorderWidth(0).Padding(0).
			// autoFocus can't do this on the web, where the page never
			// unmounts; here the page is built afresh on every return to the
			// tab, so the field is type-ready as it appears.
			AutoFocus()
		if in.Changed() {
			p.typedAt = c.Now()
		}
		p.focused = in.Focused()
		if p.focused || p.query != "" {
			// right-2 against the field's own pl-9/pr-9 inset.
			if s.glyphPad(c, "clear-search", "x", "Clear search", 14, 4, k.mutedForeground).Margin(0, -4, 0, 0).Clicked() {
				p.query, p.typedAt = "", c.Now()
				in.Focus()
			}
		}
	})
}

func (s *shell) searchTabButton(c *ui.Context, p *searchState, id, label string) {
	k := &s.k
	b := ui.ButtonBase(c.Key("search-tab-" + id)).PaddingX(12).PaddingY(4).Radius(rounded).Label(label).Cursor(ui.CursorPointer)
	ink := withAlpha(k.mutedForeground, 0.8)
	switch {
	case p.kind == id:
		b.Background(k.secondary)
		ink = k.foreground
	case b.Hovered():
		ink = withAlpha(k.foreground, 0.9)
	}
	if b.Clicked() {
		p.kind = id
	}
	b.Children(func() {
		ui.Text(c, strings.ToUpper(label)).FontSize(textXS).LetterSpacing(1.2).TextColor(ink)
	})
}

// searchTab is SearchTab: the active kind's results, or the empty state
// naming the kind that has none.
func (s *shell) searchTab(c *ui.Context, p *searchState, query string, w float32) {
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	switch p.kind {
	case "track":
		if len(p.results.tracks) == 0 {
			s.noResults(c, "tracks", query)
			return
		}
		ui.Column(c).Gap(2).Children(func() {
			for i := range p.results.tracks {
				t := &p.results.tracks[i]
				s.trackRow(c, "search-"+t.URI, t, trackRowOpts{
					current:      cur == t.URI,
					playing:      cur == t.URI && s.st.playing,
					pending:      s.pendingPlayURI == t.URI,
					onPlay:       s.playTrack,
					onAddToQueue: s.addToQueue,
				}, w)
			}
		})
	case "album":
		if len(p.results.albums) == 0 {
			s.noResults(c, "albums", query)
			return
		}
		s.grid(c, "search-albums", w, func() {
			for i := range p.results.albums {
				a := &p.results.albums[i]
				s.albumCard(c, "al-"+a.ID, a, cardOpts{
					onClick: func() { s.navAlbum(a.ID) },
					menu:    func() []menuItem { return s.albumMenu(a) },
				})
			}
		})
	case "artist":
		if len(p.results.artists) == 0 {
			s.noResults(c, "artists", query)
			return
		}
		s.grid(c, "search-artists", w, func() {
			for i := range p.results.artists {
				a := &p.results.artists[i]
				s.artistCard(c, "ar-"+a.ID, a, cardOpts{
					onClick: func() { s.navArtist(a.ID) },
					menu:    func() []menuItem { return s.artistMenu(a) },
				})
			}
		})
	default:
		if len(p.results.playlists) == 0 {
			s.noResults(c, "playlists", query)
			return
		}
		s.grid(c, "search-playlists", w, func() {
			for i := range p.results.playlists {
				pl := &p.results.playlists[i]
				s.playlistCard(c, "pl-"+pl.ID, pl, cardOpts{
					onClick: func() { s.navPlaylist(pl.ID) },
					// Ownership arrives with the result (ownedByListener), and
					// playlistMenu reads it off the owner. Edit and delete
					// open playlistOps' dialogs, which the playlist track
					// draws (aria.fm-epux.2); until those exist an owned
					// playlist shows the rest of its menu.
					menu: func() []menuItem { return s.playlistMenu(pl, nil, nil) },
				})
			}
		})
	}
}

// playTrack is App.tsx's handlePlayTrack: one track, no context.
func (s *shell) playTrack(uri string) {
	s.playURI(uri, func() error { return s.b.Play(types.PlayRequest{URIs: []string{uri}}) })
}

// noResults is SearchPage's NoResults.
func (s *shell) noResults(c *ui.Context, kind, query string) {
	s.emptyState(c, "search-x", "No "+kind+" for “"+query+"”",
		"Try a different spelling, or switch tabs to look in another category.")
}

// emptyState is EmptyState.tsx: the glyph, the line and the hint under it,
// centered.
func (s *shell) emptyState(c *ui.Context, glyph, title, hint string) {
	k := &s.k
	ui.Column(c).PaddingX(24).PaddingY(64).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if glyph != "" {
			ui.Icon(c, thinIcon(glyph)).FontSize(40).TextColor(withAlpha(k.mutedForeground, 0.4))
		}
		ui.Text(c, title).FontSize(textSM).TextAlign(ui.Center).TextColor(withAlpha(k.foreground, 0.8))
		if hint != "" {
			ui.Text(c, hint).FontSize(textXS).TextAlign(ui.Center).MaxWidth(384).LineHeight(1.625).
				TextColor(withAlpha(k.mutedForeground, 0.6))
		}
	})
}

// thinIcon is a lucide glyph drawn at strokeWidth 1.25, the weight the
// empty states give their 40px glyph; icons.go bakes 2 into the shared ones.
func thinIcon(name string) *ui.SVG {
	if svg, ok := thinIcons[name]; ok {
		return svg
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round">` + lucideGen[name] + `</svg>`))
	thinIcons[name] = svg
	return svg
}

var thinIcons = map[string]*ui.SVG{}

// skeletonGrid is Skeleton.tsx's: placeholder cards in the results grid's
// own shape, so nothing jumps when the real ones land.
func (s *shell) skeletonGrid(c *ui.Context, n int, round bool, w float32) {
	k := &s.k
	radius := float32(rounded)
	if round {
		radius = roundFull
	}
	s.grid(c, "skeleton", w, func() {
		for i := range n {
			ui.Column(c).Key(i).Children(func() {
				ui.Box(c).AspectRatio(1).Radius(radius).Background(k.secondary).
					Shadow(0, 10, 15, -3, ui.RGBA(0, 0, 0, 0.1))
				ui.Box(c).Height(12).WidthPercent(75).Radius(rounded).Background(k.secondary).Margin(8, 0, 0, 0)
				ui.Box(c).Height(10).WidthPercent(50).Radius(rounded).Background(withAlpha(k.secondary, 0.6)).Margin(6, 0, 0, 0)
			})
		}
	})
}
