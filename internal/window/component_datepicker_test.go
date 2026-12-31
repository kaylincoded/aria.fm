package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// The calendar that chooses dates (aria.fm-wl67.18).

// shows reports whether the frame has a text or a label that is exactly
// text: HasText is satisfied by any text that contains it.
func shows(tt *ui.Tester, text string) bool {
	_, ok := tt.Find(text)
	return ok
}

// datesShell is a shell on the Stats page, w wide and 800 high, with the
// fixture's own history.
func datesShell(t *testing.T, w int) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 800, false)
	onShell(s, tt, func() { s.nav.reset("stats") })
	arrive(tt)
	return s, tt
}

// The calendar as it stands, for the eye.
func TestDatePickerShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		_, tt := datesShell(t, w)
		tap(t, tt, "Custom")
		settle(tt)
		shot(t, tt, "dates-open-"+itoa(w))
		today := dayNoon(time.Now())
		tap(t, tt, today.AddDate(0, 0, -1).Format("Mon, Jan 2"))
		settle(tt)
		shot(t, tt, "dates-one-"+itoa(w))
	}
}

// calendar drives the open calendar: it knows the month it shows.
type calendar struct {
	t     *testing.T
	tt    *ui.Tester
	shown time.Time
}

// openCustom presses the Overview's Custom, and returns the calendar it
// opens on this month.
func openCustom(t *testing.T, tt *ui.Tester) *calendar {
	t.Helper()
	tap(t, tt, "Custom")
	if !tt.HasText("Choose the first day.") {
		t.Fatalf("Custom opened no calendar: %q", tt.Texts())
	}
	return &calendar{t: t, tt: tt, shown: monthOf(dayNoon(time.Now()))}
}

// turn steps the calendar to day's month.
func (cal *calendar) turn(day time.Time) {
	cal.t.Helper()
	for want := monthOf(day); !cal.shown.Equal(want); {
		step, by := "Earlier month", -1
		if cal.shown.Before(want) {
			step, by = "Later month", 1
		}
		tap(cal.t, cal.tt, step)
		cal.shown = cal.shown.AddDate(0, by, 0)
		if !cal.tt.HasText(cal.shown.Format("January 2006")) {
			cal.t.Fatalf("%s did not reach %s: %q", step, cal.shown.Format("January 2006"), cal.tt.Texts())
		}
	}
}

// pick presses day, which may read as chosen or inside the period.
func (cal *calendar) pick(day time.Time) {
	cal.t.Helper()
	cal.turn(day)
	name := day.Format("Mon, Jan 2")
	for _, label := range []string{name, name + ", chosen", name + ", in the period"} {
		if _, ok := cal.tt.Find(label); ok {
			tap(cal.t, cal.tt, label)
			return
		}
	}
	cal.t.Fatalf("the calendar offers no %s: %q", name, cal.tt.Texts())
}

// ago is noon of the day n days before today.
func ago(n int) time.Time { return dayNoon(time.Now()).AddDate(0, 0, -n) }

