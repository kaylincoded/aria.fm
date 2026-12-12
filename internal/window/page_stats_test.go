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
	return []history.Play{
		play(pale, at(1, 21, 0), 100_000),
		play(pale, at(2, 21, 0), 100_000),
		play(pale, at(3, 21, 0), 100_000),
		play(afterlife, at(2, 21, 30), 247_000),
		play(afterlife, at(4, 9, 0), 247_000),
		play(pretend, at(40, 13, 0), 205_000),
		play(pretend, at(1, 13, 0), 12_000),
	}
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
	for fraction, want := range map[float64]string{0.18: "+18%", -0.06: "−6%", 0.004: "No change", -0.004: "No change", 3.3333: "+333%", 12: "+1,200%"} {
		if got, _ := statsChange(fraction); got != want {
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

// The page at the widths PORTING.md names, and its longer periods, for the
// eye (ARIA_SHOTS=<dir>). At each width it must lay out without a panic.
func TestStatsPageShots(t *testing.T) {
	for _, w := range []int{1600, 1100, 800, 622, 420} {
		s, tt, _ := newTestShell(t, w, 2300, false)
		s.nav.reset("stats")
		arrive(tt)
		shot(t, tt, "stats-"+itoa(w))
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
