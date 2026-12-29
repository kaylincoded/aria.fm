package window

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// components/LibraryGrids.tsx and the rest of pages/LibraryPage.tsx: the
// Albums, Artists and Playlists tabs, read from the whole-library caches,
// and the filter that scopes all four (aria.fm-m9v.7.7, aria.fm-epux.5).
//
// A zero-match grid draws nothing and the page owns the empty state.
// Ragged final rows are fine: filter results are never truncated to square
// a grid (design D8).

func init() {
	libraryTabs["albums"] = (*Shell).albumsTab
	libraryTabs["artists"] = (*Shell).artistsTab
	libraryTabs["playlists"] = (*Shell).playlistsTab
}

// libraryGrid is what a grid tab is made for: the items it shows (the
// first's address tells a list read again from the one before), whether
// its cache is in, the query, and the columns, which cardGrid lays out
// once. A change of any remakes the grid; its ScrollState keeps its place
// (aria.fm-gt8g).
type libraryGrid struct {
	n      int
	first  any
	loaded bool
	q      string
	cols   int
}

// gridTab is a grid tab: the tab's items under the filter, as a card grid,
// with what shows while there are none. items reads the tab's cache and
// returns its items and the address of the first, under the tab's name as
// the asker.
func gridTab[T any](s *Shell, name string, q func() string, items func(q string) ([]T, bool), card func(it *T, q string), empty func(loaded bool)) {
	key := bind(s, func() libraryGrid {
		defer s.asking("tab:" + name)()
		f := q()
		its, loaded := items(f)
		g := libraryGrid{n: len(its), loaded: loaded, q: f, cols: s.pageColumns()}
		if len(its) > 0 {
			g.first = &its[0]
		}
		return g
	})
	ui.DynamicOn(key, func(g libraryGrid) {
		defer s.asking("tab:" + name)()
		its, _ := items(g.q)
		grid := s.cardGrid(fixed(len(its)), itoa, func(i int) { card(&its[i], g.q) }, func() {
			if g.q != "" {
				s.noMatches()
				return
			}
			empty(g.loaded)
		}, s.tabList(name))
		// Escape from an empty filter hands the focus here
		// (takeListFocus).
		lists := s.libraryLists()
		lists.grid = grid
		ui.OnCleanup(func() {
			if lists.grid == grid {
				lists.grid = ui.Element{}
			}
		})
		s.takeListFocus()
	})
}

func (s *Shell) albumsTab(q func() string) {
	gridTab(s, "albums", q, func(q string) ([]types.Album, bool) {
		all, loaded := s.savedAlbums()
		if q != "" {
			return pick(all, s.songs.picks["albums"]), loaded
		}
		return all, loaded
	}, s.albumCard, func(loaded bool) {
		if !loaded {
			s.librarySkeleton(false)
			return
		}
		s.emptyState("empty", thinIcon("disc-3", 1.25), 40, "No saved albums",
			"Save an album from its page or right-click menu and it'll show up here.", nil)
	})
}

func (s *Shell) artistsTab(q func() string) {
	gridTab(s, "artists", q, func(q string) ([]types.Artist, bool) {
		all, loaded := s.followedArtists()
		if q != "" {
			return pick(all, s.songs.picks["artists"]), loaded
		}
		return all, loaded
	}, s.artistCard, func(loaded bool) {
		if !loaded {
			s.librarySkeleton(true)
			return
		}
		s.emptyState("empty", thinIcon("mic-2", 1.25), 40, "Not following anyone yet",
			"Follow an artist from their page or right-click menu to see them here.", nil)
	})
}

func (s *Shell) playlistsTab(q func() string) {
	gridTab(s, "playlists", q, func(q string) ([]types.Playlist, bool) {
		_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
		all, loaded := s.userPlaylists()
		if q != "" {
			return pick(all, s.songs.picks["playlists"]), loaded
		}
		return all, loaded
	}, s.playlistCard, func(loaded bool) {
		if !loaded {
			s.librarySkeleton(false)
			return
		}
		s.emptyState("empty", thinIcon("list-music", 1.25), 40, "No playlists",
			"Create one from any track's "+quoted("Add to playlist")+" menu.", nil)
	})
}

