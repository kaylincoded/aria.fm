package window

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
)

func init() { registerPage("stats-genre", (*Shell).statsGenrePage) }

// Genres in Stats (aria.fm-wl67.12), after the Genres frame the owner
// approved on 2026-12-11. A play has no genre of its own: it takes the
// genres of the artists credited on it, as the music service files them,
// so a play counts for each of them and a genre list adds up to more than
// the plays.
//
// The Overview has "Top genres" between its albums and its charts: ten
// rows, ranked as the page is, each with a bar measured against the
// first. While artists are still being asked about, the heading says how
// much of the period the list speaks for; with nothing known the section
// is not drawn. A row opens the genre as a page, which is the Overview
// narrowed to it; "Show all" opens the whole ranking as the page the
// other three lists have (page_stats_top.go).

const (
	// statsGenreRows is how many genres the Overview lists.
	statsGenreRows = 10
	// statsGenreRow is a genre row's height, and statsGenreName the most
	// room its name takes.
	statsGenreRow  = 44
	statsGenreName = 170
	// statsGenresEvery is how often a list still being gathered is read
	// again: as often as a batch of artists is asked about.
	statsGenresEvery = 30 * time.Second
	// statsMonthsWide is the most the months' card spreads.
	statsMonthsWide = 520
)

// statsGenreValue is what a genre is ranked by.
func statsGenreValue(it *history.TopItem, by history.Order) int64 {
	if by == history.ByTime {
		return it.Ms
	}
	return int64(it.Count)
}

// statsGenreShare is how much of its bar a genre fills: its plays, or its
// time, against the most of either in the list.
func statsGenreShare(it *history.TopItem, most int64, by history.Order) float32 {
	if most <= 0 {
		return 0
	}
	return min(1, max(0, float32(float64(statsGenreValue(it, by))/float64(most))))
}

// statsGenreList is what the rows of a list of genres share: the value
// their bars are measured against, and their columns' widths.
type statsGenreList struct {
	most             int64
	rank, name, stat float32
}

// statsGenreListOf measures a list of genres whose rows are cell wide.
func statsGenreListOf(items []history.TopItem, by history.Order, cell float32) statsGenreList {
	l := statsGenreList{rank: 18, name: statsGenreName, stat: 64}
	if len(items) > 99 {
		l.rank = 24
	}
	// The name gives way on a narrow row, so the bar keeps some room.
	l.name = min(statsGenreName, max(96, float32(math.Round(float64(cell)*0.42))))
	// The numbers are in a font of one width: the longest is the widest.
	longest := ""
	for i := range items {
		l.most = max(l.most, statsGenreValue(&items[i], by))
		if stat := statsStat(&items[i], by); len(stat) > len(longest) {
			longest = stat
		}
	}
	if wide := ui.ShapeText(longest, style.Of(style.Font(fontMono), style.FontSize(text11.px)), 0).Width; wide+2 > l.stat {
		l.stat = float32(math.Ceil(float64(wide))) + 2
	}
	return l
}

// statsGenreCell is how wide one of per rows in a line is. It reads the
// Shell, so it is read in a binding.
func (s *Shell) statsGenreCell(per int) float32 {
	return (s.statsInner() - 40*float32(per-1)) / float32(per)
}

// statsGenreLine is one line of a ranking of genres: the per from
// items[from], side by side. A line the ranking cannot fill keeps its
// columns' width. l is a binding: the rows' columns follow it.
func (s *Shell) statsGenreLine(items []history.TopItem, from, per int, l func() statsGenreList, by history.Order) {
	ui.Row().Key(from).Style(style.Gap(40), style.Align(style.Center)).Children(func() {
		for i := from; i < from+per; i++ {
			if i >= len(items) {
				ui.Column().Key(i).Style(style.Grow(1), style.Basis(0))
				continue
			}
			ui.Row().Key(i).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				s.statsGenreItem(items, i, l, by)
			})
		}
	})
}

