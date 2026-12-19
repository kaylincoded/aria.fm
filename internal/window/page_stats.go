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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// statsState is what the Stats page keeps between frames.
type statsState struct {
	// The period and the order are the window's (statsView).
	*statsView
	// seen is the view's rev the page last drew.
	seen int
	// shown is the last Overview that arrived: it stays up while the next
	// one loads, so changing the period or coming back to the page does
	// not blank it.
	shown *history.Overview
	// gen is the nav's move count at the last frame. A new visit reads the
	// log again: plays have been recorded since.
	gen int
	// recorded is the shell's count of plays recorded, at the last frame:
	// a play recorded while the page is open is read in at once
	// (aria.fm-wl67.26).
	recorded int
	scroll   ui.ScrollState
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
	// genres is the last genre list that arrived, kept as shown is, and
	// genresAt when it was last asked for again while it was still being
	// gathered (page_stats_genres.go).
	genres   *history.Genres
	genresAt time.Time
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

// statsColumns is how many artist or album cards stand in a row, the
// page's px in from either side and statsRowGap apart (cardColumns).
func (s *Shell) statsColumns(w float32) int {
	return s.cardColumns(w, libraryPadX(w), statsRowGap)
}

func (s *Shell) statsPage(r route, w float32) {
	c := ui.Current()
	st := pageState(s, r, func() *statsState { return &statsState{statsView: &s.statsView} })
	// A new period starts the day calendar at its latest month.
	if st.seen != st.rev {
		st.seen, st.month = st.rev, 0
	}
	// Opened from another page for one name, an artist's or an album's:
	// Recents, narrowed to it (aria.fm-wl67.8).
	if r.id != "" && !st.asked {
		st.asked = true
		st.openRecents(s, 0)
		st.recents.text = r.id
	}
	// A new visit reads the log again: plays have been recorded since.
	if st.gen != s.nav.gen {
		st.gen, st.recorded = s.nav.gen, s.recorded
		st.refresh(s)
	}
	// A play recorded while the page is open is counted where it stands,
	// and the Recents list keeps as much of itself as it had read.
	if st.recorded != s.recorded {
		st.recorded = s.recorded
		pages := st.recents.pages
		st.refresh(s)
		st.recents.pages = pages
	}
	switch st.tab {
	case statsTabRecents:
		s.statsRecents(st, w)
		return
	case statsTabRecap:
		s.statsRecap(st, w)
		return
	}
	px := libraryPadX(w)
	// The listener's calendar is the clock's own zone.
	today := c.Now()
	loc := today.Location()
	cur, prev, hasPrev, period := st.ranges(today)
	// The day is in the key: a page left open past midnight asks again.
	key := st.asks(fmt.Sprintf("stats:overview:%s:%d:%s", period, st.by, today.Format(time.DateOnly)))
	q := history.OverviewQuery{
		Range: cur, Prev: prev, HasPrev: hasPrev, By: st.by, Loc: loc,
		Artists: statsCards, Tracks: statsTopTracks, Albums: statsCards,
	}
	o, done, err := load(s, key, func(b Backend) (*history.Overview, error) { return b.StatsOverview(q) })
	if done && err == nil && o != nil {
		st.shown = o
	}
	o = st.shown
	// The genres are asked for by themselves: they are read again while
	// artists are still being asked about, and the rest of the page is
	// not (aria.fm-wl67.12).
	gkey := st.asks(fmt.Sprintf("stats:genres:%s:%d:%s", period, st.by, today.Format(time.DateOnly)))
	gq := history.GenresQuery{Filter: cur.Filter(), By: st.by, Limit: statsGenreRows}
	g, gdone, gerr := load(s, gkey, func(b Backend) (*history.Genres, error) { return b.StatsGenres(gq) })
	if gdone {
		st.genres = nil
		if gerr == nil {
			st.genres = g
		}
	}
	if gdone && st.genres != nil && st.genres.Pending > 0 {
		if st.genresAt.IsZero() {
			st.genresAt = today
		}
		if left := statsGenresEvery - today.Sub(st.genresAt); left <= 0 {
			st.genresAt = today
			s.forget(gkey)
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		} else {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(left)
		}
	}

	var tracks []history.TopItem
	if o != nil {
		tracks = o.Tracks
	}
	s.statsFrame(st, w, func() { s.statsPlayButton(tracks) }, func() {
		// Neither choice moves the page: the header stays where it is, so
		// a list can be watched as its period or its order changes.
		s.statsChoices(st.statsView, w, today)
	}, func() {
		ui.ScrollView().Key("stats-scroll").TrackScroll(&st.scroll).Style(style.Grow(1), style.MinHeight(0), style.Padding(statsBodyTop, px+scrollGutter, 48, px)).Children(func() {
			ui.Column().Key("stats").Style(style.Gap(40)).Children(func() {
				switch {
				case o == nil && done && err != nil:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(err, "Could not read the history"), nil)
				case o == nil:
					s.skeletonRows(8)
				case o.Held == 0:
					s.emptyState("stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing here yet.", "Play a song and it appears when it ends.", nil)
				case o.Totals.Count == 0:
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing played "+st.quiet(today)+".", "A longer period has more.", nil)
				default:
					s.statsOverview(st, o, cur, today, w)
				}
			})
		})
	})
}

