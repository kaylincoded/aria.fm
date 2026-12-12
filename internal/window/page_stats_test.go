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
	"aria.fm/pkg/types"
)

// aria.fm-wl67.4: the Stats page's Overview.

// statsWeek is a small history worked by hand, told from the day the
// fixture runs to. Pale Moonlight was put on three times, at 9 pm one, two
// and three days ago, and left after 100 seconds each time; Afterlife was
// heard through twice, 247 seconds, at 9:30 pm two days ago and at 9 am
// four days ago; Just Pretend once, 205 seconds, forty days ago, and once
// more yesterday for twelve seconds, which does not count.
//
// The last four weeks: 5 plays, 794 s (13 min), 2 tracks, 2 artists,
// 2 albums. The four weeks before: 1 play, 205 s (3 min). By plays
// Pale Moonlight leads 3 to 2; by time Afterlife leads 494 s to 300 s.
// All time: 6 plays, 999 s (16 min), 3 of each.
func statsWeek(end time.Time) []history.Play {
	pale, afterlife, pretend := &fixtureListened[0], &fixtureListened[2], &fixtureListened[4]
	at := func(daysAgo, hour, min int) int64 {
		return time.Date(end.Year(), end.Month(), end.Day()-daysAgo, hour, min, 0, 0, end.Location()).UnixMilli()
	}
	play := func(t *types.Track, atMs, ms int64) history.Play {
		p := history.Play{
			Source: history.SourceApp, Provider: "fixture", PlayedAtMs: atMs, MsPlayed: ms,
			TrackRef: t.URI, TrackName: t.Name, AlbumRef: t.Album.URI, AlbumName: t.Album.Name,
			DurationMs: int64(t.DurationMs),
		}
		for _, a := range t.Artists {
			p.Artists = append(p.Artists, history.Artist{Ref: a.URI, Name: a.Name})
		}
		return p
	}
	plays := []history.Play{
		play(pale, at(1, 21, 0), 100_000),
		play(pale, at(2, 21, 0), 100_000),
		play(pale, at(3, 21, 0), 100_000),
		play(afterlife, at(2, 21, 30), 247_000),
		play(afterlife, at(4, 9, 0), 247_000),
		play(pretend, at(40, 13, 0), 205_000),
		play(pretend, at(1, 13, 0), 12_000),
	}
	// Pale Moonlight was played from its album and moved on from;
	// Afterlife from the playlist Late Night Drive, to its end; Just
	// Pretend from nowhere the player named, moved on from yesterday and
	// heard through forty days ago.
	for i := range plays {
		p := &plays[i]
		switch p.TrackRef {
		case pale.URI:
			p.ContextKind, p.ContextRef, p.ReasonEnd = "album", pale.Album.URI, history.ReasonFwdBtn
		case afterlife.URI:
			p.ContextKind, p.ContextRef, p.ReasonEnd = "playlist", fixturePlaylists[0].URI, history.ReasonTrackDone
		default:
			p.ReasonEnd = history.ReasonFwdBtn
			if p.MsPlayed == 205_000 {
				p.ReasonEnd = history.ReasonTrackDone
			}
		}
	}
	return plays
}

// statsShell is a shell whose history is plays, on the Stats page by way
// of the sidebar.
func statsShell(t *testing.T, w int, plays func(end time.Time) []history.Play) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 2300, false)
	f := s.b.(*fixture)
	f.stats.plays = plays
	if err := tt.Click("Stats"); err != nil {
		t.Fatal(err)
	}
	arrive(tt)
	return s, tt, f
}

// statsAt is statsShell at any width: it goes to Stats without the
// sidebar, which a narrow window folds away.
func statsAt(t *testing.T, w int, plays func(end time.Time) []history.Play) *ui.Tester {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 2300, false)
	s.b.(*fixture).stats.plays = plays
	s.nav.reset("stats")
	arrive(tt)
	return tt
}

// arrive lets what was asked for land and the motion after it finish.
func arrive(tt *ui.Tester) {
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
}

func tap(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	arrive(tt)
}

// after returns the n texts that follow the first text equal to head.
func after(t *testing.T, tt *ui.Tester, head string, n int) []string {
	t.Helper()
	texts := tt.Texts()
	i := slices.Index(texts, head)
	if i < 0 || i+n >= len(texts) {
		t.Fatalf("no %q with %d texts after it in %q", head, n, texts)
	}
	return texts[i+1 : i+1+n]
}

