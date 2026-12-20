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

// aria.fm-wl67.9. The tester's clock is the real one, so the plays are laid
// on the calendar from the running month back, never so many days ago:
//
//	the month before last   Pale Moonlight on the 11th and 12th (100 s each),
//	                        Just Pretend on the 10th (205 s): 3 plays, 405 s
//	last month              Pale Moonlight at 9 pm on the 1st, 2nd and 3rd
//	                        (100 s each), Afterlife twice on the 5th (247 s
//	                        each): 5 plays, 794 s (13 min), 2 tracks
//	this month              Pale Moonlight as the month began: 1 play, 100 s
//
// Last month against the one before: +96% listening, +67% plays; Afterlife
// and Holding Absence are new in it; Dayseeker leads both months.
func recapMonths(end time.Time) []history.Play {
	pale, afterlife, pretend := &fixtureListened[0], &fixtureListened[2], &fixtureListened[4]
	month := history.PeriodAt(history.Month, end, end.Location(), time.Monday)
	last := month.Prev()
	before := last.Prev()
	at := func(p history.Period, day, hour, min int) int64 {
		return time.Date(p.Start.Year(), p.Start.Month(), day, hour, min, 0, 0, end.Location()).UnixMilli()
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
		play(pretend, at(before, 10, 13, 0), 205_000),
		play(pale, at(before, 11, 21, 0), 100_000),
		play(pale, at(before, 12, 21, 0), 100_000),
		play(pale, at(last, 1, 21, 0), 100_000),
		play(pale, at(last, 2, 21, 0), 100_000),
		play(pale, at(last, 3, 21, 0), 100_000),
		play(afterlife, at(last, 5, 20, 0), 247_000),
		play(afterlife, at(last, 5, 20, 10), 247_000),
		play(pale, month.Start.UnixMilli(), 100_000),
	}
}

// recapShell opens the Recap of the running month, and returns that month.
func recapShell(t *testing.T, w int, plays func(end time.Time) []history.Play) (*Shell, *ui.Tester, *fixture, history.Period) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 2300, false)
	f := s.b.(*fixture)
	f.stats.plays = plays
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	tap(t, tt, "Recap")
	arrive(tt)
	tap(t, tt, "Month")
	arrive(tt)
	now := time.Now()
	return s, tt, f, history.PeriodAt(history.Month, now, now.Location(), time.Monday)
}

func earlier(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tap(t, tt, "Earlier")
	arrive(tt)
}

// recap returns the texts of the tab under its controls.
func recap(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	texts := tt.Texts()
	i, j := slices.Index(texts, "Later"), slices.Index(texts, "Nothing playing")
	if i < 0 || j < i {
		t.Fatalf("no Recap in %q", texts)
	}
	// The play button ends the controls, where the period has tracks.
	for i++; i < j && strings.HasPrefix(texts[i], "Play top "); i++ {
	}
	return texts[i:j]
}

func TestRecapOfAMonthThatIsOver(t *testing.T) {
	_, tt, _, month := recapShell(t, 1600, recapMonths)
	last := month.Prev()
	before := last.Prev()
	earlier(t, tt)
	name, was := last.Start.Format("January"), before.Start.Format("January")
	fifth := time.Date(last.Start.Year(), last.Start.Month(), 5, 12, 0, 0, 0, last.Start.Location())
	want := []string{
		// Its listening nearly doubled; the 5th had 494 s of the 794;
		// Dayseeker led the month before too.
		name + " was heavier than " + was + ": 13 minutes across 2 tracks, the most on " + fifth.Weekday().String() + "s, and Dayseeker again on top.",
		"MINUTES", "13", "+117% on " + was,
		"PLAYS", "5", "+67% on " + was,
		"TRACKS", "2", "1 for the first time",
		"ARTISTS", "2", "1 for the first time",
		"TOP ARTIST", "Dayseeker", "3 plays · 5 min",
		"TOP TRACK", "Pale Moonlight", "3 plays · 5 min",
		"TOP ALBUM", "Creature In The Black Night", "3 plays · 5 min",
		"Day by day · most on " + fifth.Format("Mon, Jan 2"),
		strings.ToUpper(last.Start.Format("Jan 2")), strings.ToUpper(last.End.Add(-12 * time.Hour).Format("Jan 2")),
		"New to you · 1 artist you had not played before", "Holding Absence",
	}
	if got := recap(t, tt); !inOrder(got, want) {
		t.Errorf("last month reads\n%q\nwant in order\n%q", got, want)
	}
	if !tt.HasText(last.Start.Format("January 2006")) {
		t.Errorf("the period is not named %s: %q", last.Start.Format("January 2006"), tt.Texts())
	}
	if _, ok := tt.Find("Play top 2"); !ok {
		t.Error("the month has two tracks to play, and no button for them")
	}
	// The card the owner cut, and what it held.
	for _, text := range tt.Texts() {
		for _, cut := range []string{"Only aria.fm knows", "Finished", "Skipped", "Longest sitting", "Played from"} {
			if strings.Contains(text, cut) {
				t.Errorf("the page reads %q", text)
			}
		}
	}
}

