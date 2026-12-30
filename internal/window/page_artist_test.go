package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fmt"
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// openArtist navigates to the fixture artist and lets its five fetches land.
func openArtist(t *testing.T, w, h int) (*Shell, *testerShell) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	settle(tt)
	return s, &testerShell{tt: tt, calls: calls}
}

// The window is tall enough to show every section: the page builds the rows
// in view (aria.fm-i24e.32), and at 800 high the last sections are below it.
func TestArtistPageShowsHeaderAndSections(t *testing.T) {
	_, h := openArtist(t, 1280, 2600)
	for _, want := range []string{
		"ARTIST",
		"Dayseeker",
		// Three genres only, beside the kicker, and the monthly listeners
		// leading the strip of figures (aria.fm-0hrx.30).
		"post-hardcore, metalcore, alternative metal", "1.3M", "monthly listeners",
		"Popular", "Play", "Show all 10",
		"Albums", "Singles & EPs", "Compilations", "Fans also like",
		"Sleeptalk (Deluxe)", "Without Me", "The Deep End", "Holding Absence",
	} {
		if !h.tt.HasText(want) {
			t.Errorf("no %q among %q", want, h.tt.Texts())
		}
	}
	// Collapsed, only the first five popular tracks show.
	if h.tt.HasText("Six Feet Of Static") {
		t.Errorf("collapsed Popular shows a sixth track: %q", h.tt.Texts())
	}
	// The two Dark Sun releases collapse into one card: the later European
	// pressing never gets a Play button of its own.
	if h.tt.HasText("Play Dark Sun") == false {
		t.Errorf("no Dark Sun card: %q", h.tt.Texts())
	}
	if _, ok := h.tt.Find("Play Dark Sun"); !ok {
		t.Error("the Dark Sun card has no Play button")
	}
}

// dedupeAlbums collapses releases Spotify duplicates per market, keeping the
// earliest date, and orders what is left newest first.
func TestDedupeAlbums(t *testing.T) {
	got := dedupeAlbums(fixtureDiscography)
	want := []string{"Dark Sun", "Without Me", "Crash & Burn", "Creature In The Black Night", "The Deep End", "Sleeptalk (Deluxe)"}
	if len(got) != len(want) {
		t.Fatalf("kept %d albums, want %d: %+v", len(got), len(want), got)
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Errorf("album %d is %q, want %q", i, got[i].Name, name)
		}
	}
	// The earlier of the two Dark Sun pressings is the one kept.
	if got[0].ID != "al-2" {
		t.Errorf("kept Dark Sun %q, want the 2024-10-04 pressing", got[0].ID)
	}
}