// noMatches is LibraryPage's NoMatches: zero matches is a fork, not a dead
// end — the query goes to the catalog Search page so the listener never
// retypes what the library didn't have. It follows the filter's text.
func (s *Shell) noMatches() {
	k := &s.k
	ui.DynamicOn(bind(s, func() string { return strings.TrimSpace(s.songs.filter) }), func(query string) {
		s.emptyState("empty", thinIcon("search-x", 1.25), 40, "Nothing in your library for "+quoted(query),
			"It might still be out there — the catalog is a bigger room.", func() {
				ui.ButtonBase().Key("search-catalog").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull), style.BorderWidth(1),
					style.Background(s.color(func() style.Color { return k.Card })),
					style.Dynamic(bind(s, func() style.Attr {
						return style.Of(style.BorderColor(k.Border), style.Hover(style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))))
					}))).
					Label("Search the catalog instead").
					OnClick(s.act(func() { s.searchCatalog(query) })).
					Children(func() {
						textSM.on(ui.Text("Search the catalog instead")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
					})
			})
	})
}

// searchCatalog is App.tsx's handleSearchCatalog: the Search page takes
// the query and the nav returns to it.
func (s *Shell) searchCatalog(q string) {
	seedSearch(s, q)
	s.nav.reset("search")
}

// The whole-library caches lib/userContext.ts holds, one fetch per kind.
// A failed fetch reads as still loading, as the 0.8.x app's did between
// mounts: it leaves `loaded` false so a later ensure retries. The ensures
// are the 0.8.x app's: each grid's on mount (a tab asks under its own name,
// so picking it again is a new asker to load), the palette's as it opens,
// a track menu's, and the page's own once the first Songs page settles.

func (s *Shell) savedAlbums() ([]types.Album, bool) {
	v, done, err := load(s, "user:albums", func(b Backend) ([]types.Album, error) { return b.GetSavedAlbumsAll() })
	return v, done && err == nil
}

func (s *Shell) followedArtists() ([]types.Artist, bool) {
	v, done, err := load(s, "user:artists", func(b Backend) ([]types.Artist, error) { return b.GetFollowedArtistsAll() })
	return v, done && err == nil
}

func (s *Shell) userPlaylists() ([]types.Playlist, bool) {
	v, done, err := load(s, "user:playlists", func(b Backend) ([]types.Playlist, error) { return b.GetMyPlaylistsAll() })
	return v, done && err == nil
}

// warmLibraryTabs is LibraryPage's effect warming the other tabs' caches
// once the first Songs page has settled, so their fan-out doesn't share a
// rate window with the visible request.
func (s *Shell) warmLibraryTabs() {
	s.savedAlbums()
	s.followedArtists()
	s.userPlaylists()
	// Whether the Podcasts tab shows at all.
	if !slices.Contains(s.libTabPrefs().off, "podcasts") {
		s.savedShows()
		if s.libTabFilled("podcasts") {
			// What else that tab shows, so that it opens whole
			// (aria.fm-0noz).
			s.episodesUnderWay()
			s.savedEpisodes()
		}
	}
}

// tabList is the ScrollState a tab keeps its place in, across the remakes
// of its grid and the tab's coming and going.
func (s *Shell) tabList(name string) *ui.ScrollState {
	if s.songs.grids == nil {
		s.songs.grids = map[string]*ui.ScrollState{}
	}
	st, ok := s.songs.grids[name]
	if !ok {
		st = ui.NewScrollState()
		s.songs.grids[name] = st
	}
	return st
}

// ---- the filter ----

// filterQuery is LibraryPage's filterText → filterQ effect: the trimmed,
// normalized query 120ms after the last keystroke, and the one-shot
// whole-library fetch the pools match against, kicked on first use. The
// pause is the 0.8.x app's: matching the whole library on every keystroke
// is work nobody asked for. It is read in a binding (libraryPage); the
// pause ends in a timer whose revision reads it again (aria.fm-gt8g).
func (s *Shell) filterQuery() string {
	c := ui.Current()
	p := &s.songs
	q := normQuery(strings.TrimSpace(p.filter))
	if q == "" {
		p.filterQ, p.pending = "", ""
		return ""
	}
	// The filter matches against the WHOLE collection, not just the pages
	// the list has streamed.
	if q != p.pending {
		p.pending, p.filterAt = q, c.Now().Add(filterDebounce)
		// ensureAllSavedTracks runs on every change of the text, so a
		// fetch that failed is asked for again by the next keystroke.
		s.retry("user:tracks")
		c.After(filterDebounce, s.act(func() {}))
	}
	_, _, _ = load(s, "user:tracks", func(b Backend) ([]types.SavedTrack, error) { return b.GetSavedTracksAll() })
	if q != p.filterQ {
		if c.Now().Before(p.filterAt) {
			return p.filterQ
		}
		p.filterQ = q
	}
	return p.filterQ
}