// The running month is not called heavier or lighter, and is set against
// as much of the month before as has passed of it.
func TestRecapOfTheMonthThatIsRunning(t *testing.T) {
	_, tt, _, month := recapShell(t, 1600, recapMonths)
	name := month.Start.Format("January")
	lead := name + " so far: 1 minute across 1 track, the most on " + month.Start.Weekday().String() + "s, and Dayseeker again on top."
	if got := recap(t, tt); len(got) == 0 || got[0] != lead {
		t.Errorf("this month begins %q, want %q", got, lead)
	}
	// One play against the Pale Moonlights of last month's first days:
	// the same listening on its first three days, and less from then on.
	// 1 minute against 1 on the 1st, 3 by the 2nd, 5 by the 3rd, and 13
	// once the 5th is in.
	now := time.Now()
	moved := " vs this point in " + month.Prev().Start.Format("January")
	want := "−92%" + moved
	switch now.Day() {
	case 1:
		want = "PLAYS"
	case 2:
		want = "−67%" + moved
	case 3, 4:
		want = "−80%" + moved
	}
	if got := after(t, tt, "MINUTES", 2); got[0] != "1" || got[1] != want {
		t.Errorf("on day %d the minutes read %q, want %q after them", now.Day(), got, want)
	}
	// Nothing was new this month: no first times, no new artists.
	if got := after(t, tt, "TRACKS", 2); got[0] != "1" || got[1] != "ARTISTS" {
		t.Errorf("tracks: %q", got)
	}
	if tt.HasText("New to you") {
		t.Error("nothing was new this month, and the page lists new artists")
	}
	// Nothing comes after the running month: Later does nothing there,
	// so one step back from it is still last month.
	_ = tt.Click("Later")
	arrive(tt)
	if !tt.HasText(month.Start.Format("January 2006")) {
		t.Errorf("Later left the running month: %q", tt.Texts())
	}
	earlier(t, tt)
	if !tt.HasText(month.Prev().Start.Format("January 2006")) {
		t.Errorf("after Later on the running month, Earlier shows %q", tt.Texts())
	}
}

func TestRecapStepsBackToItsFirstPeriodAndNoFurther(t *testing.T) {
	_, tt, _, month := recapShell(t, 1600, recapMonths)
	first := month.Prev().Prev()
	earlier(t, tt)
	earlier(t, tt)
	lead := first.Start.Format("January") + ": 6 minutes across 2 tracks"
	if got := recap(t, tt); len(got) == 0 || !strings.HasPrefix(got[0], lead) {
		t.Errorf("the month before last begins %q, want %q", got, lead)
	}
	// It has nothing before it to have moved against.
	if got := after(t, tt, "MINUTES", 2); got[0] != "6" || got[1] != "PLAYS" {
		t.Errorf("minutes: %q", got)
	}
	// The oldest play is in it: there is no month to step back to.
	if err := tt.Click("Earlier"); err == nil {
		arrive(tt)
	}
	if !tt.HasText(first.Start.Format("January 2006")) {
		t.Errorf("Earlier went past the first month: %q", tt.Texts())
	}
	// Later comes back, a month at a time.
	tap(t, tt, "Later")
	arrive(tt)
	if !tt.HasText(month.Prev().Start.Format("January 2006")) {
		t.Errorf("Later from the first month shows %q", tt.Texts())
	}
	// Another length starts over at the running period.
	tap(t, tt, "Year")
	arrive(tt)
	texts := recap(t, tt)
	if !tt.HasText(time.Now().Format("2006")) || !slices.ContainsFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Month by month · most in ") }) ||
		!inOrder(texts, []string{"JAN", "DEC"}) || !strings.HasPrefix(texts[0], time.Now().Format("2006")+" so far: ") {
		t.Errorf("the year reads %q", texts)
	}
}

