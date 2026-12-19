package window

import (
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

var searchTabs = [][2]string{{searchAll, "All"}, {"track", "Tracks"}, {"album", "Albums"}, {"artist", "Artists"}, {"playlist", "Playlists"}}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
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
	// from; sent is the query last asked, and errKey the one already
	// toasted, so a failure says so once. of is the query the results in
	// hand answer, which is an older one than sent while sent's answer is
	// on its way.
	typedAt time.Time
	sent    string
	errKey  string
	of      string
	// seed is the nonce of the query last handed over, so the same text can
	// be handed over twice (seedSearch).
	seed int
	// list is the page's place among its rows.
	list ui.ListState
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
	// for the answer to what was typed when it was pressed (searchPage).
	// frame is the last frame the page was drawn in.
	enter bool
	frame uint64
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

func (s *Shell) searchPage(r route, w float32) {
	c := ui.Current()
	p := pageState(s, r, func() *searchState { return &searchState{kind: searchAll, top: searchAll} })
	// A handed-over query is applied wholesale, keyed on the nonce.
	if seed := featureState(s, "searchseed", func() *seedQuery { return &seedQuery{} }); seed.n != p.seed {
		p.seed, p.query, p.typedAt = seed.n, seed.q, c.Now()
	}
	trimmed := strings.TrimSpace(p.query)
	loading := s.runSearch(p, trimmed)
	// The skeleton is only the first wait: once results are on screen they
	// stay while the next query loads.
	showSkeleton := utf16Len(trimmed) >= 2 && loading && !p.have

	// The page is one windowed list (component_tracklist.go, aria.fm-i24e.19.9): the
	// field and the tabs as its first row, then a row for each track of the
	// Tracks tab, or one row holding whatever else the page shows.
	page := ui.Column().Style(style.Grow(1), style.MinHeight(0))
	// The field takes the focus as the page appears, not each time the
	// list builds its row again after it was scrolled out of the window.
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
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
	// A tab opens at its top.
	moved := false
	if p.top != p.kind {
		p.top, moved = p.kind, true
		p.list.ScrollTo(0, style.Start)
	}
	// Enter is for the answer to what is typed, not the one before it: a
	// query typed and entered in one motion opens its own top result when
	// that is in. It waits for nothing else: typing on, leaving the field
	// (which picking a tab does), or a search that fails, and it is
	// dropped. On a kind's own tab the answer has no top result to open.
	// Nor does it outlive the page being left, which is a frame the page
	// was not drawn in.
	away := p.frame+1 < s.frame
	p.frame = s.frame
	enter := false
	switch {
	case !p.enter:
	case away || !p.focused || utf16Len(trimmed) < 2:
		p.enter = false
	case p.have && !loading && p.of == trimmed:
		enter, p.enter = true, false
	case !loading && p.sent == trimmed:
		p.enter = false
	}

	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	var (
		// rows is how many rows the list has after its head, gap the
		// space between them, and row what builds one.
		rows int
		gap  = float32(listGap)
		key  = func(int) string { return p.kind }
		row  func(i int)
		tail func()
	)
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case trimmed == "":
		tail = func() {
			s.emptyState("search", thinIcon("search", 1.25), 40, "Search Spotify",
				"Find tracks, albums, artists, or playlists. Results update as you type.", nil)
		}
	case showSkeleton && (p.kind == "track" || p.kind == searchAll):
		tail = func() {
			ui.Column().Key("skeleton").Style(style.Width(style.Fill)).Children(func() { s.skeletonRows(6) })
		}
	case showSkeleton:
		cols := s.cardColumns(w, 24, cardGap)
		tail = func() { s.skeletonGrid(cols, 2*cols, p.kind == "artist") }
	case p.have && p.kind == searchAll:
		res := p.results
		if enter {
			s.openTopResult(&res, p.of)
		}
		gap = 0
		tail = func() { s.searchAllView(p, &res, p.of, w) }
	case p.have:
		// What is shown is the answer in hand, and it is that answer's
		// lists the tab reads on in: what is typed since has not been
		// asked yet.
		of := p.of
		res, loadingMore, more := s.searchList(p, of, p.kind)
		n := res.count(p.kind)
		// The page is 24 in from either side (headedList's padding below).
		cols := s.cardColumns(w, 24, cardGap)
		switch {
		case n == 0:
			kind := p.kind
			tail = func() { s.noResults(kind+"s", of) }
		case p.kind == "track":
			tracks := res.tracks
			rows = n
			key = func(i int) string { return tracks[i].URI }
			row = func(i int) {
				t := &tracks[i]
				s.trackRow("search", t, trackRowOpts{
					current:      cur == t.URI,
					playing:      cur == t.URI && s.st.playing,
					pending:      s.pendingPlayURI == t.URI,
					onPlay:       func(uri string) { s.playTrack(uri, t.Album.URI) },
					onAddToQueue: s.addToQueue,
				}, w)
			}
		default:
			// The cards carry their own click, hint and menu, as
			// EntityCards' do on the Library's tabs (aria.fm-epux.5).
			// A line of them is a row of the list, so a long result
			// costs the lines in view.
			kind := p.kind
			rows, gap = (n+cols-1)/cols, cardGap
			row = func(i int) {
				from := i * cols
				searchCardLine(cols, min(cols, n-from), func(j int) { s.searchCard(&res, kind, from+j) })
			}
		}
		// Near the end of what is in hand the next page is asked for.
		// Not in the frame that puts the list at its top: where it stood
		// until now was another tab's place.
		if _, last := p.list.Visible(); n > 0 && more && !loadingMore && !moved && last >= rows-searchAhead {
			if p.pages == nil {
				p.pages = map[string]int{}
			}
			p.pages[p.kind] = max(p.pages[p.kind], 1) + 1
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		if n > 0 && (more || loadingMore) {
			if p.kind == "track" {
				tail = func() { s.skeletonRows(2) }
			} else {
				round := p.kind == "artist"
				tail = func() { s.skeletonGrid(cols, cols, round) }
			}
		}
	}
	head := func() {
		ui.Column().Style(style.Margin(0, 0, 24-gap, 0), style.Width(style.Fill)).Children(func() {
			text2XL.on(ui.Text("Search")).Style(style.FontWeight(300), style.Margin(0, 0, 16, 0))
			s.searchField(p, autoFocus)
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Margin(16, 0, 0, 0)).Children(func() {
				for _, t := range searchTabs {
					s.searchTabButton(p, t[0], t[1])
				}
			})
		})
	}
	page.Children(func() {
		s.headedList(&p.list, rows, key, head, row, tail).
			Style(style.Grow(1), style.MinHeight(0), style.Padding(24, 24+scrollGutter, 24, 24), style.Gap(gap))
	})
}

