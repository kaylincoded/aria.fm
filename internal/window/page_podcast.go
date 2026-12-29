package window

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() {
	registerPage("show", (*Shell).showPageView)
	registerPage("episode", (*Shell).episodePage)
}

// The podcast page and an episode's (aria.fm-4ppe.3). They are the album page's shape: a hero over the cover, and what follows in
// panels over the backdrop.

// showPageSize is how many episodes are read at a time.
const showPageSize = 50

// showPage reads one page of a podcast's episodes, newest first.
func (s *Shell) showPage(id string, offset, limit int) (*types.EpisodesPage, bool, error) {
	return load(s, "show-episodes:"+id+":"+itoa(offset)+":"+itoa(limit), func(b Backend) (*types.EpisodesPage, error) {
		return b.GetShowEpisodes(id, limit, offset)
	})
}

// loadShow reads a podcast.
func (s *Shell) loadShow(id string) (*types.Show, bool, error) {
	return load(s, "show:"+id, func(b Backend) (*types.Show, error) { return b.GetShow(id) })
}

// showMissing is why there may be no podcast at an address: the service has
// more than podcasts under the same ones.
const showMissing = "It may have been removed, or it's something aria.fm can't play."

// showGone is the page at an address with no podcast.
func (s *Shell) showGone(id string) {
	ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(func() {
		s.emptyState("error", nil, 0, "No podcast here.", showMissing, func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				s.faultButton("fault-back", "Back", s.nav.back)
				s.faultButton("fault-out", "Open in Spotify", func() { openLink(showURL(id)) })
			})
		})
	})
}

// Which of a podcast's episodes its page lists.
const (
	showEvery     = "all"
	showUnplayed  = "unplayed"
	showInProcess = "progress"
)

// showState is a podcast page's own.
type showState struct {
	scroll *ui.ScrollState
	view   ui.Rect
	about  bool
	open   bool // the notes shown whole where there is one column
	// which, oldest and filter choose and order the episodes; box is the
	// filter's input.
	which  string
	oldest bool
	filter string
	box    ui.Element
	// pages is how many pages the list was scrolled to.
	pages int
	// eps are the pages put together, in the order they are listed, and
	// from the answers they were put together of: a row is made for an
	// episode's address, so they are put together once.
	eps  []types.Episode
	from []any
}

func newShowState() *showState {
	return &showState{scroll: ui.NewScrollState(), which: showEvery, pages: 1}
}

// showData is what the podcast's page shows as of a revision.
type showData struct {
	show         *types.Show
	done, hinted bool
	err          error
	total        int
	eps          []*types.Episode
	loading      bool
	epsErr       error
	more         bool
	// next is what the hero's button plays, resume whether it goes on in
	// it, nil while that is not known or there is nothing to play.
	next   *types.Episode
	resume bool
	notes  notes
	hero   string
}

func (s *Shell) showPageView(r route) {
	st := pageState(s, r, newShowState)
	dm := ui.NewMemoFunc(bind(s, func() *showData { return s.showData(r, st) }), func(a, b *showData) bool { return false })
	data := dm.Get
	s.podcastBackdrop(r, func() string { return data().hero })
	ui.DynamicOn(func() detailPhase {
		d := data()
		switch {
		case d.show != nil:
			return detailLoaded
		case d.done:
			return detailFailed
		}
		return detailLoading
	}, func(ph detailPhase) {
		if d := dm.Peek(); ph == detailFailed && faultOf(d.err) == faultMissing {
			s.showGone(r.id)
			return
		}
		if s.podcastPhase(ph, dm.Peek().err, func() { s.refreshShow(r.id) }) {
			s.showBody(r, st, dm)
		}
	})
}

// podcastBackdrop keeps the page's hero the picture at url.
func (s *Shell) podcastBackdrop(r route, url func() string) {
	ui.Watch(url, func(u, _ string) {
		s.art.get(u)
		s.registerHero(r.key(), u)
		s.touch()
	})
}

// podcastPhase draws a page that has nothing to show yet, or cannot be
// shown, and reports whether there is a page to draw.
func (s *Shell) podcastPhase(ph detailPhase, err error, retry func()) bool {
	switch ph {
	case detailLoading:
		ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(s.detailSkeleton)
	case detailFailed:
		ui.ScrollView().Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(func() { s.pageFault(err, s.act(retry)) })
	default:
		return true
	}
	return false
}