// section returns the texts from head up to until, or to the charts.
func section(t *testing.T, tt *ui.Tester, head, until string) []string {
	t.Helper()
	texts := tt.Texts()
	i := slices.Index(texts, head)
	if i < 0 {
		t.Fatalf("no %q in %q", head, texts)
	}
	texts = texts[i+1:]
	for j, text := range texts {
		if text == until || until == "" && strings.HasPrefix(text, "Time of day") {
			return texts[:j]
		}
	}
	return texts
}

// inOrder reports whether want's texts all appear in texts, in want's order.
func inOrder(texts, want []string) bool {
	for _, text := range texts {
		if len(want) > 0 && text == want[0] {
			want = want[1:]
		}
	}
	return len(want) == 0
}

func TestTheSidebarOpensStats(t *testing.T) {
	s, tt, _ := statsShell(t, 1600, statsWeek)
	if s.nav.primary() != "stats" || s.nav.canBack() {
		t.Fatalf("the stack is %+v, want Stats alone", s.nav.stack)
	}
	// Stats is a primary beside Library and Search: its state and scroll
	// are kept under its bare name, as theirs are.
	if r := s.nav.current(); !r.primary() || r.key() != "stats" {
		t.Errorf("Stats is kept as %q (primary %v)", r.key(), r.primary())
	}
	if !tt.HasText("Top artists") {
		t.Errorf("no Overview on the page: %q", tt.Texts())
	}
	// Library takes its place back.
	tap(t, tt, "Library")
	if s.nav.primary() != "library" || tt.HasText("Top artists") {
		t.Errorf("after Library the stack is %+v", s.nav.stack)
	}
}

func TestStatsTotalsOfTheLastFourWeeks(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	for label, want := range map[string]string{"MINUTES": "13", "PLAYS": "5", "TRACKS": "2", "ARTISTS": "2", "ALBUMS": "2"} {
		if got := after(t, tt, label, 1)[0]; got != want {
			t.Errorf("%s reads %q, want %q", label, got, want)
		}
	}
	// 13 minutes against 3, 5 plays against 1, 2 of each against 1.
	for label, want := range map[string]string{"MINUTES": "+333%", "PLAYS": "+400%", "TRACKS": "+100%"} {
		if got := after(t, tt, label, 2)[1]; got != want+" vs the 4 weeks before" {
			t.Errorf("%s moved %q, want %q against the 4 weeks before", label, got, want)
		}
	}
}

// statsEven is statsWeek with one more play, of a second track by a second
// artist from a second album, 35 days ago: the four weeks before then hold
// 2 plays of 2 tracks, as many tracks, artists and albums as the last four.
func statsEven(end time.Time) []history.Play {
	plays := statsWeek(end)
	old, t := plays[5], &fixtureListened[2]
	old.PlayedAtMs += 5 * 24 * time.Hour.Milliseconds()
	old.TrackRef, old.TrackName, old.AlbumRef, old.AlbumName = t.URI, t.Name, t.Album.URI, t.Album.Name
	old.Artists = []history.Artist{{Ref: t.Artists[0].URI, Name: t.Artists[0].Name}}
	return append(plays, old)
}

func TestANumberThatDidNotMoveSaysNothing(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsEven)
	// 5 plays against 2; 2 tracks, artists and albums against 2.
	if got := after(t, tt, "PLAYS", 2); got[0] != "5" || got[1] != "+150% vs the 4 weeks before" {
		t.Errorf("plays: %q", got)
	}
	for _, pair := range [][2]string{{"TRACKS", "ARTISTS"}, {"ARTISTS", "ALBUMS"}, {"ALBUMS", "Top artists"}} {
		if got := after(t, tt, pair[0], 2); got[0] != "2" || got[1] != pair[1] {
			t.Errorf("%s did not move, and reads %q", pair[0], got)
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "No change") {
			t.Errorf("the page reads %q", text)
		}
	}
}

// The totals are one height whatever the period, whatever moved and
// however wide the window: what follows them never shifts.
func TestTheTotalsKeepTheirHeight(t *testing.T) {
	for _, w := range []int{1600, 1265, 1100, 900, 700, 420} {
		for _, plays := range []func(time.Time) []history.Play{statsWeek, statsEven, fixturePlays} {
			tt := statsAt(t, w, plays)
			top := func() float32 {
				t.Helper()
				band, ok := tt.Find("MINUTES")
				next, ok2 := tt.Find("Top artists")
				if !ok || !ok2 {
					t.Fatalf("at %d the page has no totals or no artists: %q", w, tt.Texts())
				}
				return next.Y - band.Y
			}
			want := top()
			for _, period := range []string{"6 months", "This year", "All time", "4 weeks"} {
				tap(t, tt, period)
				arrive(tt)
				if got := top(); got != want {
					t.Errorf("at %d wide, %s: the totals are %v tall, and were %v", w, period, got, want)
				}
			}
		}
	}
}

