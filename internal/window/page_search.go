package window

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

func init() { registerPage("search", (*Shell).searchPage) }

// SearchPage.tsx: a field over its tabs, the results of one backend.Search
// under them. The query debounces; a response that is no longer the
// current query is never shown, which the cache's per-query key gives for
// free.
//
// The first tab is All (page_search_all.go, aria.fm-0hrx.6): the best
// match and some of each kind, from that one search. A kind's own tab is
// its whole list, read on a page at a time as it is scrolled (searchList).

const (
	searchDebounce = 300 * time.Millisecond
	searchPageSize = 20
)

// searchAll is the tab a search lands on: the others are one kind each.
const searchAll = "all"

var searchTabs = [][2]string{{searchAll, "All"}, {"track", "Tracks"}, {"album", "Albums"}, {"artist", "Artists"}, {"playlist", "Playlists"},
	{"show", "Podcasts"}, {"episode", "Episodes"}}

// searchNouns are the kinds as an empty tab names them.
var searchNouns = map[string]string{"track": "tracks", "album": "albums", "artist": "artists", "playlist": "playlists", "show": "podcasts", "episode": "episodes"}

// searchInRows is a kind whose tab lists rows and not cards.
func searchInRows(kind string) bool { return kind == "track" || kind == "episode" }

// searchState is the page's own: what is typed, which tab, and the last
// results that landed — the previous ones stay on screen while a newer
// query is in flight, as they did in the 0.8.x app.
type searchState struct {
	// query is what the field holds, mirrored from its signal as it is
	// typed (aria.fm-gt8g).
	query   string
	focused bool
	// shown is whether Search was the page in front as of the last write:
	// the field takes the focus on each return to it, and refocus asks
	// the field's row for it when the row is made again.
	shown   bool
	refocus bool
	kind    string
	results groupedResults
	have    bool
	// resp and uid are the answer and the listener results was grouped
	// from; resGen counts the answers grouped, which keys what shows them.
	resp   *sdk.SearchResponse
	uid    string
	resGen int
	// loading is v0.8.2's flag: set when a request goes out, and cleared
	// by the answer to the current query or by a query under two characters.
	// A keystroke under a request that is still out leaves it set.
	loading bool
	// typedAt is when the query last changed, which the debounce counts
	// from, and timerAt the typedAt the debounce's timer was set for; sent
	// is the query last asked, and errKey the one already toasted, so a
	// failure says so once, and failed a failure still to be toasted. of
	// is the query the results in hand answer, which is an older one than
	// sent while sent's answer is on its way.
	typedAt time.Time
	timerAt time.Time
	sent    string
	errKey  string
	failed  string
	of      string
	// seed is the nonce of the query last handed over, so the same text can
	// be handed over twice (seedSearch).
	seed int
	// pages is how many pages of a kind's own list its tab has asked for,
	// by kind, and read what it has of them (searchList); another query's
	// answer starts them over. moreErr is the page whose failure was
	// already said.
	pages   map[string]int
	read    map[string]*searchRead
	moreErr string
	// top is the tab the list was last put at its top for: a tab opens at
	// its start, wherever the one before it was scrolled to.
	top string
	// enter is Enter pressed in the field and not acted on yet: it waits
	// for the answer to what was typed when it was pressed (searchDrive);
	// fired counts the times it was acted on.
	enter bool
	fired int
	// items are the list's rows as of the last write, and what they show
	// of a kind's own tab: its results, whether a page of them is on its
	// way, and whether there are more (searchDrive). gap is the space
	// between the rows.
	items       []searchItem
	listed      groupedResults
	loadingMore bool
	more        bool
	gap         float32
	// list is the page's windowed list, for what moves it from outside
	// its rows (a test scrolling it to its end).
	list *ui.ListElement[searchItem, searchItem]
}

// searchItem is one row of the page's list: the head (the field and the
// tabs), a track of the Tracks tab, a line of cards of another kind's
// tab, or the tail, whatever closes the page. It is its own key, so a row
// is made anew when what it shows changes: a line of cards when its count,
// its columns or the answer it shows do, the tail when what it is does.
type searchItem struct {
	part searchPart
	// key is a track's URI, a line's kind, or the tail's name.
	key string
	// i is a track's or a line's place; n is a line's cards, cols its
	// columns; gen the answer a line or the All tail shows.
	i, n, cols, gen int
}

type searchPart uint8

const (
	searchHead searchPart = iota
	searchTrack
	searchLine
	searchEpisode
	searchTail
)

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

