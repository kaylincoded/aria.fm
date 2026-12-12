package window

import (
	"aria.fm/pkg/types"
)

// "Add to queue" on an album and a playlist (aria.fm-0hrx.15): all of it
// goes to the queue in its own order, and a toast says how many songs that
// was. One add takes a hundred, so a longer list says it was cut.

// queueAddMax is the most songs one add asks for: what the backend takes.
const queueAddMax = 100

// queueAlbumItem and queuePlaylistItem are the menus' "Add to queue".
func (s *Shell) queueAlbumItem(a *types.Album) menuItem {
	ac := *a
	return menuItem{label: "Add to queue", onSelect: func() { s.queueAlbum(&ac) }}
}

func (s *Shell) queuePlaylistItem(p *types.Playlist) menuItem {
	id := p.ID
	return menuItem{label: "Add to queue", onSelect: func() { s.queuePlaylist(id) }}
}

// queueAlbum reads the album's tracks and queues them. A track as an album
// lists it does not carry the album, which the queue's rows draw their
// covers from: it is given the one in hand.
func (s *Shell) queueAlbum(a *types.Album) {
	b := s.b
	background(func() {
		tracks, err := b.GetAlbumTracksAll(a.ID, 0)
		for i := range tracks {
			if tracks[i].Album.ID == "" {
				tracks[i].Album = *a
			}
		}
		s.queueAll(b, tracks, len(tracks), err)
	})
}

// queuePlaylist reads a playlist's first hundred tracks and queues the
// ones that can play: a track taken down has no track left, and a local
// file is on someone's own machine.
func (s *Shell) queuePlaylist(id string) {
	b := s.b
	background(func() {
		p, err := b.GetPlaylist(id)
		if err != nil || p == nil || p.Tracks == nil {
			s.queueAll(b, nil, 0, err)
			return
		}
		items, total := p.Tracks.Items, p.Tracks.Total
		if want := min(total, queueAddMax); len(items) < want {
			var rest []types.PlaylistTrack
			if rest, err = b.GetPlaylistTracksAll(id, len(items), want); err != nil {
				s.queueAll(b, nil, 0, err)
				return
			}
			items = append(items[:len(items):len(items)], rest...)
		}
		var tracks []types.Track
		for _, it := range items {
			if it.Track != nil && !it.IsLocal && it.Track.URI != "" {
				tracks = append(tracks, *it.Track)
			}
		}
		// What was read and cannot play is not counted as left out.
		s.queueAll(b, tracks, total-(len(items)-len(tracks)), nil)
	})
}

// queueAll queues tracks, the ones read of a list of total, and says what
// happened. It runs off the main thread; err is the read's.
func (s *Shell) queueAll(b Backend, tracks []types.Track, total int, err error) {
	n := 0
	if err == nil && len(tracks) > 0 {
		n, err = b.QueueTracks(tracks)
	}
	s.update(func() {
		msg, kind := queueAddedWords(n, max(total, len(tracks)), err)
		icon := ""
		if kind == toastInfo && n > 0 {
			icon = "queue"
		}
		s.toast(msg, kind, icon)
	})
}

// queueAddedWords is the toast for n songs of total added, with the error
// that ended it, if one did.
func queueAddedWords(n, total int, err error) (string, toastKind) {
	switch {
	case err != nil && n == 0:
		return formatError(err, "Could not add to queue"), toastError
	case err != nil:
		return "Added " + itoa(n) + " of " + plural(total, "song") + " to the queue. The rest could not be added.", toastWarn
	case total == 0:
		return "No songs here to add.", toastInfo
	case n < total:
		return "Added the first " + itoa(n) + " of " + plural(total, "song") + " to the queue", toastInfo
	}
	return "Added " + plural(n, "song") + " to the queue", toastInfo
}