// A number is never cut short: fixturePlays' year is 7,000 minutes and
// more, at every width.
func TestTheTotalsShowTheirNumbersWhole(t *testing.T) {
	for _, w := range []int{1600, 1265, 1100, 900, 800, 700, 622, 420} {
		tt := statsAt(t, w, fixturePlays)
		tap(t, tt, "This year")
		arrive(tt)
		minutes := after(t, tt, "MINUTES", 1)[0]
		box, ok := tt.Find(minutes)
		label, _ := tt.Find("MINUTES")
		next, ok2 := tt.Find("PLAYS")
		if !ok || !ok2 {
			t.Fatalf("at %d: no %q on the page", w, minutes)
		}
		// The number ends inside its card: before the next card begins,
		// or, where PLAYS is the row's last, within the window.
		end := next.X
		if next.X <= label.X {
			end = float32(w)
		}
		if len(minutes) < 5 || box.X+box.W > end-20 {
			t.Errorf("at %d wide, minutes %q runs from %v for %v; its card ends before %v", w, minutes, box.X, box.W, end)
		}
	}
}

// How many totals stand in a row follows the room the page has: the
// window's width less the sidebar, or less the rail when it is folded.
func TestTheTotalsStandFiveAcrossWhereTheyFit(t *testing.T) {
	across := func(w int, mode string) bool {
		t.Helper()
		s, tt, _ := newTestShell(t, w, 2300, false)
		s.sidebarMode = mode
		s.nav.reset("stats")
		arrive(tt)
		first, ok := tt.Find("MINUTES")
		third, ok2 := tt.Find("TRACKS")
		if !ok || !ok2 {
			t.Fatalf("at %d: no totals in %q", w, tt.Texts())
		}
		return first.Y == third.Y
	}
	for _, at := range []struct {
		w    int
		mode string
		five bool
	}{
		{1265, "expanded", true}, {1040, "expanded", false}, {1040, "rail", true}, {900, "expanded", false}, {700, "rail", false},
	} {
		if got := across(at.w, at.mode); got != at.five {
			t.Errorf("at %d wide, sidebar %s: five across is %v, want %v", at.w, at.mode, got, at.five)
		}
	}
}

func TestStatsFit(t *testing.T) {
	// A text 3 wide for each pixel of its size.
	wide := func(px float32) float32 { return 3 * px }
	for room, want := range map[float32]float32{200: 36, 108: 36, 107: 30, 90: 30, 80: 24, 60: 20, 48: 16, 10: 16} {
		if got := statsFit(room, wide); got != want {
			t.Errorf("in %v: size %v, want %v", room, got, want)
		}
	}
}

// A window too narrow for "+18% vs the 4 weeks before" on one line gives
// the change alone, on every card.
func TestNarrowTotalsGiveTheChangeAlone(t *testing.T) {
	tt := statsAt(t, 1265, statsWeek)
	if got := after(t, tt, "MINUTES", 2); got[1] != "+333%" {
		t.Errorf("minutes: %q", got)
	}
	if got := after(t, tt, "TRACKS", 2); got[1] != "+100%" {
		t.Errorf("tracks: %q", got)
	}
	tt = statsAt(t, 1600, statsWeek)
	if got := after(t, tt, "MINUTES", 2); got[1] != "+333% vs the 4 weeks before" {
		t.Errorf("wide, minutes: %q", got)
	}
}

