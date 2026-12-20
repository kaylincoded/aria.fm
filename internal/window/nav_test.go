package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// Navigating to the page already in front stacks nothing: ten clicks on
// the playing track's artist while on that artist leave one Back, not ten.
// (lib/nav.tsx's navigate pushes unconditionally; its reset already has
// this guard, and navigate now does too.)
func TestNavigateToTheFrontPageIsANoOp(t *testing.T) {
	var n nav
	n.stack = []route{{kind: "library"}}
	for range 10 {
		n.navigate(route{kind: "artist", id: "ar-1"})
	}
	if len(n.stack) != 2 {
		t.Fatalf("stack %v: the same artist pushed %d times", n.stack, len(n.stack)-1)
	}
	gen := n.gen
	n.navigate(route{kind: "artist", id: "ar-1"})
	if n.gen != gen {
		t.Error("a no-op navigation still started a page transition")
	}
	// A different page still pushes, and the same page further down is fine.
	n.navigate(route{kind: "album", id: "al-1"})
	n.navigate(route{kind: "artist", id: "ar-1"})
	if len(n.stack) != 4 {
		t.Errorf("stack %v", n.stack)
	}
}

// The same album twice in the stack, as album → artist → that album makes
// it, is two pages: each keeps its own card and its own scroll handle.
// Sharing them panicked MyGo mid-build ("Handle bound to two controls in
// one build") and took playback down with the process.
func TestTheSameAlbumTwiceInTheStack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-2"})
	settle(tt)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	s.navigate(route{kind: "album", id: "al-2"})
	settle(tt)
	if got := len(s.nav.stack); got != 4 {
		t.Fatalf("stack %v", s.nav.stack)
	}
	front, first := s.nav.current(), s.nav.stack[1]
	if front.slot() == first.slot() {
		t.Fatalf("both copies hold slot %q", front.slot())
	}
	under := pageState(s, first, func() *albumState { return nil })
	over := pageState(s, front, func() *albumState { return nil })
	if under == nil || over == nil || under == over {
		t.Errorf("the two copies share their state: %p %p", under, over)
	}
	// Back to the first copy, which still draws.
	s.nav.back()
	settle(tt)
	s.nav.back()
	settle(tt)
	if s.nav.current().slot() != "album:al-2" || !tt.HasText("Dark Sun") {
		t.Errorf("back at %q, texts %q", s.nav.current().slot(), tt.Texts())
	}
}

// restPage lets a page come to rest: its loads land, then a second of the
// clock for a smooth scroll or a slide to finish.
func restPage(tt *ui.Tester) {
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
}

// pagesEmitter is the backend's event stream, landing on the test's thread.
func pagesEmitter(s *Shell) *emitter {
	return &emitter{update: s.update, s: s}
}

// AlbumPage.tsx: "Consumed once per mount — detail pages remount per
// navigation." A popped card is gone; opening the album again starts at
// the top and aims at the playing track again, rather than returning to
// where the listener left the last visit (aria.fm-i24e.19.27).
//
// The two visits also rest at one offset whatever was drawn on the way: the
// first reads the listener's plays and is built more often for it, which
// once ran out an aim that counted builds and left it 2 DIPs off center
// (aria.fm-u8kl).
func TestAlbumRevisitStartsFresh(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 500, false)
	r := route{kind: "album", id: "al-1"} // holds the playing track
	s.navigate(r)
	restPage(tt)
	st := pageState(s, r, func() *albumState { return nil })
	first := st.scroll.Y()
	// The listener scrolls somewhere else on the page.
	tt.Wheel(ui.Point{X: 800, Y: 300}, 0, (400)/40, false, 0)
	restPage(tt)
	moved := st.scroll.Y()
	if moved == first {
		t.Fatalf("the wheel didn't move the page from Y=%v; nothing to compare", first)
	}
	s.nav.back()
	restPage(tt)
	s.navigate(r)
	restPage(tt)
	st2 := pageState(s, r, func() *albumState { return nil })
	if st2 == st {
		t.Errorf("the reopened album has the popped page's state")
	}
	if st2.scroll.Y() == moved {
		t.Errorf("a popped album page keeps its state: reopened at the old scroll offset %.0f instead of starting fresh and centering the playing track (%.0f)", moved, first)
	}
	if st2.scroll.Y() != first {
		t.Errorf("the second visit opens at Y=%.0f; the first aimed at the playing track, Y=%.0f", st2.scroll.Y(), first)
	}
}

