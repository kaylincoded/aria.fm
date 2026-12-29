package window

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// The context menus, item for item as v0.8.2's lib/menus/*.ts built them.
// Each is a factory: it builds from what the library set and the user
// context know, asks about what they don't, and is run again by the open
// menu when the answer lands (refreshMenu).

// openTrackMenu, openAlbumMenu and openArtistMenu open the menu of a row,
// a card or a link at at, the pointer in the window. The factory holds a copy of the
// entity, as the list it came from can be replaced while the menu is open.
func (s *Shell) openTrackMenu(at ui.Point, t *types.Track) {
	tc := *t
	s.openMenu(at, func() []menuItem { return s.trackMenu(&tc) })
}

func (s *Shell) openAlbumMenu(at ui.Point, a *types.Album) {
	if strings.HasPrefix(a.URI, types.ShowURI) {
		s.openShowMenu(at, &types.Show{ID: a.ID, Name: a.Name, URI: a.URI, Images: a.Images})
		return
	}
	ac := *a
	s.openMenu(at, func() []menuItem { return s.albumMenu(&ac) })
}

func (s *Shell) openArtistMenu(at ui.Point, a *types.Artist) {
	if id, ok := strings.CutPrefix(a.URI, types.ShowURI); ok {
		s.openShowMenu(at, &types.Show{ID: id, Name: a.Name, URI: a.URI})
		return
	}
	ac := *a
	s.openMenu(at, func() []menuItem { return s.artistMenu(&ac) })
}

// addToPlaylistItem is Add to playlist: a new one, or one of the listener's
// own.
func (s *Shell) addToPlaylistItem(uri string) menuItem {
	uid, _ := peek[string](s, "user:id")
	own := []menuItem{{label: "+ New playlist", onSelect: func() { s.requestNewPlaylist([]string{uri}) }}}
	lists, _, _ := load(s, "user:playlists", func(b Backend) ([]types.Playlist, error) { return b.GetMyPlaylistsAll() })
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	first := true
	for _, p := range lists {
		if uid != "" && p.Owner.ID != uid {
			continue
		}
		if first {
			own = append(own, menuSep())
			first = false
		}
		p := p
		own = append(own, menuItem{label: p.Name, onSelect: func() { s.addURIsToPlaylist(p.ID, p.Name, []string{uri}) }})
	}
	return menuItem{label: "Add to playlist", trailing: "submenu", submenu: own}
}

func (s *Shell) trackMenu(t *types.Track) []menuItem {
	if t.IsEpisode() {
		e := types.EpisodeOf(t)
		return s.episodeMenu(&e)
	}
	// A menu asks under its own name: each open is an ensure, so a list
	// that failed for the last one is fetched again (load.go).
	defer s.asking("menu")()
	id, uri := t.ID, t.URI
	saved, known := s.isSaved(libTrack, id)
	label := "Save to Liked Songs"
	if saved {
		label = "Remove from Liked Songs"
	}
	items := []menuItem{
		{label: label, check: saved, onSelect: func() { s.toggleSaved(libTrack, id, "Could not update Liked Songs") }},
		s.addToPlaylistItem(uri),
		{label: "Add to queue", onSelect: func() { s.menuAddToQueue(uri) }},
		s.startRadioItem(uri),
		s.goToRadioItem(uri),
		menuSep(),
	}
	// Every caller's navArtist and navAlbum hint before they navigate
	// (TrackRow.tsx:170-179, NowPlayingBar.tsx:451-459,
	// CommandPalette.tsx:337-347): the artist found among the track's, and
	// the track's album, so the page opens on its header and not on the
	// whole skeleton (aria.fm-i24e.24).
	goArtist := func(a types.Artist) func() {
		return func() { s.hintArtist(&a); s.navArtist(a.ID) }
	}
	switch len(t.Artists) {
	case 0:
	case 1:
		items = append(items, menuItem{label: "Go to artist", onSelect: goArtist(t.Artists[0])})
	default:
		var sub []menuItem
		for _, a := range t.Artists {
			sub = append(sub, menuItem{label: a.Name, onSelect: goArtist(a)})
		}
		items = append(items, menuItem{label: "Go to artist", trailing: "submenu", submenu: sub})
	}
	if album := t.Album; album.ID != "" {
		items = append(items, menuItem{label: "Go to album", onSelect: func() { s.hintAlbum(&album); s.navAlbum(album.ID) }})
	}
	tt := *t
	items = append(items, menuItem{label: "View credits", onSelect: func() { s.requestCredits(&tt) }})
	items = append(items, menuSep())
	if id != "" {
		items = append(items, s.copyLinkItem("Copy link to song", trackURL(id)))
	}
	if !known {
		s.menuEnsure(libTrack, id)
	}
	return items
}

