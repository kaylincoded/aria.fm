package window

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// likeRig is the Library in front with a song that can be liked.
func likeRig(t *testing.T) (*Shell, *ui.Tester, *flaky, types.Track) {
	song := fixtureTrack("Brand New Song", "Dark Sun", 200_000, 2)
	song.ID = "brand-new"
	s, tt, b := newFlakyShell(t, 1280, 800, false, func(b *flaky) { b.likable = &song })
	if tt.HasText(song.Name) {
		t.Fatal("the song is listed before it is liked")
	}
	return s, tt, b, song
}

func like(s *Shell, tt *ui.Tester, id string) {
	s.toggleSaved(libTrack, id, "Could not update Liked Songs")
	retouch(s)
	settle(tt)
}

// A song liked with the Library open is on the list at once, first, and
// counted; it used to wait for the page to be left (aria.fm-6kl5).
func TestALikedSongShowsInTheOpenLibrary(t *testing.T) {
	s, tt, _, song := likeRig(t)
	total := s.songs.total
	like(s, tt, song.ID)
	if !tt.HasText(song.Name) || s.songs.tracks[0].ID != song.ID || s.songs.total != total+1 {
		t.Fatalf("after the like: shown %v, first %q, %d songs, want it first of %d", tt.HasText(song.Name), s.songs.tracks[0].Name, s.songs.total, total+1)
	}
	was, now := place(t, tt, "Sleeptalk"), place(t, tt, song.Name)
	if tabs := place(t, tt, "SONGS"); now.Y < tabs.Y+tabs.H || now.Y >= was.Y {
		t.Errorf("the new song is at %+v, want it in view under the tabs at %+v and over the old first at %+v", now, tabs, was)
	}
	shot(t, tt, "library-liked")
	like(s, tt, song.ID)
	if tt.HasText(song.Name) || s.songs.total != total {
		t.Errorf("after taking it back: shown %v, %d songs, want %d", tt.HasText(song.Name), s.songs.total, total)
	}
}

// Further down, the rows in view stay where they are.
func TestALikeKeepsThePlaceInAScrolledLibrary(t *testing.T) {
	s, tt, _, song := likeRig(t)
	s.songsScroll().ScrollTo(0, 600)
	settle(tt)
	row := s.songs.tracks[12].Name
	was := place(t, tt, row)
	like(s, tt, song.ID)
	if now := place(t, tt, row); s.songs.tracks[0].ID != song.ID || now.Y != was.Y {
		t.Errorf("%q moved from %v to %v", row, was.Y, now.Y)
	}
}

func TestALikeThatFailsAddsNothing(t *testing.T) {
	s, tt, b, song := likeRig(t)
	b.failSave = errors.New("down")
	n := b.count("GetSavedTracks")
	like(s, tt, song.ID)
	if tt.HasText(song.Name) || b.count("GetSavedTracks") != n {
		t.Errorf("shown %v, %d more fetches", tt.HasText(song.Name), b.count("GetSavedTracks")-n)
	}
}

// The page asked for after a like can land after the listener took it back,
// still with the song on it.
func TestALikeTakenBackIsNotPutBackByItsRefresh(t *testing.T) {
	s, tt, b, song := likeRig(t)
	b.saved[song.ID] = true // the service still has it
	s.setSaved(libTrack, song.ID, false)
	s.refreshAfterLike(song.ID)
	retouch(s)
	settle(tt)
	if saved, _ := s.isSaved(libTrack, song.ID); saved || tt.HasText(song.Name) {
		t.Errorf("the song came back: saved %v, shown %v", saved, tt.HasText(song.Name))
	}
}
