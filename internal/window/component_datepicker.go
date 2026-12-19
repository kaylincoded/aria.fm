package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// The one calendar that chooses dates (aria.fm-wl67.18), after the Dates
// frame the owner approved on 2026-12-11: the month and the squares of the
// Overview's "Each day" card, Monday first, every square as tall as a
// finger with its date on it. It opens under the control that asked for it
// and closes on a choice, on Escape, or on a press outside. Days that have
// not happened, and days before the first play, cannot be chosen.
//
// It chooses one day, with a click, or a period: the first day chosen
// starts it and the second ends it, a third starts over, and Show hands
// the two back.

// datePicker is the calendar's state: one is open at a time.
type datePicker struct {
	open bool
	// owner names the control that asked, so it can show that it is open.
	owner string
	// ranged is a period, two days and Show; otherwise one day.
	ranged bool
	// month is noon of the first of the month shown.
	month time.Time
	// from and to are noon of the days chosen, zero for none. A single
	// day is from.
	from, to time.Time
	// anchor is the asking control's place when it asked.
	anchor ui.Rect
	// done is handed the choice: one day as from and to alike.
	done func(from, to time.Time)
}

const (
	// datesWidth is the calendar's width, and datesPad its padding, on a
	// window with room; a narrow window's is as wide as the window less
	// its margins.
	datesWidth = 328
	datesPad   = 16
	datesGap   = 4
	// datesBelow is the room between the control and the calendar.
	datesBelow = 8
	// datesHead is the height of the weekdays' line.
	datesHead = 16
	// datesFoot is the height of a period's last line, where its buttons
	// are: two lines of its words.
	datesFoot = 32
)

// dayNoon is noon of t's day: noon to noon is a whole number of days
// through a clock change.
func dayNoon(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location())
}

// dayStart and dayEnd are the instants a day begins and the next one does,
// unix milliseconds.
func dayStart(day time.Time) int64 {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location()).UnixMilli()
}

func dayEnd(day time.Time) int64 {
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, day.Location()).UnixMilli()
}

// dayWords names a day: "Dec 5", with its year when that is not this one.
func dayWords(day, today time.Time) string {
	if day.Year() != today.Year() {
		return day.Format("Jan 2, 2006")
	}
	return day.Format("Jan 2")
}

// periodWords names a period by its two days, "Dec 2 – Dec 9", and one
// day by itself.
func periodWords(from, to, today time.Time) string {
	if from.Equal(to) {
		return dayWords(from, today)
	}
	return dayWords(from, today) + " – " + dayWords(to, today)
}

// openDates opens the calendar under el for owner. from and to are what is
// chosen already, zero for nothing; done is handed the new choice.
func (s *Shell) openDates(el ui.Element, owner string, ranged bool, from, to time.Time, done func(from, to time.Time)) {
	s.dates = datePicker{open: true, owner: owner, ranged: ranged, from: from, to: to, anchor: el.Bounds(), done: done}
	// It opens on what is chosen, and with nothing chosen on this month,
	// which drawDates knows.
	switch {
	case !to.IsZero():
		s.dates.month = monthOf(to)
	case !from.IsZero():
		s.dates.month = monthOf(from)
	}
}

// monthOf is noon of the first of day's month.
func monthOf(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 12, 0, 0, 0, day.Location())
}

// datesOpenFor reports whether the calendar is open for owner.
func (s *Shell) datesOpenFor(owner string) bool { return s.dates.open && s.dates.owner == owner }

// pick takes a click on day.
func (d *datePicker) pick(day time.Time) {
	switch {
	case !d.ranged:
		d.from, d.to = day, day
		d.finish()
	case d.from.IsZero() || !d.to.IsZero():
		// The first day, or a third, which starts over.
		d.from, d.to = day, time.Time{}
	case day.Before(d.from):
		d.from, d.to = day, d.from
	default:
		d.to = day
	}
}

// finish hands the choice back and closes.
func (d *datePicker) finish() {
	done, from, to := d.done, d.from, d.to
	d.open = false
	if done != nil {
		done(from, to)
	}
}