// albumMenu is the album menu of a card and of the bar's cover. Their
// callers in the TSX pass a navArtist that only navigates
// (LibraryGrids.tsx:95, ArtistPage.tsx:228, NowPlayingBar.tsx:407), so the
// artist page opened on its skeleton; this one hints the artist as the
// album page's and the palette's do (aria.fm-i24e.33, PARITY.md).
func (s *Shell) albumMenu(a *types.Album) []menuItem { return s.buildAlbumMenu(a, true, true) }

// albumPageMenu is AlbumPage's own: built without navRadio, so no "Go to
// radio" (the page is the album, and its radio is a click on Start radio).
// Its navArtist hints the artist (AlbumPage.tsx:224-228).
func (s *Shell) albumPageMenu(a *types.Album) []menuItem { return s.buildAlbumMenu(a, false, true) }

// paletteAlbumMenu is the palette's album rows', whose navArtist hints too
// (CommandPalette.tsx:359-364).
func (s *Shell) paletteAlbumMenu(a *types.Album) []menuItem { return s.buildAlbumMenu(a, true, true) }

// buildAlbumMenu is buildAlbumMenu; goToRadio is whether the caller passed
// navRadio, and hint whether its navArtist hints the artist it goes to
// (aria.fm-i24e.24).
func (s *Shell) buildAlbumMenu(a *types.Album, goToRadio, hint bool) []menuItem {
	id, uri := a.ID, a.URI
	saved, known := s.isSaved(libAlbum, id)
	label := "Save to your library"
	if saved {
		label = "Remove from your library"
	}
	items := []menuItem{
		{label: label, check: saved, onSelect: func() { s.saveOrRemove(libAlbum, id, a.Name) }},
		s.queueAlbumItem(a),
		s.startRadioItem(uri),
	}
	if goToRadio {
		items = append(items, s.goToRadioItem(uri))
	}
	items = append(items, menuSep())
	goArtist := func(ar types.Artist) func() {
		return func() {
			if hint {
				s.hintArtist(&ar)
			}
			s.navArtist(ar.ID)
		}
	}
	switch len(a.Artists) {
	case 0:
	case 1:
		items = append(items, menuItem{label: "Go to artist", onSelect: goArtist(a.Artists[0])})
	default:
		var sub []menuItem
		for _, ar := range a.Artists {
			sub = append(sub, menuItem{label: ar.Name, onSelect: goArtist(ar)})
		}
		items = append(items, menuItem{label: "Go to artist", trailing: "submenu", submenu: sub})
	}
	items = append(items, menuSep())
	if id != "" {
		items = append(items, s.copyLinkItem("Copy link to album", albumURL(id)))
	}
	if !known {
		s.menuEnsure(libAlbum, id)
	}
	return items
}

func (s *Shell) artistMenu(a *types.Artist) []menuItem {
	id, uri := a.ID, a.URI
	followed, known := s.isSaved(libArtist, id)
	label := "Follow"
	if followed {
		label = "Unfollow"
	}
	items := []menuItem{
		{label: label, check: followed, onSelect: func() { s.saveOrRemove(libArtist, id, a.Name) }},
		s.startRadioItem(uri),
		s.goToRadioItem(uri),
	}
	if id != "" {
		items = append(items, menuSep(), s.copyLinkItem("Copy link to artist", artistURL(id)))
	}
	if !known {
		s.menuEnsure(libArtist, id)
	}
	return items
}