// AlbumPage remounts per navigation: didScrollRef starts false and the
// scroll starts at the top, so each visit centers the playing track.
func TestAlbumRevisitAimsAtThePlayingTrackAgain(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 420, false)
	a, _ := s.b.GetAlbum("al-1")
	rest, _ := s.b.GetAlbumTracksAll("al-1", len(a.Tracks.Items))
	last := rest[len(rest)-1]
	pagesEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &last, IsPlaying: true, RepeatState: "off"}))
	settle(tt)
	r := route{kind: "album", id: "al-1"}
	s.navigate(r)
	restPage(tt)
	st := pageState(s, r, func() *albumState { return &albumState{} })
	first := st.scroll.Y()
	if first <= 0 {
		t.Fatalf("the first visit did not scroll to the playing track: Y %v", first)
	}
	// The listener scrolls back up, leaves, and comes back.
	st.scroll.ScrollTo(0, 0, ui.Animation{})
	restPage(tt)
	s.nav.back()
	restPage(tt)
	s.navigate(r)
	restPage(tt)
	st2 := pageState(s, s.nav.current(), func() *albumState { return &albumState{} })
	if st2.scroll.Y() <= 0 {
		t.Errorf("the second visit did not aim at the playing track: Y %v (first visit %v)", st2.scroll.Y(), first)
	}
}

