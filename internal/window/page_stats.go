package window

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPage("stats", (*Shell).statsPage) }

// The Stats page has no TSX behind it: the 0.8.x app had no such page. Its
// source is the canvas the owner approved on 2026-12-11 (aria.fm-wl67.4),
// drawn with this package's own parts: the Library's header, tabs and
// filter (statsFrame, aria.fm-wl67.21), the card grid, the track row.
//
// In mygo 1.0 (aria.fm-gt8g) the page is made once. What it shows follows
// the Shell's revision: the log is read beside the main thread (load) from
// inside bindings, and a part that changes shape (a tab, a phase, an
// answer, a breakpoint) is a ui.DynamicOn keyed by what decides it.

// statsView is the period and the order the Stats pages show. The
// Overview and the rankings opened from it share one (aria.fm-wl67.19):
// changed on either, it is changed on both. It lasts as long as the
// window does, so Stats opens on the period it was left on.
type statsView struct {
	span history.Span
	by   history.Order
	// custom is that the period is the listener's own, from and to its
	// first and last days at noon (aria.fm-wl67.18). span is kept under
	// it: it is the preset the page returns to.
	custom   bool
	from, to time.Time
	// rev counts the changes of period, for what a page keeps of one.
	rev int
}

// ranges are the view's period, the one it is compared with when there
// is one, and the period's name in a cache key.
func (v *statsView) ranges(today time.Time) (cur, prev history.Range, hasPrev bool, period string) {
	if v.custom {
		// A period chosen by hand, both days whole, compared with as
		// many days before it.
		cur = history.Range{FromMs: dayStart(v.from), ToMs: dayEnd(v.to)}
		prev, hasPrev = cur.Before()
		return cur, prev, hasPrev, v.from.Format(time.DateOnly) + ":" + v.to.Format(time.DateOnly)
	}
	cur, prev, hasPrev = history.SpanRange(v.span, today, today.Location())
	return cur, prev, hasPrev, itoa(int(v.span))
}

// statsState is what the Stats page keeps for as long as the window does.
type statsState struct {
	// The period and the order are the window's (statsView).
	*statsView
	// seen is the view's rev month was last stepped under: a new period
	// starts the day calendar at its latest month (monthNow).
	seen int
	// shown is the last Overview that arrived: it stays up while the next
	// one loads, so changing the period or coming back to the page does
	// not blank it.
	shown *history.Overview
	// gen is the nav's move count the page last read the log at. A new
	// visit reads the log again: plays have been recorded since.
	gen int
	// recorded is the shell's count of plays recorded, as the page last
	// read the log: a play recorded while the page is open is read in at
	// once (aria.fm-wl67.26).
	recorded int
	// scroll is where the Overview is scrolled, kept across its tab's
	// mounts (TrackScroll).
	scroll *ui.ScrollState
	// tab is the tab in front, and recents the Recents tab's own state
	// (page_stats_recents.go).
	tab     string
	recents statsFeed
	// recap is the Recap tab's own state (page_stats_recap.go).
	recap statsRecapState
	// month is how many months before this one the day calendar shows,
	// where it shows a month at a time (page_stats_calendar.go).
	month int
	// asked is that the name the page was opened for has been put in the
	// Recents filter, which is the reader's to change from then on.
	asked bool
	// keys are the cache keys the page has read since its last refresh.
	keys []string
	// genres is the last genre list that arrived, kept as shown is
	// (page_stats_genres.go), and genresWait the timer that asks for one
	// still being gathered again.
	genres     *history.Genres
	genresWait func()
}

// monthNow is how many months back the day calendar shows, at most
// months: none under a period it was not stepped under.
func (st *statsState) monthNow(months int) int {
	m := st.month
	if st.seen != st.rev {
		m = 0
	}
	return min(max(m, 0), months)
}

// statsSpans are the period choices, in order.
var statsSpans = []struct {
	span   history.Span
	label  string
	before string // what the totals are compared with
	quiet  string // the range named in "Nothing played …"
}{
	{history.SpanFourWeeks, "4 weeks", "vs the 4 weeks before", "in these 4 weeks"},
	{history.SpanSixMonths, "6 months", "vs the 6 months before", "in these 6 months"},
	{history.SpanThisYear, "This year", "vs this time last year", "this year"},
	{history.SpanAllTime, "All time", "", ""},
}

const (
	// statsTopTracks is how many top tracks the page asks for: the ten it
	// lists, and the rest of the fifty its Play button plays.
	statsTopTracks = 50
	statsTrackRows = 10
	// statsCards is how many artists and albums the page asks for: as
	// many as the widest row of cards holds, some 5,500 wide, so a row
	// is full however many columns the window makes (aria.fm-0hrx.34).
	statsCards = 24
	// statsRowGap is the room between two cards of a row.
	statsRowGap = 20
	// statsBars is the height of a bar chart's tallest bar.
	statsBars = 120
)

// Sizes the canvas uses between Tailwind's steps.
var (
	text11 = textPx(11)
	text13 = textPx(13)
	text15 = textPx(15)
)

// statsTotalMin is the narrowest a column of the totals is in a row of
// all of them: the Recap's four, or the Overview's six, Minutes taking two
// (aria.fm-wl67.28).
const statsTotalMin = 160

// statsTileMin is the narrowest a column of the Overview's six is: the
// approved mock's at a 1,000-wide page is 148, and a number too long for
// it is set smaller (aria.fm-wl67.28).
const statsTileMin = 140

// statsInner is the width the page's content has: the page's, less its
// padding and the scroll bar's gutter. It reads the Shell, so it is read
// in a binding.
func (s *Shell) statsInner() float32 {
	return s.pageWidth() - 2*libraryPadX(s.winW) - scrollGutter
}

// statsColumns is how many artist or album cards stand in a row, the
// page's px in from either side and statsRowGap apart, as cardColumns
// counts every card grid's. It reads the Shell, so it is read in a
// binding.
func (s *Shell) statsColumns() int {
	return cardsAcross(s.statsInner(), statsRowGap)
}

// statsPad is a page's padding with the page's px at either side, and the
// scroll bar's gutter at its right, as a binding: px steps at sm.
func (s *Shell) statsPad(top, bottom float32) func() style.Edges {
	return bind(s, func() style.Edges {
		px := libraryPadX(s.winW)
		return style.Pad(top, px+scrollGutter, bottom, px)
	})
}

// statsSM is whether the window is sm wide or wider, as a binding: the
// page's layout steps there.
func (s *Shell) statsSM() func() bool {
	return s.when(func() bool { return s.winW >= bpSM })
}

// statsHover is style states in the theme's colors as they stand: a
// state's attributes are constants, so the states are made again as a
// theme fades in.
func (s *Shell) statsHover(states func(k *theme.Tokens) style.Attr) style.Attr {
	k := &s.k
	return style.Dynamic(bind(s, func() style.Attr { return states(k) }))
}

// statsMeasure is the width of one line of text in the app's sans at px
// and weight (0 for the body's), in the body's tracking.
func statsMeasure(text string, px float32, weight int) float32 {
	st := style.Of(style.Font(fontFor(px)), style.FontSize(px), style.LetterSpacing(bodyTracking))
	if weight != 0 {
		st = style.Of(st, style.FontWeight(style.Weight(weight)))
	}
	return ui.ShapeText(text, st, 0).Width
}

// statsMoves is what makes a Stats page read the log again: the nav's
// moves, the plays recorded, and whether the page is the one in front.
type statsMoves struct {
	gen, recorded int
	front         bool
}

// statsWatchMoves calls apply with the moves as they change; apply reports
// whether it forgot what the page read, and then the page reads it again.
// A page that is covered reads nothing again until it is in front.
func (s *Shell) statsWatchMoves(r route, apply func(m statsMoves) bool) {
	first := true
	ui.Watch(bind(s, func() statsMoves {
		return statsMoves{gen: s.nav.gen, recorded: s.recorded, front: s.nav.current().slot() == r.slot()}
	}), func(m, _ statsMoves) {
		changed := m.front && apply(m)
		// The first time is as the page is made, before any binding reads
		// what it forgot.
		if changed && !first {
			s.touch()
		}
		first = false
	})
}

