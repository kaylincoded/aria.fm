package window

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

func init() { registerPage("stats-day", (*Shell).statsDayPage) }

// A day of the Stats calendar as a page (aria.fm-wl67.22), after panel D
// of the Calendar frame the owner approved on 2026-12-11: the day's name
// over what it came to, the plays that count newest first as Recents rows,
// a step to the day before and after, and a button that plays the day.
//
// It is a detail page, so the bar above it has Back, and Back leaves it
// for the Overview where it was left: a day used to open the Recents tab
// in the Overview's place, and nothing led back.

// statsDayState is what a day's page keeps while it is up.
type statsDayState struct {
	// day is noon of the day shown: the route's, until a step changes it.
	day time.Time
	// rows are the day's plays as last read, of the day whose date of is,
	// built from the pages in seen: they are built again only from pages
	// they were not built from, so the list keeps its rows.
	rows []statsRow
	sum  history.Stat
	of   string
	seen []*history.RecentsPage
	// keys are the cache keys the page has read since its last refresh.
	keys   []string
	scroll *ui.ScrollState
}

// statsDayPages is the most pages of plays a day's page reads.
const statsDayPages = 20

func (st *statsDayState) asks(key string) string {
	if !slices.Contains(st.keys, key) {
		st.keys = append(st.keys, key)
	}
	return key
}

func (st *statsDayState) refresh(s *Shell) {
	for _, key := range st.keys {
		s.forget(key)
	}
	st.keys = st.keys[:0]
}

// statsDayNoon is noon of t's day, where the page keeps its days.
func statsDayNoon(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location())
}

// statsDayRead is a day's plays as far as they have been read.
type statsDayRead struct {
	// read is that the rows are this day's: another day's rows do not
	// stand under this day's name.
	read   bool
	rows   []statsRow
	failed error
	// first is that nothing was played before the day, last that the day
	// is today: the steps have nowhere to go.
	first, last bool
}

// read reads the day's plays that count, a page at a time to its end,
// beside the main thread the first time each page is asked for. It reads
// the Shell, so it is called in a binding or a handler.
func (st *statsDayState) read(s *Shell) statsDayRead {
	loc := s.now.Location()
	date := st.day.Format(time.DateOnly)
	from := time.Date(st.day.Year(), st.day.Month(), st.day.Day(), 0, 0, 0, 0, loc)
	to := time.Date(st.day.Year(), st.day.Month(), st.day.Day()+1, 0, 0, 0, 0, loc)
	var (
		rd      statsDayRead
		got     []*history.RecentsPage
		sum     history.Stat
		at      history.Cursor
		loading bool
	)
	for range statsDayPages {
		q := history.Query{
			Filter: history.Filter{FromMs: from.UnixMilli(), ToMs: to.UnixMilli(), MinMsPlayed: history.CountedMs},
			Limit:  statsFeedPage, After: at,
		}
		key := st.asks(fmt.Sprintf("stats:day:%s:%d:%d", date, at.Ms, at.ID))
		page, done, err := load(s, key, func(b Backend) (*history.RecentsPage, error) { return b.StatsRecents(q, loc) })
		if !done {
			loading = true
			break
		}
		if err != nil || page == nil {
			rd.failed = err
			if rd.failed == nil {
				rd.failed = fmt.Errorf("no answer")
			}
			break
		}
		got = append(got, page)
		if day, ok := page.Days[date]; ok {
			sum = day
		}
		if !page.More {
			break
		}
		at = page.Next
	}
	if !loading && rd.failed == nil && (st.of != date || !slices.Equal(got, st.seen)) {
		st.rows = nil
		for _, page := range got {
			for i := range page.Plays {
				st.rows = append(st.rows, statsRow{day: date, play: &page.Plays[i]})
			}
		}
		st.sum, st.of, st.seen = sum, date, got
	}
	if rd.read = st.of == date; rd.read {
		rd.rows = st.rows
	}
	// Whether anything was played before this day: the step back has
	// somewhere to go.
	before, asked, _ := load(s, st.asks("stats:day-before:"+date), func(b Backend) (*history.RecentsPage, error) {
		return b.StatsRecents(history.Query{
			Filter: history.Filter{ToMs: from.UnixMilli(), MinMsPlayed: history.CountedMs}, Limit: 1,
		}, loc)
	})
	rd.first = !asked || before == nil || len(before.Plays) == 0
	rd.last = !st.day.Before(statsDayNoon(s.now))
	return rd
}

// statsDayHead is how a day's header is laid out: the name's size, and
// whether it stands beside the controls.
type statsDayHead struct {
	size   textSize
	beside bool
}