// searchSig is what the page shows, in brief: when it changes, the rows
// were built anew and what shows them follows.
type searchSig struct {
	items  int
	gap    float32
	fired  int
	failed string
}

func (s *Shell) searchPage(r route) {
	c := ui.Current()
	p := pageState(s, r, func() *searchState { return &searchState{kind: searchAll, top: searchAll} })
	slot := r.slot()
	// A handed-over query is applied wholesale, keyed on the nonce: the
	// one waiting as the page is made, and any handed over while it shows.
	seed := featureState(s, "searchseed", func() *seedQuery { return &seedQuery{} })
	if seed.n != p.seed {
		p.seed, p.query, p.typedAt = seed.n, seed.q, c.Now()
	}
	query := ui.NewSignal(p.query)
	ui.Watch(bind(s, func() int { return seed.n }), func(n, _ int) {
		if n == p.seed {
			return
		}
		p.seed, p.query, p.typedAt = n, seed.q, c.Now()
		query.Set(seed.q)
		s.touch()
	})

	// The rows are built again after every write, as v0.11 built them on
	// every frame (searchDrive). A change in them is shown by the revision
	// the apply asks for; the first build is in place before anything
	// below reads it. Enter's top result is opened, and a failure toasted,
	// here, where a write may be made.
	first, itemsGen, fired := true, 0, p.fired
	ui.Watch(bind(s, func() searchSig {
		defer s.asking(slot)()
		if s.searchDrive(p) {
			itemsGen++
		}
		return searchSig{items: itemsGen, gap: p.gap, fired: p.fired, failed: p.failed}
	}), func(v, _ searchSig) {
		toast := p.failed
		p.failed = ""
		if first {
			first = false
			if toast != "" {
				c.Post(s.act(func() { s.toast(toast, toastError, "") }))
			}
			return
		}
		if toast != "" {
			s.toast(toast, toastError, "")
		}
		if v.fired != fired {
			fired = v.fired
			if l, ok := s.linkOf(linkQuery(p.query)); ok {
				if l.open != nil {
					l.open()
				}
			} else {
				res := p.results
				s.openTopResult(&res, p.of)
			}
		}
		s.touch()
	})

	// The page is one windowed list (component_tracklist.go, aria.fm-i24e.19.9): the
	// field and the tabs as its first row, then a row for each track of the
	// Tracks tab, or of each line of another kind's cards, then a row
	// holding whatever else the page shows.
	var (
		list  *ui.ListElement[searchItem, searchItem]
		field ui.Element
		// The field takes the focus as the page appears, not each time
		// the list makes its row again after it was scrolled out of the
		// window.
		fresh = true
	)
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		list = ui.List(bind(s, func() []searchItem { return p.items }), func(it searchItem) searchItem { return it },
			func(it searchItem, _ ui.ListRow) {
				switch it.part {
				case searchHead:
					auto := fresh || p.refocus
					fresh, p.refocus = false, false
					field = s.searchHead(p, query, auto)
				case searchTrack:
					if it.i < len(p.listed.tracks) {
						s.searchTrackRow("search", &p.listed.tracks[it.i])
					}
				case searchEpisode:
					if it.i < len(p.listed.episodes) {
						s.searchEpisodeRow("search", p.listed.episodes, it.i)
					}
				case searchLine:
					res, kind, from := p.listed, it.key, it.i*it.cols
					searchCardLine(it.cols, it.n, func(j int) { s.searchCard(&res, kind, from+j) })
				case searchTail:
					s.searchTail(p, it)
				}
			}).
			// Near the end of what is in hand the next page is asked for.
			NearEnd(searchAhead).EndReached(func(int) { s.act(func() { s.searchMore(p) })() }).
			Style(style.Grow(1), style.MinHeight(0), style.Padding(24, 24+scrollGutter, 24, 24), style.Gap(bind(s, func() float32 { return p.gap })))
		p.list = list
	})

	// And on every later return: the page stays built under a detail
	// page, so coming Back to it mounts nothing. The web focuses on each
	// edge of `visible`, which is the route in front being Search. The
	// field's row isn't made while it is scrolled out of the window, so
	// the list goes to its top, and the row takes the focus as it is made
	// again; focusing an input brings it into view. Enter does not outlive
	// the page being left.
	firstShown := true
	ui.Watch(s.when(func() bool { return s.nav.current().kind == "search" }), func(shown, _ bool) {
		if firstShown {
			firstShown = false
			p.shown = shown
			return
		}
		if shown && !p.shown {
			p.refocus = true
			if first, _ := list.Visible(); first > 0 {
				list.ScrollTo(0, 0)
			}
			if field.Valid() {
				p.refocus = false
				field.Focus()
			}
		}
		if !shown {
			p.enter = false
		}
		p.shown = shown
	})
	// A refocus asked for while the field's row is made is done at once;
	// otherwise the row does it as it is made again.
	ui.Watch(bind(s, func() bool { return p.refocus }), func(on, _ bool) {
		if on && field.Valid() {
			p.refocus = false
			field.Focus()
		}
	})
	// Enter does not outlive the page being left, nor does the page
	// being taken down (a reset of the nav) leave it waiting for the next
	// time the page is made.
	ui.OnCleanup(func() { p.enter = false })
	// A tab opens at its top.
	ui.Watch(bind(s, func() string { return p.kind }), func(kind, _ string) {
		if p.top != kind {
			p.top = kind
			list.ScrollTo(0, style.Start)
		}
	})
}

