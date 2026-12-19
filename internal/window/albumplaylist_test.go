package window

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// awaitCall waits for the UI to make the call named, past the fetches
// the page made on its way there.
func awaitCall(t *testing.T, calls chan string, want string) {
	t.Helper()
	for range 20 {
		if got := next(t, calls); got == want {
			return
		}
	}
	t.Fatalf("the UI never called %q", want)
}

// The album's hero: its type, name, artist, year, counts and length, and
// every track of it once the second fetch lands.
func TestAlbumPage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	settle(tt)
	shot(t, tt, "album-1280")
	for _, want := range []string{"ALBUM", "Creature In The Black Night", "Dayseeker", "October 2015 · 14 tracks · 49m 30s", "Play", "Crawl Back To My Coffin"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// The list builds the rows in view (aria.fm-i24e.19.9): the last track,
	// from the second fetch, is at its end.
	st := pageState(s, route{kind: "album", id: "al-1"}, func() *albumState { return nil })
	st.scroll.ScrollTo(0, math.MaxFloat32)
	restPage(tt)
	if !tt.HasText("Deep Cut 14") {
		t.Errorf("no %q at the end of the list: %q", "Deep Cut 14", tt.Texts())
	}
	// The rows are numbered and the album column is gone, as hideAlbum
	// and trackNumber ask.
	if !tt.HasText("14") {
		t.Errorf("no track numbers: %q", tt.Texts())
	}
}

// A single-artist album hides the artist sub-line on its rows; the page's
// own artist link still goes to the artist.
func TestAlbumArtistLink(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-2"})
	retouch(s)
	settle(tt)
	if err := tt.Click("Dayseeker"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-dayseeker" {
		t.Fatalf("the hero's artist went to %+v", r)
	}
}

// Play starts the album in its own context, and a row starts it at that
// row; a right-click on the hero opens the album's menu.
func TestAlbumPlayAndMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-2"})
	retouch(s)
	settle(tt)
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "play-context")
	settle(tt)
	if s.pendingPlayURI != "spotify:album:al-2" {
		t.Errorf("hero Play pends %q", s.pendingPlayURI)
	}
	if err := tt.RightClick("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "album-menu-1280")
	for _, want := range []string{"Save to your library", "Start radio", "Go to artist", "Copy link to album"} {
		if !tt.HasText(want) {
			t.Errorf("the album menu lacks %q: %q", want, tt.Texts())
		}
	}
}

// The focus-track hint centers its row once the list is laid out.
func TestAlbumFocusTrackScrolls(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 620, false)
	s.hintFocusTrack("al-1", "spotify:track:fx-1-Deep Cut 14")
	retouch(s)
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	settle(tt)
	// The glide to a row this far down takes a little over a second, and
	// the aim is done a few frames after it stops (aria.fm-u8kl: it used
	// to be called done here by the frames drawn, not by arriving).
	tt.Advance(2 * time.Second)
	tt.Frame()
	st := pageState(s, route{kind: "album", id: "al-1"}, func() *albumState { return &albumState{} })
	// v0.11 kept the URI still to center (st.center) until the aim landed;
	// 1.0's list lands it itself, once a visit (didScroll), so the row is
	// looked for where it was centered: in the window (aria.fm-gt8g).
	if !st.didScroll {
		t.Error("the hinted row was never aimed at")
	}
	// Centered in the list's own box, as v0.11's aim put it (listAim:
	// the row's top at (view.H - row.H)/2 into the view), within a sixth
	// of a row: the list's box is what assistive technology reads of it
	// (aria.fm-gt8g.21).
	r, ok := tt.Find("Deep Cut 14")
	if !ok {
		t.Fatalf("the hinted row is not shown: %q", tt.Texts())
	}
	var view ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleList && a.Bounds.Y <= r.Y && r.Y+r.H <= a.Bounds.Y+a.Bounds.H {
			view = a.Bounds
			break
		}
	}
	if view.H == 0 {
		t.Fatalf("no list holds the hinted row at %+v", r)
	}
	if mid, row := view.Y+view.H/2, r.Y+r.H/2; row < mid-r.H/6 || row > mid+r.H/6 {
		t.Errorf("the hinted row was never centered: its middle is at %v, the list's (%+v) at %v", row, view, mid)
	}
	if st.scroll.Y() <= 0 {
		t.Errorf("the list did not scroll: Y %v of %v", st.scroll.Y(), st.scroll.MaxY())
	}
	if got := s.takeFocusTrack("al-1"); got != "" {
		t.Errorf("the hint survived its page: %q", got)
	}
}

// An album the backend doesn't have shows EmptyState saying so, and not
// the error's own text.
func TestAlbumLoadFailure(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-nope"})
	retouch(s)
	settle(tt)
	for _, want := range []string{"Nothing here.", "The link may be wrong, or what it led to was removed."} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "al-nope") {
			t.Errorf("the page shows the error's own text: %q", text)
		}
	}
}

