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

	"aria.fm/internal/history"
)

// aria.fm-wl67.12: genres in Stats.

// genresShell is a shell on the Stats page, w wide and high enough to
// show all of it, whose history has the genres given: nil is the
// fixture's own, with every artist asked about.
func genresShell(t *testing.T, w int, genres map[string][]string) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 3000, false)
	f := s.b.(*fixture)
	f.stats.genres = genres
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	return s, tt, f
}

// genresNow is the genre ranking the page's period has, as the log tells
// it: the whole of it, in the page's order.
func genresNow(t *testing.T, s *Shell, tt *ui.Tester, f *fixture) history.Genres {
	t.Helper()
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	cur, _, _, _ := s.statsView.ranges(testDay())
	g, err := log.Genres(history.GenresQuery{Filter: cur.Filter(), By: s.statsView.by, Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// genreNow is one genre's page as the log tells it.
func genreNow(t *testing.T, s *Shell, tt *ui.Tester, f *fixture, genre string) history.GenrePage {
	t.Helper()
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	cur, _, _, _ := s.statsView.ranges(testDay())
	g, err := log.Genre(history.GenreQuery{
		Genre: genre, Range: cur, By: s.statsView.by, Artists: statsCards, Tracks: statsTopTracks,
		Now: testDay(), Loc: testDay().Location(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// genreRow is where a genre's row and the name in it stand.
func genreRow(t *testing.T, tt *ui.Tester, it *history.TopItem, by history.Order) (row, name ui.Rect) {
	t.Helper()
	return place(t, tt, it.Name+", "+statsStat(it, by)), place(t, tt, it.Name)
}

// genreBar measures a genre's bar in the picture: how long it is, and how
// much of it is filled. The bar is the run of anything but the page's
// ground after the name, on the row's middle line.
func genreBar(t *testing.T, s *Shell, tt *ui.Tester, row, name ui.Rect) (whole, fill int) {
	t.Helper()
	img := tt.Image()
	y := int(row.Y + row.H/2)
	ground := s.k.Background
	in := false
	for x := int(name.X + name.W + 1); x < int(row.X+row.W); x++ {
		px := img.RGBAAt(x, y)
		bare := px.R == ground.R && px.G == ground.G && px.B == ground.B
		if bare && in {
			break
		}
		if bare {
			continue
		}
		in = true
		whole++
		if px.R > 110 {
			fill++
		}
	}
	return whole, fill
}

// genrePage is a shell on one genre's page, w wide.
func genrePage(t *testing.T, w int, genre string) (*Shell, *ui.Tester, *fixture) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 900, false)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: genre}) })
	arrive(tt)
	return s, tt, s.b.(*fixture)
}

// The pages as they stand, for the eye.
func TestStatsGenreShots(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, _ := newTestShell(t, w, 1700, false)
		poke(s, func() { s.nav.reset("stats") })
		arrive(tt)
		shot(t, tt, "genres-overview-"+itoa(w))
		poke(s, func() { s.navigate(route{kind: "stats-genre", id: "progressive metalcore"}) })
		arrive(tt)
		shot(t, tt, "genres-genre-"+itoa(w))
		poke(s, func() { s.nav.reset("stats") })
		arrive(tt)
		poke(s, func() { s.navigate(route{kind: "stats-top", id: "genres"}) })
		arrive(tt)
		shot(t, tt, "genres-ranking-"+itoa(w))
	}
}

// The Overview lists its ten most played genres between its albums and
// its charts, ranked as the page is, and says how many more there are.
func TestTheOverviewListsItsGenres(t *testing.T) {
	s, tt, f := genresShell(t, 1280, nil)
	// Of all time, which has every artist of the fixture's whatever the
	// day is.
	tap(t, tt, "All time")
	g := genresNow(t, s, tt, f)
	if g.Total <= statsGenreRows || g.Pending != 0 {
		t.Fatalf("the fixture has %d genres with %d plays waiting; the test wants more than %d and none", g.Total, g.Pending, statsGenreRows)
	}
	// Under the albums and over the charts, under its own heading, with
	// nothing after the heading's words: every play has been asked about.
	head, albums, charts := place(t, tt, "Top genres"), place(t, tt, "Top albums"), titled(t, tt, "Time of day")
	if head.Y <= albums.Y || head.Y >= charts.Y || tt.HasText("so far") {
		t.Errorf("Top genres is at %v, the albums at %v, the charts at %v: %q", head.Y, albums.Y, charts.Y, tt.Texts())
	}
	// Ten rows in two columns, the ranks running down the first and then
	// the second (aria.fm-u7cg; they ran across, then down).
	half := statsGenreRows / 2
	var first ui.Rect
	for i := range statsGenreRows {
		row, name := genreRow(t, tt, &g.Items[i], history.ByCount)
		if i == 0 {
			first = row
		}
		if wantY := first.Y + float32(i%half)*statsGenreRow; row.Y != wantY || row.H != statsGenreRow || (i < half) != (row.X == first.X) {
			t.Errorf("genre %d, %s, is at %+v; the first at %+v", i+1, g.Items[i].Name, row, first)
		}
		if name.X < row.X || name.Y < row.Y || name.Y+name.H > row.Y+row.H {
			t.Errorf("%s stands at %+v outside its row %+v", g.Items[i].Name, name, row)
		}
	}
	if eleventh := &g.Items[statsGenreRows]; shows(tt, eleventh.Name) {
		t.Errorf("an eleventh genre, %s, is listed: %q", eleventh.Name, tt.Texts())
	}
	// And the way to all of them, which says how many that is.
	link := "Show all " + itoa(g.Total)
	if !shows(tt, link) || !shows(tt, link+" genres") {
		t.Fatalf("no %q: %q", link, tt.Texts())
	}
	tap(t, tt, link+" genres")
	if got := s.nav.current(); got.kind != "stats-top" || got.id != "genres" || !shows(tt, "Top genres") || !shows(tt, "Back") {
		t.Fatalf("the genres' link opened %+v: %q", got, tt.Texts())
	}
	// The whole ranking, the eleventh and the last with the rest.
	for i := range g.Items {
		genreRow(t, tt, &g.Items[i], history.ByCount)
	}
}