// A week runs Monday to Sunday, as the Overview's weekdays do.
func TestRecapWeeksBeginOnMonday(t *testing.T) {
	_, tt, _, _ := recapShell(t, 1600, fixturePlays)
	tap(t, tt, "Week")
	arrive(tt)
	now := time.Now()
	week := history.PeriodAt(history.Week, now, now.Location(), time.Monday)
	if name := statsPeriodName(week, true); !tt.HasText(name) || week.Start.Weekday() != time.Monday {
		t.Errorf("the running week is not named %q: %q", name, tt.Texts())
	}
	if texts := recap(t, tt); tt.HasText("MINUTES") && !inOrder(texts, []string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}) {
		t.Errorf("the week's days read %q", texts)
	}
}

// The play button is as wide for 2 tracks as for the canned listener's
// many: what stands beside it does not move when the period changes.
func TestThePlayButtonKeepsItsWidth(t *testing.T) {
	button := func(plays func(time.Time) []history.Play) (string, ui.Rect) {
		t.Helper()
		_, tt, _ := statsShell(t, 1600, plays)
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "Play top ") {
				r, _ := tt.Find(text)
				return text, r
			}
		}
		t.Fatalf("no play button in %q", tt.Texts())
		return "", ui.Rect{}
	}
	few, two := button(statsWeek)
	many, more := button(fixturePlays)
	if few != "Play top 2" || len(many) <= len(few) {
		t.Fatalf("the buttons read %q and %q, want 2 tracks and ten or more", few, many)
	}
	if two.W != more.W || two.X != more.X {
		t.Errorf("%s is at %+v and %s at %+v", few, two, many, more)
	}
}

func TestTheRecapsTopsOpenAndPlay(t *testing.T) {
	s, tt, f, _ := recapShell(t, 1600, recapMonths)
	earlier(t, tt)
	pale, afterlife := fixtureListened[0], fixtureListened[2]
	tap(t, tt, "Top track: Pale Moonlight")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, []string{pale.URI, afterlife.URI}) || req.OffsetURI != pale.URI {
		t.Errorf("the top track asked for %+v, want the month's tracks from Pale Moonlight", req)
	}
	tap(t, tt, "Play top 2")
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, []string{pale.URI, afterlife.URI}) || req.OffsetURI != "" {
		t.Errorf("the button asked for %+v, want the month's tracks from the top", req)
	}
	tap(t, tt, "Top artist: Dayseeker")
	arrive(tt)
	// The artist opens its page in Stats (aria.fm-zb1b).
	if r := s.nav.current(); r.kind != "stats-artist" || r.id != pale.Artists[0].URI {
		t.Errorf("the top artist opened %+v", r)
	}
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	tap(t, tt, "Top album: Creature In The Black Night")
	arrive(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != pale.Album.ID {
		t.Errorf("the top album opened %+v", r)
	}
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	// Stats came back on the Recap it was left on, and a new artist opens
	// its page as well.
	tap(t, tt, "Holding Absence")
	arrive(tt)
	if r := s.nav.current(); r.kind != "stats-artist" || r.id != afterlife.Artists[0].URI {
		t.Errorf("the new artist opened %+v", r)
	}
}

func TestRecapOfAPeriodWithNothingInIt(t *testing.T) {
	_, tt, _, month := recapShell(t, 1600, func(end time.Time) []history.Play {
		plays := statsWeek(end)[:1]
		plays[0].PlayedAtMs = end.AddDate(-2, 0, 0).UnixMilli()
		return plays
	})
	if !tt.HasText("Nothing played in "+month.Start.Format("January 2006")+".") || !tt.HasText("Earlier months may have more.") {
		t.Errorf("a month of nothing reads %q", recap(t, tt))
	}
	if tt.HasText("MINUTES") || tt.HasText("Play top 1") {
		t.Error("a month of nothing has totals or a play button")
	}
	tap(t, tt, "Week")
	arrive(tt)
	if !tt.HasText("Nothing played this week.") || !tt.HasText("Earlier weeks may have more.") {
		t.Errorf("a week of nothing reads %q", recap(t, tt))
	}
	earlier(t, tt)
	if !tt.HasText("Nothing played that week.") {
		t.Errorf("the week before reads %q", recap(t, tt))
	}
}