func TestStatsRanksByPlaysOrByTime(t *testing.T) {
	_, tt, f := statsShell(t, 1600, statsWeek)
	pale, afterlife := fixtureListened[0], fixtureListened[2]
	// Each section reads its first item and then its second: the rank,
	// the name, the number. (A card's name is there more than once, as its
	// label and its picture's.)
	check := func(by string, artists, tracks, albums [6]string) {
		t.Helper()
		for _, sec := range []struct {
			head, until string
			want        [6]string
		}{
			{"Top artists", "Top tracks", artists},
			{"Top tracks", "Top albums", tracks},
			{"Top albums", "", albums},
		} {
			if got := section(t, tt, sec.head, sec.until); !inOrder(got, sec.want[:]) {
				t.Errorf("%s by %s: %q, want in order %q", sec.head, by, got, sec.want)
			}
		}
	}
	check("plays",
		[6]string{"1", "Dayseeker", "3 plays", "2", "Holding Absence", "2 plays"},
		[6]string{"1", "Pale Moonlight", "3 plays", "2", "Afterlife", "2 plays"},
		[6]string{"1", pale.Album.Name, "3 plays", "2", afterlife.Album.Name, "2 plays"})
	tap(t, tt, "Play top 2")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, []string{pale.URI, afterlife.URI}) || req.OffsetURI != "" {
		t.Errorf("Play top 2 by plays asked for %+v", req)
	}

	tap(t, tt, "Time")
	check("time",
		[6]string{"1", "Holding Absence", "8 min", "2", "Dayseeker", "5 min"},
		[6]string{"1", "Afterlife", "8 min", "2", "Pale Moonlight", "5 min"},
		[6]string{"1", afterlife.Album.Name, "8 min", "2", pale.Album.Name, "5 min"})
	tap(t, tt, "Play top 2")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, []string{afterlife.URI, pale.URI}) {
		t.Errorf("Play top 2 by time asked for %+v", req)
	}
}

func TestAStatsTrackRowPlaysTheListFromThere(t *testing.T) {
	_, tt, f := statsShell(t, 1600, statsWeek)
	pale, afterlife := fixtureListened[0], fixtureListened[2]
	tap(t, tt, "Afterlife")
	req := f.lastPlay.Load()
	if req == nil || !reflect.DeepEqual(req.URIs, []string{pale.URI, afterlife.URI}) || req.OffsetURI != afterlife.URI {
		t.Errorf("the second row asked for %+v, want the top tracks starting at Afterlife", req)
	}
}

func TestStatsPeriodsEachAskTheirOwnRange(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	tap(t, tt, "All time")
	for label, want := range map[string]string{"MINUTES": "16", "PLAYS": "6", "TRACKS": "3", "ARTISTS": "3", "ALBUMS": "3"} {
		if got := after(t, tt, label, 1)[0]; got != want {
			t.Errorf("all time, %s reads %q, want %q", label, got, want)
		}
	}
	// All time has nothing before it to be compared with.
	if got := after(t, tt, "MINUTES", 2)[1]; got != "PLAYS" {
		t.Errorf("all time compares its minutes: %q", got)
	}
	if _, ok := tt.Find("Play top 3"); !ok {
		t.Error("all time has three tracks to play, and no button for them")
	}
	tap(t, tt, "6 months")
	// Six months reach the play of forty days ago, and have six months
	// before them with nothing in them: no change to state.
	if got := after(t, tt, "PLAYS", 2); got[0] != "6" || got[1] != "TRACKS" {
		t.Errorf("six months: %q", got)
	}
}

func TestStatsChartsSayWhatStandsOut(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	// Four of the five plays began in the nine o'clock hour; two of them
	// two days ago; 794 s over the four days from the first play to the
	// last is 198 s a day.
	twoDaysAgo := tt.Now().AddDate(0, 0, -2).Weekday().String()
	for _, want := range []string{
		"Time of day · most at 9 pm",
		"Day of week · most on " + twoDaysAgo,
		"Each day · 3 min on average",
	} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if tt.HasText("The most recent") {
		t.Error("four weeks of days are all shown, and the chart says it left some out")
	}
}

func TestStatsBeforeAnythingIsPlayed(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, func(time.Time) []history.Play { return nil })
	if !tt.HasText("Nothing here yet.") || !tt.HasText("Play a song and it appears when it ends.") {
		t.Errorf("an empty history reads %q", tt.Texts())
	}
	if tt.HasText("Top artists") || tt.HasText("MINUTES") {
		t.Error("an empty history shows empty sections")
	}
	for _, text := range tt.Texts() {
		if len(text) > 8 && text[:8] == "Play top" {
			t.Errorf("an empty history offers %q", text)
		}
	}
}

func TestStatsOfAPeriodWithNothingInIt(t *testing.T) {
	old := func(end time.Time) []history.Play { return statsWeek(end)[5:6] }
	_, tt, _ := statsShell(t, 1600, old)
	if !tt.HasText("Nothing played in these 4 weeks.") || tt.HasText("Nothing here yet.") {
		t.Errorf("a quiet four weeks reads %q", tt.Texts())
	}
	tap(t, tt, "All time")
	if got := after(t, tt, "PLAYS", 1)[0]; got != "1" {
		t.Errorf("all time has the old play, and reads %q", got)
	}
}