// fmtFollowers is the monthly-listener count, short.
func TestFmtFollowers(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 942: "942", 1_284_000: "1.3M", 12_500: "12.5K", 999: "999"} {
		if got := fmtFollowers(n); got != want {
			t.Errorf("fmtFollowers(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestArtistShowAllTopTracks(t *testing.T) {
	_, h := openArtist(t, 1280, 2600)
	if err := h.tt.Click("Show all 10"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if !h.tt.HasText("Six Feet Of Static") || !h.tt.HasText("Show less") {
		t.Errorf("after Show all: %q", h.tt.Texts())
	}
	if err := h.tt.Click("Show less"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if h.tt.HasText("Six Feet Of Static") {
		t.Errorf("Show less kept the tail: %q", h.tt.Texts())
	}
}

// The Popular Play button plays the artist, as the service's own clients do,
// and keys its spinner on the artist. It used to send the top tracks as a
// bare list, which the player has refused since 2026-11-14 (aria.fm-4n0l):
// an artist context still loads.
func TestArtistPlaysTopTracks(t *testing.T) {
	s, h := openArtist(t, 1280, 800)
	artist, err := (&fixture{}).artistTrackArtist(fixtureArtistID)
	if err != nil || artist.URI == "" {
		t.Fatalf("fixture artist: %+v, %v", artist, err)
	}
	rec := &pbRecordingPlay{Backend: s.b, reqs: make(chan types.PlayRequest, 4)}
	s.b = rec
	if err := h.tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	select {
	case req := <-rec.reqs:
		if req.ContextURI != artist.URI || len(req.URIs) != 0 || req.OffsetURI != "" {
			t.Errorf("Play sent %+v; want the artist's context, with no list and no offset", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the Popular Play button played nothing")
	}
	settle(h.tt)
	if s.pendingPlayURI != artist.URI {
		t.Errorf("pending %q, want the artist", s.pendingPlayURI)
	}
}

// An album card's own Play button plays the album in context, not the card's
// click, which navigates.
func TestArtistAlbumCardPlaysAndNavigates(t *testing.T) {
	s, h := openArtist(t, 1280, 2600)
	if err := h.tt.Click("Play Creature In The Black Night"); err != nil {
		t.Fatal(err)
	}
	// In the album's context: the shared fixture tells the two kinds of
	// Play apart (fixture_shared.go).
	awaitCall(t, h.calls, "play-context")
	settle(h.tt)
	if err := h.tt.Click("Creature In The Black Night"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if r := s.nav.current(); r.kind != "album" || r.id != "al-1" {
		t.Fatalf("the album card went to %+v", r)
	}
}

// "Fans also like" is two complete rows collapsed, four with Show all, and a
// card opens that artist.
func TestArtistRelatedShowAllAndOpen(t *testing.T) {
	s, h := openArtist(t, 1280, 2600)
	// Four columns at 1280: eight of the twelve show collapsed, all twelve
	// in three whole rows with Show all.
	if h.tt.HasText("Spiritbox") {
		t.Errorf("collapsed Fans also like shows an eleventh: %q", h.tt.Texts())
	}
	if err := h.tt.Click("Show all"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if !h.tt.HasText("Spiritbox") || !h.tt.HasText("Polaris") {
		t.Errorf("after Show all: %q", h.tt.Texts())
	}
	if err := h.tt.Click("Holding Absence"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-holding-absence" {
		t.Fatalf("a related card went to %+v", r)
	}
}

// Right-clicking the header opens the artist menu, whose Go to radio takes
// the station page.
func TestArtistHeaderMenu(t *testing.T) {
	s, h := openArtist(t, 1280, 800)
	if err := h.tt.RightClick("Dayseeker"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	for _, want := range []string{"Follow", "Start radio", "Go to radio", "Copy link to artist"} {
		if !h.tt.HasText(want) {
			t.Errorf("artist menu lacks %q: %q", want, h.tt.Texts())
		}
	}
	if err := h.tt.Click("Go to radio"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	if r := s.nav.current(); r.kind != "station" || r.id != fixtureStationSeed {
		t.Fatalf("Go to radio went to %+v", r)
	}
}

// An artist the backend doesn't know draws the empty state, not a skeleton
// that never resolves.
func TestArtistLoadFailure(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "artist", id: "ar-nope"})
	retouch(s)
	settle(tt)
	if !tt.HasText("Nothing here.") {
		t.Errorf("a missing artist: %q", tt.Texts())
	}
	shot(t, tt, "artist-error-1280")
}

// The page feeds its hero to the shared backdrop, which holds the previous
// one while the next artist's photo resolves.
func TestArtistRegistersHeroBackdrop(t *testing.T) {
	s, h := openArtist(t, 1280, 800)
	key := route{kind: "artist", id: fixtureArtistID}.key()
	if got := s.hero().urls[key]; got != fixtureHeroURL {
		t.Errorf("registered hero %q, want %q", got, fixtureHeroURL)
	}
	if s.hero().shown != fixtureHeroURL {
		t.Errorf("the layer shows %q", s.hero().shown)
	}
	// A hero-bearing route with nothing registered yet holds what is up.
	s.navigate(route{kind: "artist", id: "ar-spiritbox"})
	retouch(s)
	h.tt.Frame()
	if s.hero().shown != fixtureHeroURL {
		t.Errorf("mid-load the layer dropped to %q", s.hero().shown)
	}
}

func TestArtistScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		_, h := openArtist(t, sz.w, sz.h)
		shot(t, h.tt, fmt.Sprintf("artist-%dx%d", sz.w, sz.h))
	}
}

// The popular rows sit in the frost panel, and the frost must stay under
// them: hovered by the pointer where it is and clicked there, as a listener
// does, not by label. An element for the frost painted over the rows and
// took their pointer (aria.fm-epux.3).
func TestPopularRowsTakeThePointerOverTheFrost(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	retouch(s)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	settle(tt)
	tt.Frame() // the frost is placed from the frame before's layout
	r, ok := tt.Find("Burial Plot")
	if !ok {
		t.Fatalf("no popular row: %q", tt.Texts())
	}
	// The duration, at the row's right end: the row's own, where the title
	// and the album are links of their own.
	x, y := r.X+r.W-20, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if tt.Cursor() != style.CursorPointer {
		t.Errorf("hovering a popular row: cursor %v, want the pointer", tt.Cursor())
	}
	shot(t, tt, "artist-popular-hover")
	tt.ClickAt(ui.Point{X: x, Y: y})
	awaitCall(t, calls, "play-uris")
}

// An artist visited before comes back with its frost in hand, and the
// popular panel paints once: the frost stays where it is as the section's
// entrance ends. Under the entrance's fade the panel paints in a layer of
// its own, and the frost, placed in the window's coordinates, drew a
// sidebar's width off there and jumped home after 300ms (aria.fm-9qcw).
func TestRevisitedArtistFrostHoldsThroughTheEntrance(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	retouch(s)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	settle(tt)
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	settle(tt)
	tt.Advance(time.Second)
	tt.Frame()
	// Everything the page needs is in hand: no settle, whose frames would
	// run the entrance out before it is looked at.
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	tt.Frame()
	// A patch of the panel between its rows, right of the titles, where
	// only the panel and its frost paint.
	patch := func() float64 {
		r, ok := tt.Find("Popular")
		if !ok {
			t.Fatalf("no Popular section: %q", tt.Texts())
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		x0, y0 := int((r.X+370)*sc), int((r.Y+94)*sc)
		var sum, n float64
		for y := y0; y < y0+int(12*sc); y++ {
			for x := x0; x < x0+int(50*sc); x++ {
				c := img.RGBAAt(x, y)
				sum += 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				n++
			}
		}
		return sum / n
	}
	// Late in the entrance, its opacity all but whole, and after it.
	tt.Advance(sectionInDur - 30*time.Millisecond)
	tt.Frame()
	during := patch()
	tt.Advance(time.Second)
	tt.Frame()
	after := patch()
	if d := after - during; d > 1.5 || d < -1.5 {
		t.Errorf("the popular panel changed by %.1f of 255 as the entrance ended (%.1f, then %.1f): the frost moved", d, during, after)
	}
	shot(t, tt, "artist-revisit-frost")
}

// Back from an artist to the library, as a listener opening an artist from
// the tracks pane does: the artist page leaves with an exit animation,
// painted without being built, so the frost's Draw runs in a pass its
// panel was not built in and must reach for nothing of that build. It
// read the panel's layout box there, and MyGo ended the app
// (aria.fm-3jw4).
func TestBackFromAnArtistToTheLibrary(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	retouch(s)
	s.navigate(route{kind: "library"})
	retouch(s)
	restPage(tt)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	restPage(tt)
	s.nav.back()
	retouch(s)
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if tt.HasText("Popular") {
		t.Fatalf("back left the artist page up: %q", tt.Texts())
	}
}

// coldArtist opens the fixture artist from the library with its frost still
// being made, and returns a pump that lands the
// answers without moving the clock (settle runs the page's transition out)
// and a reading of the popular panel between its rows, -1 while there is
// no panel.
func coldArtist(t *testing.T, each func(s *Shell, tt *ui.Tester)) (s *Shell, tt *ui.Tester, pump func(), panel func() float64) {
	s, tt, _ = newTestShell(t, 1280, 900, false)
	s.navigate(route{kind: "library"})
	retouch(s)
	restPage(tt)
	// The frost being made, as a real hero's blur is: the fixture has no
	// bytes for one, so the load is marked in flight and lands when the
	// test puts it.
	s.art.m["frost:"+fixtureHeroURL] = nil
	retouch(s)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	tt.Frame()
	pump = func() {
		for {
			select {
			case fn := <-testUpdates:
				landUpdate(fn)
				tt.Frame()
				if each != nil {
					each(s, tt)
				}
			case <-time.After(30 * time.Millisecond):
				return
			}
		}
	}
	panel = func() float64 {
		r, ok := tt.Find("Popular")
		if !ok {
			return -1
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		x0, y0 := int((r.X+370)*sc), int((r.Y+94)*sc)
		var sum, n float64
		for y := y0; y < y0+int(12*sc); y++ {
			for x := x0; x < x0+int(50*sc); x++ {
				c := img.RGBAAt(x, y)
				sum += 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				n++
			}
		}
		return sum / n
	}
	pump()
	return s, tt, pump, panel
}

// On an artist not seen before, the frost lands after the catalog. The
// sections wait for it, so the popular panel enters once, with its frost,
// and never shows its plain fill, darker than the frost, on the way
// (aria.fm-fn5n).
func TestColdArtistPanelEntersWithItsFrost(t *testing.T) {
	// ~150ms after the catalog, as a blur finishing after it. v0.11's
	// frames left the clock alone and this was the ninth frame of the
	// loop below; a 1.0 frame moves it 16ms, and landing the page's
	// answers takes a frame each, so the time is read as they land
	// (aria.fm-gt8g).
	put := false
	frostAfter := func(s *Shell, tt *ui.Tester) {
		st := pageState(s, route{kind: "artist", id: fixtureArtistID}, func() *artistState { return nil })
		if put || st == nil || st.catalogAt.IsZero() || windowNow(s, tt).Sub(st.catalogAt) < 150*time.Millisecond {
			return
		}
		put = true
		s.art.put("frost:"+fixtureHeroURL, frostHero(t))
		retouch(s)
	}
	s, tt, pump, panel := coldArtist(t, frostAfter)
	var seen []float64
	for range 45 {
		frostAfter(s, tt)
		if v := panel(); v >= 0 {
			seen = append(seen, v)
		}
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		pump()
	}
	if len(seen) == 0 {
		t.Fatalf("the popular panel never showed: %q", tt.Texts())
	}
	if !put {
		t.Fatal("the catalog never came in")
	}
	rest := seen[len(seen)-1]
	for i, v := range seen {
		if v < rest-1 {
			t.Fatalf("the panel dipped to %.1f (frame %d) below where it rests, %.1f: it showed its fill before its frost: %.1f", v, i, rest, seen)
		}
	}
}

// A frost that doesn't come holds the sections no longer than frostHold.
func TestColdArtistSectionsDoNotWaitLongForAFrost(t *testing.T) {
	_, tt, pump, _ := coldArtist(t, nil)
	for range 10 {
		tt.Advance(frostHold / 8)
		tt.Frame()
		pump()
	}
	if !tt.HasText("Popular") {
		t.Fatalf("the sections were still waiting for a frost %v after the catalog: %q", frostHold*10/8, tt.Texts())
	}
}

// The artist page's sections fade in where they rest, without the 6 DIP
// rise: fading and rising at once, each section painted in a MyGo layer
// that the GPU, at some widths, drew 12 DIPs above the layout for the
// entrance's length (aria.fm-ya9g, aria.fm-tt8o).
func TestArtistSectionsFadeWithoutRising(t *testing.T) {
	RegisterFonts()
	// A 1.0 section plays its entrance once, from its mount (aria.fm-gt8g).
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, 1)), style.Padding(40)).Children(func() {
			ui.Column().Key("section").Style(sectionFade(0)).Children(func() {
				ui.Text("Popular").Style(style.FontSize(32), style.TextColor(style.RGBA(255, 255, 255, 1)))
			})
		})
	}, 400, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	ink := func() (float64, float32) {
		r, ok := tt.Find("Popular")
		if !ok {
			t.Fatalf("no text: %q", tt.Texts())
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 400
		best := 0.0
		for y := int(r.Y * sc); y < int((r.Y+r.H)*sc); y++ {
			for x := int(r.X * sc); x < int((r.X+r.W)*sc); x++ {
				c := img.RGBAAt(x, y)
				best = max(best, 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B))
			}
		}
		return best, r.Y
	}
	tt.Advance(80 * time.Millisecond) // inside the 300ms entrance
	tt.Frame()
	mid, midY := ink()
	tt.Advance(time.Second)
	tt.Frame()
	rest, restY := ink()
	if d := midY - restY; d > 0.5 || d < -0.5 {
		t.Errorf("the section at %.1f mid-entrance, %.1f at rest: it moved", midY, restY)
	}
	if mid > rest*0.9 {
		t.Errorf("the section at %.0f of its %.0f mid-entrance: it did not fade", mid, rest)
	}
}

// windowNow is the time on the window's clock, read on its main thread: a
// frame, which moves it on by 16ms. v0.11's tests read it off the tester
// (tt.Now, gone in 1.0) (aria.fm-gt8g).
func windowNow(s *Shell, tt *ui.Tester) time.Time {
	var now time.Time
	s.post(func() { now = ui.Current().Now() })
	tt.Frame()
	return now
}
