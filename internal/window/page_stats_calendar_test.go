package window

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// The Overview's days as a calendar, and a day's own page
// (aria.fm-wl67.22).

// dayLabel is the label of a day of the calendar that was not played.
func dayLabel(day time.Time, minutes string) string {
	return day.Format("Mon, Jan 2") + " · " + minutes
}

// weekdays returns the calendar's weekday heads as they read.
func weekdays(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	texts := tt.Texts()
	i := slices.IndexFunc(texts, func(text string) bool { return strings.HasPrefix(text, "Each day") })
	if i < 0 || len(texts) < i+8 {
		t.Fatalf("no day calendar in %q", texts)
	}
	return texts[i+1:]
}

func TestStatsSpanCoversThePeriodPlayedOrNot(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// The four weeks to 10 March 2026 hold the night the clocks went
	// forward, and are 28 days all the same.
	today := time.Date(2026, 3, 10, 12, 0, 0, 0, zone)
	cur, _, _ := history.SpanRange(history.SpanFourWeeks, today, zone)
	o := &history.Overview{}
	o.PerDay.Days = []history.Day{{Date: "2026-03-07"}, {Date: "2026-03-08"}}
	o.PerDay.Days[0].Ms, o.PerDay.Days[1].Ms = 60_000, 120_000
	d := statsSpanOf(o, cur, today)
	if first, last := d.first.Format(time.DateOnly), d.last.Format(time.DateOnly); d.days() != 28 || first != "2026-02-11" || last != "2026-03-10" {
		t.Fatalf("%d days, %s to %s; want the 28 to the 10th", d.days(), first, last)
	}
	if d.ms["2026-03-07"] != 60_000 || d.ms["2026-03-08"] != 120_000 || d.ms["2026-03-09"] != 0 || d.top != 120_000 {
		t.Errorf("the played days: %+v, the most %d", d.ms, d.top)
	}
	if d.months() != 1 || !d.holds(d.first) || !d.holds(d.last) || d.holds(d.first.AddDate(0, 0, -1)) || d.holds(d.last.AddDate(0, 0, 1)) {
		t.Errorf("the span reaches %d months back and holds the wrong days", d.months())
	}
	// All time begins at the first play, however long ago.
	o.PerDay.Days = append([]history.Day{{Date: "2024-01-31"}}, o.PerDay.Days...)
	d = statsSpanOf(o, history.Range{}, today)
	if d.first.Format(time.DateOnly) != "2024-01-31" || d.months() != 26 {
		t.Errorf("all time begins %s, %d months back", d.first.Format(time.DateOnly), d.months())
	}
	// A week begins on its Monday.
	for i, want := range []string{"2026-03-09", "2026-03-09", "2026-03-09", "2026-03-02"} {
		day := time.Date(2026, 3, 9+[]int{0, 1, 6, -1}[i], 12, 0, 0, 0, zone)
		if got := statsMonday(day).Format(time.DateOnly); got != want {
			t.Errorf("the Monday of %s is %s, want %s", day.Format(time.DateOnly), got, want)
		}
	}
}

func TestTheFourWeeksStandAsACalendar(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	if got := weekdays(t, tt); !reflect.DeepEqual(got[:7], []string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}) {
		t.Errorf("the calendar is headed %q", got[:7])
	}
	today := time.Now()
	// Every day of the four weeks can be chosen, and is named with what
	// was listened to on it.
	for back := range 28 {
		day := today.AddDate(0, 0, -back)
		minutes := map[int]string{1: "1 min", 2: "5 min", 3: "1 min", 4: "4 min"}[back]
		if minutes == "" {
			minutes = "0 min"
		}
		if _, ok := tt.Find(dayLabel(day, minutes)); !ok {
			t.Errorf("no day %q in %q", dayLabel(day, minutes), tt.Texts())
		}
	}
	// The days before the period and the days to come are not.
	for _, day := range []time.Time{today.AddDate(0, 0, -28), today.AddDate(0, 0, 1)} {
		if _, ok := tt.Find(dayLabel(day, "0 min")); ok {
			t.Errorf("%s can be chosen", day.Format(time.DateOnly))
		}
	}
	// The first square is a Monday and says its month; a day has its date
	// on it.
	monday := statsMonday(today.AddDate(0, 0, -27))
	texts := weekdays(t, tt)[7:]
	if texts[0] != monday.Format("Jan 2") && texts[1] != monday.Format("Jan 2") {
		t.Errorf("the calendar begins %q, want %s", texts[:3], monday.Format("Jan 2"))
	}
	if !slices.Contains(texts, itoa(today.Day())) && today.Day() != 1 {
		t.Errorf("today's date is not on the calendar: %q", texts)
	}
	if !tt.HasText("Choose a day to see what you played.") {
		t.Errorf("the calendar does not say its days can be chosen: %q", tt.Texts())
	}
}