// ArtistPage's two Show all toggles are useState(false) on a page that
// remounts per navigation: an artist left expanded opens collapsed again.
func TestArtistRevisitCollapsesShowAll(t *testing.T) {
	s, h := openArtist(t, 1280, 2600)
	tt := h.tt
	for _, label := range []string{"Show all 10", "Show all"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	if !tt.HasText("Six Feet Of Static") || !tt.HasText("Spiritbox") {
		t.Fatalf("Show all opened nothing: %q", tt.Texts())
	}
	s.nav.back()
	restPage(tt)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	restPage(tt)
	if tt.HasText("Six Feet Of Static") || tt.HasText("Show less") {
		t.Errorf("the reopened artist's Popular is still expanded")
	}
	if tt.HasText("Spiritbox") {
		t.Errorf("the reopened artist's Fans also like is still expanded")
	}
}

// A page's state goes when its route leaves the stack, by Back or by a
// sidebar reset, so the map holds the pages in the stack and no more. A
// page under another one keeps its state: PageStack keeps a covered card
// mounted.
func TestPageStateLeavesWithItsPage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	held := func(r route) bool { _, ok := s.pageStates[r.slot()]; return ok }
	album := route{kind: "album", id: "al-1"}
	artist := route{kind: "artist", id: fixtureArtistID}
	playlist := route{kind: "playlist", id: "pl-1"}
	station := route{kind: "station", id: fixtureStationSeed}
	for _, r := range []route{album, artist, playlist, station} {
		s.navigate(r)
		restPage(tt)
	}
	for _, r := range []route{album, artist, playlist, station} {
		if !held(r) {
			t.Fatalf("%s keeps no state while it is in the stack", r.slot())
		}
	}
	under := s.pageStates[album.slot()]
	s.nav.back()
	restPage(tt)
	if held(station) {
		t.Errorf("the station's state outlived its page")
	}
	if !held(playlist) || s.pageStates[album.slot()] != under {
		t.Errorf("Back dropped the state of a page still in the stack")
	}
	s.nav.reset("library")
	restPage(tt)
	for _, r := range []route{album, artist, playlist} {
		if held(r) {
			t.Errorf("%s's state outlived a reset to the Library", r.slot())
		}
	}
	// The map holds the primaries and the features, and no page that left.
	for _, k := range keysOf(s.pageStates) {
		if !strings.HasPrefix(k, "feature:") && k != "library" && k != "search" {
			t.Errorf("page state %q is held with only the Library in the stack", k)
		}
	}
	// The two primaries are the persisted base: Search keeps what was typed
	// across a visit to the Library.
	s.nav.reset("search")
	restPage(tt)
	search := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	s.nav.reset("library")
	restPage(tt)
	s.nav.reset("search")
	restPage(tt)
	if got := pageState(s, route{kind: "search"}, func() *searchState { return nil }); got != search {
		t.Errorf("the Search page lost its state on a visit to the Library")
	}
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// The second copy of an album leaves alone: the one under it keeps its
// state, and a third visit after both have gone is a fresh page.
func TestNavRecordsThePagesThatLeft(t *testing.T) {
	n := newNav()
	n.navigate(route{kind: "album", id: "al-1"})
	n.navigate(route{kind: "artist", id: "ar-1"})
	n.navigate(route{kind: "album", id: "al-1"})
	n.back()
	if want := []string{"album:al-1#1"}; !slices.Equal(n.left, want) {
		t.Errorf("after Back, left %q, want %q", n.left, want)
	}
	n.left = nil
	n.reset("search")
	if want := []string{"album:al-1", "artist:ar-1"}; !slices.Equal(n.left, want) {
		t.Errorf("after a reset, left %q, want %q", n.left, want)
	}
	// Back on a bare primary with no history behind it leaves nothing.
	// (Back on a section's top now returns to the stack a switch left,
	// aria.fm-hjy1, so that history is cleared to ask this.)
	n.left, n.behind = nil, nil
	n.back()
	n.reset("search")
	if len(n.left) != 0 {
		t.Errorf("nothing left the stack, yet left is %q", n.left)
	}
}

// Going to the library from a page, that page leaves as MyGo's copy of
// it, which paints under the live elements beside it. Beside the hero
// layer, it went under the photo, itself fading out on the same clock: the
// page vanished on the first frame and rose back into view as the photo
// cleared, on its way out (aria.fm-xgg0). It must be there from the first
// frame and only fade.
func TestLeavingForTheLibraryThePageFadesOutWithoutVanishing(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	restPage(tt)
	r, ok := tt.Find("Dayseeker")
	if !ok {
		t.Fatalf("no artist name: %q", tt.Texts())
	}
	// The brightest of the artist's name, where it was drawn at rest.
	name := func() float64 {
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		best := 0.0
		for y := int(r.Y * sc); y < int((r.Y+r.H)*sc); y++ {
			for x := int(r.X * sc); x < int((r.X+r.W)*sc); x++ {
				c := img.RGBAAt(x, y)
				best = max(best, 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B))
			}
		}
		return best
	}
	rest := name()
	poke(s, func() { s.nav.reset("library") }) // the sidebar's Library
	tt.Frame()
	var seen []float64
	// A frame a step: 1.0's Frame moves the clock 16ms, where v0.11's
	// Advance(16ms) and Frame did between them (aria.fm-gt8g).
	for range 14 {
		seen = append(seen, name())
		tt.Frame()
	}
	if seen[0] < rest*0.7 {
		t.Fatalf("the page was at %.0f of its %.0f in the first frame of leaving: it vanished: %.0f", seen[0], rest, seen)
	}
	// The first frames only: later, the library's own text rises where
	// the name was. Through 80ms, as v0.11's first six frames were: 1.0
	// times the move from the frame before the handler that made it, so
	// its first frame is already 16ms in and frame i is v0.11's i+1
	// (aria.fm-gt8g).
	for i := 1; i < 5; i++ {
		if seen[i] > seen[i-1]+8 {
			t.Fatalf("the leaving page brightened from %.0f to %.0f (frame %d) on its way out: %.0f", seen[i-1], seen[i], i, seen)
		}
	}
}