// A period is two days: the first starts it, the second ends it, and Show
// makes it the Overview's. statsWeek has three plays on the two days from
// three days ago, 447 s of them, and one on the two days before those.
func TestACustomPeriodIsTwoDaysAndShow(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	today := ago(0)
	cal := openCustom(t, tt)
	if shows(tt, "Show") || !shows(tt, "Cancel") {
		t.Errorf("with no day chosen the calendar reads %q", tt.Texts())
	}
	// The later day first: the two are a period whichever is chosen first.
	cal.pick(ago(2))
	if want := dayWords(ago(2), today) + " to …"; !tt.HasText(want) || !tt.HasText("Choose the last day.") || shows(tt, "Show") {
		t.Errorf("with one day chosen, want %q and no Show: %q", want, tt.Texts())
	}
	// Nothing has changed under it yet.
	if got := after(t, tt, "PLAYS", 1)[0]; got != "5" {
		t.Errorf("before Show the page reads %q plays, want the four weeks' 5", got)
	}
	cal.pick(ago(3))
	if want := dayWords(ago(3), today) + " to " + dayWords(ago(2), today) + " · 2 days"; !tt.HasText(want) {
		t.Errorf("with both chosen, want %q: %q", want, tt.Texts())
	}
	for _, day := range []int{3, 2} {
		if _, ok := tt.Find(ago(day).Format("Mon, Jan 2") + ", chosen"); !ok {
			t.Errorf("%d days ago does not read as chosen", day)
		}
	}
	tap(t, tt, "Show")
	if shows(tt, "Cancel") || tt.HasText("Choose the first day.") {
		t.Fatalf("Show left the calendar up: %q", tt.Texts())
	}
	// The control names the period, and the page is that period's,
	// compared with as many days before it.
	name := periodWords(ago(3), ago(2), today)
	if !tt.HasText(name) || shows(tt, "Custom") {
		t.Errorf("the control should read %q: %q", name, tt.Texts())
	}
	for label, want := range map[string]string{"MINUTES": "7", "PLAYS": "3", "TRACKS": "2"} {
		if got := after(t, tt, label, 1)[0]; got != want {
			t.Errorf("%s reads %q, want %q", label, got, want)
		}
	}
	// The plays' tile gives the pill; the hero says against what
	// (aria.fm-wl67.28).
	if got := after(t, tt, "PLAYS", 2)[1]; got != "+200%" || !tt.HasText("vs the 2 days before") {
		t.Errorf("the plays moved %q, want +200%% against the 2 days before: %q", got, tt.Texts())
	}
	// Pressed again it opens on what is chosen, to change it.
	tap(t, tt, name)
	if _, ok := tt.Find(ago(3).Format("Mon, Jan 2") + ", chosen"); !ok || !shows(tt, "Show") {
		t.Fatalf("the period's control did not open the calendar on it: %q", tt.Texts())
	}
	// Another period is read for itself: four days ago had one play.
	cal.pick(ago(4))
	cal.pick(ago(4))
	tap(t, tt, "Show")
	if got := after(t, tt, "PLAYS", 1)[0]; got != "1" || !shows(tt, dayWords(ago(4), today)) {
		t.Errorf("a second period reads %q plays under %q, want its own 1", got, tt.Texts())
	}
	// A preset takes the page back, and the control its own name.
	tap(t, tt, "4 weeks")
	if got := after(t, tt, "PLAYS", 1)[0]; got != "5" || !shows(tt, "Custom") || tt.HasText(name) {
		t.Errorf("back on 4 weeks: %q plays, control %q", got, tt.Texts())
	}
}

// A third day starts the period over, and a day chosen twice is a period
// of that one day.
func TestACustomPeriodStartsOverAndCanBeOneDay(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	today := ago(0)
	cal := openCustom(t, tt)
	cal.pick(ago(4))
	cal.pick(ago(1))
	if _, ok := tt.Find(ago(2).Format("Mon, Jan 2") + ", in the period"); !ok {
		t.Errorf("a day between the two does not read as in the period: %q", tt.Texts())
	}
	cal.pick(ago(2))
	if want := dayWords(ago(2), today) + " to …"; !tt.HasText(want) || shows(tt, "Show") {
		t.Fatalf("a third day should start over at it, want %q: %q", want, tt.Texts())
	}
	cal.pick(ago(2))
	if want := dayWords(ago(2), today) + " · 1 day"; !shows(tt, want) {
		t.Fatalf("the same day twice, want %q: %q", want, tt.Texts())
	}
	tap(t, tt, "Show")
	// Two days ago: Pale Moonlight and Afterlife, 347 s; the day before
	// had one play.
	if got := after(t, tt, "PLAYS", 2); got[0] != "2" || got[1] != "+100%" || !tt.HasText("vs the day before") {
		t.Errorf("a period of one day reads %q", got)
	}
	if !tt.HasText(dayWords(ago(2), today)) {
		t.Errorf("the control should read the one day: %q", tt.Texts())
	}
}

