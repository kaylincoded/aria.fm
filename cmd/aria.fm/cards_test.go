package main

import (
	"testing"

	"aria.fm/pkg/types"
)

// lib/legacy.ts's sdkPlaylist gives a card's owner as display_name || id,
// so a card reads "by <user id>" for an owner Spotify gives no display
// name, as the playlist page's hero already does (aria.fm-i24e.19.48).
func TestPlaylistCardOwnerFallsBackToTheID(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, true)
	rb.playlists = []types.Playlist{
		{ID: "pl-x", URI: "spotify:playlist:pl-x", Name: "Nameless Owner", Owner: types.UserRef{ID: "31abcxyz"}},
		{ID: "pl-y", URI: "spotify:playlist:pl-y", Name: "Named Owner", Owner: types.UserRef{ID: "u2", DisplayName: "Sam"}},
		{ID: "pl-z", URI: "spotify:playlist:pl-z", Name: "No Owner At All"},
	}
	s.forget("user:playlists")
	if err := tt.Click("Playlists"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Nameless Owner") {
		t.Fatalf("no card: %q", tt.Texts())
	}
	for _, want := range []string{"by 31abcxyz", "by Sam", "by —"} {
		if !tt.HasText(want) {
			t.Errorf("no card reads %q: %q", want, tt.Texts())
		}
	}
}