func TestStatsThatCannotBeRead(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 1200, false)
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, "Stats")
	if !tt.HasText("Couldn't read your listening history") {
		t.Errorf("a failed read shows %q", tt.Texts())
	}
}

// A play recorded while the page was away is there on the way back: each
// visit asks the log again.
func TestStatsAreReadAgainOnEachVisit(t *testing.T) {
	_, tt, f := statsShell(t, 1600, statsWeek)
	if got := after(t, tt, "PLAYS", 1)[0]; got != "5" {
		t.Fatalf("plays read %q", got)
	}
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	again := statsWeek(tt.Now())[0]
	again.PlayedAtMs += 5 * 60_000
	if ok, err := log.Record(again); err != nil || !ok {
		t.Fatalf("recording another play: %v, %v", ok, err)
	}
	tap(t, tt, "Library")
	tap(t, tt, "Stats")
	if got := after(t, tt, "PLAYS", 1)[0]; got != "6" {
		t.Errorf("back on Stats the plays read %q, want the new one counted", got)
	}
}

func TestStatsDaysCoverThePeriodPlayedOrNot(t *testing.T) {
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
	days, capped := statsDays(o, cur, today)
	if len(days) != 28 || capped {
		t.Fatalf("%d days (capped %v), want 28", len(days), capped)
	}
	if first, last := days[0].date.Format(time.DateOnly), days[27].date.Format(time.DateOnly); first != "2026-02-11" || last != "2026-03-10" {
		t.Errorf("the days run %s to %s", first, last)
	}
	// 7 March is four days from the end, the 8th three.
	if days[24].ms != 60_000 || days[25].ms != 120_000 || days[26].ms != 0 {
		t.Errorf("the played days: %+v", days[23:])
	}
	// All time begins at the first play.
	days, capped = statsDays(o, history.Range{}, today)
	if len(days) != 4 || capped || days[0].ms != 60_000 {
		t.Errorf("all time: %+v (capped %v), want the four days from the 7th", days, capped)
	}
	// And stops a year of weeks back, saying so.
	o.PerDay.Days = append([]history.Day{{Date: "2024-01-01"}}, o.PerDay.Days...)
	days, capped = statsDays(o, history.Range{}, today)
	if len(days) != statsWeeks*7 || !capped || days[len(days)-1].date.Format(time.DateOnly) != "2026-03-10" {
		t.Errorf("two years: %d days (capped %v) ending %v", len(days), capped, days[len(days)-1].date)
	}
}

func TestStatsWords(t *testing.T) {
	for fraction, want := range map[float64]string{0.18: "+18%", -0.06: "−6%", 0.004: "", -0.004: "", 0: "", 3.3333: "+333%", 12: "+1,200%"} {
		if got := statsChange(fraction); got != want {
			t.Errorf("a change of %v reads %q, want %q", fraction, got, want)
		}
	}
	for hour, want := range map[int]string{0: "12 am", 1: "1 am", 11: "11 am", 12: "12 pm", 13: "1 pm", 21: "9 pm", 23: "11 pm"} {
		if got := statsHour(hour); got != want {
			t.Errorf("hour %d reads %q, want %q", hour, got, want)
		}
	}
	if statsWeekday(0) != "Monday" || statsWeekday(5) != "Saturday" || statsWeekday(6) != "Sunday" {
		t.Errorf("the week reads %s … %s, %s", statsWeekday(0), statsWeekday(5), statsWeekday(6))
	}
	if got := statsListened(48 * 60_000); got != "48 min" {
		t.Errorf("48 minutes reads %q", got)
	}
	if got := statsListened(312 * 60_000); got != "5 h 12 min" {
		t.Errorf("312 minutes reads %q", got)
	}
	if statsPeak([]int{0, 4, 4, 1}) != 1 || statsPeak([]int{0, 0}) != 0 {
		t.Error("the peak is the first of the largest")
	}
}

// aria.fm-wl67.7: the Recents tab.

// recentsShell is statsShell on the Recents tab.
func recentsShell(t *testing.T, plays func(end time.Time) []history.Play) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, f := statsShell(t, 1600, plays)
	tap(t, tt, "Recents")
	return s, tt, f
}

// feed returns the texts of the Recents feed: what stands between its
// search field and the player bar.
func feed(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	return section(t, tt, "Find in your history", "Nothing playing")
}

// daysAgo names the day n days before the tester's today as a heading does.
func daysAgo(tt *ui.Tester, n int) string {
	return statsDayName(tt.Now().AddDate(0, 0, -n).Format(time.DateOnly), tt.Now())
}