// matchPools is LibraryPage's songMatches and gridCounts memos: the Songs
// pool is the paged list unioned with the whole-library cache, minus
// anything the library set has since reported unsaved, and each grid's
// matches are its cache filtered. They are built again only when a pool
// they read has moved.
func (s *Shell) matchPools(q string) {
	p := &s.songs
	albums, _ := s.savedAlbums()
	artists, _ := s.followedArtists()
	lists, _ := s.userPlaylists()
	all, _ := peek[[]types.SavedTrack](s, "user:tracks")
	// Read by the page, not by the filter.
	shows, _ := peek[[]types.Show](s, savedShowsKey)
	var episodes []types.Episode
	if q != "" && len(shows) > 0 {
		episodes, _ = s.savedEpisodes()
	}
	key := matchKey{
		q: q, rev: p.rev, all: len(all), lib: s.lib.rev, built: true,
		albums: len(albums), artists: len(artists), playlists: len(lists),
		shows: len(shows), episodes: len(episodes),
	}
	if p.matchedAt == key {
		return
	}
	p.matchedAt = key
	p.matches, p.picks = nil, map[string][]int{}
	if q == "" {
		return
	}
	seen := map[string]bool{}
	for i := range p.tracks {
		t := &p.tracks[i]
		seen[t.ID] = true
		if saved, known := s.isSaved(libTrack, t.ID); known && !saved {
			continue
		}
		if trackMatches(t, q) {
			p.matches = append(p.matches, t)
		}
	}
	for i := range all {
		t := &all[i].Track
		if seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		if saved, known := s.isSaved(libTrack, t.ID); known && !saved {
			continue
		}
		if trackMatches(t, q) {
			p.matches = append(p.matches, t)
		}
	}
	for i := range albums {
		if albumMatches(&albums[i], q) {
			p.picks["albums"] = append(p.picks["albums"], i)
		}
	}
	for i := range artists {
		if has(artists[i].Name, q) {
			p.picks["artists"] = append(p.picks["artists"], i)
		}
	}
	for i := range lists {
		if has(lists[i].Name, q) {
			p.picks["playlists"] = append(p.picks["playlists"], i)
		}
	}
	for i := range shows {
		if has(shows[i].Name, q) || has(shows[i].Publisher, q) {
			p.picks["podcasts"] = append(p.picks["podcasts"], i)
		}
	}
	for i := range episodes {
		if episodeMatches(&episodes[i], q) {
			p.picks["episodes"] = append(p.picks["episodes"], i)
		}
	}
}

// matchCount is the tabs' dimming cue: how many of a tab's items the
// filter matches.
func (s *Shell) matchCount(tab string) int {
	if tab == "songs" {
		return len(s.songs.matches)
	}
	if tab == "podcasts" {
		return len(s.songs.picks[tab]) + len(s.songs.picks["episodes"])
	}
	return len(s.songs.picks[tab])
}

// trackMatches, albumMatches and has are lib/libraryFilter's. q is already
// normalized, once per keystroke rather than once per row.
func trackMatches(t *types.Track, q string) bool {
	if has(t.Name, q) || has(t.Album.Name, q) {
		return true
	}
	for i := range t.Artists {
		if has(t.Artists[i].Name, q) {
			return true
		}
	}
	return false
}

func albumMatches(a *types.Album, q string) bool {
	if has(a.Name, q) {
		return true
	}
	for i := range a.Artists {
		if has(a.Artists[i].Name, q) {
			return true
		}
	}
	return false
}

func has(hay, q string) bool { return hay != "" && strings.Contains(normQuery(hay), q) }

// pick is the items at idx, which the grids read their matches through.
func pick[T any](all []T, idx []int) []T {
	out := make([]T, 0, len(idx))
	for _, i := range idx {
		out = append(out, all[i])
	}
	return out
}

// ---- the header's subtitle ----