// Each genre's bar is its plays against the first's, or its time where
// the page ranks by time.
func TestAGenresBarIsMeasuredAgainstTheFirst(t *testing.T) {
	s, tt, f := genresShell(t, 1280, nil)
	tap(t, tt, "All time")
	for _, by := range []history.Order{history.ByCount, history.ByTime} {
		if by == history.ByTime {
			tap(t, tt, "Time")
		}
		g := genresNow(t, s, tt, f)
		most := statsGenreValue(&g.Items[0], by)
		length := 0
		for i := range statsGenreRows {
			it := &g.Items[i]
			row, name := genreRow(t, tt, it, by)
			whole, fill := genreBar(t, s, tt, row, name)
			if i == 0 {
				length = whole
			}
			want := float64(statsGenreValue(it, by)) / float64(most) * float64(whole)
			if whole < 40 || whole != length || float64(fill) < want-2.5 || float64(fill) > want+2.5 {
				t.Errorf("by %v, %s (%s): %d of a bar of %d are filled, want %.1f of %d", by, it.Name, statsStat(it, by), fill, whole, want, length)
			}
		}
		// The order is the page's.
		for i := 1; i < statsGenreRows; i++ {
			if statsGenreValue(&g.Items[i], by) > statsGenreValue(&g.Items[i-1], by) {
				t.Errorf("by %v, genre %d has more than genre %d", by, i+1, i)
			}
		}
	}
}

func TestGenreShareAndSum(t *testing.T) {
	it := &history.TopItem{Stat: history.Stat{Count: 30, Ms: 900_000}}
	for _, c := range []struct {
		most int64
		by   history.Order
		want float32
	}{
		{60, history.ByCount, 0.5}, {3_600_000, history.ByTime, 0.25}, {30, history.ByCount, 1},
		{0, history.ByCount, 0}, {10, history.ByCount, 1},
	} {
		if got := statsGenreShare(it, c.most, c.by); got != c.want {
			t.Errorf("30 plays and 15 minutes against %d by %v: %v, want %v", c.most, c.by, got, c.want)
		}
	}
	page := func(count int, ms int64, plays int) *history.GenrePage {
		return &history.GenrePage{Totals: history.Totals{Stat: history.Stat{Count: count, Ms: ms}}, Plays: plays}
	}
	for _, c := range []struct {
		g    *history.GenrePage
		want []string
	}{
		{page(412, 94_200_000, 2893), []string{"412 PLAYS · 26 H 10 MIN", "14% OF YOUR PLAYS"}},
		{page(1, 200_000, 1), []string{"1 PLAY · 3 MIN", "100% OF YOUR PLAYS"}},
		{page(1, 200_000, 400), []string{"1 PLAY · 3 MIN", "UNDER 1% OF YOUR PLAYS"}},
		{page(2, 400_000, 400), []string{"2 PLAYS · 6 MIN", "1% OF YOUR PLAYS"}},
		{page(0, 0, 400), []string{"NO PLAYS"}},
		{page(3, 400_000, 0), []string{"3 PLAYS · 6 MIN"}},
	} {
		if got := statsGenreSum(c.g); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%d plays of %d: %q, want %q", c.g.Totals.Count, c.g.Plays, got, c.want)
		}
	}
}