// The hero backdrop holds the living-color field, which reads what is
// behind it, and MyGo paints a faded element holding such an effect flat,
// each thing in it faded on its own, not as one layer: faded as a whole,
// the photo showed through its own fading scrim, and leaving for the
// library the backdrop brightened before it went (aria.fm-8gdy). Going to
// the library, the backdrop only darkens toward the library's ground.
func TestBackdropOnlyDarkensLeavingForTheLibrary(t *testing.T) {
	// Small: the field draws on the CPU here, every pixel of it.
	s, tt, _ := newTestShell(t, 820, 600, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	restPage(tt)
	// A band low in the page, under the scrim's dark end and clear of the
	// sections, where only the backdrop paints.
	band := func() float64 {
		img := tt.Image()
		b := img.Bounds()
		var sum, n float64
		for y := b.Dy() * 78 / 100; y < b.Dy()*81/100; y++ {
			for x := b.Dx() * 86 / 100; x < b.Dx()*97/100; x++ {
				c := img.RGBAAt(x, y)
				sum += 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				n++
			}
		}
		return sum / n
	}
	// The field drawn from here on only: on the CPU it is slow.
	was := fieldAccelerated
	fieldAccelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { fieldAccelerated = was })
	tt.Frame()
	poke(s, func() { s.nav.reset("library") })
	tt.Frame()
	var seen []float64
	for range 16 {
		seen = append(seen, band())
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] > seen[i-1]+1 {
			t.Fatalf("the backdrop brightened from %.1f to %.1f (frame %d) on its way out: %.1f", seen[i-1], seen[i], i, seen)
		}
	}
}

// Back from an album to its artist, the page stack fades through: the album
// is gone before the artist comes in. Cross-faded, both showed at once, the
// album's title over the artist's name and its rows over the artist's
// (aria.fm-ea44).
func TestBackFromAnAlbumFadesThrough(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	restPage(tt)
	name, ok := tt.Find("Popular")
	if !ok {
		t.Fatalf("no artist page: %q", tt.Texts())
	}
	s.navigate(route{kind: "album", id: "al-1"})
	restPage(tt)
	title, ok := tt.Find("Creature In The Black Night")
	if !ok {
		t.Fatalf("no album title: %q", tt.Texts())
	}
	// The brightest of a box, against its brightest at rest.
	brightest := func(r ui.Rect) float64 {
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		best := 0.0
		for y := int(r.Y * sc); y < int((r.Y+r.H)*sc); y++ {
			for x := int(r.X * sc); x < int((r.X+r.W)*sc); x++ {
				c := img.RGBAAt(x, y)
				best = max(best, 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B))
			}
		}
		return best
	}
	// Both boxes where the other page has nothing bright of its own.
	albumRest := brightest(title)
	poke(s, func() { s.nav.back() })
	tt.Frame()
	var album, artist []float64
	for range 16 {
		album = append(album, brightest(title))
		artist = append(artist, brightest(name))
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	artistRest := artist[len(artist)-1]
	// Each box holds text of both pages, one where the other's title is:
	// faded through, there is a frame where neither page shows, both
	// boxes down to the backdrop; cross-faded, there never is.
	gap := 1.0
	for i := range album {
		gap = min(gap, max(album[i]/albumRest, artist[i]/artistRest))
	}
	if gap > 0.4 {
		t.Errorf("no frame without both pages: at best %.0f%% of one showed; album %.0f, artist %.0f", gap*100, album, artist)
	}
}

