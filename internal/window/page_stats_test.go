package window

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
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
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	return tt
}

// arrive lets what was asked for land and the motion after it finish.
func arrive(tt *ui.Tester) {
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
}

// scrollToEnd scrolls a list to its end with the wheel, at the middle of
// the window, as ScrollToEnd on v0.11's list state did. A 1.0 list reads on
// (EndReached) only as the user scrolls, not as the app does, so the test
// scrolls as the user would (aria.fm-gt8g).
func scrollToEnd(tt *ui.Tester, sc *ui.ScrollState) {
	b := tt.Image().Bounds()
	at := ui.Point{X: float32(b.Dx()) / 2, Y: float32(b.Dy()) * 2 / 3}
	for range 20 {
		left := sc.MaxY() - sc.Y()
		if left <= 0 {
			return
		}
		tt.Wheel(at, 0, left+40, true, 0)
	}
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
	if s.nav.primary() != "stats" || s.nav.inside() { // its top; a way Back is history (aria.fm-hjy1)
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
	// 13 minutes against 3, 5 plays against 1, 2 of each against 1. The
	// hero says against what; the four small tiles give the pill alone
	// (aria.fm-wl67.28).
	if got := after(t, tt, "MINUTES", 3); got[1] != "+333%" || got[2] != "vs the 4 weeks before" {
		t.Errorf("minutes moved %q, want +333%% vs the 4 weeks before", got)
	}
	for label, want := range map[string]string{"PLAYS": "+400%", "TRACKS": "+100%"} {
		if got := after(t, tt, label, 2)[1]; got != want {
			t.Errorf("%s moved %q, want %q", label, got, want)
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
	if got := after(t, tt, "PLAYS", 2); got[0] != "5" || got[1] != "+150%" {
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
// however wide the window: what follows them never shifts, and no tile
// moves, through every period and both rankings (aria.fm-wl67.20,
// aria.fm-wl67.28).
func TestTheTotalsKeepTheirHeight(t *testing.T) {
	labels := []string{"MINUTES", "PLAYS", "TRACKS", "ARTISTS", "ALBUMS", "Top artists"}
	for _, w := range []int{1600, 1280, 1100, 900, 700, 420} {
		for _, plays := range []func(time.Time) []history.Play{statsWeek, statsEven, statsDrop, fixturePlays} {
			s, tt, _ := newTestShell(t, w, 2300, false)
			s.b.(*fixture).stats.plays = plays
			poke(s, func() { s.nav.reset("stats") })
			arrive(tt)
			place := func() []ui.Rect {
				t.Helper()
				var at []ui.Rect
				for _, label := range labels {
					r, ok := tt.Find(label)
					if !ok {
						t.Fatalf("at %d the page has no %s: %q", w, label, tt.Texts())
					}
					// Each tile's place, and how far below the band the page
					// goes on.
					at = append(at, ui.Rect{X: r.X, Y: r.Y})
				}
				return at
			}
			want := place()
			check := func(what string) {
				t.Helper()
				if got := place(); !reflect.DeepEqual(got, want) {
					t.Errorf("at %d wide, %s: the totals stand at %v, and stood at %v", w, what, got, want)
				}
			}
			for _, period := range []string{"6 months", "This year", "All time", "4 weeks"} {
				tap(t, tt, period)
				check(period)
				tap(t, tt, "Time")
				check(period + " by time")
				tap(t, tt, "Plays")
			}
			poke(s, func() {
				s.statsView.custom, s.statsView.from, s.statsView.to = true, ago(60), ago(3)
				s.statsView.rev++
			})
			arrive(tt)
			check("a custom period")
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
// In one row they are six columns, Minutes taking two (aria.fm-wl67.28).
func TestTheTotalsStandInOneRowWhereTheyFit(t *testing.T) {
	across := func(w int, mode string) bool {
		t.Helper()
		s, tt, _ := newTestShell(t, w, 2300, false)
		poke(s, func() { s.sidebarMode = mode })
		poke(s, func() { s.nav.reset("stats") })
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
		one  bool
	}{
		{1600, "expanded", true}, {1280, "expanded", true}, {1100, "expanded", false}, {1100, "rail", true}, {900, "expanded", false}, {700, "rail", false},
	} {
		if got := across(at.w, at.mode); got != at.one {
			t.Errorf("at %d wide, sidebar %s: one row is %v, want %v", at.w, at.mode, got, at.one)
		}
	}
}

// The hero is two columns of six and the gap between them: the step from
// its tile to the next is twice the step between two small ones.
func TestTheMinutesTileIsTwoColumnsWide(t *testing.T) {
	for _, w := range []int{1920, 1600, 1280} {
		tt := statsAt(t, w, statsWeek)
		var x []float32
		var y float32
		for i, label := range []string{"MINUTES", "PLAYS", "TRACKS", "ARTISTS", "ALBUMS"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("at %d: no %s in %q", w, label, tt.Texts())
			}
			if i > 0 && r.Y != y {
				t.Fatalf("at %d wide, %s stands at %v, MINUTES at %v: not one row", w, label, r.Y, y)
			}
			x, y = append(x, r.X), r.Y
		}
		hero, small := x[1]-x[0], x[2]-x[1]
		if d := hero - 2*small; d < -1 || d > 1 {
			t.Errorf("at %d wide, the hero's step is %v and a small tile's %v: want twice", w, hero, small)
		}
		for i := 3; i < 5; i++ {
			if d := x[i] - x[i-1] - small; d < -1 || d > 1 {
				t.Errorf("at %d wide, the small tiles step %v then %v", w, small, x[i]-x[i-1])
			}
		}
	}
}

// Below one row the tiles stand one, two and two: Minutes the width of the
// page, the other four two by two, every row complete (aria.fm-wl67.28).
func TestNarrowTotalsStandOneTwoTwo(t *testing.T) {
	for _, w := range []int{1100, 900, 700, 420} {
		tt := statsAt(t, w, statsWeek)
		at := map[string]ui.Rect{}
		for _, label := range []string{"MINUTES", "PLAYS", "TRACKS", "ARTISTS", "ALBUMS"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("at %d: no %s in %q", w, label, tt.Texts())
			}
			at[label] = r
		}
		m, p, tr, a, al := at["MINUTES"], at["PLAYS"], at["TRACKS"], at["ARTISTS"], at["ALBUMS"]
		if !(m.Y < p.Y && p.Y == tr.Y && tr.Y < a.Y && a.Y == al.Y) {
			t.Errorf("at %d wide, the rows stand at %v %v %v %v %v: want 1, 2, 2", w, m.Y, p.Y, tr.Y, a.Y, al.Y)
		}
		if !(m.X == p.X && p.X == a.X && tr.X == al.X && tr.X > p.X) {
			t.Errorf("at %d wide, the columns begin at %v %v %v %v %v", w, m.X, p.X, tr.X, a.X, al.X)
		}
	}
}

func TestStatsFit(t *testing.T) {
	// A text 3 wide for each pixel of its size.
	wide := func(px float32) float32 { return 3 * px }
	for room, want := range map[float32]float32{200: 36, 108: 36, 107: 30, 90: 30, 80: 24, 60: 20, 48: 16, 10: 16} {
		if got := statsFit(room, 36, wide); got != want {
			t.Errorf("in %v: size %v, want %v", room, got, want)
		}
	}
	// The hero starts at 56 and the small tiles at 40 (aria.fm-wl67.28).
	for room, want := range map[float32]float32{200: 56, 168: 56, 167: 48, 120: 40, 10: 16} {
		if got := statsFit(room, 56, wide); got != want {
			t.Errorf("hero in %v: size %v, want %v", room, got, want)
		}
	}
	if got := statsFit(500, 40, wide); got != 40 {
		t.Errorf("a small tile with room to spare: size %v, want 40", got)
	}
}

// Only the hero in a single row spells its change out; the small tiles,
// and the hero where the page is narrow, give the pill alone and say the
// rest when pointed at (aria.fm-wl67.28).
func TestNarrowTotalsGiveTheChangeAlone(t *testing.T) {
	tt := statsAt(t, 1600, statsWeek)
	if got := after(t, tt, "MINUTES", 3); got[1] != "+333%" || got[2] != "vs the 4 weeks before" {
		t.Errorf("wide, minutes: %q", got)
	}
	tip := func(tt *ui.Tester, word, want string) {
		t.Helper()
		if tt.HasText(want) {
			t.Fatalf("%q is on the page before %s is pointed at", want, word)
		}
		r, ok := tt.Find(word)
		if !ok {
			t.Fatalf("no %s in %q", word, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		settle(tt)
		tt.Advance(3 * time.Second)
		settle(tt)
		if !tt.HasText(want) {
			t.Errorf("pointing at %s says nothing of %q: %q", word, want, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: 1, Y: 1})
		arrive(tt)
	}
	tip(tt, "+100%", "+100% vs the 4 weeks before")
	tt = statsAt(t, 420, statsWeek)
	if got := after(t, tt, "MINUTES", 3); got[1] != "+333%" || got[2] != "PLAYS" {
		t.Errorf("narrow, minutes: %q", got)
	}
	tip(tt, "+333%", "+333% vs the 4 weeks before")
}

// statsDrop is statsWeek after a busier month: eight more plays of Pale
// Moonlight, 30 to 37 days ago, make the four weeks before 9 plays and
// 16 minutes against the last four's 5 and 13, and as many tracks.
func statsDrop(end time.Time) []history.Play {
	plays := statsWeek(end)
	for i := range 8 {
		old := plays[0]
		old.PlayedAtMs -= int64(29+i) * 24 * time.Hour.Milliseconds()
		plays = append(plays, old)
	}
	return plays
}

// pillAt is where a change's pill begins, and the middle of its line: the
// pill is its text and 8 either side.
func pillAt(t *testing.T, tt *ui.Tester, word string) (left, mid float32) {
	t.Helper()
	r, ok := tt.Find(word)
	if !ok {
		t.Fatalf("no %s in %q", word, tt.Texts())
	}
	return r.X - 8, r.Y + r.H/2
}

// inkNear reports whether a pixel near ink is in the row y from x0 to x1.
func inkNear(tt *ui.Tester, x0, x1, y float32, ink style.Color) bool {
	img := tt.Image()
	for x := int(x0); x < int(x1); x++ {
		for dy := -3; dy <= 3; dy++ {
			if near(img.RGBAAt(x, int(y)+dy), ink) {
				return true
			}
		}
	}
	return false
}

// A rise is the Positive pair and a fall the Negative pair, read from the
// theme: the arrow in the ink, 6 to the left of the pill and outside it,
// the pill filled with the tint (aria.fm-wl67.28).
func TestTheChangePillsTakeTheThemesColors(t *testing.T) {
	for _, c := range []struct {
		plays      func(time.Time) []history.Play
		word, tile string
		negative   bool
	}{
		{statsWeek, "+400%", "PLAYS", false},
		{statsDrop, "−44%", "PLAYS", true},
	} {
		s, tt, _ := newTestShell(t, 1600, 2300, false)
		s.b.(*fixture).stats.plays = c.plays
		poke(s, func() { s.nav.reset("stats") })
		arrive(tt)
		if got := after(t, tt, c.tile, 2)[1]; got != c.word {
			t.Fatalf("%s moved %q, want %q", c.tile, got, c.word)
		}
		check := func(what string) {
			t.Helper()
			ink, tint := s.k.Positive, s.k.PositiveTint
			if c.negative {
				ink, tint = s.k.Negative, s.k.NegativeTint
			}
			left, mid := pillAt(t, tt, c.word)
			if got := tt.Image().RGBAAt(int(left+3), int(mid)); !near(got, over(tint, s.k.Card)) {
				t.Errorf("%s, %s: the pill is filled %v, want the tint %v over the card", what, c.word, got, over(tint, s.k.Card))
			}
			// The 6 between the arrow and the pill is the card's.
			if got := tt.Image().RGBAAt(int(left-3), int(mid)); !near(got, s.k.Card) {
				t.Errorf("%s, %s: between the arrow and the pill is %v, want the card %v", what, c.word, got, s.k.Card)
			}
			if !inkNear(tt, left-6-14, left-6, mid, ink) {
				t.Errorf("%s, %s: no arrow in %v in the 14 left of the pill", what, c.word, ink)
			}
			if inkNear(tt, left, left+8, mid, ink) {
				t.Errorf("%s, %s: the arrow is inside the pill", what, c.word)
			}
		}
		check("the theme's colors")
		// Another theme's pair is drawn as it is given.
		poke(s, func() { s.k.Positive, s.k.PositiveTint = style.Hex("#3b82f6"), style.RGBA(59, 130, 246, 0.2) })
		poke(s, func() { s.k.Negative, s.k.NegativeTint = style.Hex("#eab308"), style.RGBA(234, 179, 8, 0.2) })
		tt.Frame()
		arrive(tt)
		check("colors set on the tokens")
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
	twoDaysAgo := time.Now().AddDate(0, 0, -2).Weekday().String()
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
	again := statsWeek(time.Now())[0]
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

// A play recorded while the Overview is open is counted there, without
// leaving the page (aria.fm-wl67.26).
func TestAPlayRecordedWhileStatsIsOpenIsCounted(t *testing.T) {
	s, tt, f := statsShell(t, 1600, statsWeek)
	if got := after(t, tt, "PLAYS", 1)[0]; got != "5" {
		t.Fatalf("plays read %q", got)
	}
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	again := statsWeek(time.Now())[0]
	again.PlayedAtMs += 5 * 60_000
	if ok, err := log.Record(again); err != nil || !ok {
		t.Fatalf("recording another play: %v, %v", ok, err)
	}
	arrive(tt)
	if got := after(t, tt, "PLAYS", 1)[0]; got != "5" {
		t.Fatalf("the page read the log with nothing said: %q", got)
	}
	e := &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
	e.Emit(app.PlayRecorded{})
	arrive(tt)
	if got := after(t, tt, "PLAYS", 1)[0]; got != "6" {
		t.Errorf("after the play was recorded the plays read %q, want 6", got)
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
// filter and the player bar.
func feed(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	return section(t, tt, "Filter history", "Nothing playing")
}

// daysAgo names the day n days before the tester's today as a heading does.
func daysAgo(tt *ui.Tester, n int) string {
	return statsDayName(time.Now().AddDate(0, 0, -n).Format(time.DateOnly), time.Now())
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
	// A row's name is there three times: as its label, as its title
	// link's (aria.fm-0hrx.31) and as its text. 1.0's Texts leaves out a
	// label that says no more than the texts inside it, as the title
	// link's does, so it reads the name twice; the access tree folds the
	// link into the row's button too. That the title is a link of its own
	// is TestARecentsRowsTitleAndArtistsAreLinks's to show, by clicking it
	// (aria.fm-gt8g).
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

func TestRecentsFilterNarrowsThePlaysNotTheirDays(t *testing.T) {
	_, tt, _ := recentsShell(t, statsWeek)
	if err := tt.Click("Filter history"); err != nil {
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
	scrollToEnd(tt, st.recents.scroll)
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
		poke(s, func() { s.nav.reset("stats") })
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
			if w == 1600 || w == 800 || label == "6 months" {
				shot(t, tt, "stats-"+itoa(w)+"-"+label)
			}
		}
		// A day of the calendar with something played on it, as a page.
		texts := tt.Texts()
		i := slices.IndexFunc(texts, func(text string) bool {
			return strings.Contains(text, ", ") && strings.HasSuffix(text, " min") && !strings.HasSuffix(text, " · 0 min")
		})
		if i < 0 {
			t.Fatalf("at %d wide, no day was played: %q", w, texts)
		}
		// Stacked on a narrow window, the calendar is past the fold. The
		// pointer is moved there first, as a wheel's pointer always is:
		// 1.0's Tester.Wheel sends the scroll alone, where v0.11's took
		// its point as the pointer's, so the shot lost the hovered row and
		// the scroll bar the pointer shows (aria.fm-gt8g.27).
		tt.MoveTo(ui.Point{X: float32(w) / 2, Y: 1000})
		for range 6 {
			tt.Wheel(ui.Point{X: float32(w) / 2, Y: 1000}, 0, 600, true, 0)
			arrive(tt)
		}
		shot(t, tt, "stats-foot-"+itoa(w))
		tap(t, tt, texts[i])
		if !tt.HasText("Play the day") {
			t.Errorf("at %d wide, the day's page has nothing to play: %q", w, tt.Texts())
		}
		shot(t, tt, "stats-day-"+itoa(w))
	}
}

// The Overview's totals beside the approved mock's boards, at the widths
// they were drawn for, with a rise, a fall, no change and no period before
// (ARIA_SHOTS=<dir>; aria.fm-wl67.28).
func TestStatsTotalsShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		for name, plays := range map[string]func(time.Time) []history.Play{"rise": statsWeek, "drop": statsDrop, "even": statsEven} {
			tt := statsAt(t, w, plays)
			if !tt.HasText("MINUTES") {
				t.Fatalf("at %d, %s: no totals in %q", w, name, tt.Texts())
			}
			shot(t, tt, "totals-"+itoa(w)+"-"+name)
			if name == "rise" {
				tap(t, tt, "All time")
				shot(t, tt, "totals-"+itoa(w)+"-no-previous")
			}
		}
		// A year of the canned listener: numbers in the thousands.
		tt := statsAt(t, w, fixturePlays)
		tap(t, tt, "This year")
		shot(t, tt, "totals-"+itoa(w)+"-year")
	}
}

// A Recents row's title and each of its artists are links of their own, as
// on every other track row: the title opens its album on the track, each
// artist opens theirs, and the row around them still plays on a click
// (aria.fm-0hrx.31). The row was one button, and a click anywhere on it
// played.
func TestARecentsRowsTitleAndArtistsAreLinks(t *testing.T) {
	const guest = "Guest Singer"
	withGuest := func(end time.Time) []history.Play {
		plays := statsWeek(end)
		// The newest play, Pale Moonlight yesterday, is by two artists.
		plays[0].Artists = append(plays[0].Artists, history.Artist{Ref: "fixture:artist:ar-guest", Name: guest})
		return plays
	}
	pale := fixtureListened[0]
	open := func() (*Shell, *ui.Tester, *fixture, ui.Rect, ui.Rect) {
		t.Helper()
		s, tt, f := recentsShell(t, withGuest)
		g, ok := tt.Find(guest)
		if !ok {
			t.Fatalf("no second artist among %q", tt.Texts())
		}
		// The row's label is its track's name, and the newest is first.
		row, ok := tt.Find(pale.Name)
		if !ok || g.Y < row.Y || g.Y > row.Y+row.H {
			t.Fatalf("no Pale Moonlight row around its artists: row %v, artist %v", row, g)
		}
		return s, tt, f, row, g
	}

	// The title: past the padding, the time, the cover and their gaps.
	s, tt, f, row, _ := open()
	if row.H != 54 {
		t.Errorf("a row is %v tall, want 54 as before", row.H)
	}
	tt.ClickAt(ui.Point{X: row.X + 8 + 64 + 14 + 36 + 14 + 10, Y: row.Y + 8 + 10})
	arrive(tt)
	if cur := s.nav.current(); cur.kind != "album" || cur.id != refID(pale.Album.URI) {
		t.Errorf("the title went to %+v, want album %s", cur, refID(pale.Album.URI))
	} else if st := pageState(s, cur, func() *albumState { return &albumState{} }); st.focusURI != pale.URI {
		t.Errorf("the album has no focus hint for the clicked title: %q", st.focusURI)
	}
	if req := f.lastPlay.Load(); req != nil {
		t.Errorf("the title played %+v", req)
	}

	// Each artist: the first on its line under the title, then the guest.
	s, tt, _, row, g := open()
	tt.ClickAt(ui.Point{X: row.X + 8 + 64 + 14 + 36 + 14 + 10, Y: g.Y + g.H/2})
	arrive(tt)
	if cur := s.nav.current(); cur.kind != "artist" || cur.id != refID(pale.Artists[0].URI) {
		t.Errorf("the first artist went to %+v, want %s", cur, refID(pale.Artists[0].URI))
	}
	s, tt, f, _, g = open()
	tt.ClickAt(ui.Point{X: g.X + g.W/2, Y: g.Y + g.H/2})
	arrive(tt)
	if cur := s.nav.current(); cur.kind != "artist" || cur.id != "ar-guest" {
		t.Errorf("the second artist went to %+v", cur)
	}
	if req := f.lastPlay.Load(); req != nil {
		t.Errorf("an artist played %+v", req)
	}

	// The row itself, on its cover: it plays, as before.
	_, tt, f, row, _ = open()
	tt.ClickAt(ui.Point{X: row.X + 8 + 64 + 14 + 18, Y: row.Y + row.H/2})
	arrive(tt)
	if req := f.lastPlay.Load(); req == nil || req.OffsetURI != pale.URI {
		t.Errorf("the row's cover asked for %+v", req)
	}
}
