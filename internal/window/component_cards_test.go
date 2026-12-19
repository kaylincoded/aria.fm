package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"

	"github.com/egoist/mygo/ui"
)

// lib/legacy.ts's sdkPlaylist gives a card's owner as display_name || id,
// so a card reads "by <user id>" for an owner who has no display name,
// as the playlist page's hero already does (aria.fm-i24e.19.48).
func TestPlaylistCardOwnerFallsBackToTheID(t *testing.T) {
	s, tt, _, rb := rowsShell(t, 1280, 800, true)
	rb.playlists = []types.Playlist{
		{ID: "pl-x", Name: "Nameless Owner", Owner: types.UserRef{ID: "31abcxyz"}},
		{ID: "pl-y", Name: "Named Owner", Owner: types.UserRef{ID: "u2", DisplayName: "Sam"}},
		{ID: "pl-z", Name: "No Owner At All"},
	}
	onShell(s, tt, func() { s.forget("user:playlists") })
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

// A card's cover carries its name as alt text (EntityCards.tsx:46-49,
// 95-98, 133-136), which a browser never shows on hover: resting the
// pointer on a cover brings up no tooltip repeating the name printed
// under it (aria.fm-i24e.19.48).
func TestCardCoverHasNoTooltip(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	onShell(s, tt, func() { s.selectTab("albums") })
	settle(tt)
	name := fixtureAlbums[0].Name
	card, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no card for %q: %q", name, tt.Texts())
	}
	count := func() int {
		n := 0
		for _, x := range tt.Texts() {
			if x == name {
				n++
			}
		}
		return n
	}
	before := count()
	// The middle of the cover: the card is padded 8 and the cover square.
	tt.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + 8 + (card.W-16)/2})
	settle(tt)
	tt.Advance(3 * time.Second)
	settle(tt)
	shot(t, tt, "card-cover-hover")
	if after := count(); after != before {
		t.Errorf("resting on the cover of %q put its name on screen %d times, %d before: a tooltip", name, after, before)
	}
}