func TestANarrowCalendarKeepsItsDates(t *testing.T) {
	// Tall enough that the calendar, last on a narrow page, is all in
	// view under a header of three lines (aria.fm-wl67.18) and a list of
	// genres, one to a line (aria.fm-wl67.12).
	s, tt, _ := newTestShell(t, 420, 3000, false)
	s.b.(*fixture).stats.plays = statsWeek
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	got := weekdays(t, tt)
	if !reflect.DeepEqual(got[:7], []string{"M", "T", "W", "T", "F", "S", "S"}) {
		t.Errorf("the narrow calendar is headed %q", got[:7])
	}
	today := time.Now()
	day, ok := tt.Find(dayLabel(today.AddDate(0, 0, -2), "5 min"))
	if !ok || day.H < statsCalRow {
		t.Errorf("a day of the narrow calendar is at %+v (%v), want one to put a finger on", day, ok)
	}
	if !slices.Contains(got[7:], itoa(today.AddDate(0, 0, -2).Day())) {
		t.Errorf("the narrow calendar's days carry no dates: %q", got)
	}
}

func TestALongerPeriodStandsAMonthAtATime(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, fixturePlays)
	tap(t, tt, "6 months")
	today := time.Now()
	month := func(back int) string {
		return time.Date(today.Year(), today.Month()-time.Month(back), 1, 12, 0, 0, 0, today.Location()).Format("January 2006")
	}
	if !tt.HasText(month(0)) {
		t.Fatalf("the calendar is not of %s: %q", month(0), tt.Texts())
	}
	// Nothing comes after this month.
	_ = tt.Click("Later month")
	arrive(tt)
	if !tt.HasText(month(0)) {
		t.Errorf("Later month left this month: %q", tt.Texts())
	}
	// Tomorrow cannot be chosen; the first of the month can, unless it is
	// yet to come.
	if _, ok := tt.Find(dayLabel(today.AddDate(0, 0, 1), "0 min")); ok {
		t.Error("tomorrow can be chosen")
	}
	tap(t, tt, "Earlier month")
	if !tt.HasText(month(1)) || tt.HasText(month(0)) {
		t.Fatalf("one month back the calendar reads %q", tt.Texts())
	}
	// Every day of last month is there, and none of this one.
	first := time.Date(today.Year(), today.Month()-1, 1, 12, 0, 0, 0, today.Location())
	days := 0
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, first.Format("Mon, Jan 2")[:0]) && strings.Contains(text, first.Format(", Jan ")) && strings.HasSuffix(text, " min") {
			days++
		}
	}
	// Each day's label is among the texts twice over at most; count the
	// distinct ones.
	seen := map[string]bool{}
	for _, text := range tt.Texts() {
		if strings.Contains(text, first.Format(", Jan ")) && strings.HasSuffix(text, " min") {
			seen[text] = true
		}
	}
	if want := first.AddDate(0, 1, -1).Day(); len(seen) != want || days == 0 {
		t.Errorf("%s has %d days to choose, want %d: %q", month(1), len(seen), want, tt.Texts())
	}
	// The weeks it begins and ends in show nothing of the months beside it.
	for _, other := range []time.Time{first.AddDate(0, 0, -1), first.AddDate(0, 1, 0)} {
		for _, text := range tt.Texts() {
			if strings.Contains(text, other.Format(", Jan ")) && strings.HasSuffix(text, " min") {
				t.Errorf("%s shows a day of another month: %q", month(1), text)
			}
		}
	}
	// The period reaches six months back and the calendar no further.
	for range 12 {
		if err := tt.Click("Earlier month"); err != nil {
			break
		}
		arrive(tt)
	}
	cur, _, _ := history.SpanRange(history.SpanSixMonths, today, today.Location())
	if first := time.UnixMilli(cur.FromMs).In(today.Location()).Format("January 2006"); !tt.HasText(first) {
		t.Errorf("stepped back as far as it goes, the calendar reads %q, want %s", tt.Texts(), first)
	}
	// Another period begins at this month again.
	tap(t, tt, "This year")
	if !tt.HasText(month(0)) {
		t.Errorf("This year opened on %q, want %s", tt.Texts(), month(0))
	}
}