func TestRecentsListsThePlaysUnderTheirDays(t *testing.T) {
	_, tt, _ := recentsShell(t, statsWeek)
	texts := feed(t, tt)
	// Newest first: each day's name and total, then its plays, each with
	// when it began and where it was played from.
	want := []string{
		"Yesterday", "1 PLAY · 1 MIN",
		"9:00 PM", "Pale Moonlight", "Dayseeker", "Album · Creature In The Black Night",
		daysAgo(tt, 2), "2 PLAYS · 5 MIN",
		"9:30 PM", "Afterlife", "Holding Absence", "Playlist · Late Night Drive",
		"9:00 PM", "Pale Moonlight",
		daysAgo(tt, 3), "1 PLAY · 1 MIN",
		daysAgo(tt, 4), "1 PLAY · 4 MIN",
		"9:00 AM", "Afterlife",
		daysAgo(tt, 40), "1 PLAY · 3 MIN",
		"1:00 PM", "Just Pretend", "Bad Omens",
		"Right-click any row to remove it from your history.",
	}
	if !inOrder(texts, want) {
		t.Errorf("the feed reads\n%q\nwant in order\n%q", texts, want)
	}
	if slices.Contains(texts, "Today") || slices.Contains(texts, "Top artists") {
		t.Error("nothing was played today, and Recents is not the Overview")
	}
	// A day's rows are the plays its heading counts: yesterday's twelve
	// seconds of Just Pretend are not listed, so the one row of that name
	// is the one from forty days ago, and six rows begin at a time.
	names, times := 0, 0
	for _, text := range texts {
		if text == "Just Pretend" {
			names++
		}
		if strings.HasSuffix(text, " PM") || strings.HasSuffix(text, " AM") {
			times++
		}
	}
	// A row's name is there twice: as its label and as its text.
	if names != 2 || times != 6 {
		t.Errorf("Just Pretend is read %d times and %d rows begin at a time; want 2 and 6:\n%q", names, times, texts)
	}
	// A row does not say how its play ended or how much of it was heard.
	for _, text := range texts {
		if strings.Contains(text, "Skipped") || strings.Contains(text, "Stopped") || strings.Contains(text, " / ") {
			t.Errorf("a row reads %q", text)
		}
	}
}

func TestRecentsFindNarrowsThePlaysNotTheirDays(t *testing.T) {
	_, tt, _ := recentsShell(t, statsWeek)
	if err := tt.Click("Find in your history"); err != nil {
		t.Fatal(err)
	}
	tt.Type("holding abs")
	// The search waits out the typing.
	settle(tt)
	if !slices.Contains(feed(t, tt), "Pale Moonlight") {
		t.Fatal("the feed changed before the typing had stopped")
	}
	tt.Advance(searchDebounce)
	arrive(tt)
	want := []string{daysAgo(tt, 2), "2 PLAYS · 5 MIN", "9:30 PM", "Afterlife", daysAgo(tt, 4), "1 PLAY · 4 MIN", "9:00 AM", "Afterlife"}
	texts := feed(t, tt)
	if !inOrder(texts, want) || slices.Contains(texts, "Pale Moonlight") || slices.Contains(texts, "Yesterday") {
		t.Errorf("searching for the artist: %q", texts)
	}
	tt.Type(" zzz")
	tt.Advance(searchDebounce)
	arrive(tt)
	if !tt.HasText("Nothing matches “holding abs zzz”.") || slices.Contains(feed(t, tt), "Afterlife") {
		t.Errorf("a search with no match reads %q", tt.Texts())
	}
	// Recents asked for again starts over: the search is cleared.
	tap(t, tt, "Overview")
	tap(t, tt, "Recents")
	if texts := feed(t, tt); !inOrder(texts, []string{"Yesterday", "Pale Moonlight", daysAgo(tt, 2), "Afterlife"}) || tt.HasText("Nothing matches") {
		t.Errorf("Recents opened again still searches: %q", texts)
	}
}

func TestARecentsRowPlaysFromThere(t *testing.T) {
	_, tt, f := recentsShell(t, statsWeek)
	pale, afterlife, pretend := fixtureListened[0], fixtureListened[2], fixtureListened[4]
	// The first Afterlife is the third row: it and what follows it, each
	// track once.
	tap(t, tt, "Afterlife")
	req := f.lastPlay.Load()
	if req == nil || !reflect.DeepEqual(req.URIs, []string{afterlife.URI, pale.URI, pretend.URI}) || req.OffsetURI != afterlife.URI {
		t.Errorf("the row asked for %+v", req)
	}
}