// openShowAbout opens a podcast's page on its About tab, from the top, as
// openArtistAbout does an artist's.
func (s *Shell) openShowAbout(p *types.Show) {
	s.openShow(p)
	st := pageState(s, s.nav.current(), newShowState)
	st.about = true
	st.scroll.ScrollTo(0, 0)
	if !s.docked() {
		s.showPanel("")
	}
}

// refreshShow reads a podcast and its episodes again.
func (s *Shell) refreshShow(id string) {
	s.forget("show:" + id)
	s.forget("show-newest:" + id)
	s.forgetUnder("show-episodes:" + id + ":")
	s.forgetUnder("show-locked:" + id + ":")
}

func (s *Shell) showData(r route, st *showState) *showData {
	defer s.asking(r.slot())()
	d := &showData{}
	d.show, d.done, d.err = s.loadShow(r.id)
	if d.show == nil && !d.done {
		if h := s.hints().shows[r.id]; h != nil {
			d.show, d.hinted = h, true
		}
	}
	// Asked with the podcast and not after it.
	first, firstDone, firstErr := s.showPage(r.id, 0, showPageSize)
	if d.show == nil {
		return d
	}
	d.hero = artURL(d.show.Images, "large")
	d.notes = parseNotes(d.show.Description)
	d.total = d.show.TotalEpisodes
	if first != nil {
		d.total = first.Total
	}
	if d.loading, d.epsErr = !firstDone, firstErr; first == nil {
		return d
	}
	s.showEpisodes(r.id, st, d)
	s.showNext(d)
	return d
}

// showEpisodes puts the pages in hand together and picks what is listed.
// The service gives the newest first, so the oldest first is read from the
// end. While a filter leaves the list short, it goes on reading.
func (s *Shell) showEpisodes(id string, st *showState, d *showData) {
	q := normQuery(strings.TrimSpace(st.filter))
	picking := q != "" || st.which != showEvery
	var from []any
	var pages []*types.EpisodesPage
	have := 0
	read := func() bool {
		n := len(pages)
		off, limit := n*showPageSize, showPageSize
		if st.oldest {
			end := d.total - n*showPageSize
			off = max(0, end-showPageSize)
			limit = end - off
		}
		p, done, err := s.showPage(id, off, limit)
		if !done || p == nil {
			d.loading, d.epsErr = !done, err
			return false
		}
		locked, _, _ := load(s, "show-locked:"+id+":"+itoa(off)+":"+itoa(limit), func(b Backend) ([]string, error) { return b.GetLockedEpisodes(id, limit, off) })
		pages = append(pages, p)
		from = append(from, p, strings.Join(locked, ","))
		have += limit
		return true
	}
	from = append(from, st.oldest)
	put := func() {
		if slices.Equal(from, st.from) {
			return
		}
		st.from = slices.Clone(from)
		st.eps = nil
		for i, p := range pages {
			closed := strings.Split(from[2+2*i].(string), ",")
			items := slices.Clone(p.Items)
			if st.oldest {
				slices.Reverse(items)
			}
			for _, e := range items {
				if e.ID == "" {
					continue
				}
				e.Show = d.show
				if slices.Contains(closed, e.ID) {
					no := false
					e.IsPlayable, e.Restrictions = &no, &types.Restrictions{Reason: types.PaymentRequired}
				}
				st.eps = append(st.eps, e)
			}
		}
	}
	pick := func() {
		d.eps = d.eps[:0]
		for i := range st.eps {
			e := &st.eps[i]
			at := s.placeOf(e)
			if st.which == showUnplayed && (at.played || at.ms > 0) || st.which == showInProcess && (at.played || at.ms == 0) {
				continue
			}
			if q != "" && !has(e.Name, q) && !has(e.Description, q) {
				continue
			}
			d.eps = append(d.eps, e)
		}
	}
	for have < d.total || len(pages) == 0 {
		if len(pages) >= st.pages {
			if !picking {
				break
			}
			put()
			pick()
			if len(d.eps) >= st.pages*showPageSize/2 {
				break
			}
		}
		if !read() {
			break
		}
		if d.total == 0 {
			break
		}
	}
	put()
	pick()
	d.more = have < d.total && !d.loading && d.epsErr == nil
}

