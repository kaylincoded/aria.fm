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
	c := ui.Current()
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
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	if wide, _ := c.MeasureText(0, ui.Span{Text: longest, Style: style.Of(style.Font(fontMono), style.FontSize(text11.px))}); wide+2 > l.stat {
		l.stat = float32(math.Ceil(float64(wide))) + 2
	}
	return l
}

// statsGenreCell is how wide one of per rows in a line is, on a page w
// wide.
func (s *Shell) statsGenreCell(w float32, per int) float32 {
	room := s.pageWidth(w) - 2*libraryPadX(w) - scrollGutter
	return (room - 40*float32(per-1)) / float32(per)
}

// statsGenreLine is one line of a ranking of genres: the per from
// items[from], side by side. Each is its rank, its name, its bar and its
// plays, and opens the genre's page. A line the ranking cannot fill
// keeps its columns' width.
func (s *Shell) statsGenreLine(items []history.TopItem, from, per int, l statsGenreList, by history.Order) {
	k := &s.k
	ui.Row().Key(from).Style(style.Gap(40), style.Align(style.Center)).Children(func() {
		for i := from; i < from+per; i++ {
			if i >= len(items) {
				ui.Column().Key(i).Style(style.Grow(1), style.Basis(0))
				continue
			}
			it := &items[i]
			stat := statsStat(it, by)
			share := statsGenreShare(it, l.most, by)
			// The rank stands outside the row, as a track's does, so the
			// two lists' ranks and names are in line.
			ui.Row().Key(i).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Width(l.rank) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text11.on(ui.Text(itoa(i+1))).Style(style.Width(l.rank), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true))
				b := ui.ButtonBase().Key("stats-genre-"+itoa(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(statsGenreRow), style.Padding(0, 8), style.Radius(roundMD), style.Gap(14), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(it.Name + ", " + stat)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(theme.WithAlpha(k.Secondary, 0.4))
				}
				b.Children(func() {
					// TODO(mygo 1.0): .Width(l.name) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textSM.on(ui.Text(it.Name)).Style(style.Width(l.name), style.NoShrink(true), style.SingleLine(true))
					// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("bar").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(6), style.Radius(3), style.Background(k.Secondary)).Children(func() {
						// Something of every genre shows: it was played.
						// TODO(mygo 1.0): .Grow(share) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Foreground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("fill").Style(style.Grow(share), style.Basis(0), style.MinWidth(2), style.Height(6), style.Radius(3), style.Background(theme.WithAlpha(k.Foreground, 0.7)))
						// TODO(mygo 1.0): .Grow(1 - share) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("rest").Style(style.Grow(1-share), style.Basis(0), style.Height(6))
					})
					// TODO(mygo 1.0): .Width(l.stat) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text11.on(ui.Text(stat)).Style(style.Width(l.stat), style.TextAlign(style.End), style.Font(fontMono), style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.NoShrink(true), style.NoWrap(true))
				})
				b.OnClick(func() {
					s.navigate(route{kind: "stats-genre", id: it.Name})
				})
			})
		}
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

