package window

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
	"aria.fm/internal/theme"
)

// The Overview's days as a calendar (aria.fm-wl67.22), after the Calendar
// frame the owner approved on 2026-12-11. The squares the Overview first
// had carried no date: a day could be told from its neighbors only by a
// tooltip, which a touch does not get. Here every day stands under its
// weekday with its date on it, and is a button as tall as a finger.
//
// A period of five weeks or less shows all of its days at once, in whole
// weeks, the days of those weeks outside the period outlined. A longer one
// shows a month, with a step to the month before and after, no further
// back than the period reaches and no further on than this month.
//
// The frame put the month's steps beside the card's title. They have a row
// of their own here: beside the title they left it no room on a card a
// third of the page wide.

const (
	// statsCalWhole is the most days the calendar shows at once.
	statsCalWhole = 35
	// statsCalFull is the narrowest a day is with its month written on it
	// ("Nov 30"), its date in its corner and the weekdays spelled; a
	// narrower one has its date alone, centered, under the weekday's
	// first letter, as the frame's narrow card has.
	statsCalFull = 46
	// statsCalRow is a day's height in a month of six weeks, and
	// statsCalWeeks those weeks: every month is given their room, so the
	// card does not change height from one month to the next.
	statsCalRow   = 44
	statsCalWeeks = 6
	// statsCalStep is the size of the month's step buttons.
	statsCalStep = 32
	// statsCalMin and statsCalMax are the card's width beside the bar
	// charts.
	statsCalMin = 340
	statsCalMax = 440
)

// statsSpan is the days a period covers and what was listened to on them.
type statsSpan struct {
	// first and last are noon of the period's first day and of its last,
	// which is today unless the period ends sooner.
	first, last time.Time
	// ms is the listening on each day played, by its date, and top the
	// most of them.
	ms  map[string]int64
	top int64
}

// statsSpanOf reads an Overview's days: the period's own, or from the
// first play when the period has no beginning.
func statsSpanOf(o *history.Overview, cur history.Range, today time.Time) statsSpan {
	loc := today.Location()
	// Noon to noon is a whole number of days through a clock change.
	noon := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, loc) }
	d := statsSpan{first: noon(today), last: noon(today), ms: make(map[string]int64, len(o.PerDay.Days))}
	// A period that ends before today ends there: its last day is the
	// one before its end.
	if end := time.UnixMilli(cur.ToMs - 1).In(loc); cur.ToMs > 0 && end.Before(d.last) {
		d.last = noon(end)
	}
	switch {
	case cur.FromMs > 0:
		d.first = noon(time.UnixMilli(cur.FromMs).In(loc))
	case len(o.PerDay.Days) > 0:
		if f, err := time.ParseInLocation(time.DateOnly, o.PerDay.Days[0].Date, loc); err == nil {
			d.first = noon(f)
		}
	}
	for _, day := range o.PerDay.Days {
		d.ms[day.Date] = day.Ms
		d.top = max(d.top, day.Ms)
	}
	return d
}

// days is how many days the span covers, both ends counted.
func (d statsSpan) days() int { return statsDaysBetween(d.first, d.last) + 1 }

// months is how many months before its last the span reaches.
func (d statsSpan) months() int {
	return (d.last.Year()-d.first.Year())*12 + int(d.last.Month()) - int(d.first.Month())
}

// holds reports whether day is one of the span's.
func (d statsSpan) holds(day time.Time) bool { return !day.Before(d.first) && !day.After(d.last) }

// statsDaysBetween counts the days from one noon to another.
func statsDaysBetween(from, to time.Time) int { return int(math.Round(to.Sub(from).Hours() / 24)) }

