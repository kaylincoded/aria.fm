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

// datesShape is what the calendar's squares are made for: the month shown,
// today, the first play's day, and whether the window is narrow. A pick
// moves only bindings; any of these makes the panel anew.
type datesShape struct {
	month, today, first time.Time
	narrow              bool
}

// drawDates draws the calendar over everything else while it is open. The
// shell calls it once (aria.fm-gt8g).
func (s *Shell) drawDates() {
	c := ui.Current()
	d := &s.dates
	size := c.Size()
	today := func() time.Time { s.follow(); return dayNoon(c.Now()) }
	shape := bind(s, func() datesShape {
		t := today()
		// Nothing before the first play: an empty history has only today.
		first := t
		if ms, done, err := load(s, "stats:first-play", func(b Backend) (int64, error) { return b.StatsFirstPlay() }); !done || err != nil {
			first = time.Time{}
		} else if ms > 0 {
			first = dayNoon(time.UnixMilli(ms).In(t.Location()))
		}
		month := d.month
		if month.IsZero() {
			// With nothing chosen it opens on this month.
			month = monthOf(t)
		}
		return datesShape{month, t, first, size.Get().Width < bpXS}
	})
	ui.Show(s.when(func() bool { return d.open }), func() {
		ui.Overlay(func() {
			shut := s.act(func() { d.open = false })
			// A press anywhere else closes it and chooses nothing.
			catcher := ui.ButtonBase().Key("dates-catcher").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Label("Close the calendar").
				OnClick(shut).OverlayShortcut(0, ui.KeyEscape, shut)
			s.onRightClick(catcher, func(ui.Point) { d.open = false })
			ui.DynamicOn(shape, func(sh datesShape) {
				s.datesPanel(d, sh, size, shut)
			})
		})
	})
}

// datesPanel is the open calendar, made for sh.
func (s *Shell) datesPanel(d *datePicker, sh datesShape, size ui.Reader[ui.Size], shut func()) {
	k := &s.k
	today, first := sh.today, sh.first
	allowed := func(day time.Time) bool { return !day.After(today) && (first.IsZero() || !day.Before(first)) }
	width := func() float32 { return float32(datesWidth) }
	pad, step := float32(datesPad), float32(statsCalStep)
	foot := float32(datesFoot)
	if sh.narrow {
		// As wide as the window less its margins, its steps and buttons as
		// tall as its days.
		pad, step, foot = 12, statsCalRow, statsCalRow
		width = func() float32 { ww := size.Get().Width; return ww - 2*libraryPadX(ww) }
	}
	// Its height, with the line around it.
	high := 2 + 2*pad + step + 12 + datesHead + datesGap + statsCalWeeks*statsCalRow + (statsCalWeeks-1)*datesGap
	if d.ranged {
		high += 12 + foot
	}
	// Under the control, from its left edge; from its right where that
	// would run off the window.
	left := func() float32 {
		ww := size.Get().Width
		if sh.narrow {
			return max(libraryPadX(ww), 8)
		}
		x := d.anchor.X
		if x+width() > ww-8 {
			x = d.anchor.X + d.anchor.W - width()
		}
		return max(x, 8)
	}
	top := func() float32 {
		wh := size.Get().Height
		y := d.anchor.Y + d.anchor.H + datesBelow
		if y+high > wh-8 {
			y = max(8, wh-8-high)
		}
		return y
	}
	panel := s.body(ui.Column().Key("dates")).Style(style.Position(style.Absolute), style.Left(left), style.Top(top), style.Width(width), style.Padding(pad), style.Gap(12), style.Radius(roundXL),
		style.Background(s.color(func() style.Color { return k.Card })), style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })),
		style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.5)})).Label("Choose a date")
	panel.OnShortcut(0, ui.KeyEscape, shut)
	// The panel takes the pointer, so a press on it between its buttons
	// stays on it and does not reach the catcher beneath, which would
	// close the calendar. In MyGo 1.0 an element with no handler lets the
	// pointer through; a hover handler takes it without giving the panel
	// a press action for assistive technology, as OnPress would.
	panel.OnHover(func(bool) {})
	panel.Children(func() {
		month := sh.month
		earliest := first.IsZero() || month.Year() > first.Year() || month.Year() == first.Year() && month.Month() > first.Month()
		latest := month.Year() < today.Year() || month.Year() == today.Year() && month.Month() < today.Month()
		ui.Row().Key("dates-month").Style(style.Height(step), style.Gap(8), style.Align(style.Center)).Children(func() {
			s.statsStep("dates-earlier", "Earlier month", "chevron-left", step, fixed(!earliest), s.act(func() {
				d.month = month.AddDate(0, -1, 0)
			}))
			textSM.on(ui.Text(month.Format("January 2006"))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.TextAlign(style.Center), style.FontFeatures("tnum"), style.SingleLine(true))
			s.statsStep("dates-later", "Later month", "chevron-right", step, fixed(!latest), s.act(func() {
				d.month = month.AddDate(0, 1, 0)
			}))
		})
		ui.Column().Key("dates-grid").Style(style.Gap(datesGap)).Children(func() {
			ui.Row().Key("dates-weekdays").Style(style.Height(datesHead), style.Gap(datesGap), style.Align(style.Center)).Children(func() {
				for i, head := range [7]string{"M", "T", "W", "T", "F", "S", "S"} {
					text10.on(ui.Text(head).Key(i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Font(fontMono), style.TextAlign(style.Center), style.LetterSpacing(0.1*text10.px), style.TextColor(s.color(func() style.Color { return k.MutedForeground })), style.NoWrap(true))
				}
			})
			// Six weeks' room whatever the month, so the calendar is one
			// height and its buttons stay where they are.
			from := statsMonday(month)
			for week := range statsCalWeeks {
				ui.Row().Key(week).Style(style.Height(statsCalRow), style.Gap(datesGap), style.Align(style.Stretch)).Children(func() {
					for i := range 7 {
						s.datesDay(d, month, from.AddDate(0, 0, week*7+i), allowed)
					}
				})
			}
		})
		if d.ranged {
			s.datesFoot(d, today, foot)
		}
	})
}