func TestRecapBeforeAnythingIsPlayed(t *testing.T) {
	_, tt, _, _ := recapShell(t, 1600, func(time.Time) []history.Play { return nil })
	if !tt.HasText("Nothing here yet.") || !tt.HasText("Play a song and it appears when it ends.") || tt.HasText("Nothing played in") {
		t.Errorf("an empty history's Recap reads %q", tt.Texts())
	}
	// With nothing played there is no period to step back to.
	if err := tt.Click("Earlier"); err == nil {
		arrive(tt)
	}
	if now := time.Now(); !tt.HasText(now.Format("January 2006")) {
		t.Errorf("Earlier left the running month of an empty history: %q", tt.Texts())
	}
}

func TestRecapThatCannotBeRead(t *testing.T) {
	s, tt, _ := newTestShell(t, 1600, 1200, false)
	s.b.(*fixture).statsErr = errors.New("disk I/O error")
	tap(t, tt, "Stats")
	tap(t, tt, "Recap")
	arrive(tt)
	if !tt.HasText("Couldn't read your listening history") {
		t.Errorf("a failed read shows %q", tt.Texts())
	}
}

// The Recap's totals are one height whatever the period, as the Overview's
// are, and its controls do not move as the period's name changes.
func TestTheRecapHoldsStill(t *testing.T) {
	for _, w := range []int{1600, 1265, 900, 420} {
		for _, plays := range []func(time.Time) []history.Play{recapMonths, fixturePlays} {
			_, tt, _, _ := recapShell(t, w, plays)
			// The totals' height, where the period has any, and where
			// the two steps stand.
			at := func() (band float32, steps [2]ui.Rect) {
				t.Helper()
				var ok, ok2 bool
				if steps[0], ok = tt.Find("Earlier"); !ok {
					t.Fatalf("at %d the Recap has no stepper: %q", w, tt.Texts())
				}
				steps[1], _ = tt.Find("Later")
				top, ok := tt.Find("MINUTES")
				next, ok2 := tt.Find("TOP ARTIST")
				if ok && ok2 {
					band = next.Y - top.Y
				}
				return band, steps
			}
			band, steps := at()
			if band == 0 {
				t.Fatalf("at %d the running month has no totals: %q", w, tt.Texts())
			}
			for _, step := range []string{"Earlier", "Earlier", "Later", "Year", "Week", "Earlier", "Month"} {
				if err := tt.Click(step); err != nil {
					continue // the first period has no Earlier
				}
				arrive(tt)
				b, st := at()
				// A period with nothing in it has no totals to measure.
				if (b != 0 && b != band) || st != steps {
					t.Errorf("at %d wide, after %s: the totals are %v tall and the steps at %v; were %v and %v", w, step, b, st, band, steps)
				}
			}
		}
	}
}