// Forward opens what Back left, nearest first, until a page is opened
// some other way (aria.fm-0hrx.11).
func TestForwardOpensWhatBackLeft(t *testing.T) {
	n := newNav()
	album, artist := route{kind: "album", id: "al-1"}, route{kind: "artist", id: "ar-1"}
	n.navigate(album)
	n.navigate(artist)
	if n.canForward() {
		t.Fatal("forward with nothing left behind")
	}
	n.forward()
	if got := n.current(); got.key() != artist.key() || len(n.stack) != 3 {
		t.Fatalf("forward with nowhere to go moved to %+v", n.stack)
	}
	n.back()
	n.back()
	if !n.canForward() || n.canBack() {
		t.Fatalf("after two Backs: stack %+v, ahead %+v", n.stack, n.ahead)
	}
	gen := n.gen
	n.forward()
	if got := n.current(); got.key() != album.key() || n.dir != "push" || n.gen != gen+1 {
		t.Errorf("the first forward is to %+v (%s)", got, n.dir)
	}
	n.forward()
	if got := n.current(); got.key() != artist.key() || n.canForward() {
		t.Errorf("the second forward is to %+v, with %+v still ahead", got, n.ahead)
	}

	// A page opened by hand is a new way on.
	n.back()
	n.navigate(route{kind: "playlist", id: "pl-1"})
	if n.canForward() {
		t.Errorf("after opening another page there is still %+v ahead", n.ahead)
	}
	// The page already in front is no navigation, and forgets nothing.
	n.back()
	n.navigate(album)
	if !n.canForward() {
		t.Error("asking for the page in front forgot the way forward")
	}
	// The section's own row at its top changes nothing either; another
	// section does.
	n.back()
	n.reset("library")
	if len(n.ahead) != 2 {
		t.Errorf("Library from the Library left %+v ahead", n.ahead)
	}
	n.reset("stats")
	if n.canForward() {
		t.Errorf("another section left %+v ahead", n.ahead)
	}
	// The top of a section from a page inside it is a new way on too,
	// and Back can undo it (aria.fm-hjy1: it used to be no way back).
	n.navigate(album)
	n.navigate(artist)
	n.back()
	n.reset("stats")
	if n.canForward() || !n.canBack() || len(n.stack) != 1 {
		t.Errorf("the section's top from inside it: stack %+v, ahead %+v, behind %+v", n.stack, n.ahead, n.behind)
	}
	// A page dropped for good is not one to go forward to.
	n.navigate(album)
	n.drop()
	if n.canForward() || len(n.stack) != 1 {
		t.Errorf("a dropped page: stack %+v, ahead %+v", n.stack, n.ahead)
	}
}