func (s *Shell) statsPage(r route) {
	st := pageState(s, r, func() *statsState { return &statsState{statsView: &s.statsView} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	st.recents.mount()
	// Opened from another page for one name, an artist's or an album's:
	// Recents, narrowed to it (aria.fm-wl67.8).
	if r.id != "" && !st.asked {
		st.asked = true
		st.openRecents(s, 0)
		st.recents.setText(r.id)
	}
	s.statsWatchMoves(r, func(m statsMoves) bool {
		switch {
		case st.gen != m.gen:
			// A new visit reads the log again: plays have been recorded
			// since.
			st.gen, st.recorded = m.gen, m.recorded
			st.refresh(s)
			return true
		case st.recorded != m.recorded:
			// A play recorded while the page is open is counted where it
			// stands, and the Recents list keeps as much of itself as it
			// had read.
			st.recorded = m.recorded
			pages := st.recents.pages
			st.refresh(s)
			st.recents.pages = pages
			return true
		}
		return false
	})
	tab := bind(s, func() string { return st.tab })
	s.statsFrame(st, func() {
		ui.DynamicOn(tab, func(t string) {
			switch t {
			case statsTabOverview:
				s.statsPlayButton(bind(s, func() []history.TopItem {
					if o := st.answer(s).o; o != nil {
						return o.Tracks
					}
					return nil
				}))
			case statsTabRecap:
				s.statsPlayButton(bind(s, func() []history.TopItem {
					if r, _, _, _ := s.statsRecapAnswer(st); r != nil {
						return r.Tracks
					}
					return nil
				}))
			}
		})
	}, func() {
		ui.DynamicOn(tab, func(t string) {
			switch t {
			case statsTabRecents:
				s.statsRecentsControls(st)
			case statsTabRecap:
				s.statsRecapControls(st)
			default:
				// Neither choice moves the page: the header stays where it
				// is, so a list can be watched as its period or its order
				// changes.
				s.statsChoices(st.statsView)
			}
		})
	}, func() {
		ui.DynamicOn(tab, func(t string) {
			switch t {
			case statsTabRecents:
				s.statsRecents(st)
			case statsTabRecap:
				s.statsRecap(st)
			default:
				s.statsOverviewBody(st)
			}
		})
	})
}

// statsAnswer is what the Overview shows: the last Overview that arrived
// and the genres, the failure while none has, and the period they are of.
type statsAnswer struct {
	o      *history.Overview
	err    error
	cur    history.Range
	genres *history.Genres
	gkey   string
}

// answer reads the Overview and the genres for the period and the order,
// beside the main thread the first time each is asked for. It reads the
// Shell, so it is called in a binding or a handler.
func (st *statsState) answer(s *Shell) statsAnswer {
	// The listener's calendar is the clock's own zone.
	today := s.now
	cur, prev, hasPrev, period := st.ranges(today)
	// The day is in the key: a page left open past midnight asks again.
	key := st.asks(fmt.Sprintf("stats:overview:%s:%d:%s", period, st.by, today.Format(time.DateOnly)))
	q := history.OverviewQuery{
		Range: cur, Prev: prev, HasPrev: hasPrev, By: st.by, Loc: today.Location(),
		Artists: statsCards, Tracks: statsTopTracks, Albums: statsCards,
	}
	o, done, err := load(s, key, func(b Backend) (*history.Overview, error) { return b.StatsOverview(q) })
	if done && err == nil && o != nil {
		st.shown = o
	}
	a := statsAnswer{o: st.shown, cur: cur}
	if st.shown == nil && done {
		a.err = err
	}
	// The genres are asked for by themselves: they are read again while
	// artists are still being asked about, and the rest of the page is
	// not (aria.fm-wl67.12).
	a.gkey = st.asks(fmt.Sprintf("stats:genres:%s:%d:%s", period, st.by, today.Format(time.DateOnly)))
	gq := history.GenresQuery{Filter: cur.Filter(), By: st.by, Limit: statsGenreRows}
	g, gdone, gerr := load(s, a.gkey, func(b Backend) (*history.Genres, error) { return b.StatsGenres(gq) })
	if gdone {
		st.genres = nil
		if gerr == nil {
			st.genres = g
		}
	}
	a.genres = st.genres
	return a
}

// The Overview's phases, which its body is made anew between.
const (
	statsPhaseLoading = iota
	statsPhaseFailed
	statsPhaseEmpty
	statsPhaseQuiet
	statsPhaseShown
)

// statsOverviewKey is what the Overview's body is made for: the phase,
// and in it the answer and what the page says of it. A new answer makes
// the body anew, as each frame drew the answer in hand.
type statsOverviewKey struct {
	phase  int
	o      *history.Overview
	genres *history.Genres
	cur    history.Range
	by     history.Order
	before string
	words  string // the failure, or the quiet period
	day    string
}

// statsOverviewBody is the Overview under the header: what scrolls.
func (s *Shell) statsOverviewBody(st *statsState) {
	// A genre list still being gathered is read again as often as a batch
	// of artists is asked about, for as long as it is shown
	// (aria.fm-wl67.12).
	type gathering struct {
		key string
		g   *history.Genres
	}
	ui.Watch(bind(s, func() gathering {
		a := st.answer(s)
		if a.genres == nil || a.genres.Pending <= 0 {
			return gathering{}
		}
		return gathering{a.gkey, a.genres}
	}), func(v, _ gathering) {
		if st.genresWait != nil {
			st.genresWait()
			st.genresWait = nil
		}
		if v.g == nil {
			return
		}
		st.genresWait = ui.Current().After(statsGenresEvery, s.act(func() {
			st.genresWait = nil
			s.forget(v.key)
		}))
	})
	ui.OnCleanup(func() {
		if st.genresWait != nil {
			st.genresWait()
			st.genresWait = nil
		}
	})
	key := bind(s, func() statsOverviewKey {
		a := st.answer(s)
		today := s.now
		k := statsOverviewKey{cur: a.cur, by: st.by, day: today.Format(time.DateOnly)}
		switch o := a.o; {
		case o == nil && a.err != nil:
			k.phase, k.words = statsPhaseFailed, formatError(a.err, "Could not read the history")
		case o == nil:
			k.phase = statsPhaseLoading
		case o.Held == 0:
			k.phase = statsPhaseEmpty
		case o.Totals.Count == 0:
			k.phase, k.words = statsPhaseQuiet, st.quiet(today)
		default:
			k.phase, k.o, k.genres, k.before = statsPhaseShown, o, a.genres, st.before()
		}
		return k
	})
	view := ui.ScrollView().Key("stats-scroll").TrackScroll(st.scroll)
	s.holdAnchor(view, st.scroll)
	view.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48))).Children(func() {
		ui.Column().Key("stats").Style(style.Gap(40)).Children(func() {
			ui.DynamicOn(key, func(k statsOverviewKey) {
				switch k.phase {
				case statsPhaseFailed:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", k.words, nil)
				case statsPhaseLoading:
					s.skeletonRows(8)
				case statsPhaseEmpty:
					s.statsFirstDay()
				case statsPhaseQuiet:
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing played "+k.words+".", "A longer period has more.", nil)
				default:
					s.statsOverview(st, k)
				}
			})
		})
	})
}

// statsChoices are the period's choices and the order's: the controls of
// the Overview, and of a ranking opened from it.
func (s *Shell) statsChoices(v *statsView) {
	ui.DynamicOn(s.statsSM(), func(sm bool) {
		s.statsGroup("period", func() {
			for _, sp := range statsSpans {
				s.statsChoice(sm, "span-"+itoa(int(sp.span)), sp.label, s.when(func() bool { return !v.custom && v.span == sp.span }), func() {
					v.span, v.custom = sp.span, false
					v.rev++
				})
			}
			// The fifth choice, where the five fit in one group.
			if sm {
				s.statsCustom(v, sm)
			}
		})
		// A narrow window has no room for five, less still for a period's
		// name: there the fifth stands beside the group, in one of its
		// own, and goes under it when it must.
		if !sm {
			s.statsGroup("period-own", func() { s.statsCustom(v, sm) })
		}
		s.statsGroup("rank-by", func() {
			s.statsChoice(sm, "by-plays", "Plays", s.when(func() bool { return v.by == history.ByCount }), func() { v.by = history.ByCount })
			s.statsChoice(sm, "by-time", "Time", s.when(func() bool { return v.by == history.ByTime }), func() { v.by = history.ByTime })
		})
	})
}

