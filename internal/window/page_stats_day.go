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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// statsDayState is what a day's page keeps between frames.
type statsDayState struct {
	// day is noon of the day shown: the route's, until a step changes it.
	day time.Time
	// rows are the day's plays as last read, of the day whose date of is.
	rows []statsRow
	sum  history.Stat
	of   string
	// keys are the cache keys the page has read since its last refresh.
	keys []string
	list ui.ListState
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

func (s *Shell) statsDayPage(r route, w float32) {
	c := ui.Current()
	k := &s.k
	st := pageState(s, r, func() *statsDayState { return &statsDayState{} })
	now := c.Now()
	loc := now.Location()
	noon := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, loc) }
	if st.day.IsZero() {
		st.day = noon(now)
		if d, err := time.ParseInLocation(time.DateOnly, r.id, loc); err == nil {
			st.day = noon(d)
		}
	}
	date := st.day.Format(time.DateOnly)
	from := time.Date(st.day.Year(), st.day.Month(), st.day.Day(), 0, 0, 0, 0, loc)
	to := time.Date(st.day.Year(), st.day.Month(), st.day.Day()+1, 0, 0, 0, 0, loc)

	// The day's plays that count, a page at a time to its end.
	var (
		plays   []history.Play
		sum     history.Stat
		at      history.Cursor
		loading bool
		failed  error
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
			failed = err
			if failed == nil {
				failed = fmt.Errorf("no answer")
			}
			break
		}
		plays = append(plays, page.Plays...)
		if got, ok := page.Days[date]; ok {
			sum = got
		}
		if !page.More {
			break
		}
		at = page.Next
	}
	if !loading && failed == nil {
		st.rows = st.rows[:0]
		for i := range plays {
			st.rows = append(st.rows, statsRow{day: date, play: &plays[i]})
		}
		st.sum, st.of = sum, date
	}
	// Another day's rows do not stand under this day's name.
	read := st.of == date
	var rows []statsRow
	if read {
		rows = st.rows
	}
	// Whether anything was played before this day: the step back has
	// somewhere to go.
	before, asked, _ := load(s, st.asks("stats:day-before:"+date), func(b Backend) (*history.RecentsPage, error) {
		return b.StatsRecents(history.Query{
			Filter: history.Filter{ToMs: from.UnixMilli(), MinMsPlayed: history.CountedMs}, Limit: 1,
		}, loc)
	})
	first := !asked || before == nil || len(before.Plays) == 0
	last := !st.day.Before(noon(now))

	caption := ""
	switch {
	case !read:
	case st.sum.Count == 0:
		caption = "NO PLAYS"
	default:
		caption = strings.ToUpper(plural(st.sum.Count, "play") + " · " + statsListened(st.sum.Ms))
	}
	// The name is never cut. It stands beside the controls where the
	// longest name a day can have fits there at the album page's title
	// size; under that it has a line to itself, at that size if the line
	// holds it and at the Library's if not. The longest name decides, not
	// this day's, so the header is laid out the same from day to day.
	px := libraryPadX(w)
	room := s.pageWidth(w) - 2*px - scrollGutter
	longest := "Wednesday, September 30"
	if st.day.Year() != now.Year() {
		longest += ", 2000"
	}
	size, beside := statsDayNameFit(room, 2*statsControl+6+statsPlayWidth("Play the day")+2*12, func(size textSize) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		wide, _ := c.MeasureText(0, ui.Span{Text: longest, Style: style.Of(style.Font(fontSans), style.FontSize(size.px), style.FontWeight(300), style.LetterSpacing(bodyTracking))})
		return wide + 2
	})
	name := func() {
		col := ui.Column().Key("stats-day-name").Style(style.MinWidth(0), style.Gap(8))
		if beside {
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			col.Grow(1).Basis(0)
		}
		col.Children(func() {
			// The line is there before the day is read: the name under
			// it does not move when it arrives.
			// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(caption).Key("stats-day-sum")).Style(style.Height(text10.line), style.Font(fontMono), style.FontFeatures("tnum"), style.LetterSpacing(0.1*text10.px), style.TextColor(k.MutedForeground), style.NoWrap(true))
			size.on(ui.Text(statsDayTitle(st.day, now)).Key("stats-day-title")).Style(style.FontWeight(300), style.SingleLine(true), style.MinWidth(0))
		})
	}
	step := func(by int) {
		st.day = st.day.AddDate(0, 0, by)
		st.list.ScrollTo(0, style.Start)
	}
	steps := func() {
		ui.Row().Key("stats-day-steps").Style(style.NoShrink(true), style.Gap(6)).Children(func() {
			if s.statsStep("day-before", "The day before", "chevron-left", statsControl, first) {
				step(-1)
			}
			if s.statsStep("day-after", "The day after", "chevron-right", statsControl, last) {
				step(1)
			}
		})
	}
	play := func() {
		label := ""
		if len(rows) > 0 {
			label = "Play the day"
		}
		// From the top of the list down, as a click on its first row.
		if s.statsPlay("stats-play-day", label, "Play the day") {
			s.playTrackList(statsFeedURIs(rows, 0), "")
		}
	}
	remove := func(id int64) { s.removeFromHistory(id, func() { st.refresh(s) }) }

	ui.Column().Key("stats-day-page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// The header is not part of what scrolls, as the Stats page's is
		// not (aria.fm-wl67.21).
		// TODO(mygo 1.0): .Background(k.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		head := ui.Column().Key("stats-day-header").Style(style.NoShrink(true), style.Padding(24, px+scrollGutter, 16, px), style.Gap(16), style.Background(k.Background))
		head.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !beside {
				name()
				ui.Row().Key("stats-day-controls").Style(style.Gap(12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					steps()
					play()
				})
				return
			}
			ui.Row().Key("stats-day-controls").Style(style.Gap(12), style.Align(style.End)).Children(func() {
				name()
				steps()
				play()
			})
		})
		tail := func() {
			ui.Column().Key("stats-day-tail").Style(style.Padding(24, 0, 0, 0)).Children(func() {
				switch {
				case failed != nil:
					s.emptyState("stats-error", thinIcon("chart-no-axes-column", 1.25), 40,
						"Couldn't read your listening history", formatError(failed, "Could not read the history"), nil)
				case !read:
					s.skeletonRows(6)
				case len(rows) == 0:
					s.emptyState("stats-day-empty", thinIcon("chart-no-axes-column", 1.25), 40,
						"Nothing played on this day.", "", nil)
				default:
					// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					textXS.on(ui.Text("Right-click any row to remove it from your history.")).Style(style.TextColor(k.MutedForeground))
				}
			})
		}
		key := func(i int) string { return "play-" + itoa(int(rows[i].play.ID)) }
		s.headedList(&st.list, len(rows), key, func() { ui.Box().Key("stats-day-head") }, func(i int) {
			s.statsPlayRow(rows, i, now, w, remove)
		}, tail).Style(style.Grow(1), style.MinHeight(0), style.Padding(statsBodyTop-listGap, px+scrollGutter, 48, px), style.Gap(listGap))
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