// statsMonday is noon of the Monday of day's week: the calendar's weeks
// run Monday to Sunday, as the weekday chart beside it does.
func statsMonday(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

// statsCalendar draws the span's days width across.
func (s *Shell) statsCalendar(st *statsState, d statsSpan, width float32) {
	k := &s.k
	gap := float32(6)
	full := (width-6*gap)/7 >= statsCalFull
	if !full {
		gap = 4
	}
	// A month's six weeks, and under a whole period the room a month's
	// steps would take: the card is one height whatever the period.
	high := float32(statsCalWeeks*statsCalRow) + (statsCalWeeks-1)*gap
	whole := d.days() <= statsCalWhole
	var from, month time.Time
	weeks := statsCalWeeks
	if whole {
		from = statsMonday(d.first)
		weeks = statsDaysBetween(from, statsMonday(d.last))/7 + 1
		high += statsCalStep + statsCardGap
	} else {
		st.month = min(max(st.month, 0), d.months())
		month = time.Date(d.last.Year(), d.last.Month()-time.Month(st.month), 1, 12, 0, 0, 0, d.last.Location())
		from = statsMonday(month)
		ui.Row().Key("stats-month").Style(style.Height(statsCalStep), style.Gap(8), style.Align(style.Center)).Children(func() {
			if s.statsStep("month-earlier", "Earlier month", "chevron-left", statsCalStep, st.month >= d.months()) {
				st.month++
			}
			textSM.on(ui.Text(month.Format("January 2006"))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
			if s.statsStep("month-later", "Later month", "chevron-right", statsCalStep, st.month == 0) {
				st.month--
			}
		})
	}

	heads := [7]string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}
	// corner sets a day's date in its corner, or in its middle where
	// the day is narrow.
	corner := func(e ui.Element) ui.Element {
		if full {
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			return e.Padding(5, 6, 0, 6).Justify(style.Start).AlignItems(style.Start)
		}
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		return e.Justify(style.Center).AlignItems(style.Center)
	}
	size := textXS
	if full {
		size = text11
	}
	ui.Column().Key("stats-calendar").Style(style.Gap(gap)).Children(func() {
		ui.Row().Key("stats-weekdays").Style(style.Gap(gap)).Children(func() {
			for i, head := range heads {
				if !full {
					head = head[:1]
				}
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				label := text10.on(ui.Text(head).Key(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Font(fontMono), style.LetterSpacing(0.1*text10.px), style.TextColor(k.MutedForeground), style.NoWrap(true))
				if full {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					label.Padding(0, 0, 0, 6)
				} else {
					// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
					label.TextAlign(style.Center)
				}
			}
		})
		// TODO(mygo 1.0): .Height(high) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("stats-days").Style(style.Height(high), style.Gap(gap)).Children(func() {
			for week := range weeks {
				ui.Row().Key(week).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Gap(gap), style.Align(style.Stretch)).Children(func() {
					for i := range 7 {
						day := from.AddDate(0, 0, week*7+i)
						date := day.Format(time.DateOnly)
						// A month shows its own days only. The place of
						// another month's day is as wide as a day: it has
						// a day's padding and edge, and nothing in them.
						if !whole && day.Month() != month.Month() {
							corner(ui.Row().Key("stats-none-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))).BorderWidth(1).BorderColor(style.Color{})
							continue
						}
						text := itoa(day.Day())
						if full && (day.Day() == 1 || whole && week == 0 && i == 0) {
							text = day.Format("Jan 2")
						}
						// A day outside the period, or yet to come, is
						// outlined and cannot be chosen.
						if !d.holds(day) {
							// TODO(mygo 1.0): .BorderColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							corner(ui.Row().Key("stats-off-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(6), style.BorderWidth(1), style.BorderColor(k.Muted))).Children(func() {
								// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								size.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
							})
							continue
						}
						// Brighter the more was listened to, and its date
						// dark once the square is bright.
						ms := d.ms[date]
						ground, ink := k.Muted, k.Foreground
						if ms > 0 {
							alpha := 0.1 + 0.8*float32(ms)/float32(d.top)
							ground = theme.WithAlpha(k.Foreground, alpha)
							if alpha > 0.5 {
								ink = k.Background
							}
						}
						label := day.Format("Mon, Jan 2") + " · " + statsMinutes(ms)
						// TODO(mygo 1.0): .Background(ground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						b := corner(ui.ButtonBase().Key("stats-day-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(6), style.Background(ground), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label))
						// The outline is always there and shows under the
						// pointer: one that came with the pointer took its
						// width from the days beside it, and the row
						// shifted.
						edge := style.Color{}
						if b.Hovered() {
							edge = k.Foreground
						}
						b.BorderWidth(1).BorderColor(edge)
						// A day opens as a page of its own, which Back
						// leaves for the Overview as it was.
						if b.Clicked() {
							s.navigate(route{kind: "stats-day", id: date})
						}
						b.Children(func() {
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							size.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(ink))
						})
					}
				})
			}
		})
	})
}