// statsCustom is the period group's last choice: a period of the
// listener's own. It opens the calendar, and once a period is shown it
// reads as that period and opens the calendar on it again.
func (s *Shell) statsCustom(st *statsView, sm bool) {
	k := &s.k
	label := s.text(func() string {
		if st.custom {
			return periodWords(st.from, st.to, s.now)
		}
		return "Custom"
	})
	pad := float32(12)
	if !sm {
		pad = 8
	}
	// Lit once it is the period shown; while its calendar is open and a
	// preset still is, it is only brighter.
	b := ui.ButtonBase().Key("stats-span-custom").Group().Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center),
		style.Background(s.color(func() style.Color {
			if st.custom {
				return k.Accent
			}
			return style.Transparent
		}))).Label(label)
	b.Children(func() {
		text13.on(ui.Text(label)).Style(style.FontFeatures("tnum"), style.NoWrap(true),
			style.TextColor(s.color(func() style.Color {
				if st.custom || s.datesOpenFor("stats-custom") {
					return k.Foreground
				}
				return k.MutedForeground
			})),
			s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }))
	})
	b.OnClick(s.act(func() {
		var from, to time.Time
		if st.custom {
			from, to = st.from, st.to
		}
		s.openDates(b, "stats-custom", true, from, to, func(from, to time.Time) {
			s.act(func() {
				st.custom, st.from, st.to = true, from, to
				st.rev++
			})()
		})
	}))
}

// before is what the period's totals are compared with, and quiet the
// period as "Nothing played …" names it.
func (st *statsView) before() string {
	if !st.custom {
		return statsSpans[st.span].before
	}
	if st.from.Equal(st.to) {
		return "vs the day before"
	}
	return "vs the " + plural(statsDaysBetween(st.from, st.to)+1, "day") + " before"
}

func (st *statsView) quiet(today time.Time) string {
	switch {
	case !st.custom:
		return statsSpans[st.span].quiet
	case st.from.Equal(st.to):
		return "on " + dayWords(st.from, today)
	}
	return "from " + dayWords(st.from, today) + " to " + dayWords(st.to, today)
}

// The page's tabs.
const (
	statsTabOverview = ""
	statsTabRecents  = "recents"
	statsTabRecap    = "recap"
)

// asks notes a cache key the page reads, for refresh to drop, and returns it.
func (st *statsState) asks(key string) string {
	if !slices.Contains(st.keys, key) {
		st.keys = append(st.keys, key)
	}
	return key
}

// refresh makes the page read the log again: everything it has asked for
// is forgotten, and what is on screen stays until the new answers land.
func (st *statsState) refresh(s *Shell) {
	for _, key := range st.keys {
		s.forget(key)
	}
	st.keys = st.keys[:0]
	st.recents.pages = 1
}

// statsBodyTop is the room between the header and what scrolls under it.
const statsBodyTop = 8

// statsControl is the height of every control in the header: the groups,
// the Recap's stepper and the play button stand level.
const statsControl = 36

// statsFrame is the page every tab draws into. Its header is the
// Library's (aria.fm-wl67.21): the title at the Library's size with the
// tab's button beside it where the Library has Shuffle, then the tabs as
// the Library's pills with the tab's controls to their right, or under
// them on a narrow window. The header is not part of what scrolls, so the
// period, the order, the tabs and the filter are in reach from anywhere
// down the page. side and controls are the tab's own; body is what
// scrolls. The frame is made once; the tab's parts follow the tab in
// front.
func (s *Shell) statsFrame(st *statsState, side, controls, body func()) {
	k := &s.k
	ui.Column().Key("stats-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Key("stats-header").Style(style.NoShrink(true), style.Padding(s.statsPad(24, 16)), style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			// As high with a button beside the title as without: the
			// tabs under it are where they were on every tab. The title
			// stands at the row's top, where the Library's does.
			ui.Row().Key("stats-title").Style(style.Height(statsControl), style.Margin(0, 0, 24, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				text2XL.on(ui.Text("Stats")).Style(style.FontWeight(300))
				if side != nil {
					side()
				}
			})
			ui.DynamicOn(s.statsSM(), func(sm bool) {
				tabs := func() {
					row := ui.Row().Key("stats-tabs").Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center))
					if sm {
						// Beside controls of any height, the tabs are level.
						row.Style(style.Height(statsControl))
					}
					row.Children(func() {
						s.statsTab(st, "stats-tab-overview", "Overview", statsTabOverview, func() { st.tab = statsTabOverview })
						// Recents opens on now, and returns to it when asked
						// again.
						s.statsTab(st, "stats-tab-recents", "Recents", statsTabRecents, func() { st.openRecents(s, 0) })
						s.statsTab(st, "stats-tab-recap", "Recap", statsTabRecap, func() { st.tab = statsTabRecap })
					})
				}
				if !sm {
					ui.Column().Key("stats-controls").Style(style.Gap(8)).Children(func() {
						tabs()
						ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
					})
					return
				}
				// The tab's controls go under the tabs together where they
				// do not fit beside them.
				ui.Row().Key("stats-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					tabs()
					ui.Spacer()
					ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
				})
			})
		})
		body()
	})
}

// statsTab is one of the page's tabs: the Library's pill, lit while its
// tab is in front, and pick run on a click.
func (s *Shell) statsTab(st *statsState, key, label, tab string, pick func()) {
	s.tabPill(key, label, s.when(func() bool { return st.tab == tab })).OnClick(s.act(pick))
}

// statsGroup is a bordered set of choices of which one is on.
func (s *Shell) statsGroup(key string, choices func()) {
	k := &s.k
	ui.Row().Key("stats-"+key).Style(style.NoShrink(true), style.Height(statsControl), style.Padding(3), style.Gap(2), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), style.Align(style.Stretch)).Children(choices)
}

// statsChoice is one choice in a statsGroup: lit while on, and choose run
// on a click that changes the group. sm is whether the window is sm wide.
func (s *Shell) statsChoice(sm bool, key, label string, on func() bool, choose func()) {
	k := &s.k
	// Closer together on a narrow window, as the tabs are: the periods
	// and the order share a line at 420.
	pad := float32(12)
	if !sm {
		pad = 8
	}
	b := ui.ButtonBase().Key("stats-"+key).Group().Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center),
		style.Background(s.color(func() style.Color {
			if on() {
				return k.Accent
			}
			return style.Transparent
		}))).Label(label)
	b.OnClick(s.act(func() {
		if !on() {
			choose()
		}
	}))
	b.Children(func() {
		text13.on(ui.Text(label)).Style(style.NoWrap(true),
			style.TextColor(s.color(func() style.Color {
				if on() {
					return k.Foreground
				}
				return k.MutedForeground
			})),
			s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }))
	})
}

// statsPlayButton plays tracks, the period's top tracks in rank order. It
// is as wide for 5 tracks as for 50, and a period with none keeps its
// place empty: the controls beside it stay where they are from one period
// to the next (aria.fm-wl67.20). tracks is a binding.
func (s *Shell) statsPlayButton(tracks func() []history.TopItem) {
	label := func() string {
		if n := len(tracks()); n > 0 {
			return "Play top " + itoa(n)
		}
		return ""
	}
	s.statsPlay("stats-play", label, "Play top 00", func() {
		s.playTrackList(statsTrackURIs(tracks()), "")
	})
}

