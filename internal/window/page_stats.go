package window

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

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

func (s *Shell) statsPage(c *ui.Context, r route, w float32) {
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
		s.statsRecents(c, st, w)
		return
	case statsTabRecap:
		s.statsRecap(c, st, w)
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
			c.Invalidate()
		} else {
			c.After(left)
		}
	}

	var tracks []history.TopItem
	if o != nil {
		tracks = o.Tracks
	}
	s.statsFrame(c, st, w, func() { s.statsPlayButton(c, tracks) }, func() {
		// Neither choice moves the page: the header stays where it is, so
		// a list can be watched as its period or its order changes.
		s.statsChoices(c, st.statsView, w, today)
	}, func() {
		ui.Scroll(c.Key("stats-scroll")).TrackScroll(&st.scroll).Grow(1).MinHeight(0).
			Padding(statsBodyTop, px+scrollGutter, 48, px).Children(func() {
			ui.Column(c.Key("stats")).Gap(40).Children(func() {
				switch {
				case o == nil && done && err != nil:
					s.emptyState(c, "stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(err, "Could not read the history"), nil)
				case o == nil:
					s.skeletonRows(c, 8)
				case o.Held == 0:
					s.emptyState(c, "stats-empty", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing here yet.", "Play a song and it appears when it ends.", nil)
				case o.Totals.Count == 0:
					s.emptyState(c, "stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing played "+st.quiet(today)+".", "A longer period has more.", nil)
				default:
					s.statsOverview(c, st, o, cur, today, w)
				}
			})
		})
	})
}

// statsChoices are the period's choices and the order's: the controls of
// the Overview, and of a ranking opened from it.
func (s *Shell) statsChoices(c *ui.Context, v *statsView, w float32, today time.Time) {
	s.statsGroup(c, "period", func() {
		for _, sp := range statsSpans {
			if s.statsChoice(c, w, "span-"+itoa(int(sp.span)), sp.label, !v.custom && v.span == sp.span) {
				v.span, v.custom = sp.span, false
				v.rev++
			}
		}
		// The fifth choice, where the five fit in one group.
		if w >= bpSM {
			s.statsCustom(c, v, w, today)
		}
	})
	// A narrow window has no room for five, less still for a period's
	// name: there the fifth stands beside the group, in one of its
	// own, and goes under it when it must.
	if w < bpSM {
		s.statsGroup(c, "period-own", func() { s.statsCustom(c, v, w, today) })
	}
	s.statsGroup(c, "rank-by", func() {
		if s.statsChoice(c, w, "by-plays", "Plays", v.by == history.ByCount) {
			v.by = history.ByCount
		}
		if s.statsChoice(c, w, "by-time", "Time", v.by == history.ByTime) {
			v.by = history.ByTime
		}
	})
}

// statsCustom is the period group's last choice: a period of the
// listener's own. It opens the calendar, and once a period is shown it
// reads as that period and opens the calendar on it again.
func (s *Shell) statsCustom(c *ui.Context, st *statsView, w float32, today time.Time) {
	k := &s.k
	label := "Custom"
	if st.custom {
		label = periodWords(st.from, st.to, today)
	}
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	b := ui.ButtonBase(c.Key("stats-span-custom")).Shrink(0).PaddingX(pad).Radius(roundSM).
		Justify(ui.Center).AlignItems(ui.Center).Label(label)
	ink := k.MutedForeground
	// Lit once it is the period shown; while its calendar is open and a
	// preset still is, it is only brighter.
	switch {
	case st.custom:
		b.Background(k.Accent)
		ink = k.Foreground
	case b.Hovered() || s.datesOpenFor("stats-custom"):
		ink = k.Foreground
	}
	b.Children(func() { text13.on(ui.Text(c, label)).FontFeatures("tnum").TextColor(ink).NoWrap() })
	if b.Clicked() {
		var from, to time.Time
		if st.custom {
			from, to = st.from, st.to
		}
		s.openDates(b, "stats-custom", true, from, to, func(from, to time.Time) {
			st.custom, st.from, st.to = true, from, to
			st.rev++
		})
	}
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
func (s *Shell) statsFrame(c *ui.Context, st *statsState, w float32, side, controls, body func()) {
	k := &s.k
	px := libraryPadX(w)
	ui.Column(c.Key("stats-page")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("stats-header")).Shrink(0).Padding(24, px+scrollGutter, 16, px).Background(k.Background).Children(func() {
			// As high with a button beside the title as without: the
			// tabs under it are where they were on every tab. The title
			// stands at the row's top, where the Library's does.
			ui.Row(c.Key("stats-title")).Height(statsControl).Margin(0, 0, 24, 0).AlignItems(ui.Start).
				Justify(ui.SpaceBetween).Gap(16).Children(func() {
				text2XL.on(ui.Text(c, "Stats")).FontWeight(300)
				if side != nil {
					side()
				}
			})
			tabs := func() {
				row := ui.Row(c.Key("stats-tabs")).Shrink(0).Gap(4).AlignItems(ui.Center)
				if w >= bpSM {
					// Beside controls of any height, the tabs are level.
					row.Height(statsControl)
				}
				row.Children(func() {
					if s.tabPill(c, "stats-tab-overview", "Overview", st.tab == statsTabOverview, w).Clicked() {
						st.tab = statsTabOverview
					}
					// Recents opens on now, and returns to it when asked again.
					if s.tabPill(c, "stats-tab-recents", "Recents", st.tab == statsTabRecents, w).Clicked() {
						st.openRecents(s, 0)
					}
					if s.tabPill(c, "stats-tab-recap", "Recap", st.tab == statsTabRecap, w).Clicked() {
						st.tab = statsTabRecap
					}
				})
			}
			if w < bpSM {
				ui.Column(c.Key("stats-controls")).Gap(8).Children(func() {
					tabs()
					ui.Row(c.Key("stats-own")).Wrap().Gap(8).AlignItems(ui.Center).Children(controls)
				})
				return
			}
			// The tab's controls go under the tabs together where they do
			// not fit beside them.
			ui.Row(c.Key("stats-controls")).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				tabs()
				ui.Spacer(c)
				ui.Row(c.Key("stats-own")).Wrap().Gap(8).AlignItems(ui.Center).Children(controls)
			})
		})
		body()
	})
}

