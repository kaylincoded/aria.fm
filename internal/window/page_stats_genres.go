package window

import (
	"math"
	"strings"
	"time"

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
func statsGenreListOf(c *ui.Context, items []history.TopItem, by history.Order, cell float32) statsGenreList {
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
	if wide, _ := c.MeasureText(0, ui.Span{Text: longest, Font: fontMono, Size: text11.px}); wide+2 > l.stat {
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
func (s *Shell) statsGenreLine(c *ui.Context, items []history.TopItem, from, per int, l statsGenreList, by history.Order) {
	k := &s.k
	ui.Row(c).Key(from).Gap(40).AlignItems(ui.Center).Children(func() {
		for i := from; i < from+per; i++ {
			if i >= len(items) {
				ui.Column(c).Key(i).Grow(1).Basis(0)
				continue
			}
			it := &items[i]
			stat := statsStat(it, by)
			share := statsGenreShare(it, l.most, by)
			// The rank stands outside the row, as a track's does, so the
			// two lists' ranks and names are in line.
			ui.Row(c).Key(i).Grow(1).Basis(0).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				text11.on(ui.Text(c, itoa(i+1))).Width(l.rank).TextAlign(ui.End).Font(fontMono).FontFeatures("tnum").
					TextColor(k.MutedForeground).Shrink(0)
				b := ui.ButtonBase(c.Key("stats-genre-"+itoa(i))).Grow(1).Basis(0).MinWidth(0).Height(statsGenreRow).
					Padding(0, 8).Radius(roundMD).Gap(14).AlignItems(ui.Center).Justify(ui.Start).
					Label(it.Name + ", " + stat).Cursor(ui.CursorPointer)
				if b.Hovered() {
					b.Background(theme.WithAlpha(k.Secondary, 0.4))
				}
				b.Children(func() {
					textSM.on(ui.Text(c, it.Name)).Width(l.name).Shrink(0).SingleLine()
					ui.Row(c).Key("bar").Grow(1).Basis(0).MinWidth(0).Height(6).Radius(3).Background(k.Secondary).Children(func() {
						// Something of every genre shows: it was played.
						ui.Box(c).Key("fill").Grow(share).Basis(0).MinWidth(2).Height(6).Radius(3).
							Background(theme.WithAlpha(k.Foreground, 0.7))
						ui.Box(c).Key("rest").Grow(1 - share).Basis(0).Height(6)
					})
					text11.on(ui.Text(c, stat)).Width(l.stat).TextAlign(ui.End).Font(fontMono).FontFeatures("tnum").
						TextColor(k.MutedForeground).Shrink(0).NoWrap()
				})
				if b.Clicked() {
					s.navigate(route{kind: "stats-genre", id: it.Name})
				}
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
func (s *Shell) statsGenres(c *ui.Context, g *history.Genres, by history.Order, w float32) {
	// The page asked for statsGenreRows of them, and draws what came.
	items, n := g.Items, len(g.Items)
	if n == 0 {
		return
	}
	per := statsTracksPer(w)
	l := statsGenreListOf(c, items, by, s.statsGenreCell(w, per))
	s.statsSection(c, history.KindGenres, "Top genres", statsGenresNote(g), 10, g.Total, n, func() {
		ui.Column(c.Key("stats-genres")).Children(func() {
			for i := 0; i < n; i += per {
				s.statsGenreLine(c, items, i, per, l, by)
			}
		})
	})
}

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

func (s *Shell) statsGenrePage(c *ui.Context, r route, w float32) {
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
	size, beside := statsGenreNameFit(room, statsPlayWidth(c, "Play top 00")+24, func(size textSize) float32 {
		wide, _ := c.MeasureText(0, ui.Span{Text: name, Font: fontSans, Size: size.px, Weight: 300, LetterSpacing: bodyTracking})
		return wide + 2
	})
	// Under the narrowest breakpoint the line over the name is two: its
	// room is there before the genre is read, so the name does not move.
	lines := 1
	if w < bpSM {
		lines = 2
	}
	title := func() {
		col := ui.Column(c.Key("stats-genre-name")).MinWidth(0).Gap(10)
		if beside {
			col.Grow(1).Basis(0)
		}
		col.Children(func() {
			ui.Column(c.Key("stats-genre-sum")).Gap(4).Children(func() {
				for i := range lines {
					words := ""
					switch {
					case lines == 1:
						words = strings.Join(sum, " · ")
					case i < len(sum):
						words = sum[i]
					}
					text10.on(ui.Text(c.Key(i), words)).Height(12).Font(fontMono).FontFeatures("tnum").
						LetterSpacing(0.1 * text10.px).TextColor(k.MutedForeground).NoWrap()
				}
			})
			size.on(ui.Text(c.Key("stats-genre-title"), name)).FontWeight(300).SingleLine().MinWidth(0)
		})
	}
	play := func() { s.statsPlayButton(c, tracks) }

	ui.Column(c.Key("stats-genre-page")).Grow(1).MinHeight(0).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21).
		ui.Column(c.Key("stats-genre-header")).Shrink(0).Padding(24, px+scrollGutter, 16, px).Gap(20).Background(k.Background).Children(func() {
			if beside {
				ui.Row(c.Key("stats-genre-head")).Gap(24).AlignItems(ui.End).Children(func() {
					title()
					play()
				})
			} else {
				title()
			}
			ui.Row(c.Key("stats-genre-controls")).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				s.statsChoices(c, v, w, today)
				if !beside {
					ui.Spacer(c)
					play()
				}
			})
		})
		ui.Scroll(c.Key("stats-genre-scroll")).TrackScroll(&st.scroll).Grow(1).MinHeight(0).
			Padding(statsBodyTop, px+scrollGutter, 48, px).Children(func() {
			ui.Column(c.Key("stats-genre")).Gap(40).Children(func() {
				switch {
				case g == nil && done && err != nil:
					s.emptyState(c, "stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(err, "Could not read the history"), nil)
				case g == nil:
					s.skeletonRows(c, 8)
				default:
					s.statsGenreBody(c, g, name, v, today, w)
				}
			})
		})
	})
}

// statsGenreBody is a genre's page under its header: its artists, its
// tracks, and its last twelve months.
func (s *Shell) statsGenreBody(c *ui.Context, g *history.GenrePage, name string, v *statsView, today time.Time, w float32) {
	if g.Totals.Count == 0 {
		s.emptyState(c, "stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
			"Nothing played "+v.quiet(today)+".", "A longer period has more.", nil)
	}
	cols := s.statsColumns(w)
	if n := min(len(g.Artists), cols); n > 0 {
		s.statsSection(c, history.KindArtists, "Top artists", "", 16, n, n, func() {
			s.statsCardRow(c, "stats-artists", cols, n, func(i int) { s.statsArtistCard(c, &g.Artists[i], i+1, v.by) })
		})
	}
	if n := min(len(g.Tracks), statsTrackRows); n > 0 {
		s.statsSection(c, history.KindTracks, "Top tracks", "", 10, n, n, func() {
			uris := statsTrackURIs(g.Tracks)
			per := statsTracksPer(w)
			ui.Column(c.Key("stats-tracks")).Gap(2).Children(func() {
				for i := 0; i < n; i += per {
					s.statsTrackLine(c, g.Tracks[:n], uris, i, per, v.by, w)
				}
			})
		})
	}
	s.statsGenreMonths(c, g, today)
}

// statsGenreMonths is the card of a genre's last twelve months, whatever
// the period is: a genre drifted to or from shows as a slope. Months with
// nothing in any of them draw no card.
func (s *Shell) statsGenreMonths(c *ui.Context, g *history.GenrePage, today time.Time) {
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
	s.statsChartCard(c, "months", "Each month", "most in "+most, func() {
		s.statsBarsOf(c, "Plays of this genre in each of the last twelve months, most in "+most, counts, 6, func(i int) string {
			return month(i).Format("January 2006") + " · " + plural(counts[i], "play")
		})
		ui.Row(c.Key("stats-months-axis")).Gap(6).Children(func() {
			for i := range counts {
				text10.on(ui.Text(c.Key(i), month(i).Format("Jan")[:1])).Grow(1).Basis(0).TextAlign(ui.Center).Font(fontMono).
					TextColor(s.k.MutedForeground)
			}
		})
	}).MaxWidth(statsMonthsWide)
}