// statsPlay is the Stats pages' play button, as wide as widest needs
// whatever label reads. No label draws nothing and keeps the button's
// room. label is a binding, and play runs on a click.
func (s *Shell) statsPlay(key string, label func() string, widest string, play func()) {
	k := &s.k
	const padL, padR, glyph, gap, high = statsPlayPadL, statsPlayPadR, statsPlayGlyph, statsPlayGap, statsControl
	words := statsPlayWords(widest)
	width := statsPlayWidth(widest)
	ui.Show(func() bool { return label() != "" }, func() {
		ui.ButtonBase().Key(key).Style(style.NoShrink(true), style.Width(width), style.Height(high), style.Padding(0, padR, 0, padL), style.Align(style.Center), style.Radius(roundFull),
			style.Background(s.color(func() style.Color { return k.Primary })),
			s.statsHover(func(k *theme.Tokens) style.Attr {
				return style.Hover(style.Background(theme.WithAlpha(k.Primary, 0.9)))
			})).
			Label(label).OnClick(s.act(play)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Gap(gap), style.Align(style.Center)).Children(func() {
				ui.Icon(solidIcon("play")).Style(style.FontSize(glyph), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })))
				text13.on(ui.Text(label)).Style(style.Width(words), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.PrimaryFg })), style.NoWrap(true))
			})
		})
	}, func() {
		ui.Box().Key(key+"-none").Style(style.Width(width), style.Height(high), style.NoShrink(true))
	})
}

// The play button's parts: its padding, its glyph and the room between
// the glyph and the words.
const (
	statsPlayPadL, statsPlayPadR = 14, 18
	statsPlayGlyph, statsPlayGap = 12, 8
)

// statsPlayWords is the room the play button gives its words, and
// statsPlayWidth the button's own width, for the longest it will read.
func statsPlayWords(widest string) float32 {
	return float32(math.Ceil(float64(statsMeasure(widest, text13.px, 0)))) + 2
}

func statsPlayWidth(widest string) float32 {
	return statsPlayPadL + statsPlayGlyph + statsPlayGap + statsPlayWords(widest) + statsPlayPadR
}

// statsStep is a square button with a chevron: a step to the period, the
// month or the day before or after. off is a binding; step runs on a
// click, and an off step takes none.
func (s *Shell) statsStep(key, label, glyph string, size float32, off func() bool, step func()) {
	k := &s.k
	// The chevron takes the button's ink: muted, bright under the pointer,
	// and faint while off, which wins over the pointer.
	ui.ButtonBase().Key("stats-"+key).Style(style.NoShrink(true), style.Width(size), style.Height(size), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), style.Justify(style.Center), style.Align(style.Center),
		style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
		s.statsHover(func(k *theme.Tokens) style.Attr {
			return style.Of(style.Hover(style.TextColor(k.Foreground)), style.Disabled(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.35))))
		})).
		Label(label).Tooltip(label).Disabled(off).DimDisabled(false).
		OnClick(s.act(func() {
			if !off() {
				step()
			}
		})).Children(func() {
		ui.Icon(icon(glyph)).Style(style.FontSize(16))
	})
}

func statsTrackURIs(tracks []history.TopItem) []string {
	uris := make([]string, 0, len(tracks))
	for i := range tracks {
		uris = append(uris, tracks[i].Ref)
	}
	return uris
}

// statsOverview is the page under its header: the totals, the three top
// lists, and when the listening happened, for the answer k holds. It is
// made anew for each answer; what follows the window's width is a binding.
func (s *Shell) statsOverview(st *statsState, k statsOverviewKey) {
	o, by := k.o, k.by
	today := ui.Untrack(func() time.Time { return s.now })
	cols := ui.NewMemo(bind(s, s.statsColumns))
	s.statsTotals(o, k.before)
	// Each list is the head of a ranking: where there is more of it, its
	// heading ends with the way to all of it (aria.fm-wl67.19). The rows
	// hold every card they have and show as many as the row has columns.
	if len(o.Artists) > 0 {
		s.statsSection(history.KindArtists, "Top artists", "", 16, o.Totals.Artists, func() int { return min(len(o.Artists), cols.Get()) }, func() {
			s.statsCardRow("stats-artists", cols.Get, len(o.Artists), func(i int) { s.statsArtistCard(&o.Artists[i], i+1, by) })
		})
	}
	if n := min(len(o.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, o.Totals.Tracks, func() int { return n }, func() { s.statsTracks(o.Tracks, n, by) })
	}
	if len(o.Albums) > 0 {
		s.statsSection(history.KindAlbums, "Top albums", "", 16, o.Totals.Albums, func() int { return min(len(o.Albums), cols.Get()) }, func() {
			s.statsCardRow("stats-albums", cols.Get, len(o.Albums), func(i int) { s.statsAlbumCard(&o.Albums[i], i+1, by) })
		})
	}
	if k.genres != nil {
		s.statsGenres(k.genres, by)
	}
	s.statsCharts(st, o, k.cur, today)
}

// statsSection is one of the Overview's top lists under its heading: the
// shown first of a ranking of total, shown a binding. With more of the
// ranking than the list shows, the heading ends with "Show all" and how
// long the ranking is, which opens it as a page. A note stands after the
// title in the quieter ink, and is what gives way where the line is short.
func (s *Shell) statsSection(kind history.TopKind, title, note string, gap float32, total int, shown func() int, body func()) {
	k := &s.k
	ui.Column().Key("stats-section-" + string(kind)).Style(style.Gap(gap)).Children(func() {
		s.anchorable("heading:"+string(kind), ui.Row().Key("stats-heading").Style(style.Height(textLG.line), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween))).Children(func() {
			if note == "" {
				textLG.on(ui.Text(title)).Style(style.SingleLine(true), style.MinWidth(0))
			} else {
				ui.Row().Key("stats-heading-words").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Baseline)).Children(func() {
					textLG.on(ui.Text(title)).Style(style.NoWrap(true), style.NoShrink(true))
					text13.on(ui.Text(" · "+note)).Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0))
				})
			}
			words := "Show all " + comma(total)
			ui.Show(func() bool { return total > shown() }, func() {
				// The link says of what, for whoever cannot see where it
				// stands.
				ui.ButtonBase().Key("stats-all").Group().Style(style.NoShrink(true), style.Height(textLG.line), style.Justify(style.Center), style.Align(style.Center), style.Cursor(style.CursorPointer)).
					Label(words + " " + string(kind)).
					OnClick(s.act(func() { s.navigate(route{kind: "stats-top", id: string(kind)}) })).
					Children(func() {
						text13.on(ui.Text(words)).Style(style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.MutedForeground })),
							s.statsHover(func(k *theme.Tokens) style.Attr { return style.GroupHover(style.TextColor(k.Foreground)) }), style.NoWrap(true))
					})
			})
		})
		body()
	})
}

// statsCardRow is one row of cards, cols wide (a binding): a row the
// period cannot fill keeps its columns' width. It holds all n cards and
// shows the first cols of them, so a change of cols shows or hides the
// ones at its end rather than making the row anew.
func (s *Shell) statsCardRow(key string, cols func() int, n int, card func(i int)) {
	ui.Column().Key(key).Style(style.Columns(func() style.TrackList { return style.Repeat(cols(), style.Fr(1)) }), style.Gap(statsRowGap), style.Align(style.Start)).Children(func() {
		for i := range n {
			ui.Show(func() bool { return i < cols() }, func() {
				ui.Column().Key(i).Style(style.MinWidth(0)).Children(func() { card(i) })
			})
		}
	})
}

// statsTotal is one card of a band of totals: a number under its label,
// and under the number a line that begins with word and goes on with rest:
// "+18%" and " vs the 4 weeks before", "31" and " for the first time".
// An empty word says nothing.
type statsTotal struct {
	label      string
	value      int64
	word, rest string
	// strong draws word in the foreground: a rise.
	strong bool
	// glyph makes the card a tile, as the Overview's are (aria.fm-wl67.28):
	// the glyph in a rose chip before the label, and word a change in a
	// pill, after an arrow that says which way, dir, it went.
	glyph *ui.SVG
	dir   int
	// hero is the tile two columns wide, its number larger, its change
	// spelled out where it stands in a row of all of them.
	hero bool
}