// showNext is what the hero's button plays: the episode of this podcast in
// the player, the one last left unfinished, or the newest the listener can
// play.
func (s *Shell) showNext(d *showData) {
	if t := s.st.track; t != nil && t.IsEpisode() && t.Album.ID == d.show.ID {
		e := types.EpisodeOf(t)
		e.Show = d.show
		d.next, d.resume = &e, true
		return
	}
	under, _ := s.episodesUnderWay()
	for i := range under {
		if e := under[i]; e.Show != nil && e.Show.ID == d.show.ID && s.episodeBlocked(&e) == playable {
			e.Show = d.show
			d.next, d.resume = &e, true
			return
		}
	}
	page, _, _ := s.showPage(d.show.ID, 0, showPageSize)
	if page == nil {
		return
	}
	locked, _ := peek[[]string](s, "show-locked:"+d.show.ID+":0:"+itoa(showPageSize))
	for i := range page.Items {
		e := page.Items[i]
		if e.ID == "" || slices.Contains(locked, e.ID) || s.episodeBlocked(&e) != playable {
			continue
		}
		e.Show = d.show
		d.next = &e
		if at := s.placeOf(&e); at.ms > 0 && !at.played {
			d.resume = true
		}
		return
	}
}

// The rows of the podcast's page past its episodes, by what they show.
type (
	showHeadVer struct {
		show  *types.Show
		total int
		sm    bool
	}
	showToolVer struct {
		which  string
		oldest bool
		narrow bool
	}
	showEpVer struct {
		e           *types.Episode
		first, last bool
		hero        string
	}
	showTailVer struct {
		kind string
		n    int
	}
	showAboutVer struct {
		text, hero string
		open       bool
		room       int
	}
)

// stageOf is the box the frost is placed by: list's, or the last known.
func stageOf(list func() ui.Rect, held *ui.Rect) func() ui.Rect {
	return func() ui.Rect {
		if b := list(); b.W > 0 {
			*held = b
		}
		return *held
	}
}

func (s *Shell) showBody(r route, st *showState, dm *ui.Memo[*showData]) {
	data := dm.Get
	var list *ui.ListElement[detailRow, string]
	stage := stageOf(func() ui.Rect { return list.Bounds() }, &st.view)
	rows := func() []detailRow {
		d := data()
		out := []detailRow{{key: "head", i: -1, ver: showHeadVer{show: d.show, total: d.total, sm: s.winW >= bpSM}}}
		if !d.notes.empty() {
			out = append(out, detailRow{key: "tabs", i: -1})
			if st.about {
				room := s.pageWidth() - 2*libraryPadX(s.winW) - scrollGutter
				return append(out, detailRow{key: "about", i: -1, ver: showAboutVer{text: d.show.Description, hero: d.hero, open: st.open, room: int(room)}})
			}
		}
		out = append(out, detailRow{key: "tools", i: -1, ver: showToolVer{which: st.which, oldest: st.oldest, narrow: s.winW < bpMD}})
		n := len(d.eps)
		tail := showTailVer{n: n}
		switch {
		case d.loading || d.more:
			// The placeholders stand for a list with nothing in it. Under
			// episodes they would say more are coming, which a filter that
			// reads the whole podcast can't know, and it can be reading
			// for seconds.
			if n == 0 {
				tail.kind = "loading"
			}
		case d.epsErr != nil:
			tail.kind = "failed"
		case n == 0:
			tail.kind = "none"
		}
		for i, e := range d.eps {
			out = append(out, detailRow{key: "ep:" + e.ID, i: i, ver: showEpVer{e: e, first: i == 0, last: i == n-1 && tail.kind == "", hero: d.hero}})
		}
		if tail.kind != "" {
			out = append(out, detailRow{key: "tail", i: -1, ver: tail})
		}
		return out
	}
	list = s.detailList(st.scroll, "", bind(s, rows), func(row detailRow, _ rowAt) {
		d := dm.Peek()
		panel := func(first, last bool, fn func()) {
			s.panelSlice(d.hero, stage, first, last, style.Of(), fn)
		}
		switch v := row.ver.(type) {
		case showHeadVer:
			s.showHero(r, d.show, v.total, data)
		case showAboutVer:
			by := ""
			if d.show.Publisher != "" {
				by = "Published by " + d.show.Publisher
			}
			s.notesPanel("about", d.hero, stage, float32(v.room), d.notes, notesOpts{by: by, open: &st.open})
		case showToolVer:
			s.showTools(st, v.narrow)
		case showEpVer:
			panel(v.first, v.last, func() {
				var beside *types.Episode
				if j := row.i + 1; j < len(d.eps) {
					beside = d.eps[j]
				} else if row.i > 0 {
					beside = d.eps[row.i-1]
				}
				s.episodeRow("row", v.e, episodeRowOpts{line: episodePreview(v.e, beside), q: normQuery(strings.TrimSpace(st.filter))})
			})
		case showTailVer:
			panel(v.n == 0, true, func() { s.showTail(r, st, v) })
		default:
			s.heroTabs(func(tab func(key, label string, on func() bool, pick func())) {
				tab("show-tab-episodes", "Episodes", func() bool { return !st.about }, func() { st.about = false })
				tab("show-tab-about", "About", func() bool { return st.about }, func() { st.about = true })
			})
		}
	})
	list.NearEnd(searchAhead).EndReached(func(int) { s.act(func() { s.moreEpisodes(st, dm.Peek()) })() })
	list.Style(style.Grow(1), style.Padding(bind(s, s.detailPadX)))
	// A row made as the last page was still short of the window is not
	// reached again by scrolling: each page that lands asks once more
	// while the end is in view.
	ui.Watch(func() int { return len(data().eps) }, func(int, int) {
		ui.Current().Post(func() {
			if first, last := list.Visible(); last > first && last >= len(dm.Peek().eps)+2 {
				s.act(func() { s.moreEpisodes(st, dm.Peek()) })()
			}
		})
	})
}