func (s *Shell) statsDayPage(r route) {
	k := &s.k
	st := pageState(s, r, func() *statsDayState { return &statsDayState{} })
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	if st.day.IsZero() {
		now := s.now
		st.day = statsDayNoon(now)
		if d, err := time.ParseInLocation(time.DateOnly, r.id, now.Location()); err == nil {
			st.day = statsDayNoon(d)
		}
	}
	read := bind(s, func() statsDayRead { return st.read(s) })
	caption := s.text(func() string {
		switch rd := read(); {
		case !rd.read:
			return ""
		case st.sum.Count == 0:
			return "NO PLAYS"
		}
		return strings.ToUpper(plural(st.sum.Count, "play") + " · " + statsListened(st.sum.Ms))
	})
	title := s.text(func() string { return statsDayTitle(st.day, s.now) })
	// The name is never cut. It stands beside the controls where the
	// longest name a day can have fits there at the album page's title
	// size; under that it has a line to itself, at that size if the line
	// holds it and at the Library's if not. The longest name decides, not
	// this day's, so the header is laid out the same from day to day.
	head := bind(s, func() statsDayHead {
		longest := "Wednesday, September 30"
		if st.day.Year() != s.now.Year() {
			longest += ", 2000"
		}
		size, beside := statsDayNameFit(s.statsInner(), 2*statsControl+6+statsPlayWidth("Play the day")+2*12, func(size textSize) float32 {
			return statsMeasure(longest, size.px, 300) + 2
		})
		return statsDayHead{size, beside}
	})
	name := func(h statsDayHead) {
		col := ui.Column().Key("stats-day-name").Style(style.MinWidth(0), style.Gap(8))
		if h.beside {
			col.Style(style.Grow(1), style.Basis(0))
		}
		col.Children(func() {
			// The line is there before the day is read: the name under
			// it does not move when it arrives.
			text10.on(ui.Text(caption).Key("stats-day-sum")).Style(style.Height(text10.line), style.Font(fontMono), style.FontFeatures("tnum"), style.LetterSpacing(0.1*text10.px),
				style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.NoWrap(true))
			h.size.on(ui.Text(title).Key("stats-day-title")).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
		})
	}
	step := func(by int) {
		st.day = st.day.AddDate(0, 0, by)
		st.scroll.ScrollTo(0, 0)
	}
	steps := func() {
		ui.Row().Key("stats-day-steps").Style(style.NoShrink(true), style.Gap(6)).Children(func() {
			s.statsStep("day-before", "The day before", "chevron-left", statsControl,
				func() bool { return read().first }, func() { step(-1) })
			s.statsStep("day-after", "The day after", "chevron-right", statsControl,
				func() bool { return read().last }, func() { step(1) })
		})
	}
	play := func() {
		label := s.text(func() string {
			if len(read().rows) > 0 {
				return "Play the day"
			}
			return ""
		})
		// From the top of the list down, as a click on its first row.
		s.statsPlay("stats-play-day", label, "Play the day", func() {
			s.playTrackList(statsFeedURIs(read().rows, 0), "")
		})
	}
	remove := func(id int64) { s.removeFromHistory(id, func() { st.refresh(s) }) }

	const (
		tailFailed = iota
		tailLoading
		tailEmpty
		tailHint
	)
	type tail struct {
		phase int
		words string
	}
	tailKey := bind(s, func() tail {
		switch rd := read(); {
		case rd.failed != nil:
			return tail{tailFailed, formatError(rd.failed, "Could not read the history")}
		case !rd.read:
			return tail{phase: tailLoading}
		case len(rd.rows) == 0:
			return tail{phase: tailEmpty}
		}
		return tail{phase: tailHint}
	})
	items := bind(s, func() []statsFeedItem { return statsFeedItems(read().rows) })
	rows := func() []statsRow { return read().rows }

	ui.Column().Key("stats-day-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21).
		ui.Column().Key("stats-day-header").Style(style.NoShrink(true), style.Padding(s.statsPad(24, 16)), style.Gap(16),
			style.Background(s.color(func() style.Color { return k.Background }))).Children(func() {
			ui.DynamicOn(head, func(h statsDayHead) {
				if !h.beside {
					name(h)
					ui.Row().Key("stats-day-controls").Style(style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						steps()
						play()
					})
					return
				}
				ui.Row().Key("stats-day-controls").Style(style.Gap(12), style.Align(style.End)).Children(func() {
					name(h)
					steps()
					play()
				})
			})
		})
		now := ui.Untrack(func() time.Time { return s.now })
		list := ui.List(items, statsFeedItem.key, func(it statsFeedItem, lr ui.ListRow) {
			if !it.tail {
				s.statsPlayRow(rows, lr, it.row.play, now, remove)
				return
			}
			ui.Column().Key("stats-day-tail").Style(style.Padding(24, 0, 0, 0)).Children(func() {
				ui.DynamicOn(tailKey, func(t tail) {
					switch t.phase {
					case tailFailed:
						s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
							"Couldn't read your listening history", t.words, nil)
					case tailLoading:
						s.skeletonRows(6)
					case tailEmpty:
						s.emptyState("stats-day-empty", thinIcon("chart-no-axes-column", 1.25), 40,
							"Nothing played on this day.", "", nil)
					default:
						textXS.on(ui.Text("Right-click any row to remove it from your history.")).Style(style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
					}
				})
			})
		})
		list.Style(style.Grow(1), style.MinHeight(0), style.Padding(s.statsPad(statsBodyTop, 48)), style.Gap(listGap))
		list.KeepOffset(statsAtTop(st.scroll))
		list.TrackScroll(st.scroll)
	})
}

// statsDayTitle names a day in full: its weekday and date, and its year
// when that is not this one.
func statsDayTitle(day, now time.Time) string {
	if day.Year() != now.Year() {
		return day.Format("Monday, January 2, 2006")
	}
	return day.Format("Monday, January 2")
}

// statsDayNameFit is the size of a day's name and whether it stands beside
// the header's controls: room is the header's width, controls what the
// controls take of it with the gaps around them, and wide the name's
// width at a size.
func statsDayNameFit(room, controls float32, wide func(textSize) float32) (size textSize, beside bool) {
	switch {
	case wide(text4XL) <= room-controls:
		return text4XL, true
	case wide(text4XL) <= room:
		return text4XL, false
	}
	return text2XL, false
}