// Leaving the calendar without Show changes nothing: Cancel, Escape, and
// a press outside it. Escape closes the calendar and not the page.
func TestLeavingTheCalendarChoosesNothing(t *testing.T) {
	s, tt, _ := statsShell(t, 1600, statsWeek)
	leave := map[string]func(){
		"Cancel":          func() { tap(t, tt, "Cancel") },
		"Escape":          func() { tt.Key(0, ui.KeyEscape); arrive(tt) },
		"a press outside": func() { tt.ClickAt(ui.Point{X: 300, Y: 700}); arrive(tt) },
	}
	for how, do := range leave {
		cal := openCustom(t, tt)
		cal.pick(ago(3))
		cal.pick(ago(2))
		do()
		if shows(tt, "Show") || tt.HasText("Choose the first day.") {
			t.Fatalf("%s left the calendar up: %q", how, tt.Texts())
		}
		if got := after(t, tt, "PLAYS", 1)[0]; got != "5" || !shows(tt, "Custom") || s.nav.current().kind != "stats" {
			t.Errorf("after %s: %q plays, on %q: %q", how, got, s.nav.current().kind, tt.Texts())
		}
	}
	// And what was chosen and left is not there the next time.
	openCustom(t, tt)
	if _, ok := tt.Find(ago(3).Format("Mon, Jan 2") + ", chosen"); ok {
		t.Errorf("a period that was not shown is still chosen")
	}
}

// Only days with something to show can be chosen: none after today, none
// before the first play, which statsWeek has forty days ago. The months
// stop where the days do.
func TestTheCalendarOffersOnlyDaysThatHappened(t *testing.T) {
	// The oldest play is forty days ago, or forty-one where that leaves a
	// day before it in its month to look at.
	back := 40
	if ago(back).Day() == 1 {
		back = 41
	}
	_, tt, _ := statsShell(t, 1600, func(end time.Time) []history.Play {
		plays := statsWeek(end)
		at := ago(back)
		plays[5].PlayedAtMs = time.Date(at.Year(), at.Month(), at.Day(), 13, 0, 0, 0, end.Location()).UnixMilli()
		return plays
	})
	cal := openCustom(t, tt)
	today, first := ago(0), ago(back)
	offered := func(day time.Time) bool {
		_, ok := tt.Find(day.Format("Mon, Jan 2"))
		return ok
	}
	if !offered(today) {
		t.Errorf("today is not offered: %q", tt.Texts())
	}
	if tomorrow := today.AddDate(0, 0, 1); tomorrow.Month() == today.Month() && offered(tomorrow) {
		t.Errorf("tomorrow is offered")
	}
	// This month is the last: its step does nothing.
	tap(t, tt, "Later month")
	if !tt.HasText(cal.shown.Format("January 2006")) {
		t.Errorf("the calendar went past this month: %q", tt.Texts())
	}
	cal.turn(first)
	if !offered(first) {
		t.Errorf("the day of the first play is not offered: %q", tt.Texts())
	}
	if before := first.AddDate(0, 0, -1); before.Month() != first.Month() || offered(before) {
		t.Errorf("the day before the first play, %s, is offered", before.Format(time.DateOnly))
	}
	tap(t, tt, "Earlier month")
	if !tt.HasText(cal.shown.Format("January 2006")) {
		t.Errorf("the calendar went before the first play's month: %q", tt.Texts())
	}
	// The first play's own day can be.
	cal.pick(first)
	if want := dayWords(first, today) + " to …"; !shows(tt, want) {
		t.Errorf("the day of the first play was not chosen: %q", tt.Texts())
	}
	tap(t, tt, "Cancel")
}

// A history with nothing in it has only today to choose.
func TestTheCalendarOfAnEmptyHistory(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, func(time.Time) []history.Play { return nil })
	tap(t, tt, "Custom")
	today := ago(0)
	if !shows(tt, today.Format("Mon, Jan 2")) {
		t.Fatalf("today is not offered: %q", tt.Texts())
	}
	if yesterday := ago(1); yesterday.Month() == today.Month() && shows(tt, yesterday.Format("Mon, Jan 2")) {
		t.Errorf("yesterday is offered by a history with nothing in it")
	}
	tap(t, tt, "Earlier month")
	if !shows(tt, monthOf(today).Format("January 2006")) {
		t.Errorf("the calendar of an empty history went back a month: %q", tt.Texts())
	}
}