// While artists are still being asked about, the heading says how much
// of the period the list speaks for, and the list is read again as often
// as they are asked.
func TestGenresStillBeingGathered(t *testing.T) {
	known := map[string][]string{"Dayseeker": fixtureGenres["Dayseeker"], "ERRA": fixtureGenres["ERRA"]}
	s, tt, f := genresShell(t, 1280, known)
	g := genresNow(t, s, tt, f)
	if g.Pending == 0 || g.Known == 0 || g.Known >= g.Plays {
		t.Fatalf("the test wants a history partly asked about: %+v", g)
	}
	note := " · from " + comma(g.Known) + " of " + plural(g.Plays, "play") + " so far"
	if !shows(tt, "Top genres") || !shows(tt, note) {
		t.Fatalf("no %q after Top genres: %q", note, tt.Texts())
	}
	// The words follow the title on its line, and end before the link.
	head, words := place(t, tt, "Top genres"), place(t, tt, note)
	if words.X < head.X+head.W || words.Y < head.Y || words.Y+words.H > head.Y+head.H+0.5 {
		t.Errorf("the note is at %+v, its heading at %+v", words, head)
	}
	if !shows(tt, "metalcore") || shows(tt, "nu metal") || shows(tt, "post-rock") {
		t.Errorf("genres of artists not asked about are listed: %q", tt.Texts())
	}
	// The rest are asked about. The page reads the list again when a
	// batch has had time to be, and not before.
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range fixtureListened {
		for _, a := range track.Artists {
			if err := log.SetArtistGenres(a.URI, fixtureGenres[a.Name], testDay()); err != nil {
				t.Fatal(err)
			}
		}
	}
	asked := func() int {
		n := 0
		for _, call := range called(f.calls) {
			if call == "stats-genres" {
				n++
			}
		}
		return n
	}
	asked()
	tt.Advance(statsGenresEvery / 2)
	settle(tt)
	if n := asked(); n != 0 || !shows(tt, note) {
		t.Errorf("half a batch's wait on, the genres were asked for %d times: %q", n, tt.Texts())
	}
	tt.Advance(statsGenresEvery)
	settle(tt)
	if n := asked(); n != 1 || tt.HasText("so far") || !shows(tt, "nu metal") {
		t.Errorf("a batch's wait on, the genres were asked for %d times: %q", n, tt.Texts())
	}
	// With everyone asked about there is nothing to read again for.
	tt.Advance(3 * statsGenresEvery)
	settle(tt)
	if n := asked(); n != 0 {
		t.Errorf("with every play asked about, the genres were asked for %d more times", n)
	}
}

// Before anything is known the section is not drawn at all, and the same
// when everyone has been asked and nobody is filed under anything.
func TestNoGenresDrawNoSection(t *testing.T) {
	none := map[string][]string{}
	for _, track := range fixtureListened {
		none[track.Artists[0].Name] = nil
	}
	for what, genres := range map[string]map[string][]string{"nobody asked about": {}, "nobody filed": none} {
		s, tt, _ := genresShell(t, 1280, genres)
		if tt.HasText("Top genres") || tt.HasText("so far") || !shows(tt, "Top albums") || !tt.HasText("Time of day") {
			t.Errorf("with %s: %q", what, tt.Texts())
		}
		// The ranking's page, reached by its kind, says why it is empty.
		poke(s, func() { s.navigate(route{kind: "stats-top", id: "artists"}) })
		arrive(tt)
		tap(t, tt, "Genres")
		if !shows(tt, "Top genres") || !tt.HasText("No genres to show.") || tt.HasText("Nothing played") {
			t.Errorf("the ranking with %s: %q", what, tt.Texts())
		}
	}
}

// A row opens its genre as a page, and Back returns to the Overview
// where it was left.
func TestAGenreOpensAsAPage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	g := genresNow(t, s, tt, f)
	// Down to the genres, which a window this high has below its foot.
	tt.Wheel(ui.Point{X: 640, Y: 500}, 0, 900, true, 0)
	arrive(tt)
	left := pageState(s, s.nav.current(), func() *statsState { return nil }).scroll.Y()
	if left == 0 {
		t.Fatal("the Overview did not scroll")
	}
	it := &g.Items[2]
	tap(t, tt, it.Name+", "+statsStat(it, history.ByCount))
	if got := s.nav.current(); got.kind != "stats-genre" || got.id != it.Name || !shows(tt, "Back") {
		t.Fatalf("the third genre's row opened %+v: %q", got, tt.Texts())
	}
	// Its name under what it came to, and the Overview's lists narrowed
	// to it.
	page := genreNow(t, s, tt, f, it.Name)
	sum := strings.Join(statsGenreSum(&page), " · ")
	if page.Totals.Count != it.Count || !shows(tt, it.Name) || !shows(tt, sum) {
		t.Errorf("%s's page, want %q over the name: %q", it.Name, sum, tt.Texts())
	}
	if !shows(tt, "Top artists") || !shows(tt, "Top tracks") || tt.HasText("Show all") || tt.HasText("Top albums") {
		t.Errorf("%s's lists: %q", it.Name, tt.Texts())
	}
	for i := range page.Artists {
		if a := &page.Artists[i]; !shows(tt, a.Name) || !tt.HasText(statsStat(a, history.ByCount)) {
			t.Errorf("no %s with %s: %q", a.Name, statsStat(a, history.ByCount), tt.Texts())
		}
	}
	if len(page.Artists) == 0 || len(page.Artists) == len(fixtureGenres) {
		t.Errorf("%s has %d of the history's %d artists: the page is not narrowed", it.Name, len(page.Artists), len(fixtureGenres))
	}
	// Back is the Overview where it was left.
	tap(t, tt, "Back")
	st := pageState(s, s.nav.current(), func() *statsState { return nil })
	if got := s.nav.current(); got.kind != "stats" || st.scroll.Y() != left {
		t.Errorf("Back went to %+v scrolled to %v, left at %v", got, st.scroll.Y(), left)
	}
}