func TestRecapWords(t *testing.T) {
	zone := time.FixedZone("test", -5*3600)
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, zone) }
	period := func(kind history.PeriodKind, t time.Time) history.Period {
		return history.PeriodAt(kind, t, zone, time.Monday)
	}
	for _, c := range []struct {
		p           history.Period
		long, short string
	}{
		{period(history.Week, at(2026, 12, 2)), "Nov 30 – Dec 6, 2026", "Nov 30 – Dec 6"},
		{period(history.Week, at(2026, 12, 9)), "Dec 7 – 13, 2026", "Dec 7 – 13"},
		{period(history.Week, at(2026, 12, 30)), "Dec 28, 2026 – Jan 3, 2027", "Dec 28 – Jan 3"},
		{period(history.Month, at(2026, 11, 9)), "November 2026", "November"},
		{period(history.Year, at(2026, 11, 9)), "2026", "2026"},
	} {
		if long, short := statsPeriodName(c.p, true), statsPeriodName(c.p, false); long != c.long || short != c.short {
			t.Errorf("%q and %q, want %q and %q", long, short, c.long, c.short)
		}
	}

	week, month, year := period(history.Week, at(2026, 12, 9)), period(history.Month, at(2026, 11, 9)), period(history.Year, at(2026, 11, 9))
	over, running := &history.Recap{}, &history.Recap{Running: true}
	for _, c := range []struct {
		r    *history.Recap
		p    history.Period
		want string
	}{
		{over, week, " on the week before"}, {running, week, " vs this point last week"},
		{over, month, " on October"}, {running, month, " vs this point in October"},
		{over, year, " on 2025"}, {running, year, " vs this point in 2025"},
	} {
		if got := statsBefore(c.r, c.p); got != c.want {
			t.Errorf("before %q, want %q", got, c.want)
		}
	}
	for _, c := range []struct {
		r    *history.Recap
		p    history.Period
		want string
	}{
		{running, week, "Nothing played this week."}, {over, week, "Nothing played that week."},
		{over, month, "Nothing played in November 2026."}, {running, year, "Nothing played in 2026."},
	} {
		if got := statsQuiet(c.r, c.p); got != c.want {
			t.Errorf("quiet %q, want %q", got, c.want)
		}
	}

	for ms, want := range map[int64]string{
		59_000: "less than a minute", 60_000: "1 minute", 42 * 60_000: "42 minutes", 3_600_000: "1 hour",
		2 * 3_600_000: "2 hours", 3_660_000: "1 hour 1 minute", 582 * 60_000: "9 hours 42 minutes",
		600 * 60_000: "10 hours", 2_460 * 60_000: "41 hours", 24_750 * 60_000: "413 hours",
	} {
		if got := statsSpoken(ms); got != want {
			t.Errorf("%d ms is spoken %q, want %q", ms, got, want)
		}
	}

	var days [7]history.Stat
	if _, ok := statsBusiest(days); ok {
		t.Error("a week of nothing has a busiest day")
	}
	days[time.Saturday].Ms, days[time.Tuesday].Ms = 900, 400
	if day, ok := statsBusiest(days); !ok || day != time.Saturday {
		t.Errorf("busiest %v (%v), want Saturday", day, ok)
	}
	days[time.Tuesday].Ms = 900
	if _, ok := statsBusiest(days); ok {
		t.Error("two days share the most, and one is named")
	}
}