// A period in another month is opened on its month, not on this one.
func TestTheCalendarOpensOnWhatIsChosen(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	today := ago(0)
	cal := openCustom(t, tt)
	cal.pick(ago(40))
	cal.pick(ago(38))
	tap(t, tt, "Show")
	tap(t, tt, periodWords(ago(40), ago(38), today))
	if month := monthOf(ago(38)).Format("January 2006"); !shows(tt, month) || !shows(tt, ago(38).Format("Mon, Jan 2")+", chosen") {
		t.Errorf("the calendar did not open on %s: %q", month, tt.Texts())
	}
}

// A date jumped to starts the feed over: one page from there, whatever had
// been read.
func TestAJumpReadsFromItsDayAlone(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 900, false)
	tap(t, tt, "Stats")
	tap(t, tt, "Recents")
	st := pageState(s, route{kind: "stats"}, func() *statsState { return nil })
	// Read on as the listener does, with the wheel: a 1.0 list reads on
	// only for the user's scrolling, not for ScrollTo (scrollToEnd).
	scrollToEnd(tt, st.recents.scroll)
	arrive(tt)
	if st.recents.pages != 2 {
		t.Fatalf("read on, the feed holds %d pages, want 2", st.recents.pages)
	}
	tap(t, tt, "Jump to a date")
	tap(t, tt, ago(2).Format("Mon, Jan 2"))
	if st.recents.pages != 1 || st.recents.until != dayEnd(ago(2)) {
		t.Errorf("after the jump the feed holds %d pages from %d, want 1 from the end of the day", st.recents.pages, st.recents.until)
	}
}

// A period in the past ends on its own last day: the day calendar under
// it shows the period's days and outlines the ones after.
func TestACustomPeriodsDaysAreItsOwn(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	cal := openCustom(t, tt)
	cal.pick(ago(4))
	cal.pick(ago(3))
	tap(t, tt, "Show")
	for day, want := range map[int]bool{5: false, 4: true, 3: true, 2: false} {
		// The Overview's days read with what was listened to.
		prefix := ago(day).Format("Mon, Jan 2") + " · "
		got := false
		for _, label := range []string{prefix + "0 min", prefix + "1 min", prefix + "4 min"} {
			if _, ok := tt.Find(label); ok {
				got = true
			}
		}
		if got != want {
			t.Errorf("%d days ago is a day of the period: %v, want %v", day, got, want)
		}
	}
}

