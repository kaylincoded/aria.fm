package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

func init() { registerPage("stats-top", (*Shell).statsTopPage) }

// A whole ranking as a page (aria.fm-wl67.19), after panel E of the Dates
// frame the owner approved on 2026-12-11. "Show all" at the end of one of
// the Overview's top lists opens it on that list: artists and albums
// continue the Overview's cards in complete rows, tracks and genres
// continue its rows one to a line (aria.fm-p61s), and the ranks run on. The header stays while the ranking scrolls:
// which ranking, the period and Plays or Time, as the Overview left them,
// and changing them here changes them there. The list reads on as it is
// scrolled; there are no pages to turn. It is a detail page, so the bar
// above it has Back, which returns to the Overview where it was left.

// statsTopState is what a ranking's page keeps while it is open.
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
	// gen is the nav's move count the page last read the log at: a new
	// visit reads the log again.
	gen    int
	scroll *ui.ScrollState
}

const (
	// statsTopSize is a page of a ranking: whole rows of two, three,
	// four, five and six cards. A row of another count can end a page
	// short until the next page is in (aria.fm-0hrx.34).
	statsTopSize = 60
	// statsTopRanks is the ranking a rank's cell is at least wide enough
	// for: five figures, so the cell is the same in a period of forty
	// tracks and one of sixteen thousand (aria.fm-p61s).
	statsTopRanks = 99999
	// statsTopAhead is how many lines from the end the list asks for more.
	statsTopAhead = 4
)

// statsTopRanked is the length a page's rank cell is made for, of a
// ranking n long.
func statsTopRanked(n int) int { return max(n, statsTopRanks) }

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

// statsTopRead is a ranking as far as it has been read: the items in hand
// and how long it is, whether a page is on its way, whether it failed,
// and whether there is more of it to read.
type statsTopRead struct {
	items   []history.TopItem
	total   int
	loading bool
	failed  error
	more    bool
}

// statsTopLine is one line of a ranking's list: per items from from, n of
// them, of the ranking top in the order by; or the list's tail.
type statsTopLine struct {
	top     string
	kind    history.TopKind
	by      history.Order
	per     int
	from, n int
	tail    bool
}

func (l statsTopLine) key() string {
	if l.tail {
		return "tail"
	}
	return l.top + "#" + itoa(l.per) + "#" + itoa(l.from)
}

