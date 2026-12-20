package window

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Taking something out of the library (aria.fm-0hrx.21). What can be put
// back is not a question: it happens, and a toast offers Undo. Only
// deleting a playlist of the listener's own asks first.

// A toast may carry one action: a word after the message, which runs what
// it was given and takes the toast away.
func TestAToastsAction(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	ran := 0
	s.toastAction("Moved it.", toastInfo, "", "Undo", func() { ran++ })
	retouch(s)
	s.toast("Plain.", toastInfo, "")
	retouch(s)
	settle(tt)
	// The word once: 1.0's tester lists a label only where it says more
	// than the texts inside it; v0.11's listed the button's name and its
	// word (aria.fm-gt8g).
	if got := after(t, tt, "Moved it.", 1); got[0] != "Undo" {
		t.Fatalf("after the message come %q, want the action", got)
	}
	// The action is after the message and before the x, on its line.
	msg, act, x := place(t, tt, "Moved it."), place(t, tt, "Undo"), place(t, tt, "Dismiss")
	if act.X < msg.X+msg.W || act.X+act.W > x.X || act.Y+act.H < msg.Y || act.Y > msg.Y+msg.H {
		t.Errorf("the action at %+v is not between the message at %+v and the x at %+v", act, msg, x)
	}
	// One toast has an action, so one Undo: the plain one has none.
	if n := len(slices.DeleteFunc(tt.Texts(), func(s string) bool { return s != "Undo" })); n != 1 {
		t.Errorf("%d texts say Undo, want the one button's word", n)
	}
	shot(t, tt, "toast-action")
	tap(t, tt, "Undo")
	if ran != 1 || tt.HasText("Moved it.") || !tt.HasText("Plain.") {
		t.Errorf("after Undo: ran %d times, texts %q", ran, tt.Texts())
	}
}

// It has to be read and then reached, so it stays as long as a sticky
// toast counts; the same message again counts again, with the new action.
func TestAToastWithAnActionStaysLonger(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	first, second := 0, 0
	s.toastAction("Moved it.", toastInfo, "", "Undo", func() { first++ })
	retouch(s)
	s.toast("Plain.", toastInfo, "")
	retouch(s)
	settle(tt)
	tt.Advance(toastTTL + 500*time.Millisecond)
	settle(tt)
	if tt.HasText("Plain.") || !tt.HasText("Moved it.") {
		t.Fatalf("after %v: %q; want the plain toast gone and the one with an action there", toastTTL, tt.Texts())
	}
	s.toastAction("Moved it.", toastInfo, "", "Undo", func() { second++ })
	retouch(s)
	settle(tt)
	tt.Advance(toastStickyTTL - time.Second)
	settle(tt)
	if !tt.HasText("Moved it.") {
		t.Fatal("pushed again, the toast did not count again")
	}
	tap(t, tt, "Undo")
	if first != 0 || second != 1 {
		t.Errorf("Undo ran the first action %d times and the second %d, want the second alone", first, second)
	}
	s.toastAction("Moved it.", toastInfo, "", "Undo", func() {})
	retouch(s)
	// The pointer that pressed Undo would rest on the new toast, which
	// holds it (aria.fm-lyq1): it goes elsewhere first.
	tt.MoveTo(ui.Point{X: 600, Y: 400})
	settle(tt)
	tt.Advance(toastStickyTTL + 500*time.Millisecond)
	settle(tt)
	if tt.HasText("Moved it.") {
		t.Errorf("the toast is still there after %v", toastStickyTTL)
	}
}

// removal opens target's menu on the page at r and presses item.
func removal(t *testing.T, s *Shell, tt *ui.Tester, r route, target, item string) {
	t.Helper()
	s.navigate(r)
	retouch(s)
	settle(tt)
	if err := tt.RightClick(target); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tap(t, tt, item)
}