// statsGenreItem is items[i] of a ranking of genres: its rank, its name,
// its bar and its plays, and it opens the genre's page.
func (s *Shell) statsGenreItem(items []history.TopItem, i int, l func() statsGenreList, by history.Order) {
	k := &s.k
	muted := s.color(func() style.Color { return k.MutedForeground })
	it := &items[i]
	stat := statsStat(it, by)
	share := func() float32 { return statsGenreShare(it, l().most, by) }
	// The rank stands outside the row, as a track's does, so the two
	// lists' ranks and names are in line.
	ui.Row().Key(i).Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
		text11.on(ui.Text(itoa(i+1))).Style(style.Width(func() float32 { return l().rank }), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted), style.NoShrink(true))
		ui.ButtonBase().Key("stats-genre-"+itoa(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(statsGenreRow), style.Padding(0, 8), style.Radius(roundMD), style.Gap(14), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer),
			s.statsHover(func(k *theme.Tokens) style.Attr {
				return style.Hover(style.Background(theme.WithAlpha(k.Secondary, 0.4)))
			})).
			Label(it.Name + ", " + stat).
			OnClick(s.act(func() { s.navigate(route{kind: "stats-genre", id: it.Name}) })).
			Children(func() {
				textSM.on(ui.Text(it.Name)).Style(style.Width(func() float32 { return l().name }), style.NoShrink(true), style.SingleLine(true))
				ui.Row().Key("bar").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(6), style.Radius(3), style.Background(s.color(func() style.Color { return k.Secondary }))).Children(func() {
					// Something of every genre shows: it was played.
					ui.Box().Key("fill").Style(style.Grow(share), style.Basis(0), style.MinWidth(2), style.Height(6), style.Radius(3), style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.7) })))
					ui.Box().Key("rest").Style(style.Grow(func() float32 { return 1 - share() }), style.Basis(0), style.Height(6))
				})
				text11.on(ui.Text(stat)).Style(style.Width(func() float32 { return l().stat }), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(muted), style.NoShrink(true), style.NoWrap(true))
			})
	})
}

// statsGenresNote is what the heading of a genre list adds while artists
// are still being asked about: how much of the period it speaks for.
// Once every play has been asked about it says nothing.
func statsGenresNote(g *history.Genres) string {
	if g.Pending <= 0 {
		return ""
	}
	return "from " + comma(g.Known) + " of " + plural(g.Plays, "play") + " so far"
}

// statsGenres is the Overview's list of genres: from lg two to a line,
// read across, in a grid whose columns follow the width.
func (s *Shell) statsGenres(g *history.Genres, by history.Order) {
	// The page asked for statsGenreRows of them, and draws what came.
	items, n := g.Items, len(g.Items)
	if n == 0 {
		return
	}
	per := ui.NewMemo(bind(s, func() int { return statsTracksPer(s.layoutW()) }))
	l := ui.NewMemo(bind(s, func() statsGenreList { return statsGenreListOf(items, by, s.statsGenreCell(per.Get())) }))
	s.statsSection(history.KindGenres, "Top genres", statsGenresNote(g), 10, g.Total, func() int { return n }, func() {
		// Numbered down each column, then the next, as the top tracks are
		// (aria.fm-u7cg); the tree, and so Tab, stays 1 to n.
		ui.Column().Key("stats-genres").Style(
			style.Columns(func() style.TrackList { return style.Repeat(per.Get(), style.Fr(1)) }),
			style.Rows(func() style.TrackList { return style.Repeat((n+per.Get()-1)/per.Get(), style.FitContent()) }),
			style.AutoFlow(style.FlowColumn),
			style.GapX(func() float32 {
				if per.Get() > 1 {
					return 40
				}
				return 0
			}), style.Align(style.Center)).Children(func() {
			for i := range n {
				ui.Row().Key(i).Style(style.MinWidth(0)).Children(func() { s.statsGenreItem(items, i, l.Get, by) })
			}
		})
	})
}

// statsGenreState is what a genre's page keeps while it is open.
type statsGenreState struct {
	// shown is the last answer that arrived, and stays up while another
	// period's is on its way.
	shown *history.GenrePage
	// gen is the nav's move count the page last read the log at: a new
	// visit reads the log again.
	gen    int
	scroll *ui.ScrollState
}