// The card is one height whatever it shows: a whole period, this month, a
// month of four weeks or of six.
func TestTheCalendarKeepsItsHeight(t *testing.T) {
	for _, w := range []int{1600, 1100, 420} {
		tt := statsAt(t, w, fixturePlays)
		// From the card's title to the line under its days.
		high := func() float32 {
			t.Helper()
			texts := tt.Texts()
			i := slices.IndexFunc(texts, func(text string) bool { return strings.HasPrefix(text, "Each day") })
			if i < 0 {
				t.Fatalf("no day calendar in %q", texts)
			}
			return place(t, tt, "Choose a day to see what you played.").Y - place(t, tt, texts[i]).Y
		}
		whole := high()
		if whole < statsCalWeeks*statsCalRow {
			t.Fatalf("%d wide: the calendar is %v high", w, whole)
		}
		for _, period := range []string{"6 months", "This year", "All time"} {
			tap(t, tt, period)
			if got := high(); got != whole {
				t.Errorf("%d wide, %s: the calendar is %v high, and the four weeks were %v", w, period, got, whole)
			}
			for range 4 {
				if err := tt.Click("Earlier month"); err != nil {
					break
				}
				arrive(tt)
				if got := high(); got != whole {
					t.Errorf("%d wide, %s, a month back: %v high, want %v", w, period, got, whole)
				}
			}
		}
	}
}

// dayShell opens the page of the day n days before today from the
// Overview's calendar.
func dayShell(t *testing.T, w, h, back int) (*Shell, *ui.Tester, *fixture, time.Time) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	f := s.b.(*fixture)
	f.stats.plays = statsWeek
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	day := time.Now().AddDate(0, 0, -back)
	minutes := map[int]string{1: "1 min", 2: "5 min", 3: "1 min", 4: "4 min"}[back]
	if minutes == "" {
		minutes = "0 min"
	}
	tap(t, tt, dayLabel(day, minutes))
	return s, tt, f, day
}

func TestADayOpensAsAPageOfItsOwn(t *testing.T) {
	s, tt, _, day := dayShell(t, 1600, 2300, 2)
	if got := s.nav.current(); got.kind != "stats-day" || got.id != day.Format(time.DateOnly) {
		t.Fatalf("the day opened %+v", got)
	}
	// Its name, what it came to, and its plays newest first with where
	// each was played from.
	want := []string{"2 PLAYS · 5 MIN", day.Format("Monday, January 2"), "9:30 PM", "Afterlife", "Playlist · Late Night Drive", "9:00 PM", "Pale Moonlight"}
	if texts := tt.Texts(); !inOrder(texts, want) || slices.Contains(texts, "9:00 AM") {
		t.Errorf("the day reads %q, want %q in order and nothing of other days", texts, want)
	}
	if tt.HasText("Overview") || tt.HasText("Filter history") {
		t.Errorf("the Stats page's header is on the day's page: %q", tt.Texts())
	}
}