// searchDrive builds the page's rows from what is typed and what has
// landed, and reports whether they changed. It runs after every write, in
// a binding: it starts fetches and writes the page's own state, and leaves
// what it has to say (Enter's top result, a failure) to its caller.
func (s *Shell) searchDrive(p *searchState) (changed bool) {
	trimmed := linkQuery(p.query)
	link, linked := s.linkOf(trimmed)
	loading := false
	if linked {
		// A link is opened, not searched for.
		trimmed = ""
	}
	loading = s.runSearch(p, trimmed)
	// The skeleton is only the first wait: once results are on screen they
	// stay while the next query loads.
	showSkeleton := utf16Len(trimmed) >= 2 && loading && !p.have

	// Enter is for the answer to what is typed, not the one before it: a
	// query typed and entered in one motion opens its own top result when
	// that is in. It waits for nothing else: typing on, leaving the field
	// (which picking a tab does), or a search that fails, and it is
	// dropped. On a kind's own tab the answer has no top result to open.
	// Nor does it outlive the page being left (searchPage).
	switch {
	case !p.enter:
	case linked && p.focused:
		// The page opens it (searchPage), once it is known what it is.
		if link.done {
			p.enter = false
			p.fired++
		}
	case !p.focused || utf16Len(trimmed) < 2:
		p.enter = false
	case p.have && !loading && p.of == trimmed:
		p.enter = false
		if p.kind == searchAll {
			p.fired++
		}
	case !loading && p.sent == trimmed:
		p.enter = false
	}

	var (
		// gap is the space between the rows.
		gap   = float32(listGap)
		items = []searchItem{{part: searchHead}}
		tail  *searchItem
		res   groupedResults
		more  bool
		// The page is 24 in from either side (the list's padding).
		cols        = s.cardColumns(24, cardGap)
		loadingMore bool
	)
	switch {
	case linked:
		tail = &searchItem{key: "link:" + link.sig()}
	case trimmed == "":
		tail = &searchItem{key: "empty"}
	case showSkeleton && (searchInRows(p.kind) || p.kind == searchAll):
		tail = &searchItem{key: "skeleton"}
	case showSkeleton:
		tail = &searchItem{key: "skeleton-grid:" + p.kind, cols: cols}
	case p.have && p.kind == searchAll:
		gap = 0
		tail = &searchItem{key: "all", gen: p.resGen}
	case p.have:
		// What is shown is the answer in hand, and it is that answer's
		// lists the tab reads on in: what is typed since has not been
		// asked yet.
		res, loadingMore, more = s.searchList(p, p.of, p.kind)
		n := res.count(p.kind)
		switch {
		case n == 0:
			tail = &searchItem{key: "none:" + p.kind + ":" + p.of}
		case p.kind == "track":
			for i := range res.tracks {
				items = append(items, searchItem{part: searchTrack, key: res.tracks[i].URI, i: i})
			}
		case p.kind == "episode":
			for i := range res.episodes {
				items = append(items, searchItem{part: searchEpisode, key: res.episodes[i].URI, i: i})
			}
		default:
			// The cards carry their own click, hint and menu, as
			// EntityCards' do on the Library's tabs (aria.fm-epux.5).
			// A line of them is a row of the list, so a long result
			// costs the lines in view.
			gap = cardGap
			for i := 0; i*cols < n; i++ {
				items = append(items, searchItem{part: searchLine, key: p.kind, i: i, n: min(cols, n-i*cols), cols: cols, gen: p.resGen})
			}
		}
		if n > 0 && (more || loadingMore) {
			// Made again as each page lands, so that a tail still in view
			// once a page is in asks for the next (searchTail): keyed by
			// whether a page is on its way, as a provider serving fewer
			// than a page can land one that leaves the count where it was.
			tail = &searchItem{key: "more:" + p.kind, cols: cols, n: n}
			if loadingMore {
				tail.i = 1
			}
		}
	}
	if tail != nil {
		tail.part = searchTail
		items = append(items, *tail)
	}
	p.listed, p.loadingMore, p.more, p.gap = res, loadingMore, more, gap
	if slices.Equal(items, p.items) {
		return false
	}
	p.items = items
	return true
}