// A genre's page plays its top fifty tracks in order, a row plays the
// list from itself, and its cards open what the Overview's open: an
// artist's page in Stats (aria.fm-zb1b).
func TestAGenresPagePlaysAndOpens(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "metalcore")
	tap(t, tt, "All time")
	page := genreNow(t, s, tt, f, "metalcore")
	uris := statsTrackURIs(page.Tracks)
	if len(uris) < 6 || len(page.Artists) < 3 {
		t.Fatalf("metalcore has %d tracks by %d artists; the test wants more", len(uris), len(page.Artists))
	}
	tap(t, tt, "Play top "+itoa(len(uris)))
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, uris) || req.OffsetURI != "" {
		t.Errorf("Play asked for %+v, want %v", req, uris)
	}
	third := &page.Tracks[2]
	tap(t, tt, third.Name)
	if req := f.lastPlay.Load(); req == nil || !reflect.DeepEqual(req.URIs, uris) || req.OffsetURI != third.Ref {
		t.Errorf("the third track's row asked for %+v, want %v from %s", req, uris, third.Ref)
	}
	// The tracks are the genre's, ranked: in two columns, numbered down
	// the first and then down the second (aria.fm-38dv; they went across,
	// 1 and 2 on the first line).
	n := min(len(page.Tracks), 10) // the section shows ten; Play top plays them all
	rows := (n + 1) / 2
	at := func(i int) ui.Rect { return place(t, tt, page.Tracks[i].Name) }
	first, top := at(0), at(rows)
	if top.Y != first.Y || top.X <= first.X {
		t.Errorf("track 1 is at %+v, track %d, the second column's first, at %+v", first, rows+1, top)
	}
	for i := 1; i < n; i++ {
		if i == rows {
			continue
		}
		if r, above := at(i), at(i-1); r.X != above.X || r.Y <= above.Y {
			t.Errorf("track %d is at %+v, not under track %d at %+v", i+1, r, i, above)
		}
	}
	second := &page.Artists[1]
	tap(t, tt, second.Name)
	if got := s.nav.current(); got.kind != "stats-artist" || got.id != second.Ref {
		t.Errorf("the second artist's card opened %+v", got)
	}
}

// The period and the order are the Overview's: changed on a genre's page
// they are changed there, and the page is read again for them.
func TestAGenreSharesThePeriodWithTheOverview(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "emo")
	month := strings.Join(statsGenreSum(ptr(genreNow(t, s, tt, f, "emo"))), " · ")
	if !shows(tt, month) || !shows(tt, "Custom") {
		t.Fatalf("emo over four weeks, want %q: %q", month, tt.Texts())
	}
	tap(t, tt, "All time")
	tap(t, tt, "Time")
	if s.statsView.span != history.SpanAllTime || s.statsView.by != history.ByTime {
		t.Fatalf("the page's choices did not reach the window's: %+v", s.statsView)
	}
	page := genreNow(t, s, tt, f, "emo")
	all := strings.Join(statsGenreSum(&page), " · ")
	if all == month || !shows(tt, all) || shows(tt, month) {
		t.Errorf("emo of all time, want %q and not %q: %q", all, month, tt.Texts())
	}
	// Ranked by time, its first artist says how long.
	if first := &page.Artists[0]; !tt.HasText(statsListened(first.Ms)) {
		t.Errorf("by time, no %q for %s: %q", statsListened(first.Ms), first.Name, tt.Texts())
	}
	tap(t, tt, "Back")
	g := genresNow(t, s, tt, f)
	if got := s.nav.current(); got.kind != "stats" || !shows(tt, g.Items[0].Name+", "+statsListened(g.Items[0].Ms)) {
		t.Errorf("back on %+v, the Overview is not of all time by time: %q", got, tt.Texts())
	}
}

func ptr[T any](v T) *T { return &v }