// Back and Forward stand in the strip on every page, dimmed and dead with
// nowhere to go, and neither moves as pages come and go.
func TestBackAndForwardStandInTheStrip(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	settle(tt)
	back, fwd := found(t, tt, "Back"), found(t, tt, "Forward")
	if !near1(back.X, sidebarW+8) || fwd.X < back.X+back.W || fwd.Y < back.Y || fwd.Y+fwd.H > back.Y+back.H {
		t.Errorf("on the Library Back is at %+v and Forward at %+v", back, fwd)
	}
	// With nowhere to go a press does nothing.
	tt.ClickAt(ui.Point{X: back.X + back.W/2, Y: back.Y + back.H/2})
	tt.ClickAt(ui.Point{X: fwd.X + fwd.W/2, Y: fwd.Y + fwd.H/2})
	settle(tt)
	if got := s.nav.current(); got.kind != "library" || s.nav.canForward() {
		t.Fatalf("Back and Forward with nowhere to go moved to %+v", got)
	}
	s.navAlbum("al-1")
	settleMotion(tt)
	if b, f := found(t, tt, "Back"), found(t, tt, "Forward"); b != back || f != fwd {
		t.Errorf("on a page the pair is at %+v and %+v; it was at %+v and %+v", b, f, back, fwd)
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "library" || !s.nav.canForward() {
		t.Fatalf("Back left %+v, ahead %+v", got, s.nav.ahead)
	}
	if err := tt.Click("Forward"); err != nil {
		t.Fatal(err)
	}
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "album" || got.id != "al-1" || s.nav.canForward() {
		t.Fatalf("Forward opened %+v", got)
	}
	// Alt+Right is Forward, and waits for an overlay as Alt+Left does. At
	// 1280 a side panel docks beside the page, which stays in view, so it
	// is no overlay there and Alt+Right goes on (aria.fm-krzw); Preferences
	// is one. This checked the queue panel, which lay over the page.
	tt.Key(ui.Alt, ui.KeyLeft)
	settleMotion(tt)
	edit(s, tt, func() { s.preferencesOpen = true })
	tt.Key(ui.Alt, ui.KeyRight)
	settle(tt)
	if got := s.nav.current(); got.kind != "library" {
		t.Errorf("Alt+Right under Preferences opened %+v", got)
	}
	edit(s, tt, func() { s.preferencesOpen = false })
	s.showPanel(panelQueue)
	settle(tt)
	tt.Key(ui.Alt, ui.KeyRight)
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "album" {
		t.Errorf("Alt+Right beside the docked queue left the page at %+v", got)
	}
	s.showPanel("")
	settle(tt)
	// Below xs the pair follows the hamburger, where Back has stood.
	_, tt, _ = newTestShell(t, 420, 800, false)
	settle(tt)
	if b, f := found(t, tt, "Back"), found(t, tt, "Forward"); !near1(b.X, 32) || f.X < b.X+b.W {
		t.Errorf("below xs Back is at %+v and Forward at %+v", b, f)
	}
}

// Another section is a step in the history, as in a browser and the
// desktop client: from an artist page, Stats, then Back returns to the
// artist, over the Library it was opened from, and Forward to Stats again
// (aria.fm-hjy1; the section's row had wiped the history, and Back
// stood dimmed with the artist out of reach).
func TestASectionSwitchIsAStepBack(t *testing.T) {
	n := newNav()
	artist := route{kind: "artist", id: "ar-sombr"}
	n.navigate(artist)
	n.reset("stats")
	if !n.canBack() {
		t.Fatalf("Stats from an artist page left nothing to go back to: stack %+v", n.stack)
	}
	n.back()
	if got := n.current(); got.key() != artist.key() || n.primary() != "library" || len(n.stack) != 2 {
		t.Fatalf("Back from Stats came to %+v", n.stack)
	}
	if n.dir != "pop" {
		t.Errorf("Back moved %q", n.dir)
	}
	if !n.canForward() {
		t.Fatal("nothing ahead after Back from Stats")
	}
	n.forward()
	if n.primary() != "stats" || len(n.stack) != 1 {
		t.Fatalf("Forward came to %+v, not Stats", n.stack)
	}
	// Inside Stats, Back steps out of Stats' own pages first, then to
	// where Stats was opened from.
	album := route{kind: "album", id: "al-1"}
	n.navigate(album)
	n.back()
	if n.primary() != "stats" || len(n.stack) != 1 {
		t.Fatalf("Back from Stats' album came to %+v", n.stack)
	}
	n.back()
	if n.current().key() != artist.key() {
		t.Fatalf("the second Back came to %+v", n.stack)
	}
	// The history is bounded: a long run of section switches keeps the
	// latest of them.
	for i := range 500 {
		n.reset([]string{"library", "stats", "search"}[i%3])
	}
	if len(n.behind) > navHistory {
		t.Errorf("%d section switches kept, more than %d", len(n.behind), navHistory)
	}
}

// The sidebar's row for the section is lit as its top, not as a page
// inside it, when the only way Back is a section switch (aria.fm-hjy1).
func TestTheSectionRowIsTheTopAfterASwitch(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.nav.navigate(route{kind: "artist", id: "ar-1"})
	settle(tt)
	tap(t, tt, "Stats")
	settleMotion(tt)
	if !s.nav.canBack() || s.nav.inside() {
		t.Fatalf("after Stats from an artist: canBack %v, inside %v", s.nav.canBack(), s.nav.inside())
	}
	r, ok := tt.Find("Back")
	if !ok {
		t.Fatal("no Back in the strip")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "artist" {
		t.Errorf("Back from Stats went to %+v", got)
	}
}