// statsGroup is a bordered set of choices of which one is on.
func (s *Shell) statsGroup(c *ui.Context, key string, choices func()) {
	ui.Row(c.Key("stats-" + key)).Shrink(0).Height(statsControl).Padding(3).Gap(2).Radius(roundMD).
		BorderWidth(1).BorderColor(s.k.Border).AlignItems(ui.Stretch).Children(choices)
}

// statsChoice is one choice in a statsGroup, and reports a click that
// changes the group.
func (s *Shell) statsChoice(c *ui.Context, w float32, key, label string, on bool) bool {
	k := &s.k
	// Closer together on a narrow window, as the tabs are: the periods
	// and the order share a line at 420.
	pad := float32(12)
	if w < bpSM {
		pad = 8
	}
	b := ui.ButtonBase(c.Key("stats-" + key)).Shrink(0).PaddingX(pad).Radius(roundSM).
		Justify(ui.Center).AlignItems(ui.Center).Label(label)
	ink := k.MutedForeground
	switch {
	case on:
		b.Background(k.Accent)
		ink = k.Foreground
	case b.Hovered():
		ink = k.Foreground
	}
	b.Children(func() { text13.on(ui.Text(c, label)).TextColor(ink).NoWrap() })
	return b.Clicked() && !on
}

// statsPlayButton plays the period's top tracks, in rank order. It is as
// wide for 5 tracks as for 50, and a period with none keeps its place
// empty: the controls beside it stay where they are from one period to
// the next (aria.fm-wl67.20).
func (s *Shell) statsPlayButton(c *ui.Context, tracks []history.TopItem) {
	label := ""
	if len(tracks) > 0 {
		label = "Play top " + itoa(len(tracks))
	}
	if s.statsPlay(c, "stats-play", label, "Play top 00") {
		s.playTrackList(statsTrackURIs(tracks), "")
	}
}