// The card of a genre's months is its last twelve whatever the period,
// and a genre with nothing in the period says so over it.
func TestAGenresMonths(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "post-hardcore")
	page := genreNow(t, s, tt, f, "post-hardcore")
	counts := make([]int, history.GenreMonths)
	for i := range counts {
		counts[i] = page.Months[i].Count
	}
	now := testDay()
	most := time.Date(now.Year(), now.Month()-time.Month(history.GenreMonths-1-statsPeak(counts)), 1, 12, 0, 0, 0, now.Location())
	title := "Each month · most in " + most.Month().String()
	card := titled(t, tt, "Each month")
	if !shows(tt, title) || card.X < libraryPadX(1280) {
		t.Errorf("the months' card, want %q: %q", title, tt.Texts())
	}
	// Twelve initials under the bars, the oldest month first and this
	// one last. The chart's own words come between.
	initials := after(t, tt, title, history.GenreMonths+1)
	if want := "Plays of this genre in each of the last twelve months, most in " + most.Month().String(); initials[0] != want {
		t.Errorf("the chart says %q, want %q", initials[0], want)
	}
	initials = initials[1:]
	for i, got := range initials {
		m := time.Date(now.Year(), now.Month()-time.Month(history.GenreMonths-1-i), 1, 12, 0, 0, 0, now.Location())
		if want := m.Month().String()[:1]; got != want {
			t.Errorf("month %d of twelve is under %q, want %q: %q", i+1, got, want, initials)
		}
	}
	// A longer period changes the lists and not the months.
	tap(t, tt, "All time")
	if got := genreNow(t, s, tt, f, "post-hardcore"); got.Months != page.Months || got.Totals.Count <= page.Totals.Count || !shows(tt, title) {
		t.Errorf("of all time the months are %+v, were %+v: %q", got.Months, page.Months, tt.Texts())
	}

	// One play of Dayseeker's, two months ago: nothing in four weeks,
	// and a month to show.
	s, tt, _ = newTestShell(t, 1280, 900, false)
	f = s.b.(*fixture)
	then := testDay().AddDate(0, 0, -60)
	f.stats.plays = func(time.Time) []history.Play {
		track := &fixtureListened[1]
		return []history.Play{{
			Source: history.SourceApp, Provider: "fixture", MsPlayed: 200_000, DurationMs: 200_000,
			PlayedAtMs: time.Date(then.Year(), then.Month(), then.Day(), 12, 0, 0, 0, time.Local).UnixMilli(),
			TrackRef:   track.URI, TrackName: track.Name, AlbumRef: track.Album.URI, AlbumName: track.Album.Name,
			Artists: []history.Artist{{Ref: track.Artists[0].URI, Name: track.Artists[0].Name}},
		}}
	}
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "emo"}) })
	arrive(tt)
	quiet := "Each month · most in " + then.Month().String()
	if !shows(tt, "NO PLAYS") || !tt.HasText("Nothing played in these 4 weeks.") || !shows(tt, quiet) ||
		tt.HasText("Play top") || tt.HasText("Top artists") {
		t.Errorf("emo, last played two months ago, want %q: %q", quiet, tt.Texts())
	}
	// A genre never played has no months either.
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "polka"}) })
	arrive(tt)
	if !shows(tt, "polka") || !shows(tt, "NO PLAYS") || !tt.HasText("Nothing played in these 4 weeks.") || tt.HasText("Each month") {
		t.Errorf("a genre never played: %q", tt.Texts())
	}
	// And a history that cannot be read says so.
	f.statsErr = errors.New("disk I/O error")
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "emo"}) })
	tap(t, tt, "6 months")
	if !tt.HasText("Couldn't read your listening history") && !shows(tt, "NO PLAYS") {
		t.Errorf("a genre that cannot be read: %q", tt.Texts())
	}
}

// A genre's page is read again on each visit: a play since is counted.
func TestAGenresPageIsReadAgainOnEachVisit(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "djent")
	before := genreNow(t, s, tt, f, "djent")
	tap(t, tt, "Back")
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	track := &fixtureListened[5]
	if fixtureGenres[track.Artists[0].Name][2] != "djent" {
		t.Fatalf("%s is not djent", track.Artists[0].Name)
	}
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 200_000, PlayedAtMs: testDay().Add(-time.Minute).UnixMilli(),
		TrackRef: track.URI, TrackName: track.Name, Artists: []history.Artist{{Ref: track.Artists[0].URI, Name: track.Artists[0].Name}},
	}); err != nil || !added {
		t.Fatalf("one more play: %v, %v", added, err)
	}
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "djent"}) })
	arrive(tt)
	after := genreNow(t, s, tt, f, "djent")
	sum := strings.Join(statsGenreSum(&after), " · ")
	if after.Totals.Count != before.Totals.Count+1 || !shows(tt, sum) {
		t.Errorf("opened again after a play, want %q: %q", sum, tt.Texts())
	}
}

