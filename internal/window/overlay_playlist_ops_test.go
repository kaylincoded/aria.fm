package window

import (
	"errors"
	"testing"

	"aria.fm/pkg/types"
)

// NewPlaylistModal's input is autoFocus with onFocus={select()}
// (playlistOps.tsx:164-167): the default name is selected, so typing
// replaces it (aria.fm-i24e.19.22).
func TestNewPlaylistTypingReplacesTheDefaultName(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	asHandler(s, func() { s.requestNewPlaylist(nil) })
	settle(tt)
	op := featureState(s, "playlistops", newPlaylistOps)
	if op.newName != "New Playlist" {
		t.Fatalf("the prompt opened on %q", op.newName)
	}
	shot(t, tt, "new-playlist-default-selected")
	tt.Type("Road Trip")
	settle(tt)
	if op.newName != "Road Trip" {
		t.Errorf("typing into the fresh prompt gives %q, want %q", op.newName, "Road Trip")
	}
	// Only the arrival selects: what is typed next is added.
	tt.Type(" 2")
	settle(tt)
	if op.newName != "Road Trip 2" {
		t.Errorf("typing on gives %q, want %q", op.newName, "Road Trip 2")
	}
	// A second prompt selects its default again.
	asHandler(s, func() { s.newPlaylistOpen = false })
	settle(tt)
	asHandler(s, func() { s.requestNewPlaylist(nil) })
	settle(tt)
	tt.Type("Gym")
	settle(tt)
	if op.newName != "Gym" {
		t.Errorf("the second prompt gives %q, want %q", op.newName, "Gym")
	}
}

// addCreatedPlaylistWithUris caches the playlist as soon as it exists and
// never throws, and NewPlaylistModal closes when it returns
// (addToPlaylist.ts:34-45, playlistOps.tsx:136-145). With the create done
// and the seeding failed, the playlist is in the list and the prompt is
// gone: there is no Create left to press a second time.
func TestCreatePlaylistWhenSeedingFails(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, false)
	rb.addTracksErr = errors.New("nope")
	asHandler(s, func() { s.trackMenu(s.st.track) }) // lists the playlists
	settle(tt)
	asHandler(s, func() { s.requestNewPlaylist([]string{fixtureSongs[0].URI}) })
	settle(tt)
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if n := len(s.toasts.items); n != 1 || s.toasts.items[0].msg != "Couldn't create playlist: nope" {
		t.Errorf("toasts after the seeding failed: %+v", s.toasts.items)
	}
	lists, _ := peek[[]types.Playlist](s, "user:playlists")
	if len(lists) == 0 || lists[0].ID != "pl-new" {
		t.Errorf("the playlist was created (CreatePlaylist ×%d) and is not in the cached list", rb.creates.Load())
	}
	if s.newPlaylistOpen {
		t.Errorf("the prompt stayed open over a playlist that already exists")
		// What the listener does next: Create again.
		if err := tt.Click("Create"); err == nil {
			settle(tt)
			if n := rb.creates.Load(); n > 1 {
				t.Errorf("a second Create made a second playlist: CreatePlaylist ×%d", n)
			}
		}
	}
}

// The modal closes when the create itself fails too: the toast says why.
func TestCreatePlaylistFailureClosesThePrompt(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, false)
	rb.createErr = errors.New("nope")
	asHandler(s, func() { s.trackMenu(s.st.track) })
	settle(tt)
	asHandler(s, func() { s.requestNewPlaylist([]string{fixtureSongs[0].URI}) })
	settle(tt)
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if n := len(s.toasts.items); n != 1 || s.toasts.items[0].msg != "Couldn't create playlist: nope" {
		t.Errorf("toasts after the create failed: %+v", s.toasts.items)
	}
	if s.newPlaylistOpen {
		t.Error("the prompt stayed open after the create failed")
	}
	if lists, _ := peek[[]types.Playlist](s, "user:playlists"); len(lists) > 0 && lists[0].ID == "pl-new" {
		t.Error("a playlist that was never created is in the cached list")
	}
}