// statsChoices are the period's choices and the order's: the controls of
// the Overview, and of a ranking opened from it.
func (s *Shell) statsChoices(v *statsView, w float32, today time.Time) {
	s.statsGroup("period", func() {
		for _, sp := range statsSpans {
			if s.statsChoice(w, "span-"+itoa(int(sp.span)), sp.label, !v.custom && v.span == sp.span) {
				v.span, v.custom = sp.span, false
				v.rev++
			}
		}
		// The fifth choice, where the five fit in one group.
		if w >= bpSM {
			s.statsCustom(v, w, today)
		}
	})
	// A narrow window has no room for five, less still for a period's
	// name: there the fifth stands beside the group, in one of its
	// own, and goes under it when it must.
	if w < bpSM {
		s.statsGroup("period-own", func() { s.statsCustom(v, w, today) })
	}
	s.statsGroup("rank-by", func() {
		if s.statsChoice(w, "by-plays", "Plays", v.by == history.ByCount) {
			v.by = history.ByCount
		}
		if s.statsChoice(w, "by-time", "Time", v.by == history.ByTime) {
			v.by = history.ByTime
		}
	})
}

// statsCustom is the period group's last choice: a period of the
// listener's own. It opens the calendar, and once a period is shown it
// reads as that period and opens the calendar on it again.
func (s *Shell) statsCustom(st *statsView, w float32, today time.Time) {
	k := &s.k
	label := "Custom"
	if st.custom {
		label = periodWords(st.from, st.to, today)
	}
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	b := ui.ButtonBase().Key("stats-span-custom").Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center)).Label(label)
	ink := k.MutedForeground
	// Lit once it is the period shown; while its calendar is open and a
	// preset still is, it is only brighter.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case st.custom:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.Accent)
		ink = k.Foreground
	case b.Hovered() || s.datesOpenFor("stats-custom"):
		ink = k.Foreground
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text13.on(ui.Text(label)).Style(style.FontFeatures("tnum"), style.TextColor(ink), style.NoWrap(true))
	})
	b.OnClick(func() {
		var from, to time.Time
		if st.custom {
			from, to = st.from, st.to
		}
		s.openDates(b, "stats-custom", true, from, to, func(from, to time.Time) {
			st.custom, st.from, st.to = true, from, to
			st.rev++
		})
	})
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
// scrolls.
func (s *Shell) statsFrame(st *statsState, w float32, side, controls, body func()) {
	k := &s.k
	px := libraryPadX(w)
	ui.Column().Key("stats-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("stats-header").Style(style.NoShrink(true), style.Padding(24, px+scrollGutter, 16, px), style.Background(k.Background)).Children(func() {
			// As high with a button beside the title as without: the
			// tabs under it are where they were on every tab. The title
			// stands at the row's top, where the Library's does.
			ui.Row().Key("stats-title").Style(style.Height(statsControl), style.Margin(0, 0, 24, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				text2XL.on(ui.Text("Stats")).Style(style.FontWeight(300))
				if side != nil {
					side()
				}
			})
			tabs := func() {
				row := ui.Row().Key("stats-tabs").Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center))
				if w >= bpSM {
					// Beside controls of any height, the tabs are level.
					// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
					row.Height(statsControl)
				}
				row.Children(func() {
					// TODO(mygo 1.0): this handler changes st.tab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.tabPill("stats-tab-overview", "Overview", st.tab == statsTabOverview, w).OnClick(func() {
						st.tab = statsTabOverview
					})
					// Recents opens on now, and returns to it when asked again.
					s.tabPill("stats-tab-recents", "Recents", st.tab == statsTabRecents, w).OnClick(func() {
						st.openRecents(s, 0)
					})
					s.tabPill("stats-tab-recap", "Recap", st.tab == statsTabRecap, w).OnClick(func() {
						st.tab = statsTabRecap
					})
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w < bpSM {
				ui.Column().Key("stats-controls").Style(style.Gap(8)).Children(func() {
					tabs()
					ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
				})
				return
			}
			// The tab's controls go under the tabs together where they do
			// not fit beside them.
			ui.Row().Key("stats-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				tabs()
				ui.Spacer()
				ui.Row().Key("stats-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(controls)
			})
		})
		body()
	})
}

