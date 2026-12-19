package window

import (
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"

	"github.com/egoist/mygo/ui"
)

// lib/entityCache's warmAlbum / warmArtist: the page under the pointer is
// fetched before it is asked for, and its cover once it lands
// (prefetchAlbumCovers / prefetchArtistImages), so it paints at once.

func TestWarmAlbumFetchesTheAlbumThenItsCover(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	const id = "al-1"
	s.update(func() {
		s.forget("album:" + id)
		s.warmAlbum(id)
	})
	settle(tt)
	a, ok := peek[*types.Album](s, "album:"+id)
	if !ok || a == nil {
		t.Fatal("the album wasn't fetched")
	}
	// The next hovered frame, with the album in hand.
	s.update(func() { s.warmAlbum(id) })
	settle(tt)
	if _, asked := s.art.m[artURL(a.Images, "large")]; !asked {
		t.Fatal("its cover wasn't asked for")
	}
}

func TestWarmArtistFetchesTheArtistThenItsImage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	const id = "ar-dayseeker"
	s.update(func() {
		s.forget("artist:" + id)
		s.warmArtist(id)
	})
	settle(tt)
	a, ok := peek[*types.Artist](s, "artist:"+id)
	if !ok || a == nil {
		t.Fatal("the artist wasn't fetched")
	}
	s.update(func() { s.warmArtist(id) })
	settle(tt)
	if len(a.Images) > 0 {
		if _, asked := s.art.m[artURL(a.Images, "large")]; !asked {
			t.Fatal("their image wasn't asked for")
		}
	}
}

// Every surface the TSX warms from: the bar's cover and title
// (NowPlayingBar), a row's album column (TrackRow), and every artist link
// (TrackRow, NowPlayingBar, CommandPalette's ArtistLinks).
func TestHoverWarms(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tr := s.st.track
	hover := func(label, key string) {
		t.Helper()
		s.update(func() { s.forget(key) })
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		settle(tt)
		if _, ok := s.cache[key]; !ok {
			t.Errorf("hovering %q didn't warm %s", label, key)
		}
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		settle(tt)
	}
	hover("Go to album "+tr.Album.Name, "album:"+tr.Album.ID)
	hover(tr.Artists[0].Name, "artist:"+tr.Artists[0].ID)
}

// App.tsx's ensureAccountProfile at sign-in, with warmImage on the avatar:
// the Account tab opens with both in hand, not on a skeleton.
func TestSignedInWarmsTheAccountProfile(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	settle(tt)
	if _, ok := peek[*webapi.CurrentUser](s, "account-profile"); !ok {
		t.Fatal("the profile wasn't fetched at sign-in")
	}
}