// datesDay is one square of the calendar shown for month.
func (s *Shell) datesDay(d *datePicker, month, day time.Time, allowed func(time.Time) bool) {
	k := &s.k
	date := day.Format(time.DateOnly)
	cell := style.Of(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(6), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1))
	// A month shows its own days only; another month's keep their room.
	if day.Month() != month.Month() {
		ui.Row().Key("dates-none-"+date).Style(cell, style.BorderColor(style.Color{}))
		return
	}
	text := itoa(day.Day())
	if !allowed(day) {
		ui.Row().Key("dates-off-"+date).Style(cell, style.BorderColor(s.color(func() style.Color { return k.Muted }))).Children(func() {
			textXS.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
		})
		return
	}
	end := func() bool { return !d.from.IsZero() && day.Equal(d.from) || !d.to.IsZero() && day.Equal(d.to) }
	within := func() bool { return !d.from.IsZero() && !d.to.IsZero() && day.After(d.from) && day.Before(d.to) }
	label := s.text(func() string {
		state := ""
		switch {
		case end():
			state = ", chosen"
		case within():
			state = ", in the period"
		}
		return day.Format("Mon, Jan 2") + state
	})
	b := ui.ButtonBase().Key("dates-day-"+date).Style(cell, style.Cursor(style.CursorPointer), s.themed(func() style.Attr {
		ground := k.Muted
		switch {
		case end():
			ground = k.Foreground
		case within():
			ground = theme.WithAlpha(k.Foreground, 0.18)
		}
		// The outline is always there and shows under the pointer, so no
		// day takes its width from its neighbors.
		if end() {
			return style.Of(style.Background(ground), style.BorderColor(style.Color{}))
		}
		return style.Of(style.Background(ground), style.BorderColor(style.Color{}), style.Hover(style.BorderColor(k.Foreground)))
	})).Label(label)
	b.OnClick(s.act(func() { d.pick(day) }))
	b.Children(func() {
		textXS.on(ui.Text(text)).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(s.color(func() style.Color {
			if end() {
				return k.Background
			}
			return k.Foreground
		})))
	})
}

// datesFoot is a period's last line: what is chosen so far, Cancel, and
// Show once there are two days to show.
func (s *Shell) datesFoot(d *datePicker, today time.Time, high float32) {
	k := &s.k
	lines := func() []string {
		switch {
		case !d.from.IsZero() && !d.to.IsZero():
			n := statsDaysBetween(d.from, d.to) + 1
			if n == 1 {
				return []string{dayWords(d.from, today) + " · 1 day"}
			}
			return []string{dayWords(d.from, today) + " to " + dayWords(d.to, today) + " · " + plural(n, "day")}
		case !d.from.IsZero():
			return []string{dayWords(d.from, today) + " to …", "Choose the last day."}
		}
		return []string{"Choose the first day."}
	}
	line := func(i int) func() string {
		return s.text(func() string {
			if l := lines(); i < len(l) {
				return l[i]
			}
			return ""
		})
	}
	muted := s.color(func() style.Color { return k.MutedForeground })
	ui.Row().Key("dates-foot").Style(style.Height(high), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Column().Key("dates-chosen").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			textXS.on(ui.Text(line(0)).Key(0)).Style(style.FontFeatures("tnum"), style.TextColor(muted), style.SingleLine(true))
			ui.Show(s.when(func() bool { return len(lines()) > 1 }), func() {
				textXS.on(ui.Text(line(1)).Key(1)).Style(style.FontFeatures("tnum"), style.TextColor(muted), style.SingleLine(true))
			})
		})
		// 28 high, and as tall as a day where the days are the room there
		// is.
		tall := float32(28)
		if high > datesFoot {
			tall = high
		}
		button := func(key, label string, solid bool, onClick func()) {
			b := ui.ButtonBase().Key(key).Group().Style(style.NoShrink(true), style.Height(tall), style.Padding(0, 12, 0, 12), style.Radius(rounded), style.Justify(style.Center), style.Align(style.Center)).Label(label)
			ink := s.themed(func() style.Attr {
				return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
			})
			if solid {
				b.Style(s.hoverFill(func() style.Color { return k.Foreground }, func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) }))
				ink = style.TextColor(s.color(func() style.Color { return k.Background }))
			} else {
				b.Style(style.BorderWidth(1), style.BorderColor(s.color(func() style.Color { return k.Border })))
			}
			b.OnClick(s.act(onClick))
			b.Children(func() {
				textXS.on(ui.Text(label)).Style(ink, style.NoWrap(true))
			})
		}
		button("dates-cancel", "Cancel", false, func() { d.open = false })
		// One day chosen is nothing to show yet.
		ui.Show(s.when(func() bool { return !d.from.IsZero() && !d.to.IsZero() }), func() {
			button("dates-show", "Show", true, d.finish)
		})
	})
}