// statsGroup is a bordered set of choices of which one is on.
func (s *Shell) statsGroup(key string, choices func()) {
	// TODO(mygo 1.0): .BorderColor(s.k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("stats-"+key).Style(style.NoShrink(true), style.Height(statsControl), style.Padding(3), style.Gap(2), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(s.k.Border), style.Align(style.Stretch)).Children(choices)
}

// statsChoice is one choice in a statsGroup, and reports a click that
// changes the group.
func (s *Shell) statsChoice(w float32, key, label string, on bool) bool {
	k := &s.k
	// Closer together on a narrow window, as the tabs are: the periods
	// and the order share a line at 420.
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	b := ui.ButtonBase().Key("stats-"+key).Style(style.NoShrink(true), style.Padding(0, pad, 0, pad), style.Radius(roundSM), style.Justify(style.Center), style.Align(style.Center)).Label(label)
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.Accent)
		ink = k.Foreground
	case b.Hovered():
		ink = k.Foreground
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text13.on(ui.Text(label)).Style(style.TextColor(ink), style.NoWrap(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked() && !on
}

// statsPlayButton plays the period's top tracks, in rank order. It is as
// wide for 5 tracks as for 50, and a period with none keeps its place
// empty: the controls beside it stay where they are from one period to
// the next (aria.fm-wl67.20).
func (s *Shell) statsPlayButton(tracks []history.TopItem) {
	label := ""
	if len(tracks) > 0 {
		label = "Play top " + itoa(len(tracks))
	}
	if s.statsPlay("stats-play", label, "Play top 00") {
		s.playTrackList(statsTrackURIs(tracks), "")
	}
}

// statsPlay is the Stats pages' play button, as wide as widest needs
// whatever label reads. No label draws nothing and keeps the button's
// room. It reports a click.
func (s *Shell) statsPlay(key, label, widest string) bool {
	k := &s.k
	const padL, padR, glyph, gap, high = statsPlayPadL, statsPlayPadR, statsPlayGlyph, statsPlayGap, statsControl
	words := statsPlayWords(widest)
	width := statsPlayWidth(widest)
	if label == "" {
		// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key(key+"-none").Style(style.Width(width), style.Height(high), style.NoShrink(true))
		return false
	}
	// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.NoShrink(true), style.Width(width), style.Height(high), style.Padding(0, padR, 0, padL), style.Align(style.Center), style.Radius(roundFull)).Label(label)
	bg := k.Primary
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(bg).Children(func() {
		ui.Row().Style(style.Grow(1), style.Gap(gap), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(solidIcon("play")).Style(style.FontSize(glyph), style.TextColor(k.PrimaryFg))
			// TODO(mygo 1.0): .Width(words) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.PrimaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text13.on(ui.Text(label)).Style(style.Width(words), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.TextColor(k.PrimaryFg), style.NoWrap(true))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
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
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	words, _ := c.MeasureText(0, ui.Span{Text: widest, Style: style.Of(style.Font(fontSans), style.FontSize(text13.px), style.LetterSpacing(bodyTracking))})
	return float32(math.Ceil(float64(words))) + 2
}

func statsPlayWidth(widest string) float32 {
	return statsPlayPadL + statsPlayGlyph + statsPlayGap + statsPlayWords(widest) + statsPlayPadR
}

// statsStep is a square button with a chevron: a step to the period, the
// month or the day before or after. It reports a click, and none when off.
func (s *Shell) statsStep(key, label, glyph string, size float32, off bool) bool {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("stats-"+key).Style(style.NoShrink(true), style.Width(size), style.Height(size), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border), style.Justify(style.Center), style.Align(style.Center)).Label(label).Disabled(off)
	ink := k.MutedForeground
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case off:
		ink = theme.WithAlpha(k.MutedForeground, 0.35)
	case b.Hovered():
		ink = k.Foreground
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(ink))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return !off && b.Clicked()
}

func statsTrackURIs(tracks []history.TopItem) []string {
	uris := make([]string, 0, len(tracks))
	for i := range tracks {
		uris = append(uris, tracks[i].Ref)
	}
	return uris
}

// statsOverview is the page under its header: the totals, the three top
// lists, and when the listening happened.
func (s *Shell) statsOverview(st *statsState, o *history.Overview, cur history.Range, today time.Time, w float32) {
	cols := s.statsColumns(w)
	s.statsTotals(st, o, w)
	// Each list is the head of a ranking: where there is more of it, its
	// heading ends with the way to all of it (aria.fm-wl67.19).
	if n := min(len(o.Artists), cols); n > 0 {
		s.statsSection(history.KindArtists, "Top artists", "", 16, o.Totals.Artists, n, func() {
			s.statsCardRow("stats-artists", cols, n, func(i int) { s.statsArtistCard(&o.Artists[i], i+1, st.by) })
		})
	}
	if n := min(len(o.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, o.Totals.Tracks, n, func() { s.statsTracks(st, o, n, w) })
	}
	if n := min(len(o.Albums), cols); n > 0 {
		s.statsSection(history.KindAlbums, "Top albums", "", 16, o.Totals.Albums, n, func() {
			s.statsCardRow("stats-albums", cols, n, func(i int) { s.statsAlbumCard(&o.Albums[i], i+1, st.by) })
		})
	}
	if st.genres != nil {
		s.statsGenres(st.genres, st.by, w)
	}
	s.statsCharts(st, o, cur, today, w)
}

// statsSection is one of the Overview's top lists under its heading: the
// shown first of a ranking of total. With more of the ranking than the
// list shows, the heading ends with "Show all" and how long the ranking
// is, which opens it as a page. A note stands after the title in the
// quieter ink, and is what gives way where the line is short.
func (s *Shell) statsSection(kind history.TopKind, title, note string, gap float32, total, shown int, body func()) {
	k := &s.k
	ui.Column().Key("stats-section-" + string(kind)).Style(style.Gap(gap)).Children(func() {
		ui.Row().Key("stats-heading").Style(style.Height(textLG.line), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			if note == "" {
				textLG.on(ui.Text(title)).Style(style.SingleLine(true), style.MinWidth(0))
			} else {
				ui.Row().Key("stats-heading-words").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Baseline)).Children(func() {
					textLG.on(ui.Text(title)).Style(style.NoWrap(true), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text13.on(ui.Text(" · "+note)).Style(style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
				})
			}
			if total <= shown {
				return
			}
			words := "Show all " + comma(total)
			// The link says of what, for whoever cannot see where it stands.
			b := ui.ButtonBase().Key("stats-all").Style(style.NoShrink(true), style.Height(textLG.line), style.Justify(style.Center), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(words + " " + string(kind))
			ink := k.MutedForeground
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text13.on(ui.Text(words)).Style(style.FontFeatures("tnum"), style.TextColor(ink), style.NoWrap(true))
			})
			b.OnClick(func() {
				s.navigate(route{kind: "stats-top", id: string(kind)})
			})
		})
		body()
	})
}