// Every width holds the Overview's genre rows and a genre's page: the
// rows inside the page with room for their bars, the header's parts
// inside the window, and the name where it stands whatever is read.
func TestGenresFit(t *testing.T) {
	for _, w := range []int{340, 420, 640, 1024, 1280, 1920} {
		wf := float32(w)
		left, right := libraryPadX(wf), wf-libraryPadX(wf)-scrollGutter
		s, tt, f := genresShell(t, w, nil)
		tap(t, tt, "All time")
		for _, by := range []history.Order{history.ByCount, history.ByTime} {
			if by == history.ByTime {
				tap(t, tt, "Time")
			}
			g := genresNow(t, s, tt, f)
			per := statsTracksPer(wf)
			for i := range statsGenreRows {
				it := &g.Items[i]
				row, name := genreRow(t, tt, it, by)
				if row.X < left || row.X+row.W > right+0.5 || name.X+name.W > row.X+row.W {
					t.Errorf("at %d by %v, %s's row is at %+v and its name at %+v; the page is %v to %v", w, by, it.Name, row, name, left, right)
				}
				if whole, _ := genreBar(t, s, tt, row, name); whole < 16 {
					t.Errorf("at %d by %v, %s's bar is %d long", w, by, it.Name, whole)
				}
				// Numbered down each column, then the next (aria.fm-u7cg;
				// they went across, row i under row i-per).
				rows := (min(len(g.Items), statsGenreRows) + per - 1) / per
				switch {
				case i%rows != 0:
					above, _ := genreRow(t, tt, &g.Items[i-1], by)
					if row.X != above.X || row.W != above.W || row.Y != above.Y+statsGenreRow {
						t.Errorf("at %d by %v, row %d is at %+v under %+v", w, by, i+1, row, above)
					}
				case i > 0:
					first, _ := genreRow(t, tt, &g.Items[0], by)
					if row.Y != first.Y || row.X <= first.X || row.W != first.W {
						t.Errorf("at %d by %v, row %d, a column's first, is at %+v beside row 1 at %+v", w, by, i+1, row, first)
					}
				}
			}
			link := place(t, tt, "Show all "+itoa(g.Total)+" genres")
			if head := place(t, tt, "Top genres"); link.X+link.W > right+0.5 || link.X < head.X+head.W || link.Y > head.Y {
				t.Errorf("at %d, the genres' link is at %+v, their heading at %+v", w, link, head)
			}
		}

		var nameAt float32
		for _, genre := range []string{"progressive metalcore", "emo", "polka"} {
			s, tt, f := genrePage(t, w, genre)
			page := genreNow(t, s, tt, f, genre)
			marks := []string{genre, "4 weeks", "Custom", "Time"}
			marks = append(marks, statsGenreSum(&page)...)
			if n := min(len(page.Tracks), statsTopTracks); n > 0 {
				marks = append(marks, "Play top "+itoa(n))
			}
			if w >= bpSM {
				marks = append(marks[:4], strings.Join(statsGenreSum(&page), " · "))
				if n := min(len(page.Tracks), statsTopTracks); n > 0 {
					marks = append(marks, "Play top "+itoa(n))
				}
			}
			for _, mark := range marks {
				if r := place(t, tt, mark); r.X < left || r.X+r.W > right+0.5 || r.Y < 0 {
					t.Errorf("at %d on %s, %q is at %+v; the page is %v to %v", w, genre, mark, r, left, right)
				}
			}
			// The name stands where it does whatever the genre came to.
			name := place(t, tt, genre)
			if genre == "progressive metalcore" {
				nameAt = name.Y
			} else if name.Y != nameAt {
				t.Errorf("at %d, %s's name is at %v and another genre's at %v", w, genre, name.Y, nameAt)
			}
			if len(page.Tracks) == 0 {
				continue
			}
			// The play button is beside the name where there is room, and
			// with the choices where not: never over either.
			play, period := place(t, tt, "Play top "+itoa(min(len(page.Tracks), statsTopTracks))), place(t, tt, "4 weeks")
			if beside := play.Y < period.Y; beside && play.X < name.X+name.W {
				t.Errorf("at %d on %s, the play button at %+v is over the name at %+v", w, genre, play, name)
			}
			if card := titled(t, tt, "Each month"); card.X < left || card.X+card.W > right+0.5 {
				t.Errorf("at %d on %s, the months' title is at %+v", w, genre, card)
			}
		}
	}
}

// Genres are the ranking page's fourth kind: reached from the others,
// laid out as the Overview's rows, each opening its genre.
func TestTheRankingOfGenres(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	f := s.b.(*fixture)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	poke(s, func() { s.navigate(route{kind: "stats-top", id: "artists"}) })
	arrive(tt)
	g := genresNow(t, s, tt, f)
	tap(t, tt, "Genres")
	if st := top(s); st.kind != history.KindGenres || st.total != g.Total || len(st.items) != g.Total || !shows(tt, "Top genres") {
		t.Fatalf("the genres' ranking has %d of %d, the log %d: %q", len(top(s).items), top(s).total, g.Total, tt.Texts())
	}
	// One to a line (aria.fm-p61s; two to a line read across before it),
	// each bar against the first.
	most := statsGenreValue(&g.Items[0], history.ByCount)
	var first ui.Rect
	for i := range g.Items {
		it := &g.Items[i]
		row, name := genreRow(t, tt, it, history.ByCount)
		if i == 0 {
			first = row
		}
		if row.Y != first.Y+float32(i)*statsGenreRow || row.X != first.X {
			t.Errorf("genre %d, %s, is at %+v; the first at %+v", i+1, it.Name, row, first)
		}
		whole, fill := genreBar(t, s, tt, row, name)
		if want := float64(it.Count) / float64(most) * float64(whole); float64(fill) < want-2.5 || float64(fill) > want+2.5 {
			t.Errorf("%s: %d of a bar of %d are filled, want %.1f", it.Name, fill, whole, want)
		}
	}
	// Play is the period's top tracks here too.
	if !tt.HasText("Play top") {
		t.Errorf("no play button on the genres' ranking: %q", tt.Texts())
	}
	last := &g.Items[len(g.Items)-1]
	tap(t, tt, last.Name+", "+statsStat(last, history.ByCount))
	if got := s.nav.current(); got.kind != "stats-genre" || got.id != last.Name {
		t.Errorf("the last genre's row opened %+v", got)
	}
	tap(t, tt, "Back")
	if got := s.nav.current(); got.kind != "stats-top" || top(s).kind != history.KindGenres {
		t.Errorf("Back went to %+v on %v", got, top(s).kind)
	}
}