func TestRecentsRemovesAPlayFromTheHistory(t *testing.T) {
	_, tt, f := recentsShell(t, statsWeek)
	if err := tt.RightClick("Just Pretend"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Add to queue") {
		t.Errorf("the row's menu is not the track's: %q", tt.Texts())
	}
	tap(t, tt, "Remove from history")
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := log.Count(); n != 6 {
		t.Fatalf("%d plays left in the log, want 6", n)
	}
	if !tt.HasText("Removed from your history") {
		t.Errorf("nothing says the play went: %q", tt.Texts())
	}
	// The row and its day are gone, and the days before it stay.
	texts := feed(t, tt)
	if !inOrder(texts, []string{"Yesterday", "Pale Moonlight", daysAgo(tt, 2), daysAgo(tt, 4)}) ||
		slices.Contains(texts, "Just Pretend") || slices.Contains(texts, daysAgo(tt, 40)) {
		t.Errorf("after removing Just Pretend: %q", texts)
	}
	// The Overview counts what is left: removing a counted play shows there.
	if err := tt.RightClick("Afterlife"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tap(t, tt, "Remove from history")
	tap(t, tt, "Overview")
	if got := after(t, tt, "PLAYS", 1)[0]; got != "4" {
		t.Errorf("the Overview counts %q plays after one of the five was removed", got)
	}
}

func TestRecentsSaysWhenAPlayCouldNotBeRemoved(t *testing.T) {
	_, tt, f := recentsShell(t, statsWeek)
	f.failRemove = errors.New("database is locked")
	if err := tt.RightClick("Just Pretend"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tap(t, tt, "Remove from history")
	if !tt.HasText("Could not remove the play: database is locked") || tt.HasText("Removed from your history") {
		t.Errorf("a failed removal reads %q", tt.Texts())
	}
	if !slices.Contains(feed(t, tt), "Just Pretend") {
		t.Error("the play that could not be removed left the feed")
	}
}

func TestADayOfTheOverviewOpensRecentsThere(t *testing.T) {
	_, tt, _ := statsShell(t, 1600, statsWeek)
	if !tt.HasText("Choose a day to see what you played.") {
		t.Fatalf("the day chart does not say its days can be chosen: %q", tt.Texts())
	}
	// Two days ago: 347 seconds, five minutes.
	day := tt.Now().AddDate(0, 0, -2)
	tap(t, tt, day.Format("Mon, Jan 2")+" · 5 min")
	texts := tt.Texts()
	if !inOrder(texts, []string{daysAgo(tt, 2), "2 PLAYS · 5 MIN", "Afterlife", daysAgo(tt, 3)}) || slices.Contains(texts, "Yesterday") {
		t.Errorf("the feed from two days ago: %q", texts)
	}
	// Recents, asked for again, is back at now.
	tap(t, tt, "Recents")
	if !inOrder(tt.Texts(), []string{"Yesterday", daysAgo(tt, 2)}) {
		t.Errorf("Recents again: %q", tt.Texts())
	}
}

// The feed reads on as its end comes into view, a page at a time.
func TestRecentsReadsOnTowardsItsEnd(t *testing.T) {
	s, tt, calls := newTestShell(t, 1600, 900, false)
	tap(t, tt, "Stats")
	tap(t, tt, "Recents")
	st := pageState(s, route{kind: "stats"}, func() *statsState { return nil })
	plays := func() (n int) {
		for _, r := range st.recents.rows {
			if r.play != nil {
				n++
			}
		}
		return n
	}
	if got := plays(); got != statsFeedPage || st.recents.pages != 1 {
		t.Fatalf("at the top the feed holds %d plays in %d pages, want one page of %d", got, st.recents.pages, statsFeedPage)
	}
	st.recents.list.ScrollToEnd()
	arrive(tt)
	if got := plays(); got != 2*statsFeedPage {
		t.Errorf("at the end of the first page the feed holds %d plays, want %d", got, 2*statsFeedPage)
	}
	// Each play is there once.
	seen := map[int64]bool{}
	for _, r := range st.recents.rows {
		if r.play != nil {
			if seen[r.play.ID] {
				t.Fatalf("play %d is in the feed twice", r.play.ID)
			}
			seen[r.play.ID] = true
		}
	}
	n := 0
	for len(calls) > 0 {
		if <-calls == "stats-recents" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("the log was asked for %d pages, want 2", n)
	}
}

func TestRecentsBeforeAnythingIsPlayed(t *testing.T) {
	_, tt, _ := recentsShell(t, func(time.Time) []history.Play { return nil })
	if !tt.HasText("Nothing here yet.") || !tt.HasText("Play a song and it appears when it ends.") || tt.HasText("Right-click") {
		t.Errorf("an empty history's Recents reads %q", tt.Texts())
	}
}

func TestRecentsThatCannotBeRead(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 1200, false)
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, "Stats")
	tap(t, tt, "Recents")
	if !tt.HasText("Couldn't read your listening history") {
		t.Errorf("a failed read shows %q", tt.Texts())
	}
}