// statsPlay is the Stats pages' play button, as wide as widest needs
// whatever label reads. No label draws nothing and keeps the button's
// room. It reports a click.
func (s *Shell) statsPlay(c *ui.Context, key, label, widest string) bool {
	k := &s.k
	const padL, padR, glyph, gap, high = statsPlayPadL, statsPlayPadR, statsPlayGlyph, statsPlayGap, statsControl
	words := statsPlayWords(c, widest)
	width := statsPlayWidth(c, widest)
	if label == "" {
		ui.Box(c.Key(key + "-none")).Width(width).Height(high).Shrink(0)
		return false
	}
	b := ui.ButtonBase(c.Key(key)).Shrink(0).Width(width).Height(high).Padding(0, padR, 0, padL).
		AlignItems(ui.Center).Radius(roundFull).Label(label)
	bg := k.Primary
	if b.Hovered() {
		bg = theme.WithAlpha(k.Primary, 0.9)
	}
	b.Background(bg).Children(func() {
		ui.Row(c).Grow(1).Gap(gap).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, solidIcon("play")).FontSize(glyph).TextColor(k.PrimaryFg)
			text13.on(ui.Text(c, label)).Width(words).TextAlign(ui.Center).FontFeatures("tnum").TextColor(k.PrimaryFg).NoWrap()
		})
	})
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
func statsPlayWords(c *ui.Context, widest string) float32 {
	words, _ := c.MeasureText(0, ui.Span{Text: widest, Font: fontSans, Size: text13.px, LetterSpacing: bodyTracking})
	return float32(math.Ceil(float64(words))) + 2
}

func statsPlayWidth(c *ui.Context, widest string) float32 {
	return statsPlayPadL + statsPlayGlyph + statsPlayGap + statsPlayWords(c, widest) + statsPlayPadR
}

// statsStep is a square button with a chevron: a step to the period, the
// month or the day before or after. It reports a click, and none when off.
func (s *Shell) statsStep(c *ui.Context, key, label, glyph string, size float32, off bool) bool {
	k := &s.k
	b := ui.ButtonBase(c.Key("stats-" + key)).Shrink(0).Width(size).Height(size).Radius(roundMD).
		BorderWidth(1).BorderColor(k.Border).Justify(ui.Center).AlignItems(ui.Center).Label(label).Disabled(off)
	ink := k.MutedForeground
	switch {
	case off:
		ink = theme.WithAlpha(k.MutedForeground, 0.35)
	case b.Hovered():
		ink = k.Foreground
	}
	b.Children(func() { ui.Icon(c, icon(glyph)).FontSize(16).TextColor(ink) })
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
func (s *Shell) statsOverview(c *ui.Context, st *statsState, o *history.Overview, cur history.Range, today time.Time, w float32) {
	cols := s.statsColumns(w)
	s.statsTotals(c, st, o, w)
	// Each list is the head of a ranking: where there is more of it, its
	// heading ends with the way to all of it (aria.fm-wl67.19).
	if n := min(len(o.Artists), cols); n > 0 {
		s.statsSection(c, history.KindArtists, "Top artists", "", 16, o.Totals.Artists, n, func() {
			s.statsCardRow(c, "stats-artists", cols, n, func(i int) { s.statsArtistCard(c, &o.Artists[i], i+1, st.by) })
		})
	}
	if n := min(len(o.Tracks), statsTrackRows); n > 0 {
		s.statsSection(c, history.KindTracks, "Top tracks", "", 10, o.Totals.Tracks, n, func() { s.statsTracks(c, st, o, n, w) })
	}
	if n := min(len(o.Albums), cols); n > 0 {
		s.statsSection(c, history.KindAlbums, "Top albums", "", 16, o.Totals.Albums, n, func() {
			s.statsCardRow(c, "stats-albums", cols, n, func(i int) { s.statsAlbumCard(c, &o.Albums[i], i+1, st.by) })
		})
	}
	if st.genres != nil {
		s.statsGenres(c, st.genres, st.by, w)
	}
	s.statsCharts(c, st, o, cur, today, w)
}

// statsSection is one of the Overview's top lists under its heading: the
// shown first of a ranking of total. With more of the ranking than the
// list shows, the heading ends with "Show all" and how long the ranking
// is, which opens it as a page. A note stands after the title in the
// quieter ink, and is what gives way where the line is short.
func (s *Shell) statsSection(c *ui.Context, kind history.TopKind, title, note string, gap float32, total, shown int, body func()) {
	k := &s.k
	ui.Column(c.Key("stats-section-" + string(kind))).Gap(gap).Children(func() {
		ui.Row(c.Key("stats-heading")).Height(textLG.line).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			if note == "" {
				textLG.on(ui.Text(c, title)).SingleLine().MinWidth(0)
			} else {
				ui.Row(c.Key("stats-heading-words")).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Baseline).Children(func() {
					textLG.on(ui.Text(c, title)).NoWrap().Shrink(0)
					text13.on(ui.Text(c, " · "+note)).FontFeatures("tnum").TextColor(k.MutedForeground).SingleLine().MinWidth(0)
				})
			}
			if total <= shown {
				return
			}
			words := "Show all " + comma(total)
			// The link says of what, for whoever cannot see where it stands.
			b := ui.ButtonBase(c.Key("stats-all")).Shrink(0).Height(textLG.line).Justify(ui.Center).AlignItems(ui.Center).
				Label(words + " " + string(kind)).Cursor(ui.CursorPointer)
			ink := k.MutedForeground
			if b.Hovered() {
				ink = k.Foreground
			}
			b.Children(func() { text13.on(ui.Text(c, words)).FontFeatures("tnum").TextColor(ink).NoWrap() })
			if b.Clicked() {
				s.navigate(route{kind: "stats-top", id: string(kind)})
			}
		})
		body()
	})
}