func (s *Shell) statsTopPage(r route) {
	k := &s.k
	st := pageState(s, r, func() *statsTopState { return &statsTopState{kind: history.TopKind(r.id)} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	v := &s.statsView
	// A new visit reads the log again: plays have been recorded since.
	// Every ranking read before goes, not this state's alone, which is
	// new when the page is opened again and has read none.
	s.statsWatchMoves(r, func(m statsMoves) bool {
		if st.gen == m.gen {
			return false
		}
		st.gen = m.gen
		s.forgetUnder("stats:top:")
		return true
	})
	ask := func(kind history.TopKind, offset int) (*history.TopPage, bool, error) {
		today := s.now
		cur, _, _, period := v.ranges(today)
		q := history.TopQuery{Kind: kind, Range: cur, By: v.by, Limit: statsTopSize, Offset: offset}
		key := statsTopKey(kind, period, v.by, today, offset)
		return load(s, key, func(b Backend) (*history.TopPage, error) { return b.StatsTop(q) })
	}
	// read is the ranking as far as it has been read. It reads the Shell,
	// so it is called in a binding or a handler.
	read := func() statsTopRead {
		today := s.now
		_, _, _, period := v.ranges(today)
		// Another ranking, period or order is read from its first page.
		if of := statsTopKey(st.kind, period, v.by, today, 0); of != st.of {
			st.of, st.pages = of, 1
		}
		// The pages in hand, in order.
		var rd statsTopRead
		var items []history.TopItem
		for p := range max(st.pages, 1) {
			page, done, err := ask(st.kind, p*statsTopSize)
			if !done {
				rd.loading = true
				break
			}
			if err != nil || page == nil {
				rd.failed = err
				break
			}
			items, rd.total = append(items, page.Items...), page.Total
			if len(page.Items) == 0 || len(items) >= rd.total {
				break
			}
		}
		// While the first page is on its way the ranking before it stays
		// up, and is shown from its top once it is there to show: the list
		// keeps its place by the rows it has, which until now were the
		// ranking before or none.
		if !rd.loading || len(items) > 0 {
			st.items, st.total = items, rd.total
			st.top = st.of
		}
		rd.items, rd.total = st.items, st.total
		rd.more = rd.failed == nil && len(rd.items) < rd.total
		return rd
	}
	ui.Watch(bind(s, func() string {
		read()
		return st.top
	}), func(string, string) { st.scroll.ScrollTo(0, 0) })
	title := s.text(func() string {
		for _, kind := range statsRankings {
			if kind.kind == st.kind {
				return kind.title
			}
		}
		return ""
	})
	// Cards stand as many to a line as the Overview's. Tracks and genres
	// stand one to a line (aria.fm-p61s): a ranking is numbered down, as
	// the Overview's is (aria.fm-38dv), and one read on as it is scrolled
	// has no second column to number down.
	per := func() int {
		if st.kind == history.KindTracks || st.kind == history.KindGenres {
			return 1
		}
		return s.statsColumns()
	}
	lines := bind(s, func() []statsTopLine {
		rd := read()
		n, p := len(rd.items), per()
		out := make([]statsTopLine, 0, (n+p-1)/p+1)
		for from := 0; from < n; from += p {
			out = append(out, statsTopLine{top: st.top, kind: st.kind, by: v.by, per: p, from: from, n: min(p, n-from)})
		}
		return append(out, statsTopLine{tail: true})
	})
	// The genres' bars are measured against the ranking's first, which
	// the first page has.
	genres := ui.NewMemo(bind(s, func() statsGenreList {
		if st.kind != history.KindGenres {
			return statsGenreList{}
		}
		l := statsGenreListOf(read().items, v.by, s.statsGenreCell(per()))
		// In line with the tracks' ranks, whichever period is shown.
		l.rank = max(l.rank, statsRankWidth(statsTopRanks))
		return l
	}))
	// Play is the period's top tracks, whichever ranking is shown.
	tracks := bind(s, func() []history.TopItem {
		tracks := read().items
		if st.kind != history.KindTracks {
			tracks = nil
			if page, done, err := ask(history.KindTracks, 0); done && err == nil && page != nil {
				tracks = page.Items
			}
		}
		return tracks[:min(len(tracks), statsTopTracks)]
	})
	gap := bind(s, func() float32 {
		switch st.kind {
		case history.KindTracks:
			return listGap
		case history.KindGenres:
			return 0
		}
		return 20
	})
	type tail struct {
		phase int
		words string
	}
	const (
		tailNone = iota
		tailFailed
		tailLoading
		tailMore
		tailNoGenres
		tailQuiet
	)
	tailKey := bind(s, func() tail {
		rd := read()
		switch {
		case rd.failed != nil:
			return tail{tailFailed, formatError(rd.failed, "Could not read the history")}
		case rd.loading && len(rd.items) == 0:
			return tail{phase: tailLoading}
		case rd.loading || rd.more:
			return tail{phase: tailMore}
		case len(rd.items) == 0 && st.kind == history.KindGenres:
			return tail{phase: tailNoGenres}
		case len(rd.items) == 0:
			return tail{tailQuiet, v.quiet(s.now)}
		}
		return tail{}
	})

	ui.Column().Key("stats-top-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21), and is laid out as that one is.
		ui.Column().Key("stats-top-header").Style(style.NoShrink(true), style.Padding(s.statsPad(24, 16)), style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			ui.Row().Key("stats-top-title").Style(style.Height(statsControl), style.Margin(0, 0, 24, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				text2XL.on(ui.Text(title)).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
				s.statsPlayButton(tracks)
			})
			// The period and the order go under the kinds where they do
			// not fit beside them.
			ui.Row().Key("stats-top-controls").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(s.statsSM(), func(sm bool) {
					s.statsGroup("kind", func() {
						for _, kind := range statsRankings {
							s.statsChoice(sm, "kind-"+string(kind.kind), kind.label, s.when(func() bool { return st.kind == kind.kind }), func() { st.kind = kind.kind })
						}
					})
				})
				ui.Spacer()
				ui.Row().Key("stats-top-own").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					s.statsChoices(v)
				})
			})
		})
		list := ui.List(lines, statsTopLine.key, func(l statsTopLine, _ ui.ListRow) {
			if l.tail {
				ui.Column().Key("stats-top-tail").Style(style.Padding(func() style.Edges { return style.Pad(24-gap(), 0, 0, 0) })).Children(func() {
					ui.DynamicOn(tailKey, func(t tail) {
						switch t.phase {
						case tailFailed:
							s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
								"Couldn't read your listening history", t.words, nil)
						case tailLoading:
							s.skeletonRows(8)
						case tailMore:
							s.skeletonRows(2)
						case tailNoGenres:
							// Plays there may be: what is missing is a genre
							// for any of them, not yet asked about or never
							// filed.
							s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
								"No genres to show.", "Genres come from the artists you played, as your music service files them.", nil)
						case tailQuiet:
							s.emptyState("stats-quiet", thinIcon("chart-no-axes-column", 1.25), 40,
								"Nothing played "+t.words+".", "A longer period has more.", nil)
						}
					})
				})
				return
			}
			items := ui.Untrack(func() []history.TopItem { return st.items })
			from, by := l.from, l.by
			switch l.kind {
			case history.KindTracks:
				// The rank's cell is as wide in every period, so the rows do
				// not move across as the period changes; and as wide as the
				// ranking's last rank, not the last read so far, where that
				// is longer still.
				total := statsTopRanked(max(ui.Untrack(func() int { return st.total }), len(items)))
				s.statsTrackItem(items, statsTrackURIs(items), from, total, by, func(id string) []types.Image {
					return s.statsCoversAt(items, from)[id]
				})
			case history.KindGenres:
				s.statsGenreLine(items, from, l.per, genres.Get, by)
			case history.KindAlbums:
				s.statsCardRow("stats-top-albums", func() int { return l.per }, l.n, func(j int) { s.statsAlbumCard(&items[from+j], from+j+1, by) })
			default:
				s.statsCardRow("stats-top-artists", func() int { return l.per }, l.n, func(j int) { s.statsArtistCard(&items[from+j], from+j+1, by) })
			}
		})
		statsReadOn(s, list, st.scroll, statsTopAhead, func() bool {
			rd := read()
			return rd.more && !rd.loading
		}, func() { st.pages++ })
		list.Style(style.Grow(1), style.MinHeight(0),
			style.Padding(bind(s, func() style.Edges {
				px := libraryPadX(s.winW)
				// v0.11's list had an empty head row, and a gap after it, above
				// the first line; 1.0's list has none, so the padding holds
				// both (aria.fm-gt8g).
				return style.Pad(max(0, statsBodyTop-gap())+gap(), px+scrollGutter, 48, px)
			})), style.Gap(gap))
		list.KeepOffset(listAtTop(st.scroll))
		list.TrackScroll(st.scroll)
	})
}