// Removing an album happens at once. When the backend has done it a toast
// names the album and offers Undo, which saves it again.
func TestRemovingAnAlbumOffersUndo(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	rb.albumsSaved = true
	removal(t, s, tt, route{kind: "album", id: "al-2"}, "Dark Sun", "Remove from your library")
	awaitCall(t, calls, "unsave-album")
	settle(tt)
	if saved, _ := s.isSaved(libAlbum, "al-2"); saved {
		t.Fatal("the album is still saved")
	}
	if got := after(t, tt, "Removed “Dark Sun” from your library.", 1); got[0] != "Undo" {
		t.Fatalf("after the toast comes %q, want Undo", got)
	}
	if _, open := tt.Find("Cancel"); open {
		t.Error("removing an album asked first")
	}
	shot(t, tt, "remove-album-undo")
	tap(t, tt, "Undo")
	awaitCall(t, calls, "save-album")
	settle(tt)
	if saved, _ := s.isSaved(libAlbum, "al-2"); !saved || tt.HasText("Removed “Dark Sun”") {
		t.Errorf("after Undo: saved %v, texts %q", saved, tt.Texts())
	}
}

func TestUnfollowingAnArtistOffersUndo(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	rb.artistsFollowed = true
	removal(t, s, tt, route{kind: "artist", id: fixtureArtistID}, "ARTIST", "Unfollow")
	awaitCall(t, calls, "unfollow")
	settle(tt)
	if got := after(t, tt, "Unfollowed Dayseeker.", 1); got[0] != "Undo" {
		t.Fatalf("after the toast comes %q, want Undo", got)
	}
	tap(t, tt, "Undo")
	awaitCall(t, calls, "follow")
	settle(tt)
	if followed, _ := s.isSaved(libArtist, fixtureArtistID); !followed {
		t.Error("Undo did not follow the artist again")
	}
}

// A playlist someone else made is removed the same way, and comes back by
// following it again.
func TestRemovingAFollowedPlaylistOffersUndo(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.setSaved(libPlaylist, "pl-2", true)
	retouch(s)
	removal(t, s, tt, route{kind: "playlist", id: "pl-2"}, "Gym", "Remove from your library")
	awaitCall(t, calls, "unfollow-playlist")
	settle(tt)
	if got := after(t, tt, "Removed “Gym” from your library.", 1); got[0] != "Undo" {
		t.Fatalf("after the toast comes %q, want Undo", got)
	}
	if _, open := tt.Find("Cancel"); open {
		t.Error("removing a playlist someone else made asked first")
	}
	tap(t, tt, "Undo")
	awaitCall(t, calls, "follow-playlist")
	settle(tt)
	if saved, _ := s.isSaved(libPlaylist, "pl-2"); !saved {
		t.Error("Undo did not follow the playlist again")
	}
}

// Saving is not a removal, and says nothing.
func TestSavingAnAlbumOffersNoUndo(t *testing.T) {
	s, tt, calls, _ := rowsShell(t, 1280, 800, false)
	removal(t, s, tt, route{kind: "album", id: "al-2"}, "Dark Sun", "Save to your library")
	awaitCall(t, calls, "save-album")
	settle(tt)
	if tt.HasText("Undo") || tt.HasText("your library.") {
		t.Errorf("saving an album toasted: %q", tt.Texts())
	}
}

// removeFails is a backend that cannot take an album out.
type removeFails struct{ *rowsBackend }

func (removeFails) RemoveSavedAlbums([]string) error { return errors.New("503: upstream") }

// A removal the backend refused did not happen: the album is asked about
// again, the failure is said, and there is nothing to undo.
func TestARemovalThatFailedOffersNoUndo(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, false)
	rb.albumsSaved = true
	s.b = removeFails{rb}
	removal(t, s, tt, route{kind: "album", id: "al-2"}, "Dark Sun", "Remove from your library")
	pbQuiet(nil)
	settle(tt)
	if tt.HasText("Undo") || tt.HasText("Removed") {
		t.Errorf("a removal that failed offers Undo: %q", tt.Texts())
	}
	if !tt.HasText("Could not update library") {
		t.Errorf("the failure was not said: %q", tt.Texts())
	}
}