// Back leaves the day for the Overview as it was left: its period, and
// how far down it had been read.
func TestBackFromADayReturnsToTheOverviewAsItWas(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 700, false)
	s.b.(*fixture).stats.plays = statsWeek
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	tap(t, tt, "This year")
	for range 6 {
		tt.Wheel(ui.Point{X: 640, Y: 500}, 0, 400, true, 0)
		arrive(tt)
	}
	day := time.Now().AddDate(0, 0, -2)
	if day.Month() != time.Now().Month() {
		tap(t, tt, "Earlier month")
	}
	left := place(t, tt, "Choose a day to see what you played.")
	tap(t, tt, dayLabel(day, "5 min"))
	if !tt.HasText(day.Format("Monday, January 2")) {
		t.Fatalf("the day did not open: %q", tt.Texts())
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats" {
		t.Fatalf("Back went to %+v", got)
	}
	if back := place(t, tt, "Choose a day to see what you played."); back != left {
		t.Errorf("the Overview came back with the calendar at %+v, and was left with it at %+v", back, left)
	}
	if !tt.HasText(day.Format("January 2006")) {
		t.Errorf("the Overview came back on another month: %q", tt.Texts())
	}
}

func TestADaysPageStepsFromDayToDay(t *testing.T) {
	_, tt, _, day := dayShell(t, 1600, 2300, 2)
	name := func(back int) string { return time.Now().AddDate(0, 0, -back).Format("Monday, January 2") }
	title := place(t, tt, name(2))
	before, after := place(t, tt, "The day before"), place(t, tt, "The day after")
	_ = day
	tap(t, tt, "The day after")
	// Yesterday's twelve seconds of Just Pretend do not count, and are
	// not listed.
	if !inOrder(tt.Texts(), []string{"1 PLAY · 1 MIN", name(1), "9:00 PM", "Pale Moonlight"}) || tt.HasText("Afterlife") || tt.HasText("Just Pretend") {
		t.Errorf("the day after reads %q", tt.Texts())
	}
	tap(t, tt, "The day after")
	// Today, with nothing played: it says so, has nothing to play, and no
	// day after it.
	if !tt.HasText(name(0)) || !tt.HasText("NO PLAYS") || !tt.HasText("Nothing played on this day.") || tt.HasText("Play the day") {
		t.Errorf("today reads %q", tt.Texts())
	}
	_ = tt.Click("The day after")
	arrive(tt)
	if !tt.HasText(name(0)) {
		t.Errorf("a day after today: %q", tt.Texts())
	}
	// The name and the steps stand where they stood on a day with plays.
	if now := place(t, tt, name(0)); now.X != title.X || now.Y != title.Y || place(t, tt, "The day before") != before || place(t, tt, "The day after") != after {
		t.Errorf("the header moved between days: the name from %+v to %+v", title, now)
	}
	// Back through the days to the first with a play, forty days ago, and
	// no further.
	for range 4 {
		tap(t, tt, "The day before")
	}
	if !inOrder(tt.Texts(), []string{"1 PLAY · 4 MIN", name(4), "9:00 AM", "Afterlife"}) {
		t.Errorf("four days ago reads %q", tt.Texts())
	}
	for range 36 {
		tap(t, tt, "The day before")
	}
	if !inOrder(tt.Texts(), []string{"1 PLAY · 3 MIN", name(40), "1:00 PM", "Just Pretend"}) {
		t.Fatalf("forty days ago reads %q", tt.Texts())
	}
	_ = tt.Click("The day before")
	arrive(tt)
	if !tt.HasText(name(40)) {
		t.Errorf("a day before the first play: %q", tt.Texts())
	}
}

func TestADaysPagePlaysTheDay(t *testing.T) {
	_, tt, f, _ := dayShell(t, 1600, 2300, 2)
	pale, afterlife := fixtureListened[0], fixtureListened[2]
	tap(t, tt, "Play the day")
	req := f.lastPlay.Load()
	if req == nil || !reflect.DeepEqual(req.URIs, []string{afterlife.URI, pale.URI}) {
		t.Fatalf("Play the day asked for %+v", req)
	}
	// A row plays itself and what is under it.
	tap(t, tt, "Pale Moonlight")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, []string{pale.URI}) || req.OffsetURI != pale.URI {
		t.Errorf("the row asked for %+v", req)
	}
}