// playlistMenu is buildPlaylistMenu; onEdit and onDelete are offered for
// the listener's own playlists when given.
func (s *Shell) playlistMenu(p *types.Playlist, onEdit, onDelete func()) []menuItem {
	defer s.asking("menu")()
	id, uri := p.ID, p.URI
	uid, _ := peek[string](s, "user:id")
	_, _, _ = load(s, "user:id", func(b Backend) (string, error) { return b.GetCurrentUserID() })
	own := uid != "" && p.Owner.ID == uid
	var items []menuItem
	if own {
		if onEdit != nil {
			items = append(items, menuItem{label: "Edit details", onSelect: onEdit})
		}
		if onDelete != nil {
			items = append(items, menuItem{label: "Delete playlist", danger: true, onSelect: onDelete})
		}
		if len(items) > 0 {
			items = append(items, menuSep())
		}
	} else {
		saved, known := s.isSaved(libPlaylist, id)
		label := "Save to your library"
		if saved {
			label = "Remove from your library"
		}
		items = append(items,
			menuItem{label: label, check: saved, onSelect: func() { s.saveOrRemove(libPlaylist, id, p.Name) }},
			menuSep())
		if !known {
			s.menuEnsure(libPlaylist, id)
		}
	}
	items = append(items, s.queuePlaylistItem(p), s.startRadioItem(uri), s.goToRadioItem(uri))
	if id != "" {
		items = append(items, menuSep(), s.copyLinkItem("Copy link to playlist", playlistURL(id)))
	}
	return items
}

// startRadioItem and goToRadioItem are the radio items of the menus
// (lib/menus/radio.ts): start a station from a seed, toasting the start or
// its failure, or go to that seed's station page.
func (s *Shell) startRadioItem(seed string) menuItem {
	return menuItem{label: "Start radio", onSelect: func() {
		b := s.b
		background(func() {
			err := b.StartRadio(seed)
			s.update(func() {
				if err != nil {
					s.playFailed(err, "Could not start radio")
				} else {
					s.toast("Starting radio…", toastInfo, "spinner")
				}
			})
		})
	}}
}

func (s *Shell) goToRadioItem(seed string) menuItem {
	return menuItem{label: "Go to radio", onSelect: func() { s.navRadio(seed) }}
}

func (s *Shell) copyLinkItem(label, link string) menuItem {
	return menuItem{label: label, trailing: "external", onSelect: func() {
		s.pendingClipboard = link
		s.toast("Link copied to clipboard", toastInfo, "link")
	}}
}

// addToQueue is App.tsx's handleAddToQueue, a row's button and the
// palette's: runQuiet, so nothing is said when it works.
func (s *Shell) addToQueue(uri string) {
	b := s.b
	s.runQuiet("queue", func() error { return b.AddToQueue(uri) })
}

// menuAddToQueue is the track menu's own "Add to queue", which confirms.
func (s *Shell) menuAddToQueue(uri string) {
	b := s.b
	background(func() {
		err := b.AddToQueue(uri)
		s.update(func() {
			if err != nil {
				s.toast(formatError(err, "Could not add to queue"), toastError, "")
			} else {
				s.toast("Added to queue", toastInfo, "queue")
			}
		})
	})
}

// addURIsToPlaylist adds uris to playlist id off the main thread and toasts
// either way (lib/addToPlaylist.ts).
func (s *Shell) addURIsToPlaylist(id, name string, uris []string) {
	b := s.b
	background(func() {
		err := b.AddTracksToPlaylist(id, uris)
		s.update(func() {
			if err != nil {
				s.toast(formatError(err, "Couldn't add to playlist"), toastError, "")
			} else {
				s.toast("Added to "+name, toastInfo, "")
			}
		})
	})
}

// requestNewPlaylist opens playlistOps' new-playlist dialog for uris, an
// overlay (overlay_playlist_ops.go).
func (s *Shell) requestNewPlaylist(uris []string) {
	s.newPlaylistURIs = uris
	s.newPlaylistOpen = true
}

// requestCredits is lib/creditsOps' trigger: it opens the credits modal
// (overlay_credits.go) on t. Asked for from a palette row's menu, the palette
// closes first, or it would stay open over the modal (aria.fm-i24e.19.26).
func (s *Shell) requestCredits(t *types.Track) {
	s.paletteOpen = false
	s.creditsFor = t
}
