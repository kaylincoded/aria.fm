package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

func init() { registerPage("stats-top", (*Shell).statsTopPage) }

// A whole ranking as a page (aria.fm-wl67.19), after panel E of the Dates
// frame the owner approved on 2026-12-11. "Show all" at the end of one of
// the Overview's top lists opens it on that list: artists and albums
// continue the Overview's cards in complete rows, tracks continue its
// rows, and the ranks run on. The header stays while the ranking scrolls:
// which ranking, the period and Plays or Time, as the Overview left them,
// and changing them here changes them there. The list reads on as it is
// scrolled; there are no pages to turn. It is a detail page, so the bar
// above it has Back, which returns to the Overview where it was left.

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// statsTopState is what a ranking's page keeps between frames.
type statsTopState struct {
	// kind is the ranking shown: the route's, until the page changes it.
	kind history.TopKind
	// pages is how many pages are asked for: one more each time the list
	// nears its end.
	pages int
	// of names what the pages in hand are of: the ranking, the period,
	// the order and the day.
	of string
	// top is the of whose first rows the list has been put at the top of.
	top string
	// items is the ranking as far as it was last read, and total how long
	// all of it is. They stay up while another period's is on its way.
	items []history.TopItem
	total int
	// gen is the nav's move count at the last frame: a new visit reads
	// the log again.
	gen  int
	list ui.ListState
}

const (
	// statsTopSize is a page of a ranking: whole rows of two, three,
	// four, five and six cards. A row of another count can end a page
	// short until the next page is in (aria.fm-0hrx.34).
	statsTopSize = 60
	// statsTopAhead is how many lines from the end the list asks for more.
	statsTopAhead = 4
)

// statsRankings are the rankings, in the Overview's order.
var statsRankings = []struct {
	kind         history.TopKind
	label, title string
}{
	{history.KindArtists, "Artists", "Top artists"},
	{history.KindTracks, "Tracks", "Top tracks"},
	{history.KindAlbums, "Albums", "Top albums"},
	{history.KindGenres, "Genres", "Top genres"},
}

// statsTopKey is the cache key of one page of one ranking.
func statsTopKey(kind history.TopKind, period string, by history.Order, today time.Time, offset int) string {
	return "stats:top:" + string(kind) + ":" + period + ":" + itoa(int(by)) + ":" + today.Format(time.DateOnly) + ":" + itoa(offset)
}