// drawDates draws the calendar over everything else while it is open.
func (s *Shell) drawDates() {
	c := ui.Current()
	d := &s.dates
	if !d.open {
		return
	}
	k := &s.k
	today := dayNoon(c.Now())
	if d.month.IsZero() {
		d.month = monthOf(today)
	}
	// Nothing before the first play: an empty history has only today.
	first := today
	if ms, done, err := load(s, "stats:first-play", func(b Backend) (int64, error) { return b.StatsFirstPlay() }); !done || err != nil {
		first = time.Time{}
	} else if ms > 0 {
		first = dayNoon(time.UnixMilli(ms).In(today.Location()))
	}
	allowed := func(day time.Time) bool { return !day.After(today) && (first.IsZero() || !day.Before(first)) }

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	ww, wh := c.Size()
	narrow := ww < bpXS
	width, pad, step := float32(datesWidth), float32(datesPad), float32(statsCalStep)
	foot := float32(datesFoot)
	if narrow {
		// As wide as the window less its margins, its steps and buttons
		// as tall as its days.
		pad, step, foot = 12, statsCalRow, statsCalRow
		width = ww - 2*libraryPadX(ww)
	}
	// Its height, with the line around it.
	high := 2 + 2*pad + step + 12 + datesHead + datesGap + statsCalWeeks*statsCalRow + (statsCalWeeks-1)*datesGap
	if d.ranged {
		high += 12 + foot
	}
	// Under the control, from its left edge; from its right where that
	// would run off the window.
	x := d.anchor.X
	if x+width > ww-8 {
		x = d.anchor.X + d.anchor.W - width
	}
	if narrow {
		x = libraryPadX(ww)
	}
	x = max(x, 8)
	y := d.anchor.Y + d.anchor.H + datesBelow
	if y+high > wh-8 {
		y = max(8, wh-8-high)
	}

	ui.Overlay(func() {
		// A press anywhere else closes it and chooses nothing.
		catcher := ui.ButtonBase().Key("dates-catcher").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label("Close the calendar")
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
		if catcher.Clicked() || catcher.RightClicked() || catcher.OverlayShortcut(0, ui.KeyEscape) {
			d.open = false
			return
		}
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := s.body(ui.Column().Key("dates")).Style(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(width), style.Padding(pad), style.Gap(12), style.Radius(roundXL), style.Background(k.Card), style.BorderWidth(1), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.5)})).Label("Choose a date")
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if panel.Shortcut(0, ui.KeyEscape) {
			d.open = false
			return
		}
		panel.Children(func() {
			earliest := first.IsZero() || d.month.Year() > first.Year() || d.month.Year() == first.Year() && d.month.Month() > first.Month()
			latest := d.month.Year() < today.Year() || d.month.Year() == today.Year() && d.month.Month() < today.Month()
			ui.Row().Key("dates-month").Style(style.Height(step), style.Gap(8), style.Align(style.Center)).Children(func() {
				if s.statsStep("dates-earlier", "Earlier month", "chevron-left", step, !earliest) {
					d.month = d.month.AddDate(0, -1, 0)
				}
				textSM.on(ui.Text(d.month.Format("January 2006"))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
				if s.statsStep("dates-later", "Later month", "chevron-right", step, !latest) {
					d.month = d.month.AddDate(0, 1, 0)
				}
			})
			ui.Column().Key("dates-grid").Style(style.Gap(datesGap)).Children(func() {
				ui.Row().Key("dates-weekdays").Style(style.Height(datesHead), style.Gap(datesGap), style.Align(style.Center)).Children(func() {
					for i, head := range [7]string{"M", "T", "W", "T", "F", "S", "S"} {
						// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						text10.on(ui.Text(head).Key(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Font(fontMono), style.TextAlign(style.Center), style.LetterSpacing(0.1*text10.px), style.TextColor(k.MutedForeground), style.NoWrap(true))
					}
				})
				// Six weeks' room whatever the month, so the calendar is
				// one height and its buttons stay where they are.
				from := statsMonday(d.month)
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for week := range statsCalWeeks {
					ui.Row().Key(week).Style(style.Height(statsCalRow), style.Gap(datesGap), style.Align(style.Stretch)).Children(func() {
						for i := range 7 {
							s.datesDay(d, from.AddDate(0, 0, week*7+i), allowed)
						}
					})
				}
			})
			if d.ranged {
				s.datesFoot(d, today, foot)
			}
		})
	})
}