// statsTotals is the Overview's band of five numbers, each over how it
// moved against the range before: Minutes the hero and four beside it
// (aria.fm-wl67.28). before is what they are compared with.
func (s *Shell) statsTotals(o *history.Overview, before string) {
	t, p := o.Totals, o.Previous
	before = " " + before
	moved := func(label string, glyph *ui.SVG, now, was int64) statsTotal {
		cell := statsTotal{label: label, value: now, rest: before, glyph: glyph}
		if change, ok := history.Change(now, was); ok && o.HasPrevious {
			cell.word = statsChange(change)
			cell.dir = 1
			if change < 0 {
				cell.dir = -1
			}
		}
		return cell
	}
	minutes := moved("Minutes", icon("clock"), t.Ms/60_000, p.Ms/60_000)
	minutes.hero = true
	s.statsBand("stats-totals", []statsTotal{
		minutes,
		moved("Plays", solidIcon("play"), int64(t.Count), int64(p.Count)),
		moved("Tracks", quarterNote(), int64(t.Tracks), int64(p.Tracks)),
		moved("Artists", icon("user"), int64(t.Artists), int64(p.Artists)),
		moved("Albums", icon("disc-3"), int64(t.Albums), int64(p.Albums)),
	}, []int{1, 2, 2})
}

// The Overview's tiles (aria.fm-wl67.28): one height whatever is in them,
// the change line one pill tall.
const (
	statsTileH    = 148
	statsPillH    = 20
	statsArrow    = 14
	statsArrowGap = 6
	statsPillPadX = 8
)

// statsBandFit is how a band of totals stands in the room it has: in one
// row or in the rows of narrow, its numbers' size and the hero's, and
// which change lines are spelled out.
type statsBandFit struct {
	one                  bool
	size, hero           float32
	spelled, heroSpelled bool
}

// statsBandFitOf fits cells, a band of totals, to a page inner wide.
func statsBandFitOf(cells []statsTotal, narrow []int, inner float32) statsBandFit {
	const gap, padX = 12, 20
	tiled := cells[0].glyph != nil
	span := func(ce statsTotal) float32 {
		if ce.hero {
			return 2
		}
		return 1
	}
	var cols float32
	for _, ce := range cells {
		cols += span(ce)
	}
	least := float32(statsTotalMin)
	if tiled {
		least = statsTileMin
	}
	rows := []int{len(cells)}
	if inner < cols*least+(cols-1)*gap {
		rows = narrow
	}
	f := statsBandFit{one: len(rows) == 1}
	// Each card's room, the narrowest of its kind: a row's columns share
	// what its gaps leave, and a card takes its span of them and the gaps
	// between.
	heroRoom, room := float32(math.MaxFloat32), float32(math.MaxFloat32)
	next := 0
	for _, n := range rows {
		var across float32
		for _, ce := range cells[next : next+n] {
			across += span(ce)
		}
		col := (inner - gap*(across-1)) / across
		for _, ce := range cells[next : next+n] {
			r := span(ce)*col + (span(ce)-1)*gap - 2*padX - 2
			if ce.hero {
				heroRoom = min(heroRoom, r)
			} else {
				room = min(room, r)
			}
		}
		next += n
	}
	// The pill a change is drawn in, and the arrow before it.
	pillW := func(ce statsTotal) float32 {
		if ce.word == "" {
			return 0
		}
		return statsArrow + statsArrowGap + statsMeasure(ce.word, textXS.px, 500) + 2*statsPillPadX
	}
	// The numbers share one size: the largest at which the longest fits.
	// Their line is one height whatever the size: a smaller number leaves
	// the card as tall. The hero's is its own, beside its change.
	top := float32(36)
	if tiled {
		top = 40
	}
	f.size = statsFit(room, top, func(px float32) float32 {
		var widest float32
		for _, ce := range cells {
			if !ce.hero {
				widest = max(widest, statsMeasure(comma(int(ce.value)), px, 300))
			}
		}
		return widest
	})
	f.spelled = true
	for _, ce := range cells {
		if ce.hero {
			reserve := float32(0)
			if ce.word != "" {
				reserve = 12 + pillW(ce)
			}
			f.hero = statsFit(heroRoom-reserve, 56, func(px float32) float32 { return statsMeasure(comma(int(ce.value)), px, 300) })
			// The hero says against what only in a row of all five, and
			// where the whole line fits beside its number.
			if f.one && ce.word != "" {
				need := statsMeasure(comma(int(ce.value)), f.hero, 300) + 12 + pillW(ce) + 8 + statsMeasure(strings.TrimSpace(ce.rest), text13.px, 0)
				f.heroSpelled = need <= heroRoom
			}
			continue
		}
		if ce.word != "" && statsMeasure(ce.word+ce.rest, textXS.px, 0) > room {
			f.spelled = false
		}
	}
	return f
}

// statsBand is a band of totals: one row where each column is
// statsTotalMin wide or more (statsTileMin for tiles), the hero taking two
// columns and the gap between them, and below that the rows of narrow,
// each complete.
//
// The cards are one height whatever the period and whatever moved
// (aria.fm-wl67.20): the line under a number is always there and is one
// line. A number with nothing to say of it leaves the line empty: nothing
// to report is not reported. Where a card cannot hold a whole line, "+18%
// vs the 4 weeks before", it gives the word alone and says the rest when
// pointed at; the Overview's small tiles always do, and its hero spells
// the line out only in a row of all five.
//
// How many stand in a row follows the room the page has, not the numbers,
// so a period with longer numbers is laid out as any other; a number too
// long for its card is set smaller on the same line, never cut short. The
// band is made anew only where that fit changes, not at each step of a
// resize.
func (s *Shell) statsBand(key string, cells []statsTotal, narrow []int) {
	const gap, padX = 12, 20
	tiled := cells[0].glyph != nil
	inner := ui.NewMemo(bind(s, s.statsInner))
	fit := ui.NewMemo(func() statsBandFit { return statsBandFitOf(cells, narrow, inner.Get()) })
	ui.Column().Key(key).Style(style.Gap(gap)).Children(func() {
		ui.DynamicOn(fit.Get, func(f statsBandFit) {
			rows := []int{len(cells)}
			if !f.one {
				rows = narrow
			}
			size, hero := textSize{px: f.size, line: 44}, textSize{px: f.hero, line: 60}
			next := 0
			for ri, n := range rows {
				ui.Row().Key(ri).Style(style.Gap(gap), style.Align(style.Stretch)).Children(func() {
					for _, ce := range cells[next : next+n] {
						switch {
						case ce.hero:
							s.statsTile(ce, hero, padX, f.heroSpelled)
						case tiled:
							s.statsTile(ce, size, padX, false)
						default:
							s.statsCard(ce, size, padX, f.spelled)
						}
					}
				})
				next += n
			}
		})
	})
}

// statsCard is a card of the Recap's band: its label, its number, and the
// line under it, the word alone where the line does not fit.
func (s *Shell) statsCard(ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	ui.Column().Key(ce.label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(18, padX, 18, padX), style.Gap(6), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border }))).Children(func() {
		text10.on(ui.Text(strings.ToUpper(ce.label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(muted))
		size.on(ui.Text(comma(int(ce.value)))).Style(style.FontWeight(300), style.FontFeatures("tnum"), style.SingleLine(true))
		ui.Row().Key("moved").Style(style.Height(textXS.line), style.MinWidth(0)).Children(func() {
			if ce.word == "" {
				return
			}
			line := textXS.on(ui.RichText(func() {
				ui.Text(ce.word).Style(style.TextColor(s.color(func() style.Color {
					if ce.strong {
						return k.Foreground
					}
					return k.MutedForeground
				})))
				if spelled {
					ui.Text(ce.rest).Style(style.TextColor(muted))
				}
			})).Style(style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
			if !spelled {
				line.Tooltip(ce.word + ce.rest)
			}
		})
	})
}

// statsTile is a tile of the Overview's band (aria.fm-wl67.28): the glyph's
// chip and the label on one line at its top, the number at its foot over
// the change, or beside it on the hero, which is filled with a rose wash
// and a large faint clock cut off at its corner. A tile holds still: no
// lift, no scale.
func (s *Shell) statsTile(ce statsTotal, size textSize, padX float32, spelled bool) {
	const gap = 12
	// The tile's place in its row is a bare box: the layout counts padding
	// and border on top of a basis, so they are drawn inside it, and the
	// hero is two columns and a gap whatever they are.
	slot := ui.Column().Key(ce.label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
	s.anchorable("tile:"+ce.label, slot)
	if ce.hero {
		slot.Style(style.Grow(2), style.Basis(gap))
	}
	slot.Children(func() { s.statsTileBody(ce, size, padX, spelled) })
}

// statsTileBody is the tile in its slot.
func (s *Shell) statsTileBody(ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	tile := ui.Column().Key("tile").Style(style.Height(statsTileH), style.MinWidth(0), style.Padding(18, padX, 18, padX), style.Justify(style.SpaceBetween), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })), s.lightShadow(tileShadow))
	if ce.hero {
		tile.Style(style.Overflow(style.Clip), style.Dynamic(bind(s, func() style.Attr {
			return ui.GradientFill(ui.LinearGradient{From: lerpColor(k.Card, k.Primary, 0.14), To: k.Card, Angle: 135, End: 0.6})
		})))
	} else {
		tile.Style(style.Background(s.color(func() style.Color { return k.Card })))
	}
	tile.Children(func() {
		if ce.hero {
			ui.Icon(thinIcon("clock", 1)).Style(style.FontSize(150), style.Position(style.Absolute), style.Right(-34), style.Bottom(-40), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Primary, 0.16) })))
		}
		ui.Row().Key("head").Style(style.Gap(10), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			ui.Row().Key("chip").Style(style.Width(30), style.Height(30), style.NoShrink(true), style.Radius(9), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Primary, 0.14) })), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				ui.Icon(ce.glyph).Style(style.FontSize(16), style.TextColor(s.color(func() style.Color { return k.Primary })))
			})
			text10.on(ui.Text(strings.ToUpper(ce.label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0))
		})
		number := func() {
			size.on(ui.Text(comma(int(ce.value)))).Style(style.FontWeight(300), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
		}
		if ce.hero {
			ui.Row().Key("foot").Style(style.Gap(12), style.Align(style.Baseline), style.MinWidth(0)).Children(func() {
				number()
				s.statsMoved(ce, spelled)
			})
			return
		}
		ui.Column().Key("foot").Style(style.Gap(6), style.MinWidth(0)).Children(func() {
			number()
			s.statsMoved(ce, false)
		})
	})
}