func (s *Shell) moreEpisodes(st *showState, d *showData) {
	if d.more && !st.about {
		st.pages++
	}
}

// showTail closes the panel of episodes.
func (s *Shell) showTail(r route, st *showState, v showTailVer) {
	switch v.kind {
	case "loading":
		s.skeletonList(6)
	case "failed":
		s.emptyState("episodes-failed", nil, 0, "The episodes could not be loaded.", "", func() {
			s.faultButton("retry", "Try again", func() { s.refreshShow(r.id) })
		})
	default:
		title, hint := "No episodes yet", ""
		switch {
		case strings.TrimSpace(st.filter) != "":
			title, hint = "No episodes for "+quoted(st.filter), "Try fewer words, or part of the title."
		case st.which == showUnplayed:
			title = "You've started every episode"
		case st.which == showInProcess:
			title, hint = "Nothing in progress", "An episode you stop partway is kept here."
		}
		s.emptyState("no-episodes", thinIcon("podcast", 1.25), 40, title, hint, nil)
	}
}

// showTools is the row over the episodes: which of them, their order, and
// the filter.
func (s *Shell) showTools(st *showState, narrow bool) {
	row := ui.Row().Key("tools").Style(style.Gap(4), style.Align(style.Center), style.Margin(0, 0, 14, 0))
	if narrow {
		row.Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(10))
	}
	top := func(fn func()) {
		st.pages = 1
		fn()
	}
	row.Children(func() {
		ui.Row().Key("which").Style(style.Gap(4), style.Wrap(true), style.Align(style.Center), style.MinWidth(0), style.When(fixed(!narrow), style.Of(style.Grow(1), style.Basis(0)))).Children(func() {
			for _, w := range [][2]string{{showEvery, "All"}, {showUnplayed, "Unplayed"}, {showInProcess, "In progress"}} {
				s.heroTabPill("show-"+w[0], w[1], s.when(func() bool { return st.which == w[0] })).OnClick(s.act(func() { top(func() { st.which = w[0] }) }))
			}
			if narrow {
				ui.Spacer()
				s.sortButton(st, top)
			}
		})
		if !narrow {
			s.sortButton(st, top)
			ui.Box().Style(style.Width(8))
		}
		s.filterFieldOver("episode-filter", "episodes", "Filter episodes", &st.filter, &st.box, func() { st.filter = ""; st.pages = 1 }, func() {})
	})
}

// sortButton turns the episodes' order round.
func (s *Shell) sortButton(st *showState, top func(func())) {
	k := &s.k
	label, other := "Newest first", "Show the oldest first"
	if st.oldest {
		label, other = "Oldest first", "Show the newest first"
	}
	ui.ButtonBase().Key("sort").Group().Label(label).Tooltip(other).Style(style.NoShrink(true), style.Padding(4, 8, 4, 8), style.Radius(rounded)).
		OnClick(s.act(func() { top(func() { st.oldest = !st.oldest }) })).
		Children(func() {
			ink := s.themed(func() style.Attr {
				return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.65)), style.GroupHover(style.TextColor(k.Foreground)))
			})
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				text13.on(ui.Text(label)).Style(ink, style.NoWrap(true))
				g := ui.Icon(icon("chevron-down")).Style(style.FontSize(14), ink)
				if st.oldest {
					g.Style(style.Rotate(180))
				}
			})
		})
}