// statsCardRow is one row of cards, cols wide: a row the period cannot
// fill keeps its columns' width.
func (s *Shell) statsCardRow(c *ui.Context, key string, cols, n int, card func(i int)) {
	ui.Row(c.Key(key)).Gap(statsRowGap).AlignItems(ui.Start).Children(func() {
		for col := range cols {
			ui.Column(c).Key(col).Grow(1).Basis(0).MinWidth(0).Children(func() {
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
func (s *Shell) statsTotals(c *ui.Context, st *statsState, o *history.Overview, w float32) {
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
	s.statsBand(c, "stats-totals", w, []statsTotal{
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
func (s *Shell) statsBand(c *ui.Context, key string, w float32, cells []statsTotal, narrow []int) {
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
		need, _ := c.MeasureText(0, ui.Span{Text: text, Font: fontSans, Size: px, Weight: weight, LetterSpacing: bodyTracking})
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
	ui.Column(c.Key(key)).Gap(gap).Children(func() {
		next := 0
		for ri, n := range rows {
			ui.Row(c).Key(ri).Gap(gap).AlignItems(ui.Stretch).Children(func() {
				for _, ce := range cells[next : next+n] {
					switch {
					case ce.hero:
						s.statsTile(c, ce, hero, padX, heroSpelled(ce))
					case tiled:
						s.statsTile(c, ce, size, padX, false)
					default:
						s.statsCard(c, ce, size, padX, spelled)
					}
				}
			})
			next += n
		}
	})
}

// statsCard is a card of the Recap's band: its label, its number, and the
// line under it, the word alone where the line does not fit.
func (s *Shell) statsCard(c *ui.Context, ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	ui.Column(c).Key(ce.label).Grow(1).Basis(0).MinWidth(0).Padding(18, padX, 18, padX).Gap(6).Radius(roundMD).
		BorderWidth(1).BorderColor(k.Border).Children(func() {
		text10.on(ui.Text(c, strings.ToUpper(ce.label))).LetterSpacing(0.1 * text10.px).
			Font(fontMono).TextColor(k.MutedForeground)
		size.on(ui.Text(c, comma(int(ce.value)))).FontWeight(300).FontFeatures("tnum").SingleLine()
		ui.Row(c).Key("moved").Height(textXS.line).MinWidth(0).Children(func() {
			if ce.word == "" {
				return
			}
			ink := k.MutedForeground
			if ce.strong {
				ink = k.Foreground
			}
			spans := []ui.Span{{Text: ce.word, Color: ink}}
			if spelled {
				spans = append(spans, ui.Span{Text: ce.rest, Color: k.MutedForeground})
			}
			line := textXS.on(ui.RichText(c, spans...)).FontFeatures("tnum").SingleLine().MinWidth(0)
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
func (s *Shell) statsTile(c *ui.Context, ce statsTotal, size textSize, padX float32, spelled bool) {
	const gap = 12
	// The tile's place in its row is a bare box: the layout counts padding
	// and border on top of a basis, so they are drawn inside it, and the
	// hero is two columns and a gap whatever they are.
	slot := ui.Column(c).Key(ce.label).Grow(1).Basis(0).MinWidth(0)
	if ce.hero {
		slot.Grow(2).Basis(gap)
	}
	slot.Children(func() { s.statsTileBody(c, ce, size, padX, spelled) })
}

// statsTileBody is the tile in its slot.
func (s *Shell) statsTileBody(c *ui.Context, ce statsTotal, size textSize, padX float32, spelled bool) {
	k := &s.k
	tile := ui.Column(c).Key("tile").Height(statsTileH).MinWidth(0).Padding(18, padX, 18, padX).
		Justify(ui.SpaceBetween).Radius(rounded).BorderWidth(1).BorderColor(k.Border)
	if ce.hero {
		tile.Clip().LinearGradient(ui.LinearGradient{
			From: lerpColor(k.Card, k.Primary, 0.14), To: k.Card, Angle: 135, End: 0.6,
		})
	} else {
		tile.Background(k.Card)
	}
	tile.Children(func() {
		if ce.hero {
			ui.Icon(c, thinIcon("clock", 1)).FontSize(150).Absolute().Right(-34).Bottom(-40).
				TextColor(theme.WithAlpha(k.Primary, 0.16))
		}
		ui.Row(c).Key("head").Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Row(c).Key("chip").Size(30, 30).Shrink(0).Radius(9).Background(theme.WithAlpha(k.Primary, 0.14)).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, ce.glyph).FontSize(16).TextColor(k.Primary)
			})
			text10.on(ui.Text(c, strings.ToUpper(ce.label))).LetterSpacing(0.1 * text10.px).
				Font(fontMono).TextColor(k.MutedForeground).SingleLine().MinWidth(0)
		})
		number := func() {
			size.on(ui.Text(c, comma(int(ce.value)))).FontWeight(300).FontFeatures("tnum").SingleLine().Shrink(0)
		}
		if ce.hero {
			ui.Row(c).Key("foot").Gap(12).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
				number()
				s.statsMoved(c, ce, spelled)
			})
			return
		}
		ui.Column(c).Key("foot").Gap(6).MinWidth(0).Children(func() {
			number()
			s.statsMoved(c, ce, false)
		})
	})
}

// statsMoved is a tile's change line, one pill tall: the arrow in the
// rise's or the fall's ink, 6 before the pill and outside it, the pill
// the percentage on the tint, signed so that the way it went never rests
// on the color alone. Spelled, the line goes on in the quieter ink; where
// it does not, the whole of it is the tooltip. No change leaves the line
// empty (aria.fm-wl67.28).
func (s *Shell) statsMoved(c *ui.Context, ce statsTotal, spelled bool) {
	k := &s.k
	line := ui.Row(c).Key("moved").Height(statsPillH).Gap(8).AlignItems(ui.Center).MinWidth(0)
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
		ui.Row(c).Key("change").Gap(statsArrowGap).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, thinIcon(arrow, 2.5)).FontSize(statsArrow).TextColor(ink)
			ui.Row(c).Key("pill").Height(statsPillH).Padding(0, statsPillPadX, 0, statsPillPadX).Radius(statsPillH / 2).
				Background(tint).AlignItems(ui.Center).Children(func() {
				textXS.on(ui.Text(c, ce.word)).FontWeight(500).FontFeatures("tnum").TextColor(ink).NoWrap()
			})
		})
		if spelled {
			text13.on(ui.Text(c, strings.TrimSpace(ce.rest))).TextColor(k.MutedForeground).SingleLine().MinWidth(0)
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
func (s *Shell) statsCardLines(c *ui.Context, rank int, name, stat string) {
	k := &s.k
	ui.Row(c).Margin(10, 0, 0, 0).Gap(8).AlignItems(ui.Baseline).Children(func() {
		text11.on(ui.Text(c, itoa(rank))).Font(fontMono).FontFeatures("tnum").TextColor(k.MutedForeground).Shrink(0)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			textSM.on(ui.Text(c, name)).SingleLine().MinWidth(0)
			text11.on(ui.Text(c, stat)).Font(fontMono).FontFeatures("tnum").TextColor(k.MutedForeground).SingleLine().MinWidth(0)
		})
	})
}

// statsArtistCard is one of the top artists: the picture the artist page
// has, the rank and name, and the plays. An artist the log only has a name
// for has no page to open.
func (s *Shell) statsArtistCard(c *ui.Context, it *history.TopItem, rank int, by history.Order) {
	s.statsArtist(c, "stats-artist-"+itoa(rank), it, func() { s.statsCardLines(c, rank, it.Name, statsStat(it, by)) })
}

// statsArtist is an artist as a card: the picture, and under it lines.
func (s *Shell) statsArtist(c *ui.Context, key string, it *history.TopItem, lines func()) {
	k := &s.k
	id := refID(it.Ref)
	var ar *types.Artist
	if id != "" {
		ar, _, _ = load(s, "artist:"+id, func(b Backend) (*types.Artist, error) { return b.GetArtist(id) })
	}
	b := ui.ButtonBase(c.Key(key)).Justify(ui.Start).Label(it.Name).Disabled(id == "")
	if id != "" {
		b.Cursor(ui.CursorPointer)
		if b.Clicked() {
			if ar != nil {
				s.hintArtist(ar)
			}
			s.navArtist(id)
		}
		if ar != nil && b.RightClicked() {
			s.openArtistMenu(b, ar)
		}
	}
	url := ""
	if ar != nil {
		url = artURL(ar.Images, "large")
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, url, it.Name, roundFull, false, false, func() {
				ui.Icon(c, thinIcon("user", 1.25)).FontSize(28).TextColor(theme.WithAlpha(k.MutedForeground, 0.4))
			})
			lines()
		})
	})
}