// statsMoved is a tile's change line, one pill tall: the arrow in the
// rise's or the fall's ink, 6 before the pill and outside it, the pill
// the percentage on the tint, signed so that the way it went never rests
// on the color alone. Spelled, the line goes on in the quieter ink; where
// it does not, the whole of it is the tooltip. No change leaves the line
// empty (aria.fm-wl67.28).
func (s *Shell) statsMoved(ce statsTotal, spelled bool) {
	k := &s.k
	line := ui.Row().Key("moved").Style(style.Height(statsPillH), style.Gap(8), style.Align(style.Center), style.MinWidth(0))
	if ce.word != "" && !spelled {
		line.Tooltip(ce.word + ce.rest)
	}
	line.Children(func() {
		if ce.word == "" {
			return
		}
		arrow := "arrow-up-right"
		ink := s.color(func() style.Color { return k.Positive })
		tint := s.color(func() style.Color { return k.PositiveTint })
		if ce.dir < 0 {
			arrow = "arrow-down-right"
			ink = s.color(func() style.Color { return k.Negative })
			tint = s.color(func() style.Color { return k.NegativeTint })
		}
		ui.Row().Key("change").Style(style.Gap(statsArrowGap), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			ui.Icon(thinIcon(arrow, 2.5)).Style(style.FontSize(statsArrow), style.TextColor(ink))
			ui.Row().Key("pill").Style(style.Height(statsPillH), style.Padding(0, statsPillPadX, 0, statsPillPadX), style.Radius(statsPillH/2), style.Background(tint), style.Align(style.Center)).Children(func() {
				textXS.on(ui.Text(ce.word)).Style(style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(ink), style.NoWrap(true))
			})
		})
		if spelled {
			text13.on(ui.Text(strings.TrimSpace(ce.rest))).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.SingleLine(true), style.MinWidth(0))
		}
	})
}

// statsFit is the largest of the totals' sizes up to top at which what is
// measured fits the room, and the smallest where none does.
func statsFit(room, top float32, measure func(px float32) float32) float32 {
	sizes := []float32{56, 48, 40, 36, 30, 24, 20, 16}
	for _, px := range sizes {
		if px <= top && measure(px) <= room {
			return px
		}
	}
	return sizes[len(sizes)-1]
}

// statsChange is a change as the page writes it: +18%, −6%, and nothing
// for a number that did not move by a whole percent.
func statsChange(fraction float64) string {
	pct := int(math.Round(fraction * 100))
	switch {
	case pct > 0:
		return "+" + comma(pct) + "%"
	case pct < 0:
		return "−" + comma(-pct) + "%"
	}
	return ""
}

// statsStat is an item's number under the page's ranking: its plays, or the
// time they lasted.
func statsStat(it *history.TopItem, by history.Order) string {
	if by == history.ByTime {
		return statsListened(it.Ms)
	}
	return plural(it.Count, "play")
}

// statsListened is a listening time in words: 48 min, 5 h 12 min.
func statsListened(ms int64) string {
	min := int(ms / 60_000)
	if min < 60 {
		return itoa(min) + " min"
	}
	return comma(min/60) + " h " + itoa(min%60) + " min"
}

// refID is the id at the end of a ref, which the pages are opened by.
func refID(ref string) string {
	if i := strings.LastIndex(ref, ":"); i >= 0 {
		return ref[i+1:]
	}
	return ref
}

// statsCardLines are a card's two lines: the rank and the name, and under
// the name the plays.
func (s *Shell) statsCardLines(rank int, name, stat string) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	ui.Row().Style(style.Margin(10, 0, 0, 0), style.Gap(8), style.Align(style.Baseline)).Children(func() {
		text11.on(ui.Text(itoa(rank))).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			textSM.on(ui.Text(name)).Style(style.SingleLine(true), style.MinWidth(0))
			text11.on(ui.Text(stat)).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// statsArtistOf is the artist of an id once it has been read, read beside
// the main thread the first time: nil until then and for no id. It reads
// the Shell, so it is called in a binding or a handler.
func (s *Shell) statsArtistOf(id string) *types.Artist {
	if id == "" {
		return nil
	}
	ar, _, _ := load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	return ar
}

// statsCover is a card's cover, its picture's address a binding that
// reads the Shell: the card shows the fallback glyph until the address is
// known, and its picture from then on.
func (s *Shell) statsCover(url func() string, alt string, radius float32, glyph string) {
	k := &s.k
	ui.DynamicOn(bind(s, url), func(u string) {
		s.cardCover(u, alt, radius, false, func() {
			ui.Icon(thinIcon(glyph, 1.25)).Style(style.FontSize(28), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.4) })))
		})
	})
}

// statsArtistCard is one of the top artists: the picture the artist page
// has, the rank and name, and the plays. An artist the log only has a name
// for has no page to open.
func (s *Shell) statsArtistCard(it *history.TopItem, rank int, by history.Order) {
	s.statsArtist("stats-artist-"+itoa(rank), it, func() { s.statsCardLines(rank, it.Name, statsStat(it, by)) })
}

// statsArtist is an artist as a card: the picture, and under it lines. It
// opens the artist's page in Stats, and the catalog's page is one step
// further, from there or from the card's menu (aria.fm-zb1b).
func (s *Shell) statsArtist(key string, it *history.TopItem, lines func()) {
	id := refID(it.Ref)
	b := ui.ButtonBase().Key(key).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "").DimDisabled(false)
	s.anchorable("stats-card:"+key, b)
	if id != "" {
		b.Style(style.Cursor(style.CursorPointer)).Group()
		b.OnClick(s.act(func() { s.navStatsArtist(it.Ref) }))
		s.onRightClick(b, func(at ui.Point) {
			if ar := s.statsArtistOf(id); ar != nil {
				s.openStatsArtistMenu(at, ar)
			}
		})
	}
	b.Children(func() {
		if id != "" {
			s.statsCardHover()
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.statsCover(func() string {
				if ar := s.statsArtistOf(id); ar != nil {
					return artURL(ar.Images, "large")
				}
				return ""
			}, it.Name, roundFull, "user")
			lines()
		})
	})
}

