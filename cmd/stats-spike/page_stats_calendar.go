package main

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
	// statsCalFullDay is the narrowest a day is with its month written on it
	// ("Nov 30"), its date in its corner and the weekdays spelled; a
	// narrower one has its date alone, centered, under the weekday's
	// first letter, as the frame's narrow card has.
	statsCalFullDay = 46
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

// statsCalendar draws the span's days; full reports that a day has room
// for its month and the weekdays their names, which the days follow in
// bindings: a step across it changes their text and spacing, and makes
// no day anew (aria.fm-gt8g.1). The month shown is a signal of the
// calendar's own: the old page kept it in its state and set it back to
// the latest month when the period changed, which here is the Overview
// being made anew for the new answer (aria.fm-gt8g.1).
func (s *Shell) statsCalendar(d statsSpan, full func() bool) {
	month := ui.NewSignal(0)
	whole := d.days() <= statsCalWhole
	if whole {
		s.statsCalendarOf(d, full, whole, 0, month)
		return
	}
	ui.DynamicOn(month.Get, func(m int) { s.statsCalendarOf(d, full, whole, m, month) })
}

func (s *Shell) statsCalendarOf(d statsSpan, full func() bool, whole bool, back int, step *ui.Signal[int]) {
	k := &s.k
	narrow := func() bool { return !full() }
	gap := func() float32 {
		if full() {
			return 6
		}
		return 4
	}
	// A month's six weeks, and under a whole period the room a month's
	// steps would take: the card is one height whatever the period.
	var from, month time.Time
	weeks := statsCalWeeks
	var extra float32
	if whole {
		from = statsMonday(d.first)
		weeks = statsDaysBetween(from, statsMonday(d.last))/7 + 1
		extra = statsCalStep + statsCardGap
	} else {
		back = min(max(back, 0), d.months())
		month = time.Date(d.last.Year(), d.last.Month()-time.Month(back), 1, 12, 0, 0, 0, d.last.Location())
		from = statsMonday(month)
		ui.Row().Key("stats-month").Style(style.Height(statsCalStep), style.Gap(8), style.Align(style.Center)).Children(func() {
			s.statsStep("month-earlier", "Earlier month", "chevron-left", statsCalStep, back >= d.months(), func() { step.Set(back + 1) })
			textSM.on(ui.Text(month.Format("January 2006"))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
			s.statsStep("month-later", "Later month", "chevron-right", statsCalStep, back == 0, func() { step.Set(back - 1) })
		})
	}
	high := func() float32 { return float32(statsCalWeeks*statsCalRow) + (statsCalWeeks-1)*gap() + extra }

	heads := [7]string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}
	// corner sets a day's date in its corner, or in its middle where
	// the day is narrow.
	corner := style.Of(style.When(full, style.Padding(5, 6, 0, 6), style.Justify(style.Start), style.Align(style.Start)),
		style.When(narrow, style.Justify(style.Center), style.Align(style.Center)))
	// The date's size: text-[11px] where the day is full, text-xs where
	// it is narrow.
	size := style.Of(style.FontSize(func() float32 {
		if full() {
			return text11.px
		}
		return textXS.px
	}), style.When(narrow, style.LineHeight(textXS.line/textXS.px)))
	ui.Column().Key("stats-calendar").Style(style.Gap(gap)).Children(func() {
		s.anchor.Mark(ui.Row().Key("stats-weekdays")).Style(style.Gap(gap)).Children(func() {
			for i, head := range heads {
				label := func() string {
					if full() {
						return head
					}
					return head[:1]
				}
				text10.on(ui.Text(label).Key(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Font(fontMono), style.LetterSpacing(0.1*text10.px), style.TextColor(k.MutedForeground), style.NoWrap(true),
					style.When(full, style.Padding(0, 0, 0, 6)), style.When(narrow, style.TextAlign(style.Center)))
			}
		})
		ui.Column().Key("stats-days").Style(style.Height(high), style.Gap(gap)).Children(func() {
			for week := range weeks {
				s.anchor.Mark(ui.Row().Key(week)).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Gap(gap), style.Align(style.Stretch)).Children(func() {
					for i := range 7 {
						day := from.AddDate(0, 0, week*7+i)
						date := day.Format(time.DateOnly)
						// A month shows its own days only. The place of
						// another month's day is as wide as a day. The old
						// code gave it ui.Color{} as its edge, which 1.0's
						// style.Color reads as unset: Transparent is the
						// color of nothing now.
						if !whole && day.Month() != month.Month() {
							ui.Row().Key("stats-none-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), corner, style.BorderWidth(1), style.BorderColor(style.Transparent))
							continue
						}
						short := itoa(day.Day())
						text := func() string { return short }
						if day.Day() == 1 || whole && week == 0 && i == 0 {
							long := day.Format("Jan 2")
							text = func() string {
								if full() {
									return long
								}
								return short
							}
						}
						// A day outside the period, or yet to come, is
						// outlined and cannot be chosen.
						if !d.holds(day) {
							ui.Row().Key("stats-off-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(6), style.BorderWidth(1), style.BorderColor(k.Muted), corner).Children(func() {
								ui.Text(text).Style(size, style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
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
						// The outline is always there and shows under the
						// pointer: a Hover state now, with no poll.
						ui.ButtonBase().Key("stats-day-"+date).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(6), style.Background(ground), style.Cursor(style.CursorPointer), corner,
							style.BorderWidth(1), style.BorderColor(style.Transparent), style.Hover(style.BorderColor(k.Foreground))).
							Label(label).Tooltip(label).Children(func() {
							ui.Text(text).Style(size, style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(ink))
						})
					}
				})
			}
		})
	})
}