// searchMore asks for the next page of a kind's own list, when there is
// one and none is on its way.
func (s *Shell) searchMore(p *searchState) {
	if !p.more || p.loadingMore || p.kind == searchAll {
		return
	}
	if p.pages == nil {
		p.pages = map[string]int{}
	}
	p.pages[p.kind] = max(p.pages[p.kind], 1) + 1
}

// searchTail is the row closing the page: the prompt, a skeleton, All's
// view, the empty line, or the skeleton under a list that goes on.
func (s *Shell) searchTail(p *searchState, it searchItem) {
	kind := p.kind
	switch {
	case strings.HasPrefix(it.key, "link:"):
		s.searchLink(linkQuery(p.query))
	case it.key == "empty":
		s.emptyState("search", thinIcon("search", 1.25), 40, "Search Spotify",
			"Find music and podcasts, or paste a link. Results update as you type.", nil)
	case it.key == "skeleton":
		ui.Column().Key("skeleton").Style(style.Width(style.Fill)).Children(func() { s.skeletonRows(6) })
	case strings.HasPrefix(it.key, "skeleton-grid:"):
		s.skeletonGrid(it.cols, 2*it.cols, kind == "artist")
	case it.key == "all":
		res := p.results
		s.searchAllView(p, &res, p.of)
	case strings.HasPrefix(it.key, "none:"):
		s.noResults(searchNouns[kind], p.of)
	case strings.HasPrefix(it.key, "more:"):
		if searchInRows(kind) {
			s.skeletonRows(2)
		} else {
			s.skeletonGrid(it.cols, it.cols, kind == "artist")
		}
		// The list makes this row only near its end, so being made is
		// the end coming into view: with the end in view and no scroll to
		// come, as on a window taller than what is in hand, the next page
		// is asked for, as v0.11 asked on the frame after one landed.
		ui.Current().Post(s.act(func() { s.searchMore(p) }))
	}
}

// runSearch is the page's debounce and fetch. The timer is set once for
// each change of the query, and its write builds the rows again once the
// debounce is due; the query's own cache key means a response that
// arrives for an older query is never read. A failure is left in p.failed
// for the page to toast.
func (s *Shell) runSearch(p *searchState, trimmed string) (loading bool) {
	c := ui.Current()
	if utf16Len(trimmed) < 2 {
		p.have, p.sent, p.of, p.results, p.loading = false, "", "", groupedResults{}, false
		p.resp = nil
		return false
	}
	if wait := searchDebounce - c.Now().Sub(p.typedAt); wait > 0 && trimmed != p.sent {
		// The web sets its flag inside the timer, so the first skeleton
		// waits out the debounce; a request already out keeps the flag
		// through this one, since only the current query's answer clears it.
		if p.timerAt != p.typedAt {
			p.timerAt = p.typedAt
			c.After(wait, s.act(func() {}))
		}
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
			p.failed = formatError(err, "")
		}
		return false
	}
	if p.of != trimmed {
		// Another query's answer: each kind's own list is read from its
		// start, as its tab comes to need it. Until now the tabs went on
		// reading the lists of the answer they showed.
		s.forgetUnder(searchListKey)
		p.of, p.pages, p.read, p.moreErr = trimmed, nil, nil, ""
	}
	if r != p.resp || uid != p.uid || !p.have {
		p.resp, p.uid, p.resGen = r, uid, p.resGen+1
		p.results, p.have = groupResults(r, uid), true
	}
	return false
}