func (s *Shell) statsTopPage(r route, w float32) {
	c := ui.Current()
	k := &s.k
	st := pageState(s, r, func() *statsTopState { return &statsTopState{kind: history.TopKind(r.id)} })
	v := &s.statsView
	// A new visit reads the log again: plays have been recorded since.
	// Every ranking read before goes, not this state's alone, which is
	// new when the page is opened again and has read none.
	if st.gen != s.nav.gen {
		st.gen = s.nav.gen
		s.forgetUnder("stats:top:")
	}
	px := libraryPadX(w)
	today := c.Now()
	cur, _, _, period := v.ranges(today)
	title := ""
	for _, kind := range statsRankings {
		if kind.kind == st.kind {
			title = kind.title
		}
	}
	// Another ranking, period or order is read from its first page.
	if of := statsTopKey(st.kind, period, v.by, today, 0); of != st.of {
		st.of, st.pages = of, 1
	}
	ask := func(kind history.TopKind, offset int) (*history.TopPage, bool, error) {
		q := history.TopQuery{Kind: kind, Range: cur, By: v.by, Limit: statsTopSize, Offset: offset}
		key := statsTopKey(kind, period, v.by, today, offset)
		return load(s, key, func(b Backend) (*history.TopPage, error) { return b.StatsTop(q) })
	}
	// The pages in hand, in order.
	var (
		items   []history.TopItem
		total   int
		loading bool
		failed  error
	)
	for p := range max(st.pages, 1) {
		page, done, err := ask(st.kind, p*statsTopSize)
		if !done {
			loading = true
			break
		}
		if err != nil || page == nil {
			failed = err
			break
		}
		items, total = append(items, page.Items...), page.Total
		if len(page.Items) == 0 || len(items) >= total {
			break
		}
	}
	// While the first page is on its way the ranking before it stays up.
	moved := false
	if !loading || len(items) > 0 {
		st.items, st.total = items, total
		// And is shown from its top, once it is there to show: the list
		// keeps its place by the rows it has, which until now were the
		// ranking before or none.
		if st.top != st.of {
			st.top = st.of
			st.list.ScrollTo(0, style.Start)
			moved = true
		}
	}
	items, total = st.items, st.total
	more := failed == nil && len(items) < total

	// Cards stand as many to a line as the Overview's, tracks as its rows
	// do. A page is whole lines at every width, so only the ranking's
	// last line can be short.
	per := s.statsColumns(w)
	if st.kind == history.KindTracks || st.kind == history.KindGenres {
		per = statsTracksPer(w)
	}
	lines := (len(items) + per - 1) / per
	// Not in the frame that puts the list at its top: where it stood
	// until now is the ranking before's end, not this one's.
	if _, last := st.list.Visible(); more && !loading && !moved && last >= lines-statsTopAhead {
		st.pages++
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}

	// Play is the period's top tracks, whichever ranking is shown.
	tracks := items
	if st.kind != history.KindTracks {
		tracks = nil
		if page, done, err := ask(history.KindTracks, 0); done && err == nil && page != nil {
			tracks = page.Items
		}
	}
	tracks = tracks[:min(len(tracks), statsTopTracks)]
	uris := statsTrackURIs(items)
	by := v.by

	ui.Column().Key("stats-top-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21), and is laid out as that one is.
		// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("stats-top-header").Style(style.NoShrink(true), style.Padding(24, px+scrollGutter, 16, px), style.Background(k.Background)).Children(func() {
			ui.Row().Key("stats-top-title").Style(style.Height(statsControl), style.Margin(0, 0, 24, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				text2XL.on(ui.Text(title)).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
				s.statsPlayButton(tracks)
			})
			kinds := func() {
				s.statsGroup("kind", func() {
					for _, kind := range statsRankings {
						if s.statsChoice(w, "kind-"+string(kind.kind), kind.label, st.kind == kind.kind) {
							st.kind = kind.kind
						}
					}
				})
			}
			// The period and the order go under the kinds where they do
			// not fit beside them.
			ui.Row().Key("stats-top-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				kinds()
				ui.Spacer()
				ui.Row().Key("stats-top-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					s.statsChoices(v, w, today)
				})
			})
		})
		gap := float32(20)
		switch st.kind {
		case history.KindTracks:
			gap = listGap
		case history.KindGenres:
			gap = 0
		}
		// The genres' bars are measured against the ranking's first,
		// which the first page has.
		var genres statsGenreList
		if st.kind == history.KindGenres {
			genres = statsGenreListOf(items, by, s.statsGenreCell(w, per))
		}
		tail := func() {
			ui.Column().Key("stats-top-tail").Style(style.Padding(24-gap, 0, 0, 0)).Children(func() {
				switch {
				case failed != nil:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(failed, "Could not read the history"), nil)
				case loading && len(items) == 0:
					s.skeletonRows(8)
				case loading || more:
					s.skeletonRows(2)
				case len(items) == 0 && st.kind == history.KindGenres:
					// Plays there may be: what is missing is a genre for
					// any of them, not yet asked about or never filed.
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						"No genres to show.", "Genres come from the artists you played, as your music service files them.", nil)
				case len(items) == 0:
					s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing played "+v.quiet(today)+".", "A longer period has more.", nil)
				}
			})
		}
		kind := st.kind
		key := func(i int) string { return string(kind) }
		s.headedList(&st.list, lines, key, func() { ui.Box().Key("stats-top-head") }, func(i int) {
			from := i * per
			n := min(per, len(items)-from)
			switch kind {
			case history.KindTracks:
				s.statsTrackLine(items, uris, from, per, by, w)
			case history.KindGenres:
				s.statsGenreLine(items, from, per, genres, by)
			case history.KindAlbums:
				s.statsCardRow("stats-top-albums", per, n, func(j int) { s.statsAlbumCard(&items[from+j], from+j+1, by) })
			default:
				s.statsCardRow("stats-top-artists", per, n, func(j int) { s.statsArtistCard(&items[from+j], from+j+1, by) })
			}
		}, tail).Style(style.Grow(1), style.MinHeight(0), style.Padding(max(0, statsBodyTop-gap), px+scrollGutter, 48, px), style.Gap(gap))
	})
}