// The playlist's hero: private, its owner, the decoded description, and
// the counts over the tracks that survived the null filter.
func TestPlaylistPage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-1"})
	retouch(s)
	settle(tt)
	shot(t, tt, "playlist-1280")
	for _, want := range []string{"PRIVATE PLAYLIST", "Late Night Drive", "Headlights & long roads.", "by Kaylin · 9 tracks · 30m 06s", "Sleeptalk"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// The item Spotify returned without a track is dropped, so eight of
	// the nine draw.
	st := pageState(s, route{kind: "playlist", id: "pl-1"}, func() *playlistState { return &playlistState{} })
	if st.scroll.MaxY() <= 0 {
		t.Errorf("the playlist did not fill its page")
	}
}

// A playlist with no cover draws the ListMusic glyph, and one owned by
// somebody else offers Save rather than Edit.
func TestPlaylistNotOwned(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-2"})
	retouch(s)
	settle(tt)
	if !tt.HasText("PLAYLIST") || tt.HasText("PRIVATE PLAYLIST") {
		t.Errorf("pl-2 is public: %q", tt.Texts())
	}
	if err := tt.RightClick("Gym"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Save to your library", "Copy link to playlist"} {
		if !tt.HasText(want) {
			t.Errorf("the menu lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Edit details") || tt.HasText("Delete playlist") {
		t.Errorf("a playlist the listener doesn't own offered Edit/Delete: %q", tt.Texts())
	}
}

// The listener's own playlist offers Edit details, whose dialog saves the
// new name into the open page.
func TestPlaylistEditDetails(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-1"})
	retouch(s)
	settle(tt)
	if err := tt.RightClick("Late Night Drive"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Edit details"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "playlist-edit-1280")
	for _, want := range []string{"Edit details", "NAME", "DESCRIPTION", "Public playlist", "Cancel", "Save"} {
		if !tt.HasText(want) {
			t.Errorf("the edit dialog lacks %q: %q", want, tt.Texts())
		}
	}
	tt.Type(" II")
	settle(tt)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "change-playlist")
	settle(tt)
	if !tt.HasText("Late Night Drive II") || !tt.HasText("Playlist updated") {
		t.Errorf("after Save: %q", tt.Texts())
	}
}

// Escape closes a dialog without popping the page under it.
func TestPlaylistDialogEscape(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-1"})
	retouch(s)
	settle(tt)
	s.editPlaylist(&types.Playlist{ID: "pl-1", Name: "Late Night Drive"})
	retouch(s)
	settle(tt)
	if !tt.HasText("Edit details") {
		t.Fatalf("the dialog didn't open: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("Edit details") {
		t.Errorf("Escape left the dialog open: %q", tt.Texts())
	}
	if r := s.nav.current(); r.kind != "playlist" {
		t.Errorf("Escape also popped the page: %+v", r)
	}
}

// Delete unfollows the playlist, drops it from the cached list and leaves
// the page showing it.
func TestPlaylistDelete(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-1"})
	retouch(s)
	settle(tt)
	// Warm the cached list the menu and the Library tab read.
	_, _, _ = load(s, "user:playlists", func(b Backend) ([]types.Playlist, error) { return b.GetMyPlaylistsAll() })
	settle(tt)
	s.deletePlaylist(&types.Playlist{ID: "pl-1", Name: "Late Night Drive"})
	retouch(s)
	settle(tt)
	shot(t, tt, "playlist-delete-1280")
	if !tt.HasText("Delete “Late Night Drive”?") || !tt.HasText("Delete playlist") {
		t.Errorf("the confirm lacks its copy: %q", tt.Texts())
	}
	if err := tt.Click("Delete playlist"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "unfollow-playlist")
	settle(tt)
	if !tt.HasText("Playlist deleted") {
		t.Errorf("no toast after deleting: %q", tt.Texts())
	}
	if r := s.nav.current(); r.kind == "playlist" && r.id == "pl-1" {
		t.Error("the deleted playlist's page stayed open")
	}
	lists, _ := peek[[]types.Playlist](s, "user:playlists")
	for _, p := range lists {
		if p.ID == "pl-1" {
			t.Error("the deleted playlist is still in the cached list")
		}
	}
}

// "+ New playlist" in a track's Add-to-playlist submenu names a playlist,
// creates it with that track and puts it at the front of the list.
func TestNewPlaylistFromTrackMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Add to playlist"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("+ New playlist"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "new-playlist-1280")
	if !tt.HasText("New playlist") || !tt.HasText("NAME") {
		t.Errorf("the prompt lacks its title or its field: %q", tt.Texts())
	}
	// A TextInput's value is not among the frame's texts, so the default
	// name is read from the state the dialog edits.
	if op := featureState(s, "playlistops", newPlaylistOps); op.newName != "New Playlist" {
		t.Errorf("the prompt opened on %q", op.newName)
	}
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "create-playlist")
	settle(tt)
	if !tt.HasText(`Created "New Playlist"`) {
		t.Errorf("no toast after creating: %q", tt.Texts())
	}
	if s.newPlaylistOpen {
		t.Error("the prompt stayed open after creating")
	}
	lists, _ := peek[[]types.Playlist](s, "user:playlists")
	if len(lists) == 0 || lists[0].ID != "pl-new" {
		t.Errorf("the new playlist isn't at the front: %+v", lists)
	}
}

// TestDetailScreenshots writes the two pages at the widths the layout
// changes at into $ARIA_SHOTS, for looking at.
func TestDetailScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		for _, p := range []route{{kind: "album", id: "al-1"}, {kind: "playlist", id: "pl-1"}} {
			s, tt, _ := newTestShell(t, sz.w, sz.h, false)
			s.navigate(p)
			retouch(s)
			settle(tt)
			tt.Advance(time.Second)
			tt.Frame()
			shot(t, tt, fmt.Sprintf("%s-%dx%d", p.kind, sz.w, sz.h))
		}
	}
	// The three dialogs, at the width they stop being 420/460/400 wide.
	for _, sz := range []struct{ w, h int }{{1280, 800}, {420, 760}} {
		s, tt, _ := newTestShell(t, sz.w, sz.h, false)
		s.requestNewPlaylist([]string{fixtureSongs[0].URI})
		retouch(s)
		settle(tt)
		shot(t, tt, fmt.Sprintf("new-playlist-%dx%d", sz.w, sz.h))

		s, tt, _ = newTestShell(t, sz.w, sz.h, false)
		s.editPlaylist(&types.Playlist{ID: "pl-1", Name: "Late Night Drive", Description: "Headlights & long roads."})
		retouch(s)
		settle(tt)
		shot(t, tt, fmt.Sprintf("edit-details-%dx%d", sz.w, sz.h))

		s, tt, _ = newTestShell(t, sz.w, sz.h, false)
		s.deletePlaylist(&types.Playlist{ID: "pl-1", Name: "Late Night Drive"})
		retouch(s)
		settle(tt)
		shot(t, tt, fmt.Sprintf("delete-playlist-%dx%d", sz.w, sz.h))
	}
}

