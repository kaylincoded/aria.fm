package window

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// heldBackend is the fixture with the three entity fetches a detail page
// opens on held until the gate is opened, which is how a test looks at
// the frames a page draws while its load is out.
type heldBackend struct {
	*fixture
	gate chan struct{}
}

func (h *heldBackend) GetAlbum(id string) (*types.Album, error) {
	holdOn(h.gate)
	return h.fixture.GetAlbum(id)
}

func (h *heldBackend) GetArtist(id string) (*types.Artist, error) {
	holdOn(h.gate)
	return h.fixture.GetArtist(id)
}

func (h *heldBackend) GetPlaylist(id string) (*types.Playlist, error) {
	holdOn(h.gate)
	return h.fixture.GetPlaylist(id)
}

// holdEntities swaps the shell's backend for one that holds GetAlbum,
// GetArtist and GetPlaylist. release lets them land; the test's end does
// too, so nothing is left blocked.
func holdEntities(t *testing.T, s *Shell) (release func()) {
	t.Helper()
	h := &heldBackend{fixture: s.b.(*fixture), gate: make(chan struct{})}
	s.b = h
	open := false
	release = func() {
		if !open {
			open = true
			openGate(h.gate)
		}
	}
	t.Cleanup(release)
	return release
}

// AlbumPage starts from peekAlbum(id) ?? peekAlbumHint(id): a card click
// hands the album over, so the hero (type, name, artists, Play) paints on
// the first frame and only the rows wait (aria.fm-i24e.19.24).
func TestAlbumHeroPaintsFromTheHint(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, true)
	// What a card holds of the album: a list response's shape, the total
	// with no items.
	full, err := s.b.GetAlbum("al-2")
	if err != nil {
		t.Fatal(err)
	}
	a := types.Album{
		ID: full.ID, URI: full.URI, Name: full.Name, AlbumType: full.AlbumType,
		Artists: full.Artists,
		Tracks:  &types.AlbumTracksPage{Total: 3},
	}
	if a.Name != "Dark Sun" || a.AlbumType != "single" || len(a.Artists) != 1 {
		t.Fatalf("the fixture's album changed: %+v", a)
	}
	release := holdEntities(t, s)
	s.update(func() {
		s.hintAlbum(&a) // what albumCard does before it navigates
		s.navAlbum("al-2")
	})
	restPage(tt)
	shot(t, tt, "album-hint-first-paint")
	if s.peekHintAlbum("al-2") == nil {
		t.Fatal("no hint held")
	}
	for _, want := range []string{"SINGLE", "Dark Sun", "Dayseeker", "Play", "3 tracks · 0s"} {
		if !tt.HasText(want) {
			t.Errorf("the fetch is out and the page shows no %q, though the hint has the album: %q", want, tt.Texts())
		}
	}
	if tt.HasText("This page could not be loaded.") || tt.HasText("Nothing here.") {
		t.Errorf("a page waiting on its fetch says it failed: %q", tt.Texts())
	}
	// The rows are the fetch's: the hint's total starts no second fetch.
	for len(calls) > 0 {
		if got := <-calls; got == "album-rest" {
			t.Errorf("the hint alone asked for the rest of the album's tracks")
		}
	}
	// The hero's Play works off the hint.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "play-context")
	settle(tt)
	if s.pendingPlayURI != a.URI {
		t.Errorf("Play on the hinted hero marked %q pending", s.pendingPlayURI)
	}
	release()
	restPage(tt)
	// The fetched album takes over: its release year, and its rows.
	if tt.HasText("3 tracks · 0s") || !tt.HasText("2022 · 3 tracks · 11m 22s") || !tt.HasText("Neon Grave") {
		t.Errorf("the album landed and the page still reads the hint: %q", tt.Texts())
	}
}

// A card hands its page a hint; the TSX paints the header from it before
// the fetch lands (AlbumPage.tsx:57-59, PlaylistPage.tsx:57,
// ArtistPage.tsx:73).
func TestHintPaintsTheHeader(t *testing.T) {
	for _, c := range []struct {
		tab, card, kind string
		also            []string
	}{
		{"albums", "Ohms", "album", []string{"Play"}},
		{"artists", "Loathe", "artist", []string{"ARTIST"}},
		{"playlists", "Gym", "playlist", []string{"Play"}},
	} {
		// Tall enough that the ninth album's card, Ohms, is in view at the
		// row width cardMin makes (aria.fm-0hrx.34).
		s, tt, _ := newTestShell(t, 1100, 1200, false)
		holdEntities(t, s)
		s.update(func() { s.tab = c.tab })
		restPage(tt)
		if err := tt.Click(c.card); err != nil {
			t.Fatal(err)
		}
		restPage(tt)
		shot(t, tt, "hint-"+c.kind+"-1100")
		if r := s.nav.current(); r.kind != c.kind {
			t.Fatalf("the %s card went to %+v", c.card, r)
		}
		for _, want := range append([]string{c.card}, c.also...) {
			if !tt.HasText(want) {
				t.Errorf("%s page with a hint and its fetch out shows no %q (the TSX paints the hinted header): %q", c.kind, want, tt.Texts())
			}
		}
	}
}

