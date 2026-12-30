package window

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/history"
)

// aria.fm-0hrx.30: the artist header's stats strip, board F. The monthly
// listeners and the listener's own figures sit in one band under the name,
// with the way to Stats at its end; where that does not fit the way to
// Stats goes under the band, and where the figures do not fit either, the
// own ones fold behind Your listening.

// stripOf is where the header's band of figures stands.
func stripOf(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleGroup, "Artist stats")
	if !ok {
		t.Fatalf("no stats strip among %q", tt.Texts())
	}
	return a.Bounds
}

// weekStats are the texts statsWeek puts in Dayseeker's strip, in order.
// The followers joined the monthly listeners by design (aria.fm-9ry6).
func weekStats(now time.Time) []string {
	out := []string{"1.3M", "monthly listeners", "486.2K", "followers", "3", "your plays", "5 min", "listened"}
	if now.AddDate(0, 0, -1).Year() == now.Year() {
		out = append(out, "#1", "this year")
	}
	return append(out, now.AddDate(0, 0, -3).Format("Jan 2006"), "first played")
}

// within reports whether r lies inside box, to the half DIP.
func within(r, box ui.Rect) bool {
	return r.X >= box.X-0.5 && r.Y >= box.Y-0.5 && r.X+r.W <= box.X+box.W+0.5 && r.Y+r.H <= box.Y+box.H+0.5
}

func TestTheArtistStripReadsInOrder(t *testing.T) {
	_, tt := ownShell(t, 1280, dayseeker)
	stats := weekStats(time.Now())
	texts := tt.Texts()
	i := slices.Index(texts, "1.3M")
	if i < 0 || i+len(stats) > len(texts) || !slices.Equal(texts[i:i+len(stats)], stats) {
		t.Fatalf("the strip reads %q, want %q", texts[max(i, 0):min(len(texts), max(i, 0)+len(stats))], stats)
	}
	if !inOrder(texts, []string{"ARTIST", "post-hardcore, metalcore, alternative metal", "Dayseeker", "1.3M", stats[len(stats)-1], "See in Stats →", "Popular"}) {
		t.Errorf("the header is out of order: %q", texts)
	}
	strip := stripOf(t, tt)
	if strip.H != 63 {
		t.Errorf("the strip is %v tall, want 63", strip.H)
	}
	// Each figure is an 18 px number over a 13 px label, one apart, its
	// left edge 16 in from the strip's or the divider's.
	for j := 0; j < len(stats); j += 2 {
		v, l := place(t, tt, stats[j]), place(t, tt, stats[j+1])
		if v.H != 24 || l.H != 18 || l.Y != v.Y+25 || v.X != l.X {
			t.Errorf("%q over %q: %+v and %+v, want 24 and 18 tall, one apart, flush", stats[j], stats[j+1], v, l)
		}
		if !within(v, strip) || !within(l, strip) {
			t.Errorf("%q is out of the strip: %+v in %+v", stats[j], v, strip)
		}
	}
	if v := place(t, tt, "1.3M"); v.X != strip.X+16 || v.Y != strip.Y+10 {
		t.Errorf("the first figure is at %+v in a strip at %+v", v, strip)
	}
	// The way to Stats is the strip's last part, inside it, 32 tall.
	pill, ok := tt.AccessByRole(ui.RoleButton, "See in Stats")
	if !ok {
		t.Fatalf("no See in Stats button")
	}
	last := place(t, tt, stats[len(stats)-1])
	if p := pill.Bounds; p.H != 32 || !within(p, strip) || p.X < last.X+last.W || strip.X+strip.W-(p.X+p.W) != 10 {
		t.Errorf("See in Stats is at %+v, the strip at %+v, its last label at %+v", p, strip, last)
	}
}