// tabCaption is LibraryPage's: the per-tab subtitle, never empty so the
// header's height stays constant. Counts use the API's total once the
// first page is in, so the number doesn't climb as pages stream; until
// then a plain label holds the line.
func (s *Shell) tabCaption() string {
	switch s.libTab() {
	case "albums":
		if all, loaded := s.savedAlbums(); loaded || len(all) > 0 {
			return plural(len(all), "album")
		}
		return "Saved albums"
	case "artists":
		if all, loaded := s.followedArtists(); loaded || len(all) > 0 {
			return plural(len(all), "artist")
		}
		return "Following"
	case "playlists":
		if all, loaded := s.userPlaylists(); loaded || len(all) > 0 {
			return plural(len(all), "playlist")
		}
		return "Playlists"
	case "podcasts":
		if all, loaded := s.savedShows(); loaded || len(all) > 0 {
			return plural(len(all), "podcast")
		}
		return "Podcasts"
	}
	if s.songs.total > 0 {
		return "Liked Songs · " + plural(s.songs.total, "track")
	}
	return "Liked Songs"
}

// filterCaption is the subtitle while the filter is live: the result
// quantity, shown exactly once, scoped to the active tab. No per-tab
// counts anywhere else — the tabs carry the non-numeric dim instead
// (design D3, revised 2026-07-11).
func (s *Shell) filterCaption() string {
	matches := s.matchCount(s.libTab())
	of := func(total int, noun string) string {
		if total > 0 {
			return comma(matches) + " of " + comma(total) + " " + noun
		}
		return comma(matches) + " matches"
	}
	switch s.libTab() {
	case "albums":
		all, _ := s.savedAlbums()
		return of(len(all), "albums")
	case "artists":
		all, _ := s.followedArtists()
		return of(len(all), "artists")
	case "playlists":
		all, _ := s.userPlaylists()
		return of(len(all), "playlists")
	case "podcasts":
		// Podcasts and saved episodes are matched together.
		return of(0, "")
	}
	return of(s.songs.total, "tracks")
}

// ---- hints ----

// entityHints is lib/hints.ts: the partial entities a card hands to the
// detail page it opens, so that page can paint its header before its own
// fetch lands. Kept apart from the loaded payloads so a partial is never
// served where the full shape is needed.
type entityHints struct {
	albums    map[string]*types.Album
	artists   map[string]*types.Artist
	playlists map[string]*types.Playlist
	shows     map[string]*types.Show
	episodes  map[string]*types.Episode
	// order is insertion order per kind, for the caps below.
	order map[string][]string
}

// The caps lib/hints.ts sets.
const (
	albumHintCap    = 100
	artistHintCap   = 100
	playlistHintCap = 60
)

func (s *Shell) hints() *entityHints {
	return featureState(s, "hints", func() *entityHints {
		return &entityHints{
			albums:    map[string]*types.Album{},
			artists:   map[string]*types.Artist{},
			playlists: map[string]*types.Playlist{},
			shows:     map[string]*types.Show{},
			episodes:  map[string]*types.Episode{},
			order:     map[string][]string{},
		}
	})
}

func (s *Shell) hintAlbum(a *types.Album) {
	h := s.hints()
	cp := *a
	h.albums[a.ID] = &cp
	h.trim("album", a.ID, albumHintCap, func(id string) { delete(h.albums, id) })
}

func (s *Shell) hintArtist(a *types.Artist) {
	h := s.hints()
	cp := *a
	h.artists[a.ID] = &cp
	h.trim("artist", a.ID, artistHintCap, func(id string) { delete(h.artists, id) })
}

func (s *Shell) hintPlaylist(p *types.Playlist) {
	h := s.hints()
	cp := *p
	h.playlists[p.ID] = &cp
	h.trim("playlist", p.ID, playlistHintCap, func(id string) { delete(h.playlists, id) })
}

// peekHintAlbum and the rest are what a detail page reads before its fetch
// lands; nil means nothing was handed over.
func (s *Shell) peekHintAlbum(id string) *types.Album       { return s.hints().albums[id] }
func (s *Shell) peekHintArtist(id string) *types.Artist     { return s.hints().artists[id] }
func (s *Shell) peekHintPlaylist(id string) *types.Playlist { return s.hints().playlists[id] }

func (h *entityHints) trim(kind, id string, limit int, drop func(string)) {
	ids := h.order[kind]
	for i, held := range ids {
		if held == id {
			ids = append(ids[:i], ids[i+1:]...)
			break
		}
	}
	ids = append(ids, id)
	for len(ids) > limit {
		drop(ids[0])
		ids = ids[1:]
	}
	h.order[kind] = ids
}

// librarySkeleton is a tab's SkeletonGrid: two whole rows of placeholder
// cards, as many to a row as the tab's grid has (aria.fm-0hrx.34).
func (s *Shell) librarySkeleton(round bool) {
	cols := s.pageColumns()
	s.skeletonGrid(cols, 2*cols, round)
}