// statsCardHover is a Stats card's answer to the pointer: the Library
// cards' panel behind the tile (albumCard, aria.fm-x8xt), reaching
// statsHoverPad past it. It is a layer of its own, placed out of the flow,
// so the card's box, and the grid, stay as they were. Made first among the
// card's children, it is drawn behind them; the card is the group whose
// hover shows it.
func (s *Shell) statsCardHover() {
	k := &s.k
	ui.Box().Key("hover").Style(style.Position(style.Absolute), style.Top(-statsHoverPad), style.Left(-statsHoverPad), style.Right(-statsHoverPad), style.Bottom(-statsHoverPad),
		style.Radius(rounded), s.themed(func() style.Attr { return style.GroupHover(style.Background(theme.WithAlpha(k.Secondary, 0.4))) }))
}

// statsHoverPad is how far the hover panel reaches past a card's tile.
const statsHoverPad = 8

// statsAlbumCard is one of the top albums.
func (s *Shell) statsAlbumCard(it *history.TopItem, rank int, by history.Order) {
	id := refID(it.Ref)
	b := ui.ButtonBase().Key("stats-album-" + itoa(rank)).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "").DimDisabled(false)
	s.anchorable("stats-album:"+itoa(rank), b)
	if id != "" {
		b.Style(style.Cursor(style.CursorPointer)).Group()
		b.OnClick(s.act(func() {
			if al := s.statsAlbum(id); al != nil {
				s.hintAlbum(al)
			}
			s.navAlbum(id)
		}))
		s.onRightClick(b, func(at ui.Point) {
			if al := s.statsAlbum(id); al != nil {
				s.openAlbumMenu(at, al)
			}
		})
	}
	b.Children(func() {
		if id != "" {
			s.statsCardHover()
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.statsCover(func() string {
				if al := s.statsAlbum(id); al != nil {
					return artURL(al.Images, "large")
				}
				return ""
			}, it.Name, roundSM, "disc-3")
			s.statsCardLines(rank, it.Name, statsStat(it, by))
		})
	})
}

// statsTracks is the top n of items as track rows, each behind its rank
// and showing its plays where a track list shows the length. From lg they
// stand two to a row, read across, as the canvas has them: a grid whose
// columns follow the width, so a step across lg moves the rows and makes
// none anew.
func (s *Shell) statsTracks(items []history.TopItem, n int, by history.Order) {
	// A row plays every track the page has from itself, not only the n
	// shown, as v0.11's did.
	uris := statsTrackURIs(items)
	items = items[:n]
	per := ui.NewMemo(bind(s, func() int { return statsTracksPer(s.layoutW()) }))
	// Numbered down each column, then the next, as a ranked list reads
	// (aria.fm-38dv): the cells fill by column, in as many rows as the
	// longest column needs. The tree, and so Tab, stays 1 to n.
	ui.Column().Key("stats-tracks").Style(
		style.Columns(func() style.TrackList { return style.Repeat(per.Get(), style.Fr(1)) }),
		style.Rows(func() style.TrackList { return style.Repeat((n+per.Get()-1)/per.Get(), style.FitContent()) }),
		style.AutoFlow(style.FlowColumn),
		style.GapX(func() float32 {
			if per.Get() > 1 {
				return 40
			}
			return 0
		}), style.GapY(2), style.Align(style.Center)).Children(func() {
		for i := range n {
			s.statsTrackItem(items, uris, i, len(items), by, nil)
		}
	})
}

// statsTracksPer is how many ranked tracks stand in a line.
func statsTracksPer(w float32) int {
	if w < bpLG {
		return 1
	}
	return 2
}

// statsTrackRowKey is what a ranked track's row is made for: whether it
// is the track playing, and whether its cover is in hand.
type statsTrackRowKey struct {
	current, playing, pending, cover bool
}

// statsRankWidth is how wide the rank's cell is in a ranking n long: as
// wide as its longest rank, which is in a font of one width (18 and 24
// for two and three figures, and 6 more a figure, aria.fm-p61s).
func statsRankWidth(n int) float32 {
	w := float32(18)
	for n > 99 {
		w += 6
		n /= 10
	}
	return w
}

// statsTrackItem is items[i] of a ranking of tracks n long, behind its
// rank. A row plays uris from itself, and wears the cover images gives
// its album; nil is the album's own read.
func (s *Shell) statsTrackItem(items []history.TopItem, uris []string, i, n int, by history.Order, images func(id string) []types.Image) {
	k := &s.k
	rank := statsRankWidth(n)
	it := &items[i]
	ui.Row().Key(i).Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
		text11.on(ui.Text(itoa(i+1))).Style(style.Width(rank), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.NoShrink(true), style.NoWrap(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			s.statsTrackRow("stats-track-"+itoa(i), it, by, images, func(uri string) { s.playTrackList(uris, uri) })
		})
	})
}

// statsTrackRow is a top track as a track row, made anew as it starts or
// stops playing and as its cover arrives.
func (s *Shell) statsTrackRow(key string, it *history.TopItem, by history.Order, images func(id string) []types.Image, play func(uri string)) {
	ui.DynamicOn(bind(s, func() statsTrackRowKey {
		t := statsTrackOf(s, it, images)
		cur := ""
		if s.st.track != nil {
			cur = s.st.track.URI
		}
		return statsTrackRowKey{
			current: cur == t.URI,
			playing: cur == t.URI && s.st.playing,
			pending: s.pendingPlayURI == t.URI,
			cover:   len(t.Album.Images) > 0,
		}
	}), func(rk statsTrackRowKey) {
		t := ui.Untrack(func() *types.Track { return statsTrackOf(s, it, images) })
		s.trackRow(key, t, trackRowOpts{
			current:   fixed(rk.current),
			playing:   fixed(rk.playing),
			pending:   fixed(rk.pending),
			hideAlbum: true,
			trailing:  statsStat(it, by),
			onPlay:    play,
		})
	})
}

// statsTrack is a top track as the track row takes one. Its cover is its
// album's, which the album page's cache has or fetches. It reads the
// Shell, so it is called in a binding or a handler.
func statsTrack(s *Shell, it *history.TopItem) *types.Track { return statsTrackOf(s, it, nil) }

// statsTrackOf is statsTrack with the cover images gives the album, where
// a list reads its rows' covers together.
func statsTrackOf(s *Shell, it *history.TopItem, images func(id string) []types.Image) *types.Track {
	t := &types.Track{ID: refID(it.Ref), URI: it.Ref, Name: it.Name, DurationMs: int(it.DurationMs)}
	for _, a := range it.Artists {
		t.Artists = append(t.Artists, types.Artist{ID: refID(a.Ref), URI: a.Ref, Name: a.Name})
	}
	t.Album = types.Album{ID: refID(it.AlbumRef), URI: it.AlbumRef, Name: it.AlbumName}
	if images != nil {
		t.Album.Images = images(t.Album.ID)
	} else if al := s.statsAlbum(t.Album.ID); al != nil {
		t.Album.Images = al.Images
	}
	return t
}

// statsCoverChunk is how many rows of a long ranking have their albums
// read together: as many as the service answers in one request.
const statsCoverChunk = 20

// statsCoverRetry is how long after each refusal a chunk of covers is
// asked for again, before its rows are left without.
var statsCoverRetry = []time.Duration{3 * time.Second, 10 * time.Second, 30 * time.Second}