// runSearch is the page's debounce and fetch. The timer is the frame clock:
// the frame the debounce comes due is asked for, and the query's own cache
// key means a response that arrives for an older query is never read.
func (s *Shell) runSearch(p *searchState, trimmed string) (loading bool) {
	c := ui.Current()
	if utf16Len(trimmed) < 2 {
		p.have, p.sent, p.of, p.results, p.loading = false, "", "", groupedResults{}, false
		return false
	}
	if wait := searchDebounce - c.Now().Sub(p.typedAt); wait > 0 && trimmed != p.sent {
		// The web sets its flag inside the timer, so the first skeleton
		// waits out the debounce; a request already out keeps the flag
		// through this one, since only the current query's answer clears it.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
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
	if p.of != trimmed {
		// Another query's answer: each kind's own list is read from its
		// start, as its tab comes to need it. Until now the tabs went on
		// reading the lists of the answer they showed.
		s.forgetUnder(searchListKey)
		p.of, p.pages, p.read, p.moreErr = trimmed, nil, nil, ""
	}
	p.results, p.have = groupResults(r, uid), true
	return false
}

// searchField is the page's input: the glyph inside it, and the clear ×
// which shows while the field is focused as well as while it holds text.
func (s *Shell) searchField(p *searchState, autoFocus bool) {
	c := ui.Current(
	// focus:border-muted-foreground/40, as the Library filter's pill.
	)
	k := &s.k

	border := k.Border
	if p.focused {
		border = theme.WithAlpha(k.MutedForeground, 0.4)
	}
	// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(38), style.Radius(rounded), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(border), style.Padding(0, 12, 0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.8)), style.NoShrink(true))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.query in a *ui.Signal and pass it
		in := textSM.on(ui.TextInput(&p.query).
			Placeholder("Artists, albums, tracks, playlists…").Key("search-query").
			Label("Search").
			Style(style.Grow(1), style.MinWidth(0))).Style(style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0))
		// autoFocus couldn't do this in the 0.8.x app, where the page
		// never unmounted; here the page is built afresh on every return
		// to the tab, so the field is type-ready as it appears.
		if autoFocus {
			in.AutoFocus()
		}
		// And on every later return (searchPage's refocus).
		if p.refocus {
			p.refocus = false
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if in.Changed() {
			p.typedAt = c.Now()
			p.enter = false
		}
		// TODO(mygo 1.0): this handler changes p.enter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		in.OnSubmit(func() {
			p.enter = true
		})
		if f := in.Focused(); f != p.focused {
			// The border above was drawn for the frame before.
			p.focused = f
			// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
			c.AnimationFrame()
		}
		if p.focused || p.query != "" {
			// right-2 against the field's own pl-9/pr-9 inset.
			// TODO(mygo 1.0): this handler changes p.query, p.typedAt, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.glyphPad("clear-search", "x", "Clear search", 14, 4, k.MutedForeground).Style(style.Margin(0, -4, 0, 0)).OnClick(func() {
				p.query, p.typedAt = "", c.Now()
				in.Focus()
			})
		}
	})
}

func (s *Shell) searchTabButton(p *searchState, id, label string) {
	k := &s.k
	b := ui.ButtonBase().Key("search-tab-"+id).Style(style.Padding(4, 12, 4, 12), style.Radius(rounded)).Label(label)
	ink := theme.WithAlpha(k.MutedForeground, 0.8)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case p.kind == id:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.Secondary)
		ink = k.Foreground
	case b.Hovered():
		ink = theme.WithAlpha(k.Foreground, 0.9)
	}
	// TODO(mygo 1.0): this handler changes p.kind, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		p.kind = id
	})
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(strings.ToUpper(label))).Style(style.LetterSpacing(1.2), style.TextColor(ink))
	})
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