func TestADaysPageRemovesAPlay(t *testing.T) {
	_, tt, _, day := dayShell(t, 1600, 2300, 2)
	if err := tt.RightClick("Afterlife"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tap(t, tt, "Remove from history")
	if !inOrder(tt.Texts(), []string{"1 PLAY · 1 MIN", day.Format("Monday, January 2"), "Pale Moonlight"}) || tt.HasText("Afterlife") {
		t.Errorf("after removing a play the day reads %q", tt.Texts())
	}
}

func TestADaysPageThatCannotBeRead(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 2300, false)
	f := s.b.(*fixture)
	f.stats.plays = statsWeek
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	f.statsErr = errors.New("disk I/O error")
	tap(t, tt, dayLabel(time.Now().AddDate(0, 0, -2), "5 min"))
	if !tt.HasText("Couldn't read your listening history") || tt.HasText("Play the day") {
		t.Errorf("a day that cannot be read: %q", tt.Texts())
	}
}

func TestStatsDayTitle(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	for day, want := range map[time.Time]string{
		time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC):  "Saturday, December 5",
		time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC): "Wednesday, December 31, 2025",
	} {
		if got := statsDayTitle(day, now); got != want {
			t.Errorf("%s is titled %q, want %q", day.Format(time.DateOnly), got, want)
		}
	}
}

// The day's name is whole at every width: beside the controls where it
// fits, on a line of its own where it does not, and smaller on a window
// too narrow for it.
func TestADaysNameIsNeverCut(t *testing.T) {
	wide := func(size textSize) float32 { return size.px * 10 } // 360 at the album's size, 240 at the Library's
	for _, c := range []struct {
		room, controls float32
		size           textSize
		beside         bool
	}{
		{800, 240, text4XL, true},
		{600, 240, text4XL, true},
		{599, 240, text4XL, false},
		{360, 240, text4XL, false},
		{359, 240, text2XL, false},
	} {
		if size, beside := statsDayNameFit(c.room, c.controls, wide); size != c.size || beside != c.beside {
			t.Errorf("in %v with controls of %v the name is %v, beside %v; want %v, %v", c.room, c.controls, size, beside, c.size, c.beside)
		}
	}
	// On the page: beside the controls on a wide window, over them on a
	// narrow one, and smaller on the narrowest.
	var full ui.Rect
	for _, w := range []int{1600, 800, 420} {
		s, tt, _ := newTestShell(t, w, 900, false)
		s.b.(*fixture).stats.plays = statsWeek
		day := time.Now().AddDate(0, 0, -2)
		poke(s, func() { s.nav.reset("stats") })
		poke(s, func() { s.navigate(route{kind: "stats-day", id: day.Format(time.DateOnly)}) })
		arrive(tt)
		name := place(t, tt, day.Format("Monday, January 2"))
		play := place(t, tt, "Play the day")
		under := play.Y >= name.Y+name.H
		switch w {
		case 1600:
			full = name
			if under {
				t.Errorf("1600 wide: the controls are under the name (%+v, %+v)", name, play)
			}
		case 800:
			if !under || name.H != full.H {
				t.Errorf("800 wide: the name is at %+v and the play button at %+v, want the name over it at full size (%v high)", name, play, full.H)
			}
		case 420:
			if !under || name.H >= full.H {
				t.Errorf("420 wide: the name is at %+v and the play button at %+v, want it smaller and over the controls", name, play)
			}
		}
	}
}

// titled is where the chart card whose title begins with head stands.
func titled(t *testing.T, tt *ui.Tester, head string) ui.Rect {
	t.Helper()
	texts := tt.Texts()
	i := slices.IndexFunc(texts, func(text string) bool { return strings.HasPrefix(text, head) })
	if i < 0 {
		t.Fatalf("no card titled %q in %q", head, texts)
	}
	return place(t, tt, texts[i])
}