// mediumWidths are the window widths between 600 and 1100 at which the
// strip's figures fit one row and the way to Stats does not.
func mediumWidths(t *testing.T) []int {
	t.Helper()
	var out []int
	for w := 600; w <= 1100; w += 20 {
		_, tt := ownShell(t, w, dayseeker)
		if tt.HasText("Your listening") {
			continue
		}
		strip := stripOf(t, tt)
		pill, ok := tt.AccessByRole(ui.RoleButton, "See in Stats")
		if ok && !within(pill.Bounds, strip) {
			out = append(out, w)
		}
	}
	return out
}

func TestMediumPutsTheWayToStatsUnderTheStrip(t *testing.T) {
	ws := mediumWidths(t)
	if len(ws) == 0 {
		t.Fatal("no width from 600 to 1100 puts See in Stats under the strip")
	}
	for _, w := range ws {
		_, tt := ownShell(t, w, dayseeker)
		strip := stripOf(t, tt)
		pill, _ := tt.AccessByRole(ui.RoleButton, "See in Stats")
		p := pill.Bounds
		if p.Y != strip.Y+strip.H+12 || p.X != strip.X || p.H != 32 {
			t.Errorf("at %d See in Stats is at %+v, the strip at %+v: want it 12 under, flush left", w, p, strip)
		}
		// Every figure is still in the one row.
		for _, text := range weekStats(time.Now()) {
			if !within(place(t, tt, text), strip) {
				t.Errorf("at %d %q is out of the strip", w, text)
			}
		}
	}
}

func TestNarrowFoldsYourListeningAndRemembersIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	open := func() (*Shell, *ui.Tester) {
		s, tt, _ := newTestShell(t, 420, 900, false)
		s.uiPrefs = loadUIPrefs(path)
		retouch(s)
		s.applyUIPrefs()
		retouch(s)
		s.b.(*fixture).stats.plays = statsWeek
		retouch(s)
		s.navigate(dayseeker)
		retouch(s)
		restPage(tt)
		return s, tt
	}
	expanded := func(tt *ui.Tester) (ui.Rect, bool) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, "Your listening")
		if !ok {
			t.Fatalf("no Your listening button among %q", tt.Texts())
		}
		return b.Bounds, b.Expanded
	}
	s, tt := open()
	// Closed by default: the listeners and the way in, one strip as tall
	// as the wide one.
	b, isOpen := expanded(tt)
	if isOpen || tt.HasText("your plays") || tt.HasText("See in Stats →") {
		t.Errorf("Your listening starts open: expanded %v, %q", isOpen, tt.Texts())
	}
	strip := stripOf(t, tt)
	if strip.H != 63 || b.H != 63 || b.H < 44 {
		t.Errorf("the closed strip is %v tall and its button %v, want both 63", strip.H, b.H)
	}
	if !within(place(t, tt, "1.3M"), b) || !within(place(t, tt, "monthly listeners"), b) {
		t.Errorf("the listeners are not in the button: %+v", b)
	}
	// A click opens it: the own figures two by two, the way to Stats under
	// them, all inside the strip.
	tap(t, tt, "Your listening")
	if _, isOpen = expanded(tt); !isOpen || !s.artistOwnOpen {
		t.Fatalf("a click left it shut: expanded %v", isOpen)
	}
	strip = stripOf(t, tt)
	stats := weekStats(time.Now())[2:]
	for _, text := range append(stats, "See in Stats →") {
		if !within(place(t, tt, text), strip) {
			t.Errorf("open, %q is at %+v outside the strip at %+v", text, place(t, tt, text), strip)
		}
	}
	plays, minutes := place(t, tt, "your plays"), place(t, tt, "listened")
	if plays.Y != minutes.Y || minutes.X <= plays.X {
		t.Errorf("the first two figures are not side by side: %+v %+v", plays, minutes)
	}
	if len(stats) == 8 {
		if rank := place(t, tt, "this year"); rank.Y <= plays.Y || rank.X != plays.X {
			t.Errorf("the third figure does not start the second row: %+v under %+v", rank, plays)
		}
	}
	pill := place(t, tt, "See in Stats →")
	if strip.Y+strip.H-(pill.Y+pill.H) < 14 {
		t.Errorf("See in Stats is at %+v, the strip ends at %v: want 14 under it", pill, strip.Y+strip.H)
	}
	// The keyboard works it as the pointer does: Enter, Space being the
	// transport's wherever the focus is (shell.go).
	tt.Key(0, ui.KeyEnter)
	arrive(tt)
	if _, isOpen = expanded(tt); isOpen || tt.HasText("your plays") {
		t.Errorf("Enter left it open")
	}
	tt.Key(0, ui.KeyEnter)
	arrive(tt)
	if _, isOpen = expanded(tt); !isOpen || !tt.HasText("your plays") {
		t.Errorf("Enter again left it shut")
	}
	// The next launch finds it open.
	_, again := open()
	if _, isOpen = expanded(again); !isOpen || !again.HasText("your plays") {
		t.Errorf("after a restart Your listening is shut")
	}
}