// searchHead is the list's first row: the title, the field and the tabs.
// It returns the field.
func (s *Shell) searchHead(p *searchState, query *ui.Signal[string], autoFocus bool) (field ui.Element) {
	ui.Column().Style(style.Dynamic(bind(s, func() style.Attr { return style.Margin(0, 0, 24-p.gap, 0) })), style.Width(style.Fill)).Children(func() {
		text2XL.on(ui.Text("Search")).Style(style.FontWeight(300), style.Margin(0, 0, 16, 0))
		field = s.searchField(p, query, autoFocus)
		ui.Row().Style(style.Gap(4), style.Wrap(true), style.Align(style.Center), style.Margin(16, 0, 0, 0)).Children(func() {
			for _, t := range searchTabs {
				s.searchTabButton(p, t[0], t[1])
			}
		})
	})
	return field
}

// searchField is the page's input: the glyph inside it, and the clear ×
// which shows while the field is focused as well as while it holds text.
// The input edits query; what is typed is mirrored into p.query, which
// the search reads (aria.fm-gt8g). It returns the input.
func (s *Shell) searchField(p *searchState, query *ui.Signal[string], autoFocus bool) (field ui.Element) {
	c := ui.Current()
	k := &s.k
	// focus:border-muted-foreground/40, as the Library filter's pill.
	ui.Row().Style(style.Height(38), style.Radius(rounded), style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1),
		style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.FocusWithin(style.BorderColor(theme.WithAlpha(k.MutedForeground, 0.4))),
		style.Padding(0, 12, 0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) })), style.NoShrink(true))
		in := ui.TextInput(query).Placeholder("Artists, albums, tracks, podcasts…")
		in.OnChange(s.act(func() {
			p.query = query.Peek()
			p.typedAt = c.Now()
			p.enter = false
		}))
		in.OnSubmit(s.act(func() {
			p.enter = true
		}))
		field = textSM.on(in.Key("search-query").
			Label("Search").
			Style(style.Grow(1), style.MinWidth(0))).Style(style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0),
			// 1.0's input stands at least 28 tall and its caret with it;
			// v0.11's stood its text-sm line, and so does its caret here
			// (aria.fm-gt8g.23).
			style.MinHeight(0),
			// muted/60 mixed over the field's card, opaque: 1.0 over-inks a
			// translucent placeholder where glyphs overlap, as the Library
			// filter's (aria.fm-gt8g.23).
			style.PlaceholderColor(s.color(func() style.Color { return lerpColor(k.Card, k.MutedForeground, 0.6) })))
		field.OnFocus(func(on bool) {
			s.act(func() { p.focused = on })()
		})
		// autoFocus couldn't do this in the 0.8.x app, where the page
		// never unmounted; here the field is type-ready as the page
		// appears, and as its row is made again on a return to the page
		// (searchPage's refocus).
		if autoFocus {
			field.AutoFocus()
		}
		ui.Show(s.when(func() bool { return p.focused || p.query != "" }), func() {
			// right-2 against the field's own pl-9/pr-9 inset.
			s.glyphPad("clear-search", "x", "Clear search", 14, 4, s.tokenOf(&k.MutedForeground)).Style(style.Margin(0, -4, 0, 0)).OnClick(s.act(func() {
				query.Set("")
				p.query, p.typedAt = "", c.Now()
				field.Focus()
			}))
		})
	})
	return field
}

func (s *Shell) searchTabButton(p *searchState, id, label string) {
	k := &s.k
	on := s.when(func() bool { return p.kind == id })
	ui.ButtonBase().Key("search-tab-"+id).Style(style.Padding(4, 12, 4, 12), style.Radius(rounded),
		style.Background(s.color(func() style.Color {
			if on() {
				return k.Secondary
			}
			return style.Transparent
		}))).Label(label).
		OnClick(s.act(func() {
			p.kind = id
		})).
		Children(func() {
			textXS.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(1.2), style.Dynamic(bind(s, func() style.Attr {
				if on() {
					return style.TextColor(k.Foreground)
				}
				return style.Of(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.GroupHover(style.TextColor(theme.WithAlpha(k.Foreground, 0.9))))
			})))
		}).Group()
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

// noResults is SearchPage's NoResults: the tab's kind had nothing, and
// another may. All has no other tab to send anyone to.
func (s *Shell) noResults(kind, query string) {
	hint := "Try a different spelling, or switch tabs to look in another category."
	if kind == "results" {
		hint = "Try a different spelling."
	}
	s.emptyState("search-x", thinIcon("search-x", 1.25), 40, "No "+kind+" for "+quoted(query), hint, nil)
}