// The column of stats is as wide as the longest of them: a long listening
// time is not cut, and a list of plays keeps the width the others have.
func TestAGenresStatsKeepTheirRoom(t *testing.T) {
	items := []history.TopItem{
		{Name: "emo", Count: 3, Ms: 5 * 60_000},
		{Name: "polka", Count: 2, Ms: 1234*3_600_000 + 56*60_000},
	}
	var plays, hours statsGenreList
	var wide float32
	tt := ui.NewTester(func() {
		plays = statsGenreListOf(items, history.ByCount, 400)
		hours = statsGenreListOf(items, history.ByTime, 400)
		wide = ui.ShapeText(statsStat(&items[1], history.ByTime), style.Of(style.Font(fontMono), style.FontSize(text11.px)), 0).Width
	}, 800, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	if wide <= 64 {
		t.Fatalf("%q is %v wide: the test needs a stat longer than the column's 64", statsStat(&items[1], history.ByTime), wide)
	}
	if plays.stat != 64 {
		t.Errorf("a list of plays keeps %v for its stats, want 64", plays.stat)
	}
	if hours.stat < wide || hours.stat > wide+3 {
		t.Errorf("a list of long times keeps %v for its stats; the longest is %v wide", hours.stat, wide)
	}
}

// A genre's page ranks its artists and tracks in the order the page is
// in: one long play of a new track is last of them by plays and first by
// time.
func TestAGenresPageIsInThePagesOrder(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "emo")
	tap(t, tt, "All time")
	before := genreNow(t, s, tt, f, "emo")
	artist := before.Artists[0]
	// An hour longer than any track of the genre: the fixture's longest
	// comes to about 20 hours, and a fixed 20 left the test to a margin
	// that flipped in CI (aria.fm-at6u).
	var longest int64
	for _, it := range before.Tracks {
		longest = max(longest, it.Ms)
	}
	long := longest + 3_600_000
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: long, PlayedAtMs: testDay().Add(-time.Minute).UnixMilli(),
		TrackRef: "fixture:track:long", TrackName: "Long", Artists: []history.Artist{{Ref: artist.Ref, Name: artist.Name}},
	}); err != nil || !added {
		t.Fatalf("one long play: %v, %v", added, err)
	}
	tap(t, tt, "Back")
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "emo"}) })
	arrive(tt)
	shown := func() []history.TopItem {
		t.Helper()
		st := pageState(s, s.nav.current(), func() *statsGenreState { return nil })
		if st == nil || st.shown == nil || len(st.shown.Tracks) < 2 {
			t.Fatalf("emo's page has no tracks to show: %+v", st)
		}
		return st.shown.Tracks
	}
	byPlays := genreNow(t, s, tt, f, "emo")
	if got := shown(); got[0].Name == "Long" || got[0].Name != byPlays.Tracks[0].Name {
		t.Errorf("by plays the page starts with %q; the log says %q", got[0].Name, byPlays.Tracks[0].Name)
	}
	tap(t, tt, "Time")
	got := shown()
	if got[0].Name != "Long" {
		t.Fatalf("by time the page starts %q, %q; want the long play first", got[0].Name, got[1].Name)
	}
	first, second := place(t, tt, "Long"), place(t, tt, got[1].Name)
	if first.Y > second.Y || first.Y == second.Y && first.X >= second.X {
		t.Errorf("by time Long is at %+v and %q at %+v: the first stands after the second", first, got[1].Name, second)
	}
}

// Where a genre's name stands, and how big: beside the play button while
// it fits there, on its own line while the line holds it, and smaller
// when not even that.
func TestWhereAGenresNameStands(t *testing.T) {
	for _, c := range []struct {
		room, button, name float32
		size               textSize
		beside             bool
	}{
		{600, 140, 300, text4XL, true},
		{600, 140, 460, text4XL, true},
		{600, 140, 461, text4XL, false},
		{600, 140, 600, text4XL, false},
		{600, 140, 601, text2XL, false},
		{300, 140, 900, text2XL, false},
	} {
		wide := func(size textSize) float32 {
			if size != text4XL {
				t.Errorf("a name %v wide was measured at %v, not at the title's size", c.name, size.px)
			}
			return c.name
		}
		if size, beside := statsGenreNameFit(c.room, c.button, wide); size != c.size || beside != c.beside {
			t.Errorf("a name %v wide in %v with a %v button: size %v beside=%v, want %v beside=%v",
				c.name, c.room, c.button, size.px, beside, c.size.px, c.beside)
		}
	}
}

