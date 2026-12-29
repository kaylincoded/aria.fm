package window

import "aria.fm/pkg/types"

// The whole-library lists (user:albums and the like, page_library_tabs.go)
// are read once a session. These keep them in step with what the listener
// saves and takes out, so the Library, its filter and the palette have it
// at once and nothing is read whole again (aria.fm-6ozv).

// syncLibrary brings id's list in line with whether it is saved, once the
// service has done what was asked.
func (s *Shell) syncLibrary(k libKind, id string) {
	saved, known := s.isSaved(k, id)
	if !known {
		return
	}
	switch k {
	case libTrack:
		if saved {
			s.refreshAfterLike(id)
			return
		}
		dropSaved(s, "user:tracks", id, savedTrackID)
	case libAlbum:
		syncList(s, k, id, saved, "user:albums", "album:"+id,
			func(a *types.Album) string { return a.ID }, Backend.GetAlbum,
			// The list holds no tracks, as GetSavedAlbumsAll's doesn't.
			func(a *types.Album) { a.Tracks = nil })
	case libArtist:
		syncList(s, k, id, saved, "user:artists", "artist:"+id,
			func(a *types.Artist) string { return a.ID }, Backend.GetArtist,
			func(*types.Artist) {})
	case libPlaylist:
		syncList(s, k, id, saved, "user:playlists", "playlist:"+id,
			func(p *types.Playlist) string { return p.ID }, Backend.GetPlaylist,
			func(p *types.Playlist) {
				if p.Tracks != nil {
					p.Tracks = &types.PlaylistTracksPage{Total: p.Tracks.Total}
				}
			})
	case libShow:
		syncList(s, k, id, saved, savedShowsKey, "show:"+id,
			func(p *types.Show) string { return p.ID }, Backend.GetShow, func(*types.Show) {})
	case libEpisode:
		syncList(s, k, id, saved, savedEpisodesKey, "episode:"+id,
			func(e *types.Episode) string { return e.ID }, Backend.GetEpisode, func(*types.Episode) {})
	}
}

func savedTrackID(t *types.SavedTrack) string { return t.Track.ID }

// syncList adds id to the front of list, where the newest go, or takes it
// out. What it adds is the page's own copy (one) if there is one, else
// fetched, and trimmed to what a list holds.
func syncList[T any](s *Shell, k libKind, id string, saved bool, list, one string, idOf func(*T) string, get func(Backend, string) (*T, error), trim func(*T)) {
	if !saved {
		dropSaved(s, list, id, idOf)
		return
	}
	add := func(it *T) {
		if still, known := s.isSaved(k, id); known && !still {
			return // taken out again while it was fetched
		}
		item := *it
		trim(&item)
		addSaved(s, list, []T{item}, idOf)
	}
	if it, ok := peek[*T](s, one); ok && it != nil {
		add(it)
		return
	}
	if e, ok := s.cache[list]; !ok || e.done && e.err != nil {
		return // not read yet: it will have it
	}
	b, epoch := s.b, s.epoch
	background(func() {
		it, err := get(b, id)
		if err != nil {
			logQuiet("saved "+string(k), err)
		}
		s.update(func() {
			switch {
			case s.epoch != epoch:
			case err != nil || it == nil:
				s.forget(list) // read whole again, rather than left without it
			default:
				add(it)
			}
		})
	})
}

// addSaved puts items at the front of list, less those it holds. A list
// still being read may have been read before the save: it is let go, and
// whoever shows it asks again. The slice is always a new one: a grid tells
// a changed list by its first item's address.
func addSaved[T any](s *Shell, list string, items []T, idOf func(*T) string) {
	e, ok := s.cache[list]
	if !ok {
		return
	}
	if !e.done {
		s.forget(list)
		return
	}
	all, ok := e.v.([]T)
	if e.err != nil || !ok {
		return
	}
	held := make(map[string]bool, len(all))
	for i := range all {
		held[idOf(&all[i])] = true
	}
	out := make([]T, 0, len(all)+len(items))
	for i := range items {
		if !held[idOf(&items[i])] {
			out = append(out, items[i])
		}
	}
	if len(out) > 0 {
		e.v = append(out, all...)
	}
}

// dropSaved takes id out of list, and lets a list still being read go as
// addSaved does.
func dropSaved[T any](s *Shell, list, id string, idOf func(*T) string) {
	e, ok := s.cache[list]
	if !ok {
		return
	}
	if !e.done {
		s.forget(list)
		return
	}
	all, ok := e.v.([]T)
	if e.err != nil || !ok {
		return
	}
	kept := make([]T, 0, len(all))
	for i := range all {
		if idOf(&all[i]) != id {
			kept = append(kept, all[i])
		}
	}
	if len(kept) < len(all) {
		e.v = kept
	}
}