// statsCoversAt is the covers of the albums of the chunk of items that
// items[i] is in, by album id, once they are read. A long ranking read an
// album a row, and the service refused them (429) a few hundred rows down,
// which left those rows without covers (aria.fm-p61s). It reads the
// Shell, so it is called in a binding.
func (s *Shell) statsCoversAt(items []history.TopItem, i int) map[string][]types.Image {
	from := i - i%statsCoverChunk
	var ids []string
	for j := from; j < min(from+statsCoverChunk, len(items)); j++ {
		if id := refID(items[j].AlbumRef); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	got, _, _ := load(s, "stats:covers:"+strings.Join(ids, ","), func(b Backend) (map[string][]types.Image, error) {
		var albums []types.Album
		var err error
		for try := 0; ; try++ {
			if albums, err = b.GetAlbums(ids); err == nil || try == len(statsCoverRetry) {
				break
			}
			time.Sleep(statsCoverRetry[try])
		}
		if err != nil {
			return nil, err
		}
		out := make(map[string][]types.Image, len(albums))
		for i := range albums {
			out[albums[i].ID] = albums[i].Images
		}
		return out, nil
	})
	return got
}

// statsCharts are the three cards on when the listening happened: the hour
// of the day, the day of the week, and each day of the period. The first
// two count plays; the days are shaded by the time listened. The calendar
// stands beside the two bar charts from md, which share a column: it is as
// tall as the pair. On a narrow window the three stack. Which is a binding
// of the cards' row, so a step across md moves the cards and makes none
// anew.
func (s *Shell) statsCharts(st *statsState, o *history.Overview, cur history.Range, today time.Time) {
	k := &s.k
	hours := make([]int, 24)
	for h := range hours {
		hours[h] = o.Dates.Hours[h].Count
	}
	// The week reads Monday to Sunday.
	week := make([]int, 7)
	for i := range week {
		week[i] = o.Dates.Weekdays[(i+1)%7].Count
	}
	days := statsSpanOf(o, cur, today)
	md := ui.NewMemo(bind(s, func() bool { return s.winW >= bpMD }))
	// across is the calendar card's width: the content's below md, and
	// 40% of it within the card's limits from md.
	across := ui.NewMemo(bind(s, func() float32 {
		room := s.statsInner()
		if s.winW < bpMD {
			return room
		}
		return float32(math.Round(float64(min(max(room*0.4, statsCalMin), statsCalMax))))
	}))
	ui.Row().Key("stats-charts").Style(style.Direction(func() style.Axis {
		if md.Get() {
			return style.Horizontal
		}
		return style.Vertical
	}), style.Gap(12), style.Align(style.Stretch)).Children(func() {
		ui.Column().Key("stats-bars").Style(style.Grow(func() float32 {
			if md.Get() {
				return 1
			}
			return 0
		}), style.Basis(func() style.Length {
			if md.Get() {
				return 0
			}
			return style.Auto
		}), style.MinWidth(0), style.Gap(12)).Children(func() {
			s.statsChartCard("hours", "Time of day", "most at "+statsHour(statsPeak(hours)), func() {
				s.statsBars("Plays by hour of day", hours, 3, statsHour)
				s.statsAxis(style.SpaceBetween, "12 AM", "6 AM", "12 PM", "6 PM", "11 PM")
			}).Style(style.Grow(1))
			s.statsChartCard("weekdays", "Day of week", "most on "+statsWeekday(statsPeak(week)), func() {
				s.statsBars("Plays by weekday", week, 10, statsWeekday)
				s.statsAxis(style.SpaceAround, "MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN")
			}).Style(style.Grow(1))
		})
		// The calendar inside its card has the card's width less its
		// padding and border.
		s.statsChartCard("days", "Each day", statsMinutes(int64(o.PerDay.AverageMs))+" on average", func() {
			s.statsCalendar(st, days, func() float32 { return across.Get() - 2*statsCardPad - 2 })
			textXS.on(ui.Text("Choose a day to see what you played.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		}).Style(style.Width(func() style.Length {
			if md.Get() {
				return style.Px(across.Get())
			}
			return style.Auto
		}), style.NoShrink(true))
	})
}

// statsCardPad and statsCardGap are a chart card's padding and the room
// between its parts.
const (
	statsCardPad = 20
	statsCardGap = 14
)

// statsChartCard is a bordered card: its title, what stands out, a chart.
func (s *Shell) statsChartCard(key, title, note string, chart func()) ui.Element {
	k := &s.k
	card := s.anchorable("chart:"+key, ui.Column().Key("stats-chart-"+key)).Style(style.MinWidth(0), style.Padding(statsCardPad), style.Gap(statsCardGap), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })))
	card.Children(func() {
		text15.on(ui.RichText(func() {
			ui.Text(title).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
			ui.Text(" · " + note).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		})).Style(style.FontFeatures("tnum"))
		chart()
	})
	return card
}

// statsBars is a bar chart of plays: the tallest bar in the foreground,
// the rest behind it, and each bar's own number in its tooltip.
func (s *Shell) statsBars(label string, counts []int, gap float32, name func(i int) string) {
	s.statsBarsOf(label, counts, gap, func(i int) string { return name(i) + " · " + plural(counts[i], "play") })
}

// statsBarsOf is a bar chart of any counts, each bar saying tip.
func (s *Shell) statsBarsOf(label string, counts []int, gap float32, tip func(i int) string) {
	k := &s.k
	top := counts[statsPeak(counts)]
	ui.Row().Style(style.Height(statsBars), style.Gap(gap), style.Align(style.End)).Label(label).Children(func() {
		for i, n := range counts {
			high := float32(2)
			if top > 0 {
				high = max(2, float32(math.Round(float64(n)/float64(top)*statsBars)))
			}
			peak := n == top && top > 0
			ui.Box().Key(i).Style(style.Grow(1), style.Basis(0), style.Height(high), style.Radius(2), style.Background(s.color(func() style.Color {
				if peak {
					return k.Foreground
				}
				return theme.WithAlpha(k.Foreground, 0.45)
			}))).Tooltip(tip(i))
		}
	})
}

// statsAxis is the row of labels under a bar chart.
func (s *Shell) statsAxis(justify style.Alignment, labels ...string) {
	k := &s.k
	ui.Row().Style(style.Justify(justify)).Children(func() {
		for _, l := range labels {
			text10.on(ui.Text(l)).Style(style.Font(fontMono), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
		}
	})
}

// statsPeak is the index of the largest count, the earliest of equals.
func statsPeak(counts []int) int {
	at := 0
	for i, n := range counts {
		if n > counts[at] {
			at = i
		}
	}
	return at
}

// statsHour is an hour of the day as the charts name it: 9 pm.
func statsHour(h int) string {
	switch {
	case h == 0:
		return "12 am"
	case h < 12:
		return itoa(h) + " am"
	case h == 12:
		return "12 pm"
	}
	return itoa(h-12) + " pm"
}

// statsWeekday names a day of the Monday-first week.
func statsWeekday(i int) string { return time.Weekday((i + 1) % 7).String() }

// statsMinutes is a listening time in minutes: 87 min.
func statsMinutes(ms int64) string { return comma(int(ms/60_000)) + " min" }

// statsReadOn asks for more of a list read a page at a time, with more,
// while can says there is more and nothing is on its way: as the
// listener's scrolling brings the rows in view within ahead of its end,
// and while what it has does not fill it, as the list asked each frame its
// last row in view was near its end. A list has nothing to scroll until
// it is filled. more changes the Shell's state.
func statsReadOn[T any, K comparable](s *Shell, l *ui.ListElement[T, K], scroll *ui.ScrollState, ahead int, can func() bool, more func()) {
	l.NearEnd(ahead).EndReached(func(int) {
		s.act(func() {
			if can() {
				more()
			}
		})()
	})
	// The check waits for the list to be laid out: rows that just came are
	// in the revision that wakes this watch, and the scroll's extent
	// follows them only once a frame has laid them out. A frame loop's
	// first run can be the frame that lays them out (a handler run from a
	// post, as an answer landing, runs before the frame it is drawn in),
	// so the check is its second. Read before then (as a timer or a post
	// would, in the same frame, before its layout), a page that fills the
	// list looked short and asked for the next at once (aria.fm-gt8g).
	ui.Watch(bind(s, func() bool { return scroll.MaxY() <= 0 && can() }), func(short, _ bool) {
		if !short {
			return
		}
		laid := false
		ui.OnFrame(func(ui.Frame) bool {
			if !laid {
				// This frame lays the rows out; the next reads them.
				laid = true
				return true
			}
			s.act(func() {
				if scroll.MaxY() <= 0 && can() {
					more()
				}
			})()
			return false
		})
	})
}

// listAtTop is whether a list shows its top, for KeepOffset: a list of
// the newest first, or one whose rows come in under the tail it showed
// while they were on their way, stays at its top as they come. A 1.0 list
// otherwise keeps the item at its top where it is, and the tail, at the
// top of an empty list, kept its place as the rows came above it: the
// list opened at its end (aria.fm-gt8g).
func listAtTop(scroll *ui.ScrollState) func() bool {
	return func() bool { return scroll.Y() <= 0 }
}