// The calendar stands beside the two bar charts from a medium window, level
// with the first of them, and under both on a narrower one.
func TestTheCalendarStandsBesideTheBarsWhereThereIsRoom(t *testing.T) {
	for _, w := range []int{1600, 1100, bpMD} {
		tt := statsAt(t, w, fixturePlays)
		hour, weekday, days := titled(t, tt, "Time of day"), titled(t, tt, "Day of week"), titled(t, tt, "Each day")
		if days.Y != hour.Y || days.X <= hour.X || weekday.X != hour.X || weekday.Y <= hour.Y {
			t.Errorf("%d wide: time of day at %+v, day of week at %+v, the calendar at %+v; want it beside them, level with the first", w, hour, weekday, days)
		}
	}
	for _, w := range []int{bpMD - 1, 420} {
		tt := statsAt(t, w, fixturePlays)
		hour, weekday, days := titled(t, tt, "Time of day"), titled(t, tt, "Day of week"), titled(t, tt, "Each day")
		if days.X != hour.X || weekday.Y <= hour.Y || days.Y <= weekday.Y {
			t.Errorf("%d wide: time of day at %+v, day of week at %+v, the calendar at %+v; want the three in a column", w, hour, weekday, days)
		}
	}
}

// The step to the day before is for a day with something on it: twelve
// seconds of a track five days ago are not a play, and there is nothing
// before the first play that counts to step to.
func TestTheDayBeforeIsADayWithAPlayThatCounts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 2300, false)
	pale := &fixtureListened[0]
	s.b.(*fixture).stats.plays = func(end time.Time) []history.Play {
		at := func(daysAgo int) int64 {
			return time.Date(end.Year(), end.Month(), end.Day()-daysAgo, 21, 0, 0, 0, end.Location()).UnixMilli()
		}
		play := func(atMs, ms int64) history.Play {
			return history.Play{
				Source: history.SourceApp, Provider: "fixture", PlayedAtMs: atMs, MsPlayed: ms,
				TrackRef: pale.URI, TrackName: pale.Name, AlbumRef: pale.Album.URI, AlbumName: pale.Album.Name,
			}
		}
		return []history.Play{play(at(2), 100_000), play(at(5), 12_000)}
	}
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	day := time.Now().AddDate(0, 0, -2)
	tap(t, tt, dayLabel(day, "1 min"))
	name := day.Format("Monday, January 2")
	if !tt.HasText(name) || !tt.HasText("1 PLAY · 1 MIN") {
		t.Fatalf("the day reads %q", tt.Texts())
	}
	_ = tt.Click("The day before")
	arrive(tt)
	if !tt.HasText(name) {
		t.Errorf("the step went back from the first play that counts: %q", tt.Texts())
	}
}

// A day's name, its steps and its Play stay where they are while its plays
// scroll under them.
func TestADaysHeaderStaysWhileItsPlaysScroll(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 520, false)
	s.b.(*fixture).stats.plays = func(end time.Time) []history.Play {
		// Twenty plays two days ago, a quarter of an hour apart.
		pale := &fixtureListened[0]
		var plays []history.Play
		for i := range 20 {
			at := time.Date(end.Year(), end.Month(), end.Day()-2, 9, 15*i, 0, 0, end.Location())
			plays = append(plays, history.Play{
				Source: history.SourceApp, Provider: "fixture", PlayedAtMs: at.UnixMilli(), MsPlayed: 100_000,
				TrackRef: pale.URI, TrackName: pale.Name, AlbumRef: pale.Album.URI, AlbumName: pale.Album.Name,
			})
		}
		return plays
	}
	day := time.Now().AddDate(0, 0, -2)
	poke(s, func() { s.navigate(route{kind: "stats-day", id: day.Format(time.DateOnly)}) })
	arrive(tt)
	name := day.Format("Monday, January 2")
	marks := []string{name, "20 PLAYS · 33 MIN", "The day before", "The day after", "Play the day"}
	before := map[string]ui.Rect{}
	for _, mark := range marks {
		before[mark] = place(t, tt, mark)
	}
	if !tt.HasText("1:45 PM") {
		t.Fatalf("the latest play is not at the top of the list: %q", tt.Texts())
	}
	tt.Wheel(ui.Point{X: 700, Y: 400}, 0, 600, true, 0)
	arrive(tt)
	if _, there := tt.Find("1:45 PM"); there {
		t.Fatalf("the wheel did not move the list")
	}
	for _, mark := range marks {
		if now := place(t, tt, mark); now != before[mark] {
			t.Errorf("%q went from %+v to %+v as the list scrolled", mark, before[mark], now)
		}
	}
}