// The Overview ranks its genres in the order the page is in: one long
// play under genres of few plays puts another first by time than by
// plays.
func TestTheOverviewsGenresAreInThePagesOrder(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 2600, false)
	f := s.b.(*fixture)
	log, err := f.statsLog()
	if err != nil {
		t.Fatal(err)
	}
	page, err := log.Genre(history.GenreQuery{Genre: "ambient", Artists: 1, Now: testDay(), Loc: testDay().Location()})
	if err != nil || len(page.Artists) == 0 {
		t.Fatalf("nobody is filed under ambient: %+v, %v", page, err)
	}
	artist := page.Artists[0]
	if added, err := log.Record(history.Play{
		Source: history.SourceApp, Provider: "fixture", MsPlayed: 900 * 3_600_000, PlayedAtMs: testDay().Add(-time.Minute).UnixMilli(),
		TrackRef: "fixture:track:long", TrackName: "Long", Artists: []history.Artist{{Ref: artist.Ref, Name: artist.Name}},
	}); err != nil || !added {
		t.Fatalf("one long play: %v, %v", added, err)
	}
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	tap(t, tt, "All time")
	byPlays := genresNow(t, s, tt, f)
	leads := func(g history.Genres, by history.Order) {
		t.Helper()
		first, _ := genreRow(t, tt, &g.Items[0], by)
		second, _ := genreRow(t, tt, &g.Items[1], by)
		if first.Y > second.Y || first.Y == second.Y && first.X >= second.X {
			t.Errorf("by %v %s's row is at %+v and %s's at %+v: the first stands after the second", by, g.Items[0].Name, first, g.Items[1].Name, second)
		}
	}
	leads(byPlays, history.ByCount)
	tap(t, tt, "Time")
	byTime := genresNow(t, s, tt, f)
	if byTime.Items[0].Name == byPlays.Items[0].Name {
		t.Fatalf("the test needs another genre to lead by time: %s leads both", byTime.Items[0].Name)
	}
	leads(byTime, history.ByTime)
	// The one that led by plays now stands after the one that leads by
	// time, wherever in the list it is.
	was := slices.IndexFunc(byTime.Items, func(it history.TopItem) bool { return it.Name == byPlays.Items[0].Name })
	if was < 1 || was >= statsGenreRows {
		t.Fatalf("the test needs %s among the genres shown by time: it is at %d", byPlays.Items[0].Name, was)
	}
	first, _ := genreRow(t, tt, &byTime.Items[0], history.ByTime)
	old, _ := genreRow(t, tt, &byTime.Items[was], history.ByTime)
	if first.Y > old.Y || first.Y == old.Y && first.X >= old.X {
		t.Errorf("by time %s's row is at %+v and %s's at %+v: the leader by plays still stands first", byTime.Items[0].Name, first, byTime.Items[was].Name, old)
	}
}

// The card of a genre's months keeps to its width on a wide page: twelve
// bars do not spread across it.
func TestAGenresMonthsKeepTheirWidth(t *testing.T) {
	s, tt, _ := newTestShell(t, 1920, 2600, false)
	poke(s, func() { s.nav.reset("stats") })
	arrive(tt)
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "post-hardcore"}) })
	arrive(tt)
	if card := titled(t, tt, "Each month"); card.W > statsMonthsWide+0.5 || card.W < statsMonthsWide/2 {
		t.Errorf("the months' card is %v wide on a page of 1920, want %v at most", card.W, statsMonthsWide)
	}
}

// On a narrow page the words after "Top genres" give way to the link
// that ends their line: they are cut before it, and it stays in the page.
func TestTheGenresNoteGivesWayWhenNarrow(t *testing.T) {
	known := map[string][]string{}
	for name, genres := range fixtureGenres {
		if name != "Make Them Suffer" {
			known[name] = genres
		}
	}
	const w = 340
	s, tt, f := genresShell(t, w, known)
	tap(t, tt, "All time")
	g := genresNow(t, s, tt, f)
	if g.Pending == 0 || g.Total <= statsGenreRows {
		t.Fatalf("the test wants a history partly asked about with more genres than the list shows: %+v", g)
	}
	note := " · from " + comma(g.Known) + " of " + plural(g.Plays, "play") + " so far"
	head, words := place(t, tt, "Top genres"), place(t, tt, note)
	link := place(t, tt, "Show all "+itoa(g.Total)+" genres")
	right := float32(w) - libraryPadX(w) - scrollGutter
	if link.X+link.W > right+0.5 || words.X < head.X+head.W || words.X+words.W > link.X+0.5 {
		t.Errorf("at %d the heading is at %+v, its note at %+v and the link at %+v; the page ends at %v", w, head, words, link, right)
	}
	natural := float32(0)
	probe := ui.NewTester(func() {
		natural = ui.ShapeText(note, style.Of(style.Font(fontSans), style.FontSize(text13.px)), 0).Width
	}, 800, 600)
	t.Cleanup(probe.Close)
	probe.Frame()
	if head.X+head.W+natural+link.W <= right {
		t.Fatalf("the test needs a note too long for its line: %v after %v and before a link of %v fits in %v", natural, head.X+head.W, link.W, right)
	}
}

// A genre opened while another's page is still being read shows its own
// plays, not the other's.
func TestAGenreOpenedOverAnotherShowsItsOwn(t *testing.T) {
	s, tt, f := genrePage(t, 1280, "emo")
	emo := strings.Join(statsGenreSum(ptr(genreNow(t, s, tt, f, "emo"))), " · ")
	tap(t, tt, "Back")
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "emo"}) })
	tt.Frame()
	poke(s, func() { s.navigate(route{kind: "stats-genre", id: "metalcore"}) })
	arrive(tt)
	metalcore := strings.Join(statsGenreSum(ptr(genreNow(t, s, tt, f, "metalcore"))), " · ")
	if emo == metalcore {
		t.Fatalf("the test needs two genres of different sums: both %q", emo)
	}
	if !shows(tt, metalcore) || shows(tt, emo) {
		t.Errorf("metalcore's page, want %q and not %q: %q", metalcore, emo, tt.Texts())
	}
}