func TestRecentsWords(t *testing.T) {
	zone := time.FixedZone("test", -5*3600)
	now := time.Date(2026, 1, 2, 0, 30, 0, 0, zone)
	for day, want := range map[string]string{
		"2026-01-02": "Today", "2026-01-01": "Yesterday", "2025-12-31": "Dec 31, 2025", "2026-01-03": "Sat, Jan 3",
	} {
		if got := statsDayName(day, now); got != want {
			t.Errorf("%s reads %q, want %q", day, got, want)
		}
	}
	// From: the album by the play's own name, the liked songs, nothing.
	var s Shell
	for _, c := range []struct {
		p    history.Play
		want string
	}{
		{history.Play{ContextKind: "album", ContextRef: "x:album:1", AlbumRef: "x:album:1", AlbumName: "Dark Sun"}, "Album · Dark Sun"},
		{history.Play{ContextKind: "artist", ContextRef: "x:artist:1", Artists: []history.Artist{{Ref: "x:artist:1", Name: "Dayseeker"}}}, "Artist · Dayseeker"},
		{history.Play{ContextKind: "collection", ContextRef: "x:collection"}, "Liked Songs"},
		{history.Play{}, ""},
	} {
		if got := s.statsFrom(&c.p); got != c.want {
			t.Errorf("a play from %q reads %q, want %q", c.p.ContextKind, got, c.want)
		}
	}
	// A row hands the player itself and what follows, each track once, and
	// no more than statsFeedList.
	var rows []statsRow
	for i := range 3 * statsFeedList {
		rows = append(rows, statsRow{day: "d"}, statsRow{play: &history.Play{TrackRef: "t" + itoa(i/2)}})
	}
	uris := statsFeedURIs(rows, 3)
	if len(uris) != statsFeedList || uris[0] != "t0" || uris[1] != "t1" || uris[statsFeedList-1] != "t"+itoa(statsFeedList-1) {
		t.Errorf("the list from the second play: %d tracks, %q…", len(uris), uris[:3])
	}
}

// The page at the widths PORTING.md names, and its longer periods, for the
// eye (ARIA_SHOTS=<dir>). At each width it must lay out without a panic.
func TestStatsPageShots(t *testing.T) {
	for _, w := range []int{1600, 1100, 800, 622, 420} {
		s, tt, _ := newTestShell(t, w, 2300, false)
		s.nav.reset("stats")
		arrive(tt)
		shot(t, tt, "stats-"+itoa(w))
		tap(t, tt, "Recents")
		// The canned listener may not have played yet today: the feed
		// then begins at yesterday (the hour after midnight failed
		// pipeline 3188537814 on "Today" alone).
		if !tt.HasText("Today") && !tt.HasText("Yesterday") {
			t.Errorf("at %d wide, Recents has no day: %q", w, tt.Texts())
		}
		shot(t, tt, "stats-recents-"+itoa(w))
		tap(t, tt, "Recap")
		arrive(tt)
		for _, kind := range []string{"Week", "Month", "Year"} {
			if kind != "Week" {
				tap(t, tt, kind)
				arrive(tt)
			}
			if !tt.HasText("MINUTES") && !tt.HasText("Nothing played this week.") {
				t.Errorf("at %d wide, the Recap of a %s has no totals: %q", w, kind, tt.Texts())
			}
			shot(t, tt, "stats-recap-"+itoa(w)+"-"+kind)
		}
		tap(t, tt, "Earlier")
		arrive(tt)
		shot(t, tt, "stats-recap-"+itoa(w)+"-last-year")
		tap(t, tt, "Overview")
		for _, label := range []string{"6 months", "This year", "All time"} {
			tap(t, tt, label)
			if !tt.HasText("Each day") {
				t.Errorf("at %d wide, %s has no day chart", w, label)
			}
			if w == 1600 || w == 800 {
				shot(t, tt, "stats-"+itoa(w)+"-"+label)
			}
		}
	}
}