func TestRecapLead(t *testing.T) {
	zone := time.FixedZone("test", -5*3600)
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, zone) }
	week := history.PeriodAt(history.Week, at(2026, 12, 2), zone, time.Monday)
	month := history.PeriodAt(history.Month, at(2026, 11, 9), zone, time.Monday)
	year := history.PeriodAt(history.Year, at(2026, 11, 9), zone, time.Monday)
	day := history.Artist{Ref: "artist:d", Name: "Dayseeker"}
	top := func(a history.Artist) []history.TopItem { return []history.TopItem{{Ref: a.Ref, Name: a.Name}} }
	recap := func(ms, before int64, tracks int, mod func(r *history.Recap)) *history.Recap {
		r := &history.Recap{}
		r.Totals.Ms, r.Totals.Tracks, r.Previous.Ms = ms, tracks, before
		r.Dates.Weekdays[time.Saturday].Ms = ms
		r.Artists = top(day)
		if mod != nil {
			mod(r)
		}
		return r
	}
	const min = 60_000
	for _, c := range []struct {
		name string
		r    *history.Recap
		p    history.Period
		want string
	}{
		{"a heavier week", recap(582*min, 500*min, 143, func(r *history.Recap) { r.PreviousArtists = top(day) }), week,
			"A heavier week than the one before: 9 hours 42 minutes across 143 tracks, the most on Saturday, and Dayseeker again on top."},
		{"a lighter week", recap(400*min, 500*min, 90, nil), week,
			"A lighter week than the one before: 6 hours 40 minutes across 90 tracks, the most on Saturday, and Dayseeker on top."},
		{"a week within a tenth of the one before", recap(540*min, 500*min, 90, nil), week,
			"Nov 30 – Dec 6: 9 hours across 90 tracks, the most on Saturday, and Dayseeker on top."},
		{"exactly a tenth more", recap(550*min, 500*min, 90, nil), week,
			"A heavier week than the one before: 9 hours 10 minutes across 90 tracks, the most on Saturday, and Dayseeker on top."},
		{"a week after nothing", recap(60*min, 0, 1, nil), week,
			"Nov 30 – Dec 6: 1 hour across 1 track, the most on Saturday, and Dayseeker on top."},
		{"the running week is not compared", recap(582*min, 100*min, 143, func(r *history.Recap) { r.Running = true }), week,
			"This week so far: 9 hours 42 minutes across 143 tracks, the most on Saturday, and Dayseeker on top."},
		{"a heavier month", recap(2460*min, 2000*min, 418, nil), month,
			"November was heavier than October: 41 hours across 418 tracks, the most on Saturdays, and Dayseeker on top."},
		{"a lighter year", recap(24_720*min, 30_000*min, 1930, nil), year,
			"2026 was lighter than 2025: 412 hours across 1,930 tracks, the most on Saturdays, and Dayseeker on top."},
		{"the running year", recap(24_720*min, 30_000*min, 1930, func(r *history.Recap) { r.Running = true }), year,
			"2026 so far: 412 hours across 1,930 tracks, the most on Saturdays, and Dayseeker on top."},
		{"another artist led before", recap(540*min, 500*min, 90, func(r *history.Recap) {
			r.PreviousArtists = top(history.Artist{Ref: "artist:s", Name: "Dayseeker"})
		}), month, "November: 9 hours across 90 tracks, the most on Saturdays, and Dayseeker on top."},
		{"the same artist known by name alone", recap(540*min, 500*min, 90, func(r *history.Recap) {
			r.Artists, r.PreviousArtists = top(history.Artist{Name: "C"}), top(history.Artist{Name: "C"})
		}), month, "November: 9 hours across 90 tracks, the most on Saturdays, and C again on top."},
		{"two days share the most, and no artist is known", recap(540*min, 500*min, 90, func(r *history.Recap) {
			r.Dates.Weekdays[time.Sunday].Ms, r.Artists = r.Totals.Ms, nil
		}), month, "November: 9 hours across 90 tracks."},
	} {
		if got := statsLead(c.r, c.p); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// manyNew is seventeen artists heard for the first time as this month
// began, one play each.
func manyNew(end time.Time) []history.Play {
	month := history.PeriodAt(history.Month, end, end.Location(), time.Monday)
	var plays []history.Play
	for i := range 17 {
		plays = append(plays, history.Play{
			Source: history.SourceApp, Provider: "fixture", PlayedAtMs: month.Start.Add(time.Duration(i) * time.Minute).UnixMilli(),
			MsPlayed: 60_000, DurationMs: 180_000,
			TrackRef: "fixture:track:new-" + itoa(i), TrackName: "Song " + itoa(i),
			AlbumRef: "fixture:album:new-" + itoa(i), AlbumName: "Album " + itoa(i),
			Artists: []history.Artist{{Ref: "fixture:artist:new-" + itoa(i), Name: "Newcomer " + itoa(i)}},
		})
	}
	return plays
}

// New to you, wide: the pictures are small enough that a row and its
// names show in a window's height, and the artists past the first row
// are a "Show all" away, in place (aria.fm-9y11: at 1689 wide six
// pictures 240 across pushed the names below the fold, and 11 of 17 new
// artists had no way to be seen).
func TestNewToYouFitsAndShowsAll(t *testing.T) {
	_, tt, _, _ := recapShell(t, 1689, manyNew)
	shot(t, tt, "recap-new-to-you")
	names := func() int {
		n := 0
		for i := range 17 {
			if tt.HasText("Newcomer " + itoa(i)) {
				n++
			}
		}
		return n
	}
	first := names()
	if first < 8 || first >= 17 {
		t.Fatalf("the first row names %d of 17 new artists at 1689 wide, want 8 or more and not all", first)
	}
	// The first, newest, is also the top artist: its card in New to you
	// is the last element of that name, as wide as its column.
	var pic ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == "Newcomer 16" {
			pic = a.Bounds
		}
	}
	if pic.W == 0 || pic.W > 175 {
		t.Errorf("a picture is %v wide at 1689, want at most 175", pic.W)
	}
	if !tt.HasText("Show all 17") {
		t.Fatalf("no Show all for 17 new artists: %q", tt.Texts())
	}
	tap(t, tt, "Show all 17 new artists")
	arrive(tt)
	if got := names(); got != 17 {
		t.Errorf("Show all names %d of 17", got)
	}
	shot(t, tt, "recap-new-to-you-all")
	tap(t, tt, "Show less")
	arrive(tt)
	if got := names(); got != first {
		t.Errorf("Show less names %d, want the first row's %d", got, first)
	}
}
