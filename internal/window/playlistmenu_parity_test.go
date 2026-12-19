package window

import (
	"slices"
	"testing"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// lib/menus/playlist.test.ts, case for case (aria.fm-cb0f.8). Ownership is
// the provider's (ownedByListener, aria.fm-lf48.3.2); it reaches the legacy
// playlist as the listener's own id, which is what playlistMenu compares.

func playlistMenuLabels(t *testing.T, owned bool) []string {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, false)
	p := legacyPlaylist(&sdk.Playlist{
		Refs:            sdkRef(sdk.EntityKind_ENTITY_KIND_PLAYLIST, "p:playlist:p1"),
		Title:           "Mix",
		OwnedByListener: owned,
		Share:           &sdk.ShareLink{Url: "https://share.example/p1"},
	}, "listener")
	// The menu reads the listener's id from the cache; let it land first.
	s.playlistMenu(&p, func() {}, func() {})
	retouch(s)
	settle(tt)
	var out []string
	for _, i := range s.playlistMenu(&p, func() {}, func() {}) {
		if i.label != "" {
			out = append(out, i.label)
		}
	}
	return out
}

// buildPlaylistMenu: offers edit and delete, and no save, on the listener's own playlist
func TestPlaylistMenuOffersEditAndDeleteOnTheListenersOwn(t *testing.T) {
	l := playlistMenuLabels(t, true)
	if !slices.Contains(l, "Edit details") || !slices.Contains(l, "Delete playlist") || slices.Contains(l, "Save to your library") {
		t.Errorf("labels %q", l)
	}
}

// buildPlaylistMenu: offers save, and no owner operations, on anyone else's
func TestPlaylistMenuOffersSaveOnAnyoneElses(t *testing.T) {
	l := playlistMenuLabels(t, false)
	if !slices.Contains(l, "Save to your library") || slices.Contains(l, "Edit details") || slices.Contains(l, "Delete playlist") {
		t.Errorf("labels %q", l)
	}
}

// buildPlaylistMenu: copies the link the provider supplied
func TestPlaylistMenuCopiesTheLinkTheProviderSupplied(t *testing.T) {
	if l := playlistMenuLabels(t, false); !slices.Contains(l, "Copy link to playlist") {
		t.Errorf("labels %q", l)
	}
}