// A period with nothing in it says which period.
func TestACustomPeriodWithNothingInIt(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	today := ago(0)
	cal := openCustom(t, tt)
	cal.pick(ago(20))
	cal.pick(ago(10))
	tap(t, tt, "Show")
	if want := "Nothing played from " + dayWords(ago(20), today) + " to " + dayWords(ago(10), today) + "."; !tt.HasText(want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
	cal = openCustom2(t, tt, periodWords(ago(20), ago(10), today), ago(10))
	cal.pick(ago(15))
	cal.pick(ago(15))
	tap(t, tt, "Show")
	if want := "Nothing played on " + dayWords(ago(15), today) + "."; !tt.HasText(want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
}

// openCustom2 presses the period's control once it names a period; the
// calendar opens on the month of the period's last day.
func openCustom2(t *testing.T, tt *ui.Tester, name string, last time.Time) *calendar {
	t.Helper()
	tap(t, tt, name)
	if !shows(tt, "Show") {
		t.Fatalf("%q opened no calendar: %q", name, tt.Texts())
	}
	return &calendar{t: t, tt: tt, shown: monthOf(last)}
}

// The calendar stands under its control and inside the window, at every
// width; on a narrow window it is as wide as the page.
func TestTheCalendarStaysInTheWindow(t *testing.T) {
	for _, w := range []int{340, 420, 520, 560, 600, 640, 900, 1280, 1920} {
		_, tt := datesShell(t, w)
		tap(t, tt, "Custom")
		settle(tt)
		at, panel := place(t, tt, "Custom"), place(t, tt, "Choose a date")
		// It hangs from its control's left edge, or from its right where
		// that would run off the window.
		if w >= bpXS && at.X+datesWidth <= float32(w)-8 && panel.X != at.X {
			t.Errorf("at %d the calendar begins at %v, its control at %v", w, panel.X, at.X)
		}
		if w >= bpXS && at.X+datesWidth > float32(w)-8 && at.X+at.W >= datesWidth+8 && panel.X+panel.W != at.X+at.W {
			t.Errorf("at %d the calendar ends at %v, its control at %v", w, panel.X+panel.W, at.X+at.W)
		}
		if panel.X < 8 || panel.X+panel.W > float32(w)-8 || panel.Y+panel.H > 800-8 || panel.Y < at.Y+at.H {
			t.Errorf("at %d the calendar is at %+v, its control at %+v", w, panel, at)
		}
		if w < bpXS {
			if pad := libraryPadX(float32(w)); panel.X != pad || panel.W != float32(w)-2*pad {
				t.Errorf("at %d the calendar is %+v, want the page's width", w, panel)
			}
		} else if panel.W != datesWidth {
			t.Errorf("at %d the calendar is %v wide, want %d", w, panel.W, datesWidth)
		}
		// It is one height whatever the month and however much is chosen.
		high := panel.H
		tap(t, tt, "Earlier month")
		// A press on the month's heading, as v0.11's Click pressed any
		// text: 1.0's Click refuses a text inside the panel that takes the
		// presses, so it is pressed where it is (aria.fm-gt8g).
		// From the month's first day: a month back from the 31st is the
		// 1st of this month, not the last (aria.fm-36b4).
		head := place(t, tt, monthOf(ago(0)).AddDate(0, -1, 0).Format("January 2006"))
		tt.ClickAt(ui.Point{X: head.X + head.W/2, Y: head.Y + head.H/2})
		arrive(tt)
		if got := place(t, tt, "Choose a date").H; got != high {
			t.Errorf("at %d the calendar is %v high on another month, and %v on this one", w, got, high)
		}
	}
}

// The period's controls stay inside the page at every width, whatever the
// period is called: a narrow window has the fifth choice beside the group
// of four, and under it when it must.
func TestThePeriodsFitWhateverThePeriodIsCalled(t *testing.T) {
	today := ago(0)
	for _, w := range []int{340, 420, 520, 640, 900, 1280} {
		s, tt := datesShell(t, w)
		st := pageState(s, s.nav.current(), func() *statsState { return nil })
		right := float32(w) - libraryPadX(float32(w)) - scrollGutter
		for _, from := range []int{0, 40, 400} {
			name := "Custom"
			if from > 0 {
				st.custom, st.from, st.to = true, ago(from), ago(2)
				arrive(tt)
				name = periodWords(ago(from), ago(2), today)
			}
			own, order := place(t, tt, name), place(t, tt, "Time")
			// A name cut short is narrower than its words.
			if words := float32(len([]rune(name))) * 5; own.X+own.W > right || order.X+order.W > right || own.W < words {
				t.Errorf("at %d, %q is at %+v and the order at %+v; the page ends at %v", w, name, own, order, right)
			}
			if first := place(t, tt, "4 weeks"); own.H != first.H || order.H != first.H {
				t.Errorf("at %d, %q is %v high, the order %v and a preset %v", w, name, own.H, order.H, first.H)
			}
		}
	}
}

// A window too short for the calendar under its control has it higher,
// whole and inside the window.
func TestTheCalendarFitsAShortWindow(t *testing.T) {
	for _, w := range []int{420, 1280} {
		s, tt, _ := newTestShell(t, w, 560, false)
		onShell(s, tt, func() { s.nav.reset("stats") })
		arrive(tt)
		tap(t, tt, "Custom")
		settle(tt)
		panel := place(t, tt, "Choose a date")
		foot := place(t, tt, "Cancel")
		if panel.Y < 8 || panel.Y+panel.H > 560-8 || foot.Y+foot.H > panel.Y+panel.H {
			t.Errorf("at %d wide and 560 high the calendar is at %+v, its last line at %+v", w, panel, foot)
		}
	}
}

// A control in the middle of a window not much wider than the calendar:
// it cannot hang from the control's left edge without passing the
// window's right, and from its right edge it would begin before the
// window does. It begins at the window's edge.
func TestTheCalendarOfAControlInAWindowsMiddle(t *testing.T) {
	s, tt := datesShell(t, 560)
	onShell(s, tt, func() {
		s.dates = datePicker{open: true, owner: "test", month: monthOf(dayNoon(testNow(tt))), anchor: ui.Rect{X: 250, Y: 120, W: 60, H: 36}}
	})
	arrive(tt)
	if panel := place(t, tt, "Choose a date"); panel.X != 8 || panel.W != datesWidth || panel.Y != 120+36+datesBelow {
		t.Errorf("the calendar is at %+v, want it %v wide from 8, under the control", panel, datesWidth)
	}
}

func TestDateWords(t *testing.T) {
	zone := time.FixedZone("test", -5*3600)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, zone) }
	today := day(2026, 12, 11)
	for _, c := range []struct {
		from, to time.Time
		want     string
	}{
		{day(2026, 12, 2), day(2026, 12, 9), "Dec 2 – Dec 9"},
		{day(2026, 12, 5), day(2026, 12, 5), "Dec 5"},
		{day(2025, 12, 28), day(2026, 1, 3), "Dec 28, 2025 – Jan 3"},
		{day(2025, 3, 1), day(2025, 3, 1), "Mar 1, 2025"},
	} {
		if got := periodWords(c.from, c.to, today); got != c.want {
			t.Errorf("%s to %s reads %q, want %q", c.from.Format(time.DateOnly), c.to.Format(time.DateOnly), got, c.want)
		}
	}
	// A day's bounds are its own midnight and the next, through a clock
	// change: 8 March 2026 in New York is 23 hours long.
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	short := time.Date(2026, 3, 8, 12, 0, 0, 0, ny)
	if got := time.Duration(dayEnd(short)-dayStart(short)) * time.Millisecond; got != 23*time.Hour {
		t.Errorf("the short day is %v long", got)
	}
	if r := (history.Range{FromMs: dayStart(short), ToMs: dayEnd(short)}); !strings.HasPrefix(time.UnixMilli(r.FromMs).In(ny).Format(time.RFC3339), "2026-03-08T00:00:00") {
		t.Errorf("the short day begins %s", time.UnixMilli(r.FromMs).In(ny).Format(time.RFC3339))
	}
}