// statsGenreSum is the line over a genre's name: its plays, how long they
// lasted, and what part of the period's plays they are. A play counts for
// every genre of its artists, so the parts of all the genres come to more
// than the whole.
func statsGenreSum(g *history.GenrePage) []string {
	if g.Totals.Count == 0 {
		return []string{"NO PLAYS"}
	}
	sum := []string{strings.ToUpper(plural(g.Totals.Count, "play") + " · " + statsListened(g.Totals.Ms))}
	if g.Plays > 0 {
		part := "UNDER 1%"
		if pct := int(math.Round(100 * float64(g.Totals.Count) / float64(g.Plays))); pct >= 1 {
			part = itoa(min(pct, 100)) + "%"
		}
		sum = append(sum, part+" OF YOUR PLAYS")
	}
	return sum
}

// statsGenreNameFit is the size of a genre's name and whether it stands
// beside the play button: beside it at the album page's title size where
// that fits, on a line of its own at that size where the line holds it,
// and at the Library's size where not.
func statsGenreNameFit(room, button float32, wide func(textSize) float32) (size textSize, beside bool) {
	switch {
	case wide(text4XL) <= room-button:
		return text4XL, true
	case wide(text4XL) <= room:
		return text4XL, false
	}
	return text2XL, false
}

// statsGenreHead is how a genre's header stands: the name's size, and
// whether it stands beside the play button.
type statsGenreHead struct {
	size   textSize
	beside bool
}

func (s *Shell) statsGenrePage(r route) {
	k := &s.k
	st := pageState(s, r, func() *statsGenreState { return &statsGenreState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	v := &s.statsView
	// A new visit reads the log again: plays have been recorded since.
	s.statsWatchMoves(r, func(m statsMoves) bool {
		if st.gen == m.gen {
			return false
		}
		st.gen = m.gen
		s.forgetUnder("stats:genre:")
		return true
	})
	name := r.id
	// answer is the genre as last read, and the failure while none has
	// arrived. It reads the Shell, so it is called in a binding.
	answer := func() (*history.GenrePage, error) {
		today := s.now
		cur, _, _, period := v.ranges(today)
		key := "stats:genre:" + name + ":" + period + ":" + itoa(int(v.by)) + ":" + today.Format(time.DateOnly)
		q := history.GenreQuery{
			Genre: name, Range: cur, By: v.by, Artists: statsCards, Tracks: statsTopTracks,
			Now: today, Loc: today.Location(),
		}
		g, done, err := load(s, key, func(b Backend) (*history.GenrePage, error) { return b.StatsGenre(q) })
		if done && err == nil && g != nil {
			st.shown = g
		}
		if st.shown == nil && done {
			return nil, err
		}
		return st.shown, nil
	}
	sum := func() []string {
		if g, _ := answer(); g != nil {
			return statsGenreSum(g)
		}
		return nil
	}
	head := ui.NewMemo(bind(s, func() statsGenreHead {
		size, beside := statsGenreNameFit(s.statsInner(), statsPlayWidth("Play top 00")+24, func(size textSize) float32 {
			return statsMeasure(name, size.px, 300) + 2
		})
		return statsGenreHead{size, beside}
	}))
	title := func(h statsGenreHead, sm bool) {
		col := ui.Column().Key("stats-genre-name").Style(style.MinWidth(0), style.Gap(10))
		if h.beside {
			col.Style(style.Grow(1), style.Basis(0))
		}
		// Under the narrowest breakpoint the line over the name is two:
		// its room is there before the genre is read, so the name does
		// not move.
		lines := 1
		if !sm {
			lines = 2
		}
		col.Children(func() {
			ui.Column().Key("stats-genre-sum").Style(style.Gap(4)).Children(func() {
				for i := range lines {
					words := s.text(func() string {
						sum := sum()
						switch {
						case lines == 1:
							return strings.Join(sum, " · ")
						case i < len(sum):
							return sum[i]
						}
						return ""
					})
					text10.on(ui.Text(words).Key(i)).Style(style.Height(12), style.Font(fontMono), style.FontFeatures("tnum"), style.LetterSpacing(0.1*text10.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.NoWrap(true))
				}
			})
			h.size.on(ui.Text(name).Key("stats-genre-title")).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
		})
	}
	play := func() {
		s.statsPlayButton(bind(s, func() []history.TopItem {
			if g, _ := answer(); g != nil {
				return g.Tracks
			}
			return nil
		}))
	}
	type layout struct {
		head statsGenreHead
		sm   bool
	}
	at := bind(s, func() layout { return layout{head.Get(), s.winW >= bpSM} })
	type phase struct {
		g     *history.GenrePage
		err   string
		by    history.Order
		quiet string
	}
	shown := bind(s, func() phase {
		g, err := answer()
		switch {
		case g != nil:
			return phase{g: g, by: v.by, quiet: v.quiet(s.now)}
		case err != nil:
			return phase{err: formatError(err, "Could not read the history")}
		}
		return phase{}
	})

	ui.Column().Key("stats-genre-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21).
		ui.Column().Key("stats-genre-header").Style(style.NoShrink(true), style.Padding(s.statsPad(24, 16)), style.Gap(20), style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			ui.DynamicOn(at, func(l layout) {
				if l.head.beside {
					ui.Row().Key("stats-genre-head").Style(style.Gap(24), style.Align(style.End)).Children(func() {
						title(l.head, l.sm)
						play()
					})
				} else {
					title(l.head, l.sm)
				}
				ui.Row().Key("stats-genre-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					s.statsChoices(v)
					if !l.head.beside {
						ui.Spacer()
						play()
					}
				})
			})
		})
		view := ui.ScrollView().Key("stats-genre-scroll").TrackScroll(st.scroll)
		s.holdAnchor(view, st.scroll)
		view.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48))).Children(func() {
			ui.Column().Key("stats-genre").Style(style.Gap(40)).Children(func() {
				ui.DynamicOn(shown, func(p phase) {
					switch {
					case p.g == nil && p.err != "":
						s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
							"Couldn't read your listening history", p.err, nil)
					case p.g == nil:
						s.skeletonRows(8)
					default:
						s.statsGenreBody(p.g, p.by, p.quiet)
					}
				})
			})
		})
	})
}