// headerHeights is how tall the loaded header and its skeleton are at w,
// the header for an artist with the listeners and own given.
func headerHeights(t *testing.T, w int, listeners int64, own *history.Own) (header, skeleton float32) {
	t.Helper()
	s, _, _ := newTestShell(t, w, 900, false)
	a, err := s.b.GetArtist(fixtureArtistID)
	if err != nil {
		t.Fatal(err)
	}
	height := func(build func()) float32 {
		tt := ui.NewTester(func() {
			ui.Column().Children(func() {
				build()
				ui.Text("END")
			})
		}, float32(w), 900)
		t.Cleanup(tt.Close)
		tt.Frame()
		return place(t, tt, "END").Y
	}
	// The header reads the window's width from the Shell, which s's own
	// window, w wide, keeps (aria.fm-gt8g).
	header = height(func() { s.artistHeader(a, listeners, 486_213, own) })
	skeleton = height(func() { s.artistHeaderSkeleton() })
	return header, skeleton
}

// The header comes in where its skeleton stood, so nothing under it moves
// when the artist lands (aria.fm-2ew3): wide, medium and narrow, with the
// listener's figures or without them.
func TestTheHeaderIsAsTallAsItsSkeleton(t *testing.T) {
	ws := mediumWidths(t)
	if len(ws) == 0 {
		t.Fatal("no medium width")
	}
	first := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	own := &history.Own{Stat: history.Stat{Count: 3, Ms: 300_000}, FirstMs: first, Rank: 1}
	for _, c := range []struct {
		name      string
		w         int
		listeners int64
		own       *history.Own
		extra     float32
	}{
		{"wide", 1280, 1_284_000, own, 0},
		{"wide, nothing played", 1280, 1_284_000, nil, 0},
		{"wide, nothing known", 1280, 0, nil, 0},
		{"medium, nothing played", ws[0], 1_284_000, nil, 0},
		// The way to Stats under the strip is what the plays add, and
		// they are read before the catalog lands under the header.
		{"medium", ws[0], 1_284_000, own, 12 + 32},
		{"narrow", 420, 1_284_000, own, 0},
		{"narrow, nothing played", 420, 1_284_000, nil, 0},
	} {
		header, skeleton := headerHeights(t, c.w, c.listeners, c.own)
		if header != skeleton+c.extra {
			t.Errorf("%s at %d: the header is %v tall and its skeleton %v, want %v more", c.name, c.w, header, skeleton, c.extra)
		}
	}
}

// bigNumbers is a backend whose artist has many listeners and whose
// listener has played them for years.
type bigNumbers struct {
	Backend
}

func (bigNumbers) GetArtistMonthlyListeners(string) (int64, error) { return 9_876_543, nil }

func (bigNumbers) StatsOwn(history.OwnQuery) (*history.Own, error) {
	first := time.Date(2019, 9, 1, 12, 0, 0, 0, time.Local).UnixMilli()
	return &history.Own{Stat: history.Stat{Count: 1_234_567, Ms: 98_765 * 3_600_000}, FirstMs: first, Rank: 100}, nil
}