// heroTabs is the row of a page's tabs under its hero, as the artist's.
func (s *Shell) heroTabs(build func(tab func(key, label string, on func() bool, pick func()))) {
	ui.Row().Key("hero-tabs").Style(style.Height(tabsH), style.Margin(0, 0, 28, 0), style.Gap(4), style.Align(style.Center)).Children(func() {
		build(func(key, label string, on func() bool, pick func()) {
			s.heroTabPill(key, label, s.when(on)).OnClick(s.act(pick))
		})
	})
}

// podcastHead is the hero of the two pages.
type podcastHead struct {
	art, kind, name string
	glyph           string
	// by is the line under the name, a link where open is set; meta the
	// smaller one under it, read in a binding.
	by   string
	open func()
	meta func() string
	// under stands between meta and the buttons.
	under   func()
	buttons func()
	menu    func(at ui.Point)
}

func (s *Shell) podcastHero(h podcastHead) {
	k := &s.k
	sm := s.winW >= bpSM
	gap, cover := float32(16), float32(112)
	if sm {
		gap, cover = 24, 192
	}
	header := ui.Row().Key("header").Style(style.Margin(0, 0, 24, 0), style.Gap(gap), style.Align(style.Stretch))
	s.onRightClick(header, h.menu)
	soft := func(a float32) func() style.Color {
		return s.color(func() style.Color { return theme.WithAlpha(k.Foreground, a) })
	}
	buttons := func(top float32) {
		ui.Row().Key("buttons").Style(style.Margin(top, 0, 0, 0), style.Gap(10), style.Wrap(true), style.Align(style.Center)).Children(h.buttons)
	}
	header.Children(func() {
		ui.Box().Style(style.Width(cover), style.Height(cover), style.NoShrink(true), style.Radius(rounded), style.Overflow(style.Clip),
			style.Background(s.color(func() style.Color { return k.Secondary })), style.Justify(style.Center), style.Align(style.Center),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
			s.pageArt(h.art, fixed(cover), style.Of(style.Width(cover), style.Height(cover)), func() {
				if h.art == "" {
					ui.Icon(thinIcon(h.glyph, 1.25)).Style(style.FontSize(48), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
				}
			})
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Justify(style.End)).Children(func() {
			text10.on(ui.Text(strings.ToUpper(h.kind))).Style(style.LetterSpacing(1), style.TextColor(soft(0.55)))
			size := text2XL
			if sm {
				size = text4XL
			}
			size.on(ui.Text(h.name).Key("name")).Style(style.FontWeight(300), style.LineHeight(1.25), style.MinWidth(0), style.MaxLines(2))
			if h.by != "" {
				if h.open == nil {
					textSM.on(ui.Text(h.by).Key("by")).Style(style.SingleLine(true), style.MinWidth(0), style.TextColor(soft(0.85)))
				} else {
					b := ui.ButtonBase().Key("by").Group().Style(style.AlignSelf(style.Start), style.MinWidth(0), style.MaxWidth(style.Percent(100)), style.Radius(linkRadius)).Label(h.by).OnClick(s.act(h.open))
					b.Children(func() {
						textSM.on(ui.Text(h.by)).Style(style.SingleLine(true), style.MinWidth(0), s.themed(func() style.Attr {
							return style.Of(style.TextColor(theme.WithAlpha(k.Foreground, 0.85)), style.GroupHover(style.TextColor(k.Foreground), style.Underline(true)))
						}))
					})
				}
			}
			meta := s.text(h.meta)
			ui.Show(func() bool { return meta() != "" }, func() {
				textXS.on(ui.Text(meta).Key("meta")).Style(style.TextColor(soft(0.65)), style.FontFeatures("tnum"), style.MinWidth(0))
			})
			if h.under != nil {
				h.under()
			}
			if sm {
				buttons(12)
			}
		})
	})
	// A narrow window has no room for them beside the cover.
	if !sm {
		ui.Column().Key("narrow-buttons").Style(style.Margin(-8, 0, 20, 0)).Children(func() { buttons(0) })
	}
}

// playPill is the hero's button in the brand color. words and glyph follow
// what it does.
func (s *Shell) playPill(words, glyph func() string, pending func() bool, press func()) {
	k := &s.k
	label := s.text(words)
	ui.ButtonBase().Key("play-podcast").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull), style.NoShrink(true),
		s.libFill(func() style.Color { return k.Primary }, func() style.Color { return theme.WithAlpha(k.Primary, 0.9) })).
		Label(label).OnClick(s.act(press)).Children(func() {
		ink := s.color(func() style.Color { return k.PrimaryFg })
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Show(s.when(pending), func() { loaderSpin(14, ui.Untrack(ink)) }, func() {
				ui.Icon(bind(s, func() *ui.SVG { return solidIcon(glyph()) })).Style(style.FontSize(14), style.TextColor(ink))
			})
			textSM.on(ui.Text(label)).Style(style.TextColor(ink))
		})
	})
}