// With the fetch failed, the page says so. The TSX keeps the hinted header
// over an empty list with no word of the failure (its error state is
// behind `if (!album)`); the port keeps the error state it had.
func TestHintGivesWayToTheError(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 1200, false)
	s.update(func() { s.tab = "albums" })
	restPage(tt)
	// The fixture has no album behind this card: GetAlbum is a 404.
	if err := tt.Click("Ohms"); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	if s.peekHintAlbum("al-saved-8") == nil {
		t.Fatal("no hint was left")
	}
	if !tt.HasText("Nothing here.") {
		t.Errorf("the album failed to load and the page doesn't say so: %q", tt.Texts())
	}
}

// TrackRow.tsx:142-164: a row's artist link hints the artist, and its
// title and album column hint the album, so the page they open paints its
// header at once.
func TestTrackRowLinksLeaveHints(t *testing.T) {
	open := func() (*Shell, *ui.Tester) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		holdEntities(t, s)
		restPage(tt)
		return s, tt
	}
	track := fixtureSongs[0] // Sleeptalk, on Sleeptalk (Deluxe)

	// The album column.
	s, tt := open()
	if err := tt.Click(track.Album.Name); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != track.Album.ID {
		t.Fatalf("the album column went to %+v", r)
	}
	if h := s.peekHintAlbum(track.Album.ID); h == nil || h.Name != track.Album.Name {
		t.Errorf("the album column left no hint: %+v", h)
	}
	if !tt.HasText("ALBUM") || !tt.HasText("Play") {
		t.Errorf("the album page opened from a row shows no header while its fetch is out: %q", tt.Texts())
	}

	// The title, which links to the album wherever the album column shows.
	s, tt = open()
	// The row is labeled with the title too, so the link is found by where
	// it sits: past the artwork, on the row's first line.
	row, ok := tt.Find(track.Name)
	if !ok {
		t.Fatalf("no %q row", track.Name)
	}
	tt.ClickAt(ui.Point{X: row.X + 70, Y: row.Y + 16})
	restPage(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != track.Album.ID {
		t.Fatalf("the title went to %+v", r)
	}
	if h := s.peekHintAlbum(track.Album.ID); h == nil || h.Name != track.Album.Name {
		t.Errorf("the title left no album hint: %+v", h)
	}

	// The artist link.
	s, tt = open()
	artist := track.Artists[0]
	if err := tt.Click(artist.Name); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != artist.ID {
		t.Fatalf("the artist link went to %+v", r)
	}
	if h := s.peekHintArtist(artist.ID); h == nil || h.Name != artist.Name {
		t.Errorf("the artist link left no hint: %+v", h)
	}
	if !tt.HasText("ARTIST") {
		t.Errorf("the artist page opened from a row shows no header while its fetch is out: %q", tt.Texts())
	}
}