// Undo puts back what is still out. Saved again from a menu meanwhile, it
// has nothing to do, and must not take the album out again.
func TestUndoAfterSavingAgainDoesNothing(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	rb.albumsSaved = true
	removal(t, s, tt, route{kind: "album", id: "al-2"}, "Dark Sun", "Remove from your library")
	awaitCall(t, calls, "unsave-album")
	settle(tt)
	s.setSaved(libAlbum, "al-2", true)
	retouch(s)
	settle(tt)
	tap(t, tt, "Undo")
	if got := pbQuiet(calls); hasCall(got, "unsave-album") || hasCall(got, "save-album") {
		t.Errorf("Undo on an album saved again called %q", got)
	}
	if saved, _ := s.isSaved(libAlbum, "al-2"); !saved {
		t.Error("Undo took the album out again")
	}
}

func TestRemovedWords(t *testing.T) {
	for _, c := range []struct {
		k          libKind
		name, want string
	}{
		{libAlbum, "Dark Sun", "Removed “Dark Sun” from your library."},
		{libPlaylist, " Gym ", "Removed “Gym” from your library."},
		{libArtist, "Dayseeker", "Unfollowed Dayseeker."},
		// A menu built from a reference that carried no name.
		{libAlbum, "", "Removed from your library."},
		{libArtist, " ", "Unfollowed."},
	} {
		if got := removedWords(c.k, c.name); got != c.want {
			t.Errorf("removedWords(%s, %q) = %q, want %q", c.k, c.name, got, c.want)
		}
	}
}

func TestDeleteWords(t *testing.T) {
	list := func(n int) *types.Playlist {
		return &types.Playlist{Tracks: &types.PlaylistTracksPage{Total: n}}
	}
	for _, c := range []struct {
		p    *types.Playlist
		want string
	}{
		{list(48), "It has 48 songs. People who follow it keep their copy."},
		{list(1), "It has 1 song. People who follow it keep their copy."},
		{list(1200), "It has 1,200 songs. People who follow it keep their copy."},
		// A count nobody gave, and an empty playlist, are not counted.
		{list(0), "People who follow it keep their copy."},
		{&types.Playlist{}, "People who follow it keep their copy."},
	} {
		if got := deleteWords(c.p); got != c.want {
			t.Errorf("deleteWords = %q, want %q", got, c.want)
		}
	}
}

// Deleting a playlist of the listener's own asks: the question names it,
// says what it holds, and its two buttons are Cancel and a destructive
// "Delete playlist". Cancel leaves it alone.
func TestDeletingAPlaylistAsksFirst(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "playlist", id: "pl-1"})
	retouch(s)
	settle(tt)
	if err := tt.RightClick("Late Night Drive"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	pbQuiet(calls)
	tap(t, tt, "Delete playlist")
	// Each button once: 1.0's tester lists a label only where it says more
	// than its text (aria.fm-gt8g).
	want := []string{"Delete “Late Night Drive”?", "It has 9 songs. People who follow it keep their copy.", "Cancel", "Delete playlist"}
	if got := after(t, tt, "Delete “Late Night Drive”?", len(want)); !slices.Equal(got, want) {
		t.Fatalf("the question reads %q, want %q", got, want)
	}
	// Destructive: the button is filled with the theme's destructive color.
	b := place(t, tt, "Delete playlist")
	if px := tt.Image().RGBAAt(int(b.X+6), int(b.Y+b.H/2)); !near(px, s.k.Destructive) {
		t.Errorf("the delete button is filled %v, want the destructive color %v", px, s.k.Destructive)
	}
	shot(t, tt, "playlist-delete-question")
	tap(t, tt, "Cancel")
	if got := pbQuiet(calls); hasCall(got, "unfollow-playlist") || tt.HasText("Delete “Late Night Drive”?") {
		t.Fatalf("Cancel: calls %q, texts %q", got, tt.Texts())
	}

	if err := tt.RightClick("Late Night Drive"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tap(t, tt, "Delete playlist")
	tap(t, tt, "Delete playlist")
	awaitCall(t, calls, "unfollow-playlist")
	settle(tt)
	// It cannot be undone here, so its toast offers nothing.
	if !tt.HasText("Playlist deleted") || tt.HasText("Undo") {
		t.Errorf("after deleting: %q", tt.Texts())
	}
}