// statsAlbumCard is one of the top albums.
func (s *Shell) statsAlbumCard(c *ui.Context, it *history.TopItem, rank int, by history.Order) {
	k := &s.k
	id := refID(it.Ref)
	var al *types.Album
	if id != "" {
		al, _, _ = load(s, "album:"+id, func(b Backend) (*types.Album, error) { return b.GetAlbum(id) })
	}
	b := ui.ButtonBase(c.Key("stats-album-" + itoa(rank))).Justify(ui.Start).Label(it.Name).Disabled(id == "")
	if id != "" {
		b.Cursor(ui.CursorPointer)
		if b.Clicked() {
			if al != nil {
				s.hintAlbum(al)
			}
			s.navAlbum(id)
		}
		if al != nil && b.RightClicked() {
			s.openAlbumMenu(b, al)
		}
	}
	url := ""
	if al != nil {
		url = artURL(al.Images, "large")
	}
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.cardCover(c, url, it.Name, roundSM, false, false, func() {
				ui.Icon(c, thinIcon("disc-3", 1.25)).FontSize(28).TextColor(theme.WithAlpha(k.MutedForeground, 0.4))
			})
			s.statsCardLines(c, rank, it.Name, statsStat(it, by))
		})
	})
}

// statsTracks is the top ten as track rows, each behind its rank and
// showing its plays where a track list shows the length. From lg they
// stand two to a row, read across, as the canvas has them.
func (s *Shell) statsTracks(c *ui.Context, st *statsState, o *history.Overview, n int, w float32) {
	uris := statsTrackURIs(o.Tracks)
	per := statsTracksPer(w)
	ui.Column(c.Key("stats-tracks")).Gap(2).Children(func() {
		for i := 0; i < n; i += per {
			s.statsTrackLine(c, o.Tracks[:n], uris, i, per, st.by, w)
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
func (s *Shell) statsTrackLine(c *ui.Context, items []history.TopItem, uris []string, from, per int, by history.Order, w float32) {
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
	ui.Row(c).Key(from).Gap(40).AlignItems(ui.Center).Children(func() {
		for i := from; i < from+per; i++ {
			if i >= len(items) {
				ui.Column(c).Key(i).Grow(1).Basis(0)
				continue
			}
			it := &items[i]
			t := statsTrack(s, it)
			ui.Row(c).Key(i).Grow(1).Basis(0).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				text11.on(ui.Text(c, itoa(i+1))).Width(rank).TextAlign(ui.End).Font(fontMono).FontFeatures("tnum").
					TextColor(k.MutedForeground).Shrink(0)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
					s.trackRow(c, "stats-track-"+itoa(i), t, trackRowOpts{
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
func (s *Shell) statsCharts(c *ui.Context, st *statsState, o *history.Overview, cur history.Range, today time.Time, w float32) {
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
		return s.statsChartCard(c, key, title, note, chart)
	}
	byHour := func() ui.Element {
		return card("hours", "Time of day", "most at "+statsHour(statsPeak(hours)), func() {
			s.statsBars(c, "Plays by hour of day", hours, 3, statsHour)
			s.statsAxis(c, ui.SpaceBetween, "12 AM", "6 AM", "12 PM", "6 PM", "11 PM")
		})
	}
	byWeekday := func() ui.Element {
		return card("weekdays", "Day of week", "most on "+statsWeekday(statsPeak(week)), func() {
			s.statsBars(c, "Plays by weekday", week, 10, statsWeekday)
			s.statsAxis(c, ui.SpaceAround, "MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN")
		})
	}
	// across is the card's width; the calendar inside it has that less
	// the card's padding and border.
	byDay := func(across float32) ui.Element {
		return card("days", "Each day", statsMinutes(int64(o.PerDay.AverageMs))+" on average", func() {
			s.statsCalendar(c, st, days, across-2*statsCardPad-2)
			textXS.on(ui.Text(c, "Choose a day to see what you played.")).TextColor(s.k.MutedForeground)
		})
	}
	// The calendar stands beside the two bar charts, which share a
	// column: it is as tall as the pair. On a narrow window the three
	// stack.
	room := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
	ui.Column(c.Key("stats-charts")).Gap(12).Children(func() {
		if w < bpMD {
			byHour()
			byWeekday()
			byDay(room)
			return
		}
		across := float32(math.Round(float64(min(max(room*0.4, statsCalMin), statsCalMax))))
		ui.Row(c).Key("clocks").Gap(12).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("stats-bars")).Grow(1).Basis(0).MinWidth(0).Gap(12).Children(func() {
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
func (s *Shell) statsChartCard(c *ui.Context, key, title, note string, chart func()) ui.Element {
	k := &s.k
	card := ui.Column(c.Key("stats-chart-" + key)).MinWidth(0).Padding(statsCardPad).Gap(statsCardGap).Radius(roundMD).
		BorderWidth(1).BorderColor(k.Border)
	card.Children(func() {
		text15.on(ui.RichText(c,
			ui.Span{Text: title, Color: k.Foreground},
			ui.Span{Text: " · " + note, Color: k.MutedForeground},
		)).FontFeatures("tnum")
		chart()
	})
	return card
}

// statsBars is a bar chart of plays: the tallest bar in the foreground,
// the rest behind it, and each bar's own number in its tooltip.
func (s *Shell) statsBars(c *ui.Context, label string, counts []int, gap float32, name func(i int) string) {
	s.statsBarsOf(c, label, counts, gap, func(i int) string { return name(i) + " · " + plural(counts[i], "play") })
}

// statsBarsOf is a bar chart of any counts, each bar saying tip.
func (s *Shell) statsBarsOf(c *ui.Context, label string, counts []int, gap float32, tip func(i int) string) {
	k := &s.k
	top := counts[statsPeak(counts)]
	ui.Row(c).Height(statsBars).Gap(gap).AlignItems(ui.End).Label(label).Children(func() {
		for i, n := range counts {
			high := float32(2)
			ink := theme.WithAlpha(k.Foreground, 0.45)
			if top > 0 {
				high = max(2, float32(math.Round(float64(n)/float64(top)*statsBars)))
			}
			if n == top && top > 0 {
				ink = k.Foreground
			}
			ui.Box(c).Key(i).Grow(1).Basis(0).Height(high).Radius(2).Background(ink).Tooltip(tip(i))
		}
	})
}

// statsAxis is the row of labels under a bar chart.
func (s *Shell) statsAxis(c *ui.Context, justify ui.Align, labels ...string) {
	ui.Row(c).Justify(justify).Children(func() {
		for _, l := range labels {
			text10.on(ui.Text(c, l)).Font(fontMono).TextColor(s.k.MutedForeground)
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