// An album carrying no track list at all — what a list or search response
// gives — draws its hero and an empty list rather than panicking.
func TestAlbumWithoutTrackList(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-hint"})
	retouch(s)
	settle(tt)
	for _, want := range []string{"COMPILATION", "Hinted Only", "0 tracks · 0s"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
}

func TestPlainDescription(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"", ""},
		{"  plain  ", "plain"},
		{"Headlights &amp; <a href=\"#\">long roads</a>.", "Headlights & long roads."},
		{"<script>alert(1)</script>ok", "alert(1)ok"},
		{"&lt;b&gt;not markup&lt;/b&gt;", "<b>not markup</b>"},
	} {
		if got := plainDescription(c.raw); got != c.want {
			t.Errorf("plainDescription(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestFormatReleaseDate(t *testing.T) {
	for _, c := range []struct{ date, stated, want string }{
		{"1981-12-25", "day", "December 25, 1981"},
		{"1981-12", "month", "December 1981"},
		{"1981", "year", "1981"},
		{"1981-12-25", "", "December 25, 1981"},
		{"1981-12", "", "December 1981"},
		{"nope", "", ""},
		{"", "day", ""},
		// A precision claiming more than the string carries falls back to
		// what is actually there.
		{"1981", "day", "1981"},
		{"1981-13-01", "day", "1981"},
	} {
		if got := formatReleaseDate(c.date, c.stated); got != c.want {
			t.Errorf("formatReleaseDate(%q, %q) = %q, want %q", c.date, c.stated, got, c.want)
		}
	}
}

func TestFmtDetailDuration(t *testing.T) {
	for _, c := range []struct {
		ms   int
		want string
	}{
		{0, "0s"},
		{48_000, "48s"},
		{(42*60 + 5) * 1000, "42m 05s"},
		{(83 * 60) * 1000, "1h 23m"},
		{-5, "0s"},
	} {
		if got := fmtDetailDuration(c.ms); got != c.want {
			t.Errorf("fmtDetailDuration(%d) = %q, want %q", c.ms, got, c.want)
		}
	}
}

// Rows share the album's artists on a single-artist album, so their sub-
// line is hidden; a guest on one track brings it back.
func TestSingleArtistAlbum(t *testing.T) {
	a := &types.Album{Artists: []types.Artist{{ID: "a1"}, {ID: "a2"}}}
	same := &types.Track{Artists: []types.Artist{{ID: "a2"}, {ID: "a1"}}}
	guest := &types.Track{Artists: []types.Artist{{ID: "a1"}, {ID: "a2"}, {ID: "a3"}}}
	other := &types.Track{Artists: []types.Artist{{ID: "a1"}, {ID: "a9"}}}
	if !singleArtistAlbum(a, same) {
		t.Error("the same artists in another order read as different")
	}
	if singleArtistAlbum(a, guest) || singleArtistAlbum(a, other) {
		t.Error("a guest artist was taken for the album's own")
	}
}