// followPill follows a podcast, or stops.
func (s *Shell) followPill(p *types.Show) {
	asker := s.asker
	ui.Watch(s.when(func() bool { _, known := s.isSaved(libShow, p.ID); return known }), func(known, _ bool) {
		if !known {
			defer s.asking(asker)()
			s.ensureKnown(libShow, p.ID)
		}
	})
	ui.DynamicOn(s.when(func() bool { v, _ := s.isSaved(libShow, p.ID); return v }), func(on bool) {
		label := "Follow"
		if on {
			label = "Following"
		}
		s.heroPill("follow", label, "").Style(style.When(on, s.themed(func() style.Attr { return style.BorderColor(theme.WithAlpha(s.k.Foreground, 0.45)) }))).
			OnClick(s.act(func() { s.saveOrRemove(libShow, p.ID, p.Name) }))
	})
}

// heroPill is an outlined button over a hero, the height of the one beside
// it in the brand color.
func (s *Shell) heroPill(key, label, glyph string) ui.Element {
	k := &s.k
	b := ui.ButtonBase().Key(key).Group().Label(label).Style(style.Padding(7, 15, 7, 15), style.Radius(roundFull), style.BorderWidth(1), style.NoShrink(true),
		s.themed(func() style.Attr {
			return style.Of(style.Background(theme.WithAlpha(k.Card, 0.25)), style.BorderColor(theme.WithAlpha(k.Foreground, 0.2)), style.Hover(style.BorderColor(theme.WithAlpha(k.Foreground, 0.6))))
		}))
	b.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ink := style.TextColor(s.color(func() style.Color { return k.Foreground }))
			textSM.on(ui.Text(label)).Style(ink, style.NoWrap(true))
			if glyph != "" {
				ui.Icon(icon(glyph)).Style(style.FontSize(14), ink)
			}
		})
	})
	return b
}

// heroProgress is how far the listener is in e, as its row shows it: a bar
// w wide, or as wide as the words over it for 0. There is none for an
// episode not started, or played.
func (s *Shell) heroProgress(e func() *types.Episode, w float32) {
	ui.DynamicOn(bind(s, func() float32 {
		e := e()
		if e == nil || e.DurationMs == 0 {
			return 0
		}
		at := s.placeOf(e)
		if at.played || at.ms == 0 {
			return 0
		}
		// In steps, as a row's: a playing episode moves every second.
		return max(1, float32(int(at.frac(e.DurationMs)*200))) / 200
	}), func(frac float32) {
		if frac > 0 {
			s.episodeBar(frac, w)
		}
	})
}

// heroMore is the hero's button for its menu.
func (s *Shell) heroMore(menu func(at ui.Point)) {
	k := &s.k
	b := s.glyphPad("hero-more", "more-horizontal", "More", 18, 8, s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.65) }))
	b.OnClick(s.act(func() {
		x, y := b.LocalToWindow(0, b.Bounds().H+4)
		menu(ui.Point{X: x, Y: y})
	}))
}

// episodeAct are the hero's button's words and glyph for playing e; idle is
// what it says of one not started.
func (s *Shell) episodeAct(e *types.Episode, resume bool, idle string) (words, glyph string) {
	if s.playingURI() == e.URI && s.st.playing {
		return "Pause", "pause"
	}
	if resume || s.playingURI() == e.URI {
		return "Resume", "play"
	}
	return idle, "play"
}