// statsGenres is the Overview's list of genres.
func (s *Shell) statsGenres(g *history.Genres, by history.Order, w float32) {
	// The page asked for statsGenreRows of them, and draws what came.
	items, n := g.Items, len(g.Items)
	if n == 0 {
		return
	}
	per := statsTracksPer(w)
	l := statsGenreListOf(items, by, s.statsGenreCell(w, per))
	s.statsSection(history.KindGenres, "Top genres", statsGenresNote(g), 10, g.Total, n, func() {
		ui.Column().Key("stats-genres").Children(func() {
			for i := 0; i < n; i += per {
				s.statsGenreLine(items, i, per, l, by)
			}
		})
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// statsGenreState is what a genre's page keeps between frames.
type statsGenreState struct {
	// shown is the last answer that arrived, and stays up while another
	// period's is on its way.
	shown *history.GenrePage
	// gen is the nav's move count at the last frame: a new visit reads
	// the log again.
	gen    int
	scroll ui.ScrollState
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

func (s *Shell) statsGenrePage(r route, w float32) {
	c := ui.Current()
	k := &s.k
	st := pageState(s, r, func() *statsGenreState { return &statsGenreState{} })
	v := &s.statsView
	// A new visit reads the log again: plays have been recorded since.
	if st.gen != s.nav.gen {
		st.gen = s.nav.gen
		s.forgetUnder("stats:genre:")
	}
	name := r.id
	px := libraryPadX(w)
	today := c.Now()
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
	g = st.shown

	var tracks []history.TopItem
	var sum []string
	if g != nil {
		tracks, sum = g.Tracks, statsGenreSum(g)
	}
	room := s.pageWidth(w) - 2*px - scrollGutter
	size, beside := statsGenreNameFit(room, statsPlayWidth("Play top 00")+24, func(size textSize) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		wide, _ := c.MeasureText(0, ui.Span{Text: name, Style: style.Of(style.Font(fontSans), style.FontSize(size.px), style.FontWeight(300), style.LetterSpacing(bodyTracking))})
		return wide + 2
	})
	// Under the narrowest breakpoint the line over the name is two: its
	// room is there before the genre is read, so the name does not move.
	lines := 1
	if w < bpSM {
		lines = 2
	}
	title := func() {
		col := ui.Column().Key("stats-genre-name").Style(style.MinWidth(0), style.Gap(10))
		if beside {
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			col.Grow(1).Basis(0)
		}
		col.Children(func() {
			ui.Column().Key("stats-genre-sum").Style(style.Gap(4)).Children(func() {
				for i := range lines {
					words := ""
					switch {
					case lines == 1:
						words = strings.Join(sum, " · ")
					case i < len(sum):
						words = sum[i]
					}
					// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text10.on(ui.Text(words).Key(i)).Style(style.Height(12), style.Font(fontMono), style.FontFeatures("tnum"), style.LetterSpacing(0.1*text10.px), style.TextColor(k.MutedForeground), style.NoWrap(true))
				}
			})
			size.on(ui.Text(name).Key("stats-genre-title")).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
		})
	}
	play := func() { s.statsPlayButton(tracks) }

	ui.Column().Key("stats-genre-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21).
		// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("stats-genre-header").Style(style.NoShrink(true), style.Padding(24, px+scrollGutter, 16, px), style.Gap(20), style.Background(k.Background)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if beside {
				ui.Row().Key("stats-genre-head").Style(style.Gap(24), style.Align(style.End)).Children(func() {
					title()
					play()
				})
			} else {
				title()
			}
			ui.Row().Key("stats-genre-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				s.statsChoices(v, w, today)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !beside {
					ui.Spacer()
					play()
				}
			})
		})
		ui.ScrollView().Key("stats-genre-scroll").TrackScroll(&st.scroll).Style(style.Grow(1), style.MinHeight(0), style.Padding(statsBodyTop, px+scrollGutter, 48, px)).Children(func() {
			ui.Column().Key("stats-genre").Style(style.Gap(40)).Children(func() {
				switch {
				case g == nil && done && err != nil:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(err, "Could not read the history"), nil)
				case g == nil:
					s.skeletonRows(8)
				default:
					s.statsGenreBody(g, name, v, today, w)
				}
			})
		})
	})
}

// statsGenreBody is a genre's page under its header: its artists, its
// tracks, and its last twelve months.
func (s *Shell) statsGenreBody(g *history.GenrePage, name string, v *statsView, today time.Time, w float32) {
	if g.Totals.Count == 0 {
		s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
			"Nothing played "+v.quiet(today)+".", "A longer period has more.", nil)
	}
	cols := s.statsColumns(w)
	if n := min(len(g.Artists), cols); n > 0 {
		s.statsSection(history.KindArtists, "Top artists", "", 16, n, n, func() {
			s.statsCardRow("stats-artists", cols, n, func(i int) { s.statsArtistCard(&g.Artists[i], i+1, v.by) })
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if n := min(len(g.Tracks), statsTrackRows); n > 0 {
		s.statsSection(history.KindTracks, "Top tracks", "", 10, n, n, func() {
			uris := statsTrackURIs(g.Tracks)
			per := statsTracksPer(w)
			ui.Column().Key("stats-tracks").Style(style.Gap(2)).Children(func() {
				for i := 0; i < n; i += per {
					s.statsTrackLine(g.Tracks[:n], uris, i, per, v.by, w)
				}
			})
		})
	}
	s.statsGenreMonths(g, today)
}

// statsGenreMonths is the card of a genre's last twelve months, whatever
// the period is: a genre drifted to or from shows as a slope. Months with
// nothing in any of them draw no card.
func (s *Shell) statsGenreMonths(g *history.GenrePage, today time.Time) {
	counts := make([]int, history.GenreMonths)
	any := false
	for i := range counts {
		counts[i] = g.Months[i].Count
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
		s.statsBarsOf("Plays of this genre in each of the last twelve months, most in "+most, counts, 6, func(i int) string {
			return month(i).Format("January 2006") + " · " + plural(counts[i], "play")
		})
		ui.Row().Key("stats-months-axis").Style(style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range counts {
				// TODO(mygo 1.0): .TextColor(s.k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text(month(i).Format("Jan")[:1]).Key(i)).Style(style.Grow(1), style.Basis(0), style.TextAlign(style.Center), style.Font(fontMono), style.TextColor(s.k.MutedForeground))
			}
		})
	}).Style(style.MaxWidth(statsMonthsWide))
}