// statsGenreBody is a genre's page under its header: its artists, its
// tracks, and its last twelve months. quiet names the period, for a genre
// with nothing played in it.
func (s *Shell) statsGenreBody(g *history.GenrePage, by history.Order, quiet string) {
	today := ui.Untrack(func() time.Time { return s.now })
	if g.Totals.Count == 0 {
		s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
			"Nothing played "+quiet+".", "A longer period has more.", nil)
	}
	cols := ui.NewMemo(bind(s, s.statsColumns))
	// The ranking is no longer than the row: no "Show all".
	if n := len(g.Artists); n > 0 {
		s.statsSection(history.KindArtists, "Top artists", "", 16, 0, func() int { return min(n, cols.Get()) }, func() {
			s.statsCardRow("stats-artists", cols.Get, n, func(i int) { s.statsArtistCard(&g.Artists[i], i+1, by) })
		})
	}
	if n := min(len(g.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, 0, func() int { return n }, func() {
			s.statsTracks(g.Tracks, n, by)
		})
	}
	s.statsMonths(g.Months, "this genre", today)
}

// statsMonths is the card of a genre's or an artist's last twelve months,
// whatever the period is: one drifted to or from shows as a slope. of
// says whose they are in the chart's words. Months with nothing in any of
// them draw no card.
func (s *Shell) statsMonths(months [history.GenreMonths]history.Stat, of string, today time.Time) {
	counts := make([]int, history.GenreMonths)
	any := false
	for i := range counts {
		counts[i] = months[i].Count
		any = any || counts[i] > 0
	}
	if !any {
		return
	}
	// The first of each month, the oldest first: by the day, the month
	// eleven before the 31st is not always eleven months back.
	month := func(i int) time.Time {
		return time.Date(today.Year(), today.Month()-time.Month(history.GenreMonths-1-i), 1, 12, 0, 0, 0, today.Location())
	}
	most := month(statsPeak(counts)).Month().String()
	s.statsChartCard("months", "Each month", "most in "+most, func() {
		s.statsBarsOf("Plays of "+of+" in each of the last twelve months, most in "+most, counts, 6, func(i int) string {
			return month(i).Format("January 2006") + " · " + plural(counts[i], "play")
		})
		ui.Row().Key("stats-months-axis").Style(style.Gap(6)).Children(func() {
			for i := range counts {
				text10.on(ui.Text(month(i).Format("Jan")[:1]).Key(i)).Style(style.Grow(1), style.Basis(0), style.TextAlign(style.Center), style.Font(fontMono), style.TextColor(s.color(func() style.Color { return s.k.MutedForeground })))
			}
		})
	}).Style(style.MaxWidth(statsMonthsWide))
}