func (s *Shell) showHero(r route, p *types.Show, total int, data func() *showData) {
	k := &s.k
	menu := func(at ui.Point) {
		s.openMenu(at, func() []menuItem { return s.showMenu(p, func() { s.refreshShow(r.id) }) })
	}
	next := func() *types.Episode { return data().next }
	s.podcastHero(podcastHead{
		art: artURL(p.Images, "large"), glyph: "podcast", kind: "Podcast", name: p.Name, by: p.Publisher, menu: menu,
		meta: func() string {
			if total == 0 {
				return ""
			}
			return plural(total, "episode")
		},
		buttons: func() {
			ui.Show(s.when(func() bool { return next() != nil }), func() {
				act := func() (string, string) {
					d := data()
					if d.next == nil {
						return "", "play"
					}
					return s.episodeAct(d.next, d.resume, "Play latest")
				}
				s.playPill(func() string { w, _ := act(); return w }, func() string { _, g := act(); return g },
					func() bool { e := next(); return e != nil && s.pendingPlayURI == e.URI },
					func() {
						if e := next(); e != nil {
							s.playEpisode(e)
						}
					})
			})
			s.followPill(p)
			s.heroMore(menu)
			// Which episode the button goes on in.
			line := s.text(func() string {
				d := data()
				if d.next == nil || !d.resume {
					return ""
				}
				at := s.placeOf(d.next)
				if at.played || at.ms == 0 || d.next.DurationMs == 0 {
					return d.next.Name
				}
				return d.next.Name + ", " + at.left(d.next.DurationMs)
			})
			ui.Show(func() bool { return line() != "" }, func() {
				ui.Column().Key("next-line").Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
					textXS.on(ui.Text(line)).Style(style.SingleLine(true), style.MinWidth(0), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.65) })))
					s.heroProgress(func() *types.Episode { return data().next }, 0)
				})
			})
		},
	})
}

// ---- an episode ----

type episodeState struct {
	scroll *ui.ScrollState
	view   ui.Rect
	open   bool
}

type episodeData struct {
	e    *types.Episode
	done bool
	err  error
	hero string
	more []types.Episode
	// closed is how many episodes are known to be for subscribers.
	closed int
}

// moreEpisodesShown is how many of the podcast's others stand under an
// episode's notes.
const moreEpisodesShown = 5

func (s *Shell) episodePage(r route) {
	st := pageState(s, r, func() *episodeState { return &episodeState{scroll: ui.NewScrollState()} })
	dm := ui.NewMemoFunc(bind(s, func() *episodeData { return s.episodeData(r) }), func(a, b *episodeData) bool { return false })
	data := dm.Get
	s.podcastBackdrop(r, func() string { return data().hero })
	type shown struct {
		ph     detailPhase
		closed int
		e      *types.Episode
		locked bool
		more   int
		sm     bool
		room   int
		open   bool
	}
	ui.DynamicOn(func() shown {
		d := data()
		s.follow()
		v := shown{e: d.e, closed: d.closed, more: len(d.more), sm: s.winW >= bpSM, room: int(s.pageWidth() - 2*libraryPadX(s.winW) - scrollGutter), open: st.open}
		switch {
		case d.e != nil:
			v.ph, v.locked = detailLoaded, s.episodeBlocked(d.e) != playable
		case d.done:
			v.ph = detailFailed
		}
		return v
	}, func(v shown) {
		d := dm.Peek()
		if !s.podcastPhase(v.ph, d.err, func() { s.forget("episode:" + r.id) }) {
			return
		}
		scroll := ui.ScrollView()
		stage := stageOf(func() ui.Rect { return scroll.Bounds() }, &st.view)
		scroll.TrackScroll(st.scroll).Style(style.Grow(1), style.Padding(bind(s, s.detailPadX))).Children(func() {
			e := d.e
			s.episodeHero(e, v.locked)
			n := parseNotes(e.Description)
			if !n.empty() {
				o := notesOpts{dur: e.DurationMs, open: &st.open}
				if !v.locked {
					o.play = func(ms int) {
						if s.playingURI() == e.URI {
							s.seekTo(ms, ui.Current().Now())
							return
						}
						s.playEpisodeAt(e, ms)
					}
				}
				s.notesPanel("notes", d.hero, stage, float32(v.room), n, o)
			}
			if len(d.more) == 0 {
				return
			}
			ui.Row().Key("more-head").Style(style.Margin(28, 0, 12, 0), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				textLG.on(ui.Text("More from "+e.Show.Name)).Style(style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
				ui.ButtonBase().Key("more-all").Group().Label("Show all episodes").Style(style.NoShrink(true)).OnClick(s.act(func() { s.openShow(e.Show) })).Children(func() {
					text13.on(ui.Text("Show all")).Style(style.NoWrap(true), s.inkOf(func() style.Color { return theme.WithAlpha(s.k.Foreground, 0.65) }, func() style.Color { return s.k.Foreground }))
				})
			})
			s.frostPanel("more", d.hero, stage, 8, func() {
				ui.Column().Style(style.Gap(listGap)).Children(func() {
					for i := range d.more {
						var beside *types.Episode
						if i+1 < len(d.more) {
							beside = &d.more[i+1]
						}
						s.episodeRow("more-"+itoa(i), &d.more[i], episodeRowOpts{line: episodePreview(&d.more[i], beside)})
					}
				})
			})
		})
	})
}

