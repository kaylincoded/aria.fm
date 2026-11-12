package main

import (
	"testing"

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
	<-h.gate
	return h.fixture.GetAlbum(id)
}

func (h *heldBackend) GetArtist(id string) (*types.Artist, error) {
	<-h.gate
	return h.fixture.GetArtist(id)
}

func (h *heldBackend) GetPlaylist(id string) (*types.Playlist, error) {
	<-h.gate
	return h.fixture.GetPlaylist(id)
}

// holdEntities swaps the shell's backend for one that holds GetAlbum,
// GetArtist and GetPlaylist. release lets them land; the test's end does
// too, so nothing is left blocked.
func holdEntities(t *testing.T, s *shell) (release func()) {
	t.Helper()
	h := &heldBackend{fixture: s.b.(*fixture), gate: make(chan struct{})}
	s.b = h
	open := false
	release = func() {
		if !open {
			open = true
			close(h.gate)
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
	s.hintAlbum(&a) // what albumCard does before it navigates
	s.navAlbum("al-2")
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
	if tt.HasText("Couldn't load album") {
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
		s, tt, _ := newTestShell(t, 1100, 800, false)
		holdEntities(t, s)
		s.tab = c.tab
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
	s, tt, _ := newTestShell(t, 1100, 800, false)
	s.tab = "albums"
	restPage(tt)
	// The fixture has no album behind this card: GetAlbum is a 404.
	if err := tt.Click("Ohms"); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	if s.peekHintAlbum("al-saved-8") == nil {
		t.Fatal("no hint was left")
	}
	if !tt.HasText("Couldn't load album") {
		t.Errorf("the album failed to load and the page doesn't say so: %q", tt.Texts())
	}
}

// TrackRow.tsx:142-164: a row's artist link hints the artist, and its
// title and album column hint the album, so the page they open paints its
// header at once.
func TestTrackRowLinksLeaveHints(t *testing.T) {
	open := func() (*shell, *ui.Tester) {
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
	tt.ClickAt(row.X+70, row.Y+16)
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
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	settle(tt)
	if err := tt.Click("Holding Absence"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if h := s.peekHintArtist("ar-holding-absence"); h == nil || h.Name != "Holding Absence" {
		t.Errorf("a related artist's card left no hint: %+v", h)
	}
	s.nav.back()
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
	s.navigate(route{kind: "album", id: "al-1"})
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