// statsCardRow is one row of cards, cols wide: a row the period cannot
// fill keeps its columns' width.
func (s *Shell) statsCardRow(key string, cols, n int, card func(i int)) {
	ui.Row().Key(key).Style(style.Gap(statsRowGap), style.Align(style.Start)).Children(func() {
		for col := range cols {
			ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if col < n {
					card(col)
				}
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
// (aria.fm-wl67.28).
func (s *Shell) statsTotals(st *statsState, o *history.Overview, w float32) {
	t, p := o.Totals, o.Previous
	before := " " + st.before()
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
	s.statsBand("stats-totals", w, []statsTotal{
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
// long for its card is set smaller on the same line, never cut short.
func (s *Shell) statsBand(key string, w float32, cells []statsTotal, narrow []int) {
	c := ui.Current()
	const gap, padX = 12, 20
	tiled := cells[0].glyph != nil
	span := func(ce statsTotal) float32 {
		if ce.hero {
			return 2
		}
		return 1
	}
	inner := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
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
	one := len(rows) == 1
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
	measure := func(text string, px float32, weight int) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		need, _ := c.MeasureText(0, ui.Span{Text: text, Style: style.Of(style.Font(fontSans), style.FontSize(px), style.FontWeight(style.Weight(weight)), style.LetterSpacing(bodyTracking))})
		return need
	}
	// The pill a change is drawn in, and the arrow before it.
	pillW := func(ce statsTotal) float32 {
		if ce.word == "" {
			return 0
		}
		return statsArrow + statsArrowGap + measure(ce.word, textXS.px, 500) + 2*statsPillPadX
	}
	// The numbers share one size: the largest at which the longest fits.
	// Their line is one height whatever the size: a smaller number leaves
	// the card as tall. The hero's is its own, beside its change.
	size, hero := textSize{line: 44}, textSize{line: 60}
	top := float32(36)
	if tiled {
		top = 40
	}
	size.px = statsFit(room, top, func(px float32) float32 {
		var widest float32
		for _, ce := range cells {
			if !ce.hero {
				widest = max(widest, measure(comma(int(ce.value)), px, 300))
			}
		}
		return widest
	})
	spelled := true
	for _, ce := range cells {
		if ce.hero {
			reserve := float32(0)
			if ce.word != "" {
				reserve = 12 + pillW(ce)
			}
			hero.px = statsFit(heroRoom-reserve, 56, func(px float32) float32 { return measure(comma(int(ce.value)), px, 300) })
			continue
		}
		if ce.word != "" && measure(ce.word+ce.rest, textXS.px, 0) > room {
			spelled = false
		}
	}
	// The hero says against what only in a row of all five, and where the
	// whole line fits beside its number.
	heroSpelled := func(ce statsTotal) bool {
		if !one || ce.word == "" {
			return false
		}
		need := measure(comma(int(ce.value)), hero.px, 300) + 12 + pillW(ce) + 8 + measure(strings.TrimSpace(ce.rest), text13.px, 0)
		return need <= heroRoom
	}
	ui.Column().Key(key).Style(style.Gap(gap)).Children(func() {
		next := 0
		for ri, n := range rows {
			ui.Row().Key(ri).Style(style.Gap(gap), style.Align(style.Stretch)).Children(func() {
				for _, ce := range cells[next : next+n] {
					switch {
					case ce.hero:
						s.statsTile(ce, hero, padX, heroSpelled(ce))
					case tiled:
						s.statsTile(ce, size, padX, false)
					default:
						s.statsCard(ce, size, padX, spelled)
					}
				}
			})
			next += n
		}
	})
}

// statsCard is a card of the Recap's band: its label, its number, and the
// line under it, the word alone where the line does not fit.
func (s *Shell) statsCard(ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(ce.label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(18, padX, 18, padX), style.Gap(6), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text10.on(ui.Text(strings.ToUpper(ce.label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(k.MutedForeground))
		size.on(ui.Text(comma(int(ce.value)))).Style(style.FontWeight(300), style.FontFeatures("tnum"), style.SingleLine(true))
		ui.Row().Key("moved").Style(style.Height(textXS.line), style.MinWidth(0)).Children(func() {
			if ce.word == "" {
				return
			}
			ink := k.MutedForeground
			if ce.strong {
				ink = k.Foreground
			}
			spans := []ui.Span{{Text: ce.word, Style: style.TextColor(ink)}}
			if spelled {
				spans = append(spans, ui.Span{Text: ce.rest, Style: style.TextColor(k.MutedForeground)})
			}
			line := textXS.on(ui.Spans(spans)).Style(style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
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
	if ce.hero {
		// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		slot.Grow(2).Basis(gap)
	}
	slot.Children(func() { s.statsTileBody(ce, size, padX, spelled) })
}

// statsTileBody is the tile in its slot.
func (s *Shell) statsTileBody(ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	tile := ui.Column().Key("tile").Style(style.Height(statsTileH), style.MinWidth(0), style.Padding(18, padX, 18, padX), style.Justify(style.SpaceBetween), style.Radius(rounded), style.BorderWidth(1), style.BorderColor(k.Border))
	if ce.hero {
		// TODO(mygo 1.0): .LinearGradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		tile.Clip().LinearGradient(ui.LinearGradient{
			From: lerpColor(k.Card, k.Primary, 0.14), To: k.Card, Angle: 135, End: 0.6,
		})
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		tile.Background(k.Card)
	}
	tile.Children(func() {
		if ce.hero {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Primary, 0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(thinIcon("clock", 1)).Style(style.FontSize(150), style.Position(style.Absolute), style.Right(-34), style.Bottom(-40), style.TextColor(theme.WithAlpha(k.Primary, 0.16)))
		}
		ui.Row().Key("head").Style(style.Gap(10), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Primary, 0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("chip").Style(style.Width(30), style.Height(30), style.NoShrink(true), style.Radius(9), style.Background(theme.WithAlpha(k.Primary, 0.14)), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(ce.glyph).Style(style.FontSize(16), style.TextColor(k.Primary))
			})
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(strings.ToUpper(ce.label))).Style(style.LetterSpacing(0.1*text10.px), style.Font(fontMono), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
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
		ink, tint, arrow := k.Positive, k.PositiveTint, "arrow-up-right"
		if ce.dir < 0 {
			ink, tint, arrow = k.Negative, k.NegativeTint, "arrow-down-right"
		}
		ui.Row().Key("change").Style(style.Gap(statsArrowGap), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(thinIcon(arrow, 2.5)).Style(style.FontSize(statsArrow), style.TextColor(ink))
			// TODO(mygo 1.0): .Background(tint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("pill").Style(style.Height(statsPillH), style.Padding(0, statsPillPadX, 0, statsPillPadX), style.Radius(statsPillH/2), style.Background(tint), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(ce.word)).Style(style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(ink), style.NoWrap(true))
			})
		})
		if spelled {
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text13.on(ui.Text(strings.TrimSpace(ce.rest))).Style(style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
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
	ui.Row().Style(style.Margin(10, 0, 0, 0), style.Gap(8), style.Align(style.Baseline)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		text11.on(ui.Text(itoa(rank))).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			textSM.on(ui.Text(name)).Style(style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text11.on(ui.Text(stat)).Style(style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// statsArtistCard is one of the top artists: the picture the artist page
// has, the rank and name, and the plays. An artist the log only has a name
// for has no page to open.
func (s *Shell) statsArtistCard(it *history.TopItem, rank int, by history.Order) {
	s.statsArtist("stats-artist-"+itoa(rank), it, func() { s.statsCardLines(rank, it.Name, statsStat(it, by)) })
}

// statsArtist is an artist as a card: the picture, and under it lines.
func (s *Shell) statsArtist(key string, it *history.TopItem, lines func()) {
	k := &s.k
	id := refID(it.Ref)
	var ar *types.Artist
	if id != "" {
		ar, _, _ = load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	}
	b := ui.ButtonBase().Key(key).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "")
	if id != "" {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		b.Cursor(style.CursorPointer)
		b.OnClick(func() {
			if ar != nil {
				s.hintArtist(ar)
			}
			s.navArtist(id)
		})
		// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
		if ar != nil && b.RightClicked() {
			s.openArtistMenu(b, ar)
		}
	}
	url := ""
	if ar != nil {
		url = artURL(ar.Images, "large")
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(url, it.Name, roundFull, false, false, func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(thinIcon("user", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			})
			lines()
		})
	})
}

// statsAlbumCard is one of the top albums.
func (s *Shell) statsAlbumCard(it *history.TopItem, rank int, by history.Order) {
	k := &s.k
	id := refID(it.Ref)
	var al *types.Album
	if id != "" {
		al, _, _ = load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
	}
	b := ui.ButtonBase().Key("stats-album-" + itoa(rank)).Style(style.Justify(style.Start)).Label(it.Name).Disabled(id == "")
	if id != "" {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		b.Cursor(style.CursorPointer)
		b.OnClick(func() {
			if al != nil {
				s.hintAlbum(al)
			}
			s.navAlbum(id)
		})
		// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
		if al != nil && b.RightClicked() {
			s.openAlbumMenu(b, al)
		}
	}
	url := ""
	if al != nil {
		url = artURL(al.Images, "large")
	}
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.cardCover(url, it.Name, roundSM, false, false, func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(thinIcon("disc-3", 1.25)).Style(style.FontSize(28), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.4)))
			})
			s.statsCardLines(rank, it.Name, statsStat(it, by))
		})
	})
}

// statsTracks is the top ten as track rows, each behind its rank and
// showing its plays where a track list shows the length. From lg they
// stand two to a row, read across, as the canvas has them.
func (s *Shell) statsTracks(st *statsState, o *history.Overview, n int, w float32) {
	uris := statsTrackURIs(o.Tracks)
	per := statsTracksPer(w)
	ui.Column().Key("stats-tracks").Style(style.Gap(2)).Children(func() {
		for i := 0; i < n; i += per {
			s.statsTrackLine(o.Tracks[:n], uris, i, per, st.by, w)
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

// statsTrackLine is one line of a ranking of tracks: the per from
// items[from], side by side, each behind its rank. A line the ranking
// cannot fill keeps its columns' width. A row plays uris from itself.
func (s *Shell) statsTrackLine(items []history.TopItem, uris []string, from, per int, by history.Order, w float32) {
	k := &s.k
	cur := ""
	if s.st.track != nil {
		cur = s.st.track.URI
	}
	// As wide as the longest rank the ranking reaches.
	rank := float32(18)
	if len(items) > 99 {
		rank = 24
	}
	ui.Row().Key(from).Style(style.Gap(40), style.Align(style.Center)).Children(func() {
		for i := from; i < from+per; i++ {
			if i >= len(items) {
				ui.Column().Key(i).Style(style.Grow(1), style.Basis(0))
				continue
			}
			it := &items[i]
			t := statsTrack(s, it)
			ui.Row().Key(i).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text11.on(ui.Text(itoa(i+1))).Style(style.Width(rank), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					s.trackRow("stats-track-"+itoa(i), t, trackRowOpts{
						current:   cur == t.URI,
						playing:   cur == t.URI && s.st.playing,
						pending:   s.pendingPlayURI == t.URI,
						hideAlbum: true,
						trailing:  statsStat(it, by),
						onPlay:    func(uri string) { s.playTrackList(uris, uri) },
					}, w)
				})
			})
		}
	})
}

// statsTrack is a top track as the track row takes one. Its cover is its
// album's, which the album page's cache has or fetches.
func statsTrack(s *Shell, it *history.TopItem) *types.Track {
	t := &types.Track{ID: refID(it.Ref), URI: it.Ref, Name: it.Name, DurationMs: int(it.DurationMs)}
	for _, a := range it.Artists {
		t.Artists = append(t.Artists, types.Artist{ID: refID(a.Ref), URI: a.Ref, Name: a.Name})
	}
	t.Album = types.Album{ID: refID(it.AlbumRef), URI: it.AlbumRef, Name: it.AlbumName}
	if id := t.Album.ID; id != "" {
		if al, _, _ := load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) }); al != nil {
			t.Album.Images = al.Images
		}
	}
	return t
}

// statsCharts are the three cards on when the listening happened: the hour
// of the day, the day of the week, and each day of the period. The first
// two count plays; the days are shaded by the time listened.
func (s *Shell) statsCharts(st *statsState, o *history.Overview, cur history.Range, today time.Time, w float32) {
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
	card := func(key, title, note string, chart func()) ui.Element {
		return s.statsChartCard(key, title, note, chart)
	}
	byHour := func() ui.Element {
		return card("hours", "Time of day", "most at "+statsHour(statsPeak(hours)), func() {
			s.statsBars("Plays by hour of day", hours, 3, statsHour)
			s.statsAxis(style.SpaceBetween, "12 AM", "6 AM", "12 PM", "6 PM", "11 PM")
		})
	}
	byWeekday := func() ui.Element {
		return card("weekdays", "Day of week", "most on "+statsWeekday(statsPeak(week)), func() {
			s.statsBars("Plays by weekday", week, 10, statsWeekday)
			s.statsAxis(style.SpaceAround, "MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN")
		})
	}
	// across is the card's width; the calendar inside it has that less
	// the card's padding and border.
	byDay := func(across float32) ui.Element {
		return card("days", "Each day", statsMinutes(int64(o.PerDay.AverageMs))+" on average", func() {
			s.statsCalendar(st, days, across-2*statsCardPad-2)
			// TODO(mygo 1.0): .TextColor(s.k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text("Choose a day to see what you played.")).Style(style.TextColor(s.k.MutedForeground))
		})
	}
	// The calendar stands beside the two bar charts, which share a
	// column: it is as tall as the pair. On a narrow window the three
	// stack.
	room := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
	ui.Column().Key("stats-charts").Style(style.Gap(12)).Children(func() {
		if w < bpMD {
			byHour()
			byWeekday()
			byDay(room)
			return
		}
		across := float32(math.Round(float64(min(max(room*0.4, statsCalMin), statsCalMax))))
		ui.Row().Key("clocks").Style(style.Gap(12), style.Align(style.Stretch)).Children(func() {
			ui.Column().Key("stats-bars").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12)).Children(func() {
				byHour().Grow(1)
				byWeekday().Grow(1)
			})
			byDay(across).Width(across).Shrink(0)
		})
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
	// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Key("stats-chart-"+key).Style(style.MinWidth(0), style.Padding(statsCardPad), style.Gap(statsCardGap), style.Radius(roundMD), style.BorderWidth(1), style.BorderColor(k.Border))
	card.Children(func() {
		text15.on(ui.RichText(func() {
			ui.Text(title).Style(style.TextColor(k.Foreground))
			ui.Text(" · " + note).Style(style.TextColor(k.MutedForeground))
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
			ink := theme.WithAlpha(k.Foreground, 0.45)
			if top > 0 {
				high = max(2, float32(math.Round(float64(n)/float64(top)*statsBars)))
			}
			if n == top && top > 0 {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): .Background(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(i).Style(style.Grow(1), style.Basis(0), style.Height(high), style.Radius(2), style.Background(ink)).Tooltip(tip(i))
		}
	})
}

// statsAxis is the row of labels under a bar chart.
func (s *Shell) statsAxis(justify style.Alignment, labels ...string) {
	ui.Row().Style(style.Justify(justify)).Children(func() {
		for _, l := range labels {
			// TODO(mygo 1.0): .TextColor(s.k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(l)).Style(style.Font(fontMono), style.TextColor(s.k.MutedForeground))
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