// Recents jumps to a date: one press on a day and the list begins with
// that day's newest play and reads back. The button then says where, and
// has the way back to now beside it.
func TestRecentsJumpsToADate(t *testing.T) {
	_, tt, _ := recentsShell(t, statsWeek)
	today := ago(0)
	tap(t, tt, "Jump to a date")
	// One day is one press: no period's words, no Show.
	if tt.HasText("Choose the first day.") || shows(tt, "Show") || shows(tt, "Cancel") {
		t.Fatalf("the calendar for one day reads %q", tt.Texts())
	}
	cal := &calendar{t: t, tt: tt, shown: monthOf(today)}
	cal.pick(ago(3))
	if _, ok := tt.Find("Choose a date"); ok {
		t.Fatalf("a day chosen left the calendar up")
	}
	from := "From " + dayWords(ago(3), today)
	if !tt.HasText(from) || tt.HasText("Jump to a date") {
		t.Errorf("the button should read %q: %q", from, tt.Texts())
	}
	// The day's own play first, then the days before it; nothing after.
	texts := feed(t, tt)
	want := []string{daysAgo(tt, 3), "1 PLAY · 1 MIN", "9:00 PM", "Pale Moonlight", daysAgo(tt, 4), "9:00 AM", "Afterlife", daysAgo(tt, 40), "Just Pretend"}
	if !inOrder(texts, want) || slices.Contains(texts, "Yesterday") || slices.Contains(texts, daysAgo(tt, 2)) {
		t.Errorf("from three days ago the feed reads\n%q\nwant in order\n%q", texts, want)
	}
	// The filter works with it.
	if err := tt.Click("Filter history"); err != nil {
		t.Fatal(err)
	}
	tt.Type("holding abs")
	tt.Advance(searchDebounce)
	arrive(tt)
	texts = feed(t, tt)
	if !inOrder(texts, []string{daysAgo(tt, 4), "Afterlife"}) || slices.Contains(texts, daysAgo(tt, 2)) || slices.Contains(texts, "Pale Moonlight") {
		t.Errorf("filtered from three days ago: %q", texts)
	}
	if !tt.HasText(from) {
		t.Errorf("filtering lost the date: %q", tt.Texts())
	}
	// The button opens the calendar on the day it names, to change it.
	tap(t, tt, from)
	if _, ok := tt.Find(ago(3).Format("Mon, Jan 2") + ", chosen"); !ok {
		t.Fatalf("the calendar did not open on the day: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	arrive(tt)
	if !tt.HasText(from) {
		t.Errorf("Escape lost the date: %q", tt.Texts())
	}
	// Back to now: the list from its top, the filter as it was.
	tap(t, tt, "Back to now")
	texts = feed(t, tt)
	if !inOrder(texts, []string{daysAgo(tt, 2), "Afterlife", daysAgo(tt, 4), "Afterlife"}) || !tt.HasText("Jump to a date") || tt.HasText(from) {
		t.Errorf("back at now: %q", tt.Texts())
	}
	if _, ok := tt.Find("Back to now"); ok {
		t.Errorf("with no date there is nothing to go back from")
	}
}

// The jump button stands with the filter in the header at every width,
// inside the page, and the header keeps its place when a date is chosen.
func TestTheJumpButtonFitsTheHeader(t *testing.T) {
	for _, w := range []int{340, 420, 640, 900, 1280} {
		s, tt, _ := newTestShell(t, w, 800, false)
		onShell(s, tt, func() { s.nav.reset("stats") })
		arrive(tt)
		tap(t, tt, "Recents")
		field, jump := place(t, tt, "Filter history"), place(t, tt, "Jump to a date")
		pad := libraryPadX(float32(w))
		// The button is inside its pill, which is the header's height with
		// a line around it.
		if jump.X < pad || jump.X+jump.W > float32(w)-pad+0.5 || jump.H != statsControl-2 {
			t.Errorf("at %d the jump button is at %+v", w, jump)
		}
		if field.X < jump.X+jump.W && jump.X < field.X+field.W && field.Y < jump.Y+jump.H && jump.Y < field.Y+field.H {
			t.Errorf("at %d the jump button %+v lies over the filter %+v", w, jump, field)
		}
		tap(t, tt, "Jump to a date")
		settle(tt)
		panel := place(t, tt, "Choose a date")
		if panel.X < 8 || panel.X+panel.W > float32(w)-8 || panel.Y < jump.Y+jump.H {
			t.Errorf("at %d the calendar is at %+v, its button at %+v", w, panel, jump)
		}
		shot(t, tt, "dates-jump-"+itoa(w))
		today := ago(0)
		tap(t, tt, today.Format("Mon, Jan 2"))
		from := place(t, tt, "From "+dayWords(today, today))
		x := place(t, tt, "Back to now")
		if from.Y != jump.Y || from.H != jump.H || x.X+x.W > float32(w)-pad+0.5 || x.X < from.X+from.W-0.5 {
			t.Errorf("at %d with a date the button is at %+v and its way back at %+v; it was at %+v", w, from, x, jump)
		}
		if got := place(t, tt, "Filter history"); got.Y != field.Y || got.H != field.H {
			t.Errorf("at %d the filter moved from %+v to %+v when a date was chosen", w, field, got)
		}
		shot(t, tt, "dates-from-"+itoa(w))
	}
}