func (s *Shell) episodeData(r route) *episodeData {
	defer s.asking(r.slot())()
	d := &episodeData{}
	e, done, err := load(s, "episode:"+r.id, func(b Backend) (*types.Episode, error) { return b.GetEpisode(r.id) })
	d.done, d.err = done, err
	if e == nil && !done {
		e = s.hints().episodes[r.id]
	}
	if e == nil {
		return d
	}
	d.e = e
	d.hero = artURL(e.Images, "large")
	if e.Show == nil || e.Show.ID == "" {
		return d
	}
	if d.hero == "" {
		d.hero = artURL(e.Show.Images, "large")
	}
	page, _, _ := s.showPage(e.Show.ID, 0, showPageSize)
	locked, _, _ := load(s, "show-locked:"+e.Show.ID+":0:"+itoa(showPageSize), func(b Backend) ([]string, error) {
		return b.GetLockedEpisodes(e.Show.ID, showPageSize, 0)
	})
	d.closed = len(locked)
	shut := func(x *types.Episode) {
		if slices.Contains(locked, x.ID) {
			no := false
			x.IsPlayable, x.Restrictions = &no, &types.Restrictions{Reason: types.PaymentRequired}
		}
	}
	shut(e)
	if page == nil {
		return d
	}
	for _, x := range page.Items {
		if x.ID == "" || x.ID == e.ID {
			continue
		}
		x.Show = e.Show
		shut(&x)
		if d.more = append(d.more, x); len(d.more) == moreEpisodesShown {
			break
		}
	}
	return d
}

func (s *Shell) episodeHero(e *types.Episode, locked bool) {
	k := &s.k
	menu := func(at ui.Point) { s.openEpisodeMenu(at, e) }
	art := artURL(e.Images, "large")
	h := podcastHead{art: art, glyph: "podcast", kind: "Podcast episode", name: e.Name, menu: menu,
		meta: func() string {
			at := s.placeOf(e)
			state := ""
			switch {
			case at.played:
				state = "Played"
			case at.ms > 0 && e.DurationMs > 0:
				state = at.left(e.DurationMs)
			}
			length := ""
			if e.DurationMs > 0 {
				length = fmtSpan(e.DurationMs)
			}
			return strings.Join(nonEmpty(formatReleaseDate(e.ReleaseDate, e.ReleaseDatePrecision), length, state), " · ")
		},
	}
	if e.Show != nil && e.Show.ID != "" {
		h.by, h.open = e.Show.Name, func() { s.openShow(e.Show) }
		if art == "" {
			h.art = artURL(e.Show.Images, "large")
		}
	}
	h.under = func() { s.heroProgress(func() *types.Episode { return e }, 192) }
	h.buttons = func() {
		if !locked {
			act := func() (string, string) {
				at := s.placeOf(e)
				idle := "Play"
				if at.played {
					idle = "Play again"
				}
				return s.episodeAct(e, at.ms > 0, idle)
			}
			s.playPill(func() string { w, _ := act(); return w }, func() string { _, g := act(); return g },
				func() bool { return s.pendingPlayURI == e.URI }, func() { s.playEpisode(e) })
		} else {
			s.lockNote(blockedLine(e.Name, s.episodeBlocked(e)))
		}
		s.saveHeart("episode-save", libEpisode, e.ID, 18, 8)
		if !locked {
			s.glyphPad("episode-queue", "list-plus", "Add to queue", 18, 8, s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.65) })).OnClick(s.act(func() { s.queueEpisode(e) }))
		}
		s.heroMore(menu)
	}
	s.podcastHero(h)
}

// lockNote is a lock and why, where a button to play would stand.
func (s *Shell) lockNote(words string) {
	k := &s.k
	ink := style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.85) }))
	ui.Row().Key("lock-note").Style(style.Gap(8), style.Align(style.Center), style.MinWidth(0), style.Shrink(1), style.Margin(0, 6, 0, 0)).Children(func() {
		ui.Icon(icon("lock")).Style(style.FontSize(14), ink, style.NoShrink(true))
		textSM.on(ui.Text(words)).Style(ink, style.MinWidth(0))
	})
}