// The detail pages' own links hint as the TSX's do: the album hero's
// artists (AlbumPage.tsx:262), the artist page's album cards and related
// artists (ArtistPage.tsx:353-395).
func TestDetailPageLinksLeaveHints(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 2600, false)
	s.update(func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	settle(tt)
	if err := tt.Click("Holding Absence"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if h := s.peekHintArtist("ar-holding-absence"); h == nil || h.Name != "Holding Absence" {
		t.Errorf("a related artist's card left no hint: %+v", h)
	}
	s.update(func() { s.nav.back() })
	settle(tt)
	if err := tt.Click("Crash & Burn"); err != nil { // a single's card
		t.Fatal(err)
	}
	settle(tt)
	r := s.nav.current()
	if r.kind != "album" {
		t.Fatalf("the album card went to %+v", r)
	}
	if h := s.peekHintAlbum(r.id); h == nil || h.Name != "Crash & Burn" {
		t.Errorf("the artist page's album card left no hint: %+v", h)
	}

	s, tt, _ = newTestShell(t, 1280, 800, true)
	s.update(func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	a, _ := s.b.GetAlbum("al-1")
	if err := tt.Click(a.Artists[0].Name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" {
		t.Fatalf("the hero's artist went to %+v", r)
	}
	if h := s.peekHintArtist(a.Artists[0].ID); h == nil || h.Name != a.Artists[0].Name {
		t.Errorf("the album hero's artist link left no hint: %+v", h)
	}
}

// hintedFrame draws the one frame after a click that navigated, with the
// page's fetch still out: what the listener sees first.
func hintedFrame(t *testing.T, s *Shell, tt *ui.Tester, what, kind, id string, texts ...string) {
	t.Helper()
	tt.Frame()
	if r := s.nav.current(); r.kind != kind || r.id != id {
		t.Fatalf("%s went to %+v, want the %s %s", what, r, kind, id)
	}
	// Whole texts, not parts of them: the Library under the page has an
	// ALBUMS tab and the same albums' names in its rows, and only a hero
	// says ALBUM or ARTIST.
	shown := tt.Texts()
	for _, want := range texts {
		if !slices.Contains(shown, want) {
			t.Errorf("%s: the first frame of the %s page shows no %q while its fetch is out (the TSX paints the hinted header): %q", what, kind, want, shown)
		}
	}
}

// NowPlayingBar.tsx:399-447: the bar's cover and its title both
// hintAlbum(shownTrack.album) before they navigate, so the album page's
// header is there on its first frame (aria.fm-i24e.24). They left none, and
// the page opened on its whole skeleton unless the hover's warm had landed.
func TestBarAlbumLinksLeaveHints(t *testing.T) {
	track := fixtureSongs[3] // what the fixture plays
	for _, link := range []string{"the cover", "the title"} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		holdEntities(t, s) // the hover's warm is held with the page's fetch
		restPage(tt)
		// The two share a label; the cover is the first, and the title sits
		// past it on the cell's first line.
		cover, ok := tt.Find("Go to album " + track.Album.Name)
		if !ok {
			t.Fatalf("the bar has no link to %q: %q", track.Album.Name, tt.Texts())
		}
		x, y := cover.X+cover.W/2, cover.Y+cover.H/2
		if link == "the title" {
			x, y = cover.X+cover.W+12+10, cover.Y+19
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		hintedFrame(t, s, tt, "the bar's "+link[4:], "album", track.Album.ID, "ALBUM")
		if h := s.peekHintAlbum(track.Album.ID); h == nil || h.Name != track.Album.Name {
			t.Errorf("%s left no album hint: %+v", link, h)
		}
		restPage(tt)
		shot(t, tt, "hint-from-the-bar-"+link[4:])
	}
}

// TrackRow.tsx:170-179, and the same in NowPlayingBar.tsx:451-459 and
// CommandPalette.tsx:337-347: a track menu's Go to artist hints the artist
// it found among the track's, and its Go to album the track's album.
func TestTrackMenuGoToEntriesLeaveHints(t *testing.T) {
	track := fixtureSongs[4] // Neon Grave, on Dark Sun: not the one playing
	for _, c := range []struct {
		item, kind, id string
		texts          []string
	}{
		{"Go to album", "album", track.Album.ID, []string{"ALBUM"}},
		{"Go to artist", "artist", track.Artists[0].ID, []string{"ARTIST"}},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, true)
		holdEntities(t, s)
		restPage(tt)
		if err := tt.RightClick(track.Name); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if err := tt.Click(c.item); err != nil {
			t.Fatalf("%v (the menu: %q)", err, tt.Texts())
		}
		hintedFrame(t, s, tt, "a row's "+c.item, c.kind, c.id, c.texts...)
		restPage(tt)
		shot(t, tt, "hint-from-the-menu-"+c.kind)
	}

	// A track of several artists: the submenu's entry hints the one chosen.
	s, tt, _ := newTestShell(t, 1280, 800, true)
	two := track
	two.Artists = []types.Artist{track.Artists[0], {ID: "ar-guest", URI: "uri:ar-guest", Name: "A Guest"}}
	for _, it := range s.trackMenu(&two) {
		if it.label != "Go to artist" {
			continue
		}
		if len(it.submenu) != 2 {
			t.Fatalf("Go to artist lists %d artists", len(it.submenu))
		}
		s.update(it.submenu[1].onSelect)
	}
	settle(tt)
	if h := s.peekHintArtist("ar-guest"); h == nil || h.Name != "A Guest" {
		t.Errorf("the submenu's artist left no hint: %+v", h)
	}
	if h := s.peekHintArtist(track.Artists[0].ID); h != nil {
		t.Errorf("the artist not chosen was hinted: %+v", h)
	}
}

// An album menu's Go to artist hints the artist: on the album page
// (AlbumPage.tsx:224-228) and on the palette's album rows
// (CommandPalette.tsx:359-364) as in the TSX, and from the Library's cards,
// the artist page's and the bar's cover, whose TSX callers pass a navArtist
// that only navigates (LibraryGrids.tsx:95, ArtistPage.tsx:228,
// NowPlayingBar.tsx:407; aria.fm-i24e.33, decided native).
func TestAlbumMenuGoToArtistHints(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	album := func(artist string) *types.Album {
		return &types.Album{ID: "al-of-" + artist, URI: "uri:al-of-" + artist, Name: "By " + artist,
			Artists: []types.Artist{{ID: artist, URI: "uri:" + artist, Name: "Name of " + artist}}}
	}
	goTo := func(items []menuItem) {
		t.Helper()
		for _, it := range items {
			if it.label == "Go to artist" {
				s.update(it.onSelect)
				return
			}
		}
		t.Fatal("the album menu has no Go to artist")
	}
	goTo(s.albumPageMenu(album("ar-page")))
	goTo(s.paletteAlbumMenu(album("ar-palette")))
	goTo(s.albumMenu(album("ar-card")))
	settle(tt)
	// A card's and the bar cover's hint too, where the TSX's don't
	// (aria.fm-i24e.33, decided native).
	for _, id := range []string{"ar-page", "ar-palette", "ar-card"} {
		if h := s.peekHintArtist(id); h == nil || h.Name != "Name of "+id {
			t.Errorf("Go to artist left no hint for %s: %+v", id, h)
		}
	}
}

// heldArtists is the fixture with GetArtist alone held: an album page loads
// and the artist its hero warms, and its menu goes to, does not.
type heldArtists struct {
	*fixture
	gate chan struct{}
}

func (h *heldArtists) GetArtist(id string) (*types.Artist, error) {
	holdOn(h.gate)
	return h.fixture.GetArtist(id)
}

// And through the window: the album page's own menu.
func TestAlbumPageMenuGoToArtistPaintsTheHeader(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	h := &heldArtists{fixture: s.b.(*fixture), gate: make(chan struct{})}
	s.b = h
	t.Cleanup(func() { openGate(h.gate) })
	s.update(func() { s.navigate(route{kind: "album", id: "al-2"}) })
	restPage(tt)
	if _, done := peek[*types.Artist](s, "artist:ar-dayseeker"); done {
		t.Fatal("the artist is already loaded: the page would paint without a hint")
	}
	if err := tt.RightClick("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Go to artist"); err != nil {
		t.Fatalf("%v (the menu: %q)", err, tt.Texts())
	}
	hintedFrame(t, s, tt, "the album page's Go to artist", "artist", "ar-dayseeker", "ARTIST")
}

// Opening an album from a card, the panel shows skeletons until the album
// lands. The rows then enter on the sections' beat, rising out of nothing,
// where they replaced the skeletons in one frame (aria.fm-z7px).
func TestAlbumRowsFadeInOverTheSkeleton(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, true) // nothing playing, so nothing moves s.now
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	s.update(func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	restPage(tt)
	full, err := s.b.GetAlbum("al-1")
	if err != nil {
		t.Fatal(err)
	}
	a := types.Album{ID: full.ID, URI: full.URI, Name: full.Name, AlbumType: full.AlbumType, Artists: full.Artists,
		Images: full.Images, Tracks: &types.AlbumTracksPage{Total: full.Tracks.Total}}
	release := holdEntities(t, s)
	s.update(func() {
		s.hintAlbum(&a)
		s.navAlbum("al-1")
	})
	// Up to the frame the rows come in with, and no further: each frame moves
	// the fade on by 16 ms, and how many follow is up to how the rest of the
	// page's updates bunch together (aria.fm-2g5d).
	pump := func() {
		for {
			if _, in := tt.Find("Midnight Lucidity"); in {
				return
			}
			select {
			case fn := <-testUpdates:
				landUpdate(fn)
				tt.Frame()
			case <-time.After(2 * time.Second):
				return
			}
		}
	}
	for range 30 { // the page's own transition run out, the skeleton up
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Advance(time.Second) // a slow album, and nobody touching anything
	release()
	pump()
	// The brightest of a row's title, which the rows' fade carries.
	title := func() float64 {
		r, ok := tt.Find("Midnight Lucidity")
		if !ok {
			return -1
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		best := 0.0
		for y := int((r.Y + 4) * sc); y < int((r.Y+r.H-4)*sc); y++ {
			for x := int((r.X + 40) * sc); x < int((r.X+200)*sc); x++ {
				c := img.RGBAAt(x, y)
				best = max(best, 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B))
			}
		}
		return best
	}
	// The skeleton is on its way out over the first few. Seven frames on,
	// rows that fade in are not half there and ones that don't nearly are.
	for range 7 {
		tt.Frame()
	}
	first := title()
	if first < 0 {
		t.Fatalf("no rows once the album landed: %q", tt.Texts())
	}
	settle(tt)
	tt.Advance(time.Second)
	tt.Frame()
	rest := title()
	if first > rest*0.6 {
		t.Errorf("the rows came in at %.0f of their %.0f 112 ms after the album landed: they replaced the skeleton at once", first, rest)
	}
}