// Long figures switch the strip to its narrower forms sooner rather than
// cut a word short: at every width every figure is whole, as wide as it is
// on the widest window, and inside the strip, which is inside the page.
func TestLongFiguresAreNeverCut(t *testing.T) {
	stats := []string{"9.9M", "monthly listeners", "1,234,567", "your plays", "98,765 h 0 min", "listened", "#100", "this year", "Sep 2019", "first played"}
	open := func(w int, folded bool) (*Shell, *ui.Tester) {
		s, tt, _ := newTestShell(t, w, 900, false)
		s.b = bigNumbers{s.b}
		s.artistOwnOpen = folded
		retouch(s)
		s.navigate(dayseeker)
		retouch(s)
		restPage(tt)
		return s, tt
	}
	_, wide := open(1800, false)
	natural := map[string]float32{}
	for _, text := range stats {
		natural[text] = place(t, wide, text).W
	}
	sawNarrow := false
	for w := 340; w <= 1400; w += 40 {
		s, tt := open(w, true)
		sawNarrow = sawNarrow || tt.HasText("Your listening")
		strip := stripOf(t, tt)
		if right := s.pageWidth(); strip.X+strip.W > float32(w)-24-scrollGutter+0.5 || strip.X < float32(w)-right {
			t.Errorf("at %d the strip at %+v leaves the page", w, strip)
		}
		for _, text := range stats {
			r := place(t, tt, text)
			if !within(r, strip) || r.W != natural[text] {
				t.Errorf("at %d %q is at %+v (%v wide at 1800) in a strip at %+v", w, text, r, natural[text], strip)
			}
		}
		if pill := place(t, tt, "See in Stats →"); pill.X+pill.W > float32(w)-24-scrollGutter+0.5 {
			t.Errorf("at %d See in Stats at %+v leaves the page", w, pill)
		}
	}
	if !sawNarrow {
		t.Error("from 340 to 1400 wide the long figures never folded")
	}
}

// With nothing played the strip is the listeners alone: no Your listening,
// no way to Stats, and as tall as ever.
func TestNothingPlayedIsTheListenersAlone(t *testing.T) {
	for _, w := range []int{1280, 900, 420} {
		s, tt, _ := newTestShell(t, w, 900, false)
		s.b.(*fixture).stats.plays = func(time.Time) []history.Play { return nil }
		retouch(s)
		s.navigate(dayseeker)
		retouch(s)
		restPage(tt)
		if tt.HasText("Your listening") || tt.HasText("See in Stats") || tt.HasText("your plays") {
			t.Errorf("at %d nothing was played and the header says %q", w, tt.Texts())
		}
		if !tt.HasText("1.3M") || !tt.HasText("monthly listeners") {
			t.Errorf("at %d the listeners are missing: %q", w, tt.Texts())
		}
		if strip := stripOf(t, tt); strip.H != 63 {
			t.Errorf("at %d the strip is %v tall, want 63", w, strip.H)
		}
	}
}

// The header as it stands, for the eye: wide, medium, and narrow shut
// and open.
func TestArtistStripShots(t *testing.T) {
	ws := mediumWidths(t)
	medium := 900
	if len(ws) > 0 && !slices.Contains(ws, medium) {
		medium = ws[len(ws)/2]
	}
	for _, c := range []struct {
		name string
		w    int
		open bool
	}{{"1280", 1280, false}, {"medium-" + strconv.Itoa(medium), medium, false}, {"420-closed", 420, false}, {"420-open", 420, true}} {
		s, tt, _ := newTestShell(t, c.w, 900, false)
		s.b.(*fixture).stats.plays = statsWeek
		retouch(s)
		s.artistOwnOpen = c.open
		retouch(s)
		s.navigate(dayseeker)
		retouch(s)
		restPage(tt)
		shot(t, tt, "artist-f-"+c.name)
	}
}