// datesDay is one square of the calendar.
func (s *Shell) datesDay(d *datePicker, day time.Time, allowed func(time.Time) bool) {
	k := &s.k
	date := day.Format(time.DateOnly)
	cell := func(e ui.Element) ui.Element {
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		return e.Grow(1).Basis(0).MinWidth(0).Radius(6).Justify(style.Center).AlignItems(style.Center).BorderWidth(1)
	}
	// A month shows its own days only; another month's keep their room.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if day.Month() != d.month.Month() {
		cell(ui.Row().Key("dates-none-" + date)).BorderColor(style.Color{})
		return
	}
	text := itoa(day.Day())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !allowed(day) {
		cell(ui.Row().Key("dates-off-" + date)).BorderColor(k.Muted).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textXS.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
		})
		return
	}
	end := !d.from.IsZero() && day.Equal(d.from) || !d.to.IsZero() && day.Equal(d.to)
	within := !d.from.IsZero() && !d.to.IsZero() && day.After(d.from) && day.Before(d.to)
	ground, ink, state := k.Muted, k.Foreground, ""
	switch {
	case end:
		ground, ink, state = k.Foreground, k.Background, ", chosen"
	case within:
		ground, state = theme.WithAlpha(k.Foreground, 0.18), ", in the period"
	}
	label := day.Format("Mon, Jan 2") + state
	b := cell(ui.ButtonBase().Key("dates-day-" + date)).Background(ground).Label(label).Cursor(style.CursorPointer)
	// The outline is always there and shows under the pointer, so no day
	// takes its width from its neighbors.
	edge := style.Color{}
	if b.Hovered() && !end {
		edge = k.Foreground
	}
	b.BorderColor(edge)
	if b.Clicked() {
		d.pick(day)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		textXS.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(ink))
	})
}

// datesFoot is a period's last line: what is chosen so far, Cancel, and
// Show once there are two days to show.
func (s *Shell) datesFoot(d *datePicker, today time.Time, high float32) {
	k := &s.k
	lines := []string{"Choose the first day."}
	switch {
	case !d.from.IsZero() && !d.to.IsZero():
		n := statsDaysBetween(d.from, d.to) + 1
		lines = []string{dayWords(d.from, today) + " to " + dayWords(d.to, today) + " · " + plural(n, "day")}
		if n == 1 {
			lines = []string{dayWords(d.from, today) + " · 1 day"}
		}
	case !d.from.IsZero():
		lines = []string{dayWords(d.from, today) + " to …", "Choose the last day."}
	}
	ui.Row().Key("dates-foot").Style(style.Height(high), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Column().Key("dates-chosen").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			for i, line := range lines {
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(line).Key(i)).Style(style.FontFeatures("tnum"), style.TextColor(k.MutedForeground), style.SingleLine(true))
			}
		})
		// 28 high, and as tall as a day where the days are the room there
		// is.
		tall := float32(28)
		if high > datesFoot {
			tall = high
		}
		button := func(key, label string, solid bool) bool {
			b := ui.ButtonBase().Key(key).Style(style.NoShrink(true), style.Height(tall), style.Padding(0, 12, 0, 12), style.Radius(rounded), style.Justify(style.Center), style.Align(style.Center)).Label(label)
			ink := k.MutedForeground
			if solid {
				ink = k.Background
				bg := k.Foreground
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					bg = theme.WithAlpha(k.Foreground, 0.9)
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(bg)
			} else {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
				b.BorderWidth(1).BorderColor(k.Border)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					ink = k.Foreground
				}
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(label)).Style(style.TextColor(ink), style.NoWrap(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			return b.Clicked()
		}
		if button("dates-cancel", "Cancel", false) {
			d.open = false
		}
		// One day chosen is nothing to show yet.
		if !d.from.IsZero() && !d.to.IsZero() && button("dates-show", "Show", true) {
			d.finish()
		}
	})
}
