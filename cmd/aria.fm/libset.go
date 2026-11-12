package main

import "time"

// libKind is librarySet.ts's LibraryKind.
type libKind string

const (
	libTrack    libKind = "track"
	libAlbum    libKind = "album"
	libArtist   libKind = "artist"
	libPlaylist libKind = "playlist"
)

// librarySet is lib/librarySet.ts: whether each track, album, artist and
// playlist is in the listener's library, known lazily and changed
// optimistically. It belongs to the main thread.
type librarySet struct {
	saved    map[libKind]map[string]bool
	inflight map[libKind]map[string]bool
	// trackQueue batches the tracks rows ask about, as ensureKnownTrack
	// does: one CheckSavedTracks per 50, after the frame that asked.
	trackQueue []string
	flushing   bool
	// rev counts the changes to saved, which is what lib/librarySet.ts's
	// subscribers are told about (aria.fm-epux.5).
	rev int
}

func newLibrarySet() librarySet {
	l := librarySet{saved: map[libKind]map[string]bool{}, inflight: map[libKind]map[string]bool{}}
	for _, k := range []libKind{libTrack, libAlbum, libArtist, libPlaylist} {
		l.saved[k], l.inflight[k] = map[string]bool{}, map[string]bool{}
	}
	return l
}

// isSaved reports what is known: known false while it isn't.
func (s *shell) isSaved(k libKind, id string) (saved, known bool) {
	saved, known = s.lib.saved[k][id]
	return saved, known
}

func (s *shell) setSaved(k libKind, id string, v bool) {
	s.lib.saved[k][id] = v
	s.lib.rev++
}

func (s *shell) invalidateSaved(k libKind, id string) {
	delete(s.lib.saved[k], id)
	delete(s.lib.inflight[k], id)
	s.lib.rev++
}

// preloadSaved marks ids saved, as a library listing proves them.
func (s *shell) preloadSaved(k libKind, ids []string) {
	for _, id := range ids {
		s.lib.saved[k][id] = true
	}
	s.lib.rev++
}

// ensureKnown asks, once, whether id is saved: tracks batched, the rest one
// at a time, as fetchSaved does.
func (s *shell) ensureKnown(k libKind, id string) {
	if id == "" {
		return
	}
	if _, ok := s.lib.saved[k][id]; ok || s.lib.inflight[k][id] {
		return
	}
	s.lib.inflight[k][id] = true
	if k == libTrack {
		s.lib.trackQueue = append(s.lib.trackQueue, id)
		if !s.lib.flushing {
			s.lib.flushing = true
			go func() {
				time.Sleep(50 * time.Millisecond)
				s.update(s.flushTrackChecks)
			}()
		}
		return
	}
	b := s.b
	go func() {
		var v bool
		var err error
		switch k {
		case libAlbum:
			var out []bool
			if out, err = b.CheckSavedAlbums([]string{id}); err == nil && len(out) == 1 {
				v = out[0]
			}
		case libArtist:
			var out []bool
			if out, err = b.CheckFollowingArtists([]string{id}); err == nil && len(out) == 1 {
				v = out[0]
			}
		case libPlaylist:
			v, err = b.CheckSavedPlaylist(id)
		}
		s.update(func() {
			delete(s.lib.inflight[k], id)
			if err == nil {
				s.lib.saved[k][id] = v
			}
			s.lib.rev++
		})
	}()
}

func (s *shell) flushTrackChecks() {
	pending := s.lib.trackQueue
	s.lib.trackQueue, s.lib.flushing = nil, false
	b := s.b
	go func() {
		for i := 0; i < len(pending); i += 50 {
			chunk := pending[i:min(i+50, len(pending))]
			res, err := b.CheckSavedTracks(chunk)
			s.update(func() {
				for j, id := range chunk {
					delete(s.lib.inflight[libTrack], id)
					if err == nil && j < len(res) {
						s.lib.saved[libTrack][id] = res[j]
					}
				}
				s.lib.rev++
			})
		}
	}()
}

// toggleSaved flips id optimistically and tells the backend, putting it
// back and toasting failMsg if that fails.
// toggleSaved flips k's saved state for id at once and asks the backend,
// rolling back on a failure, which toasts under failMsg, or quietly (as
// runQuiet) when failMsg is "".
func (s *shell) toggleSaved(k libKind, id, failMsg string) {
	cur, _ := s.isSaved(k, id)
	s.setSaved(k, id, !cur)
	b := s.b
	s.run(string(k)+" save", func() error {
		var err error
		switch k {
		case libTrack:
			if cur {
				err = b.RemoveSavedTracks([]string{id})
			} else {
				err = b.SaveTracks([]string{id})
			}
		case libAlbum:
			if cur {
				err = b.RemoveSavedAlbums([]string{id})
			} else {
				err = b.SaveAlbums([]string{id})
			}
		case libArtist:
			if cur {
				err = b.UnfollowArtists([]string{id})
			} else {
				err = b.FollowArtists([]string{id})
			}
		case libPlaylist:
			if cur {
				err = b.UnfollowPlaylist(id)
			} else {
				err = b.FollowPlaylist(id)
			}
		}
		if err != nil {
			s.update(func() {
				s.invalidateSaved(k, id)
				if failMsg == "" {
					// runQuiet's caller (the Ctrl/⌘+S chord): its filters and
					// formatError's words alone.
					s.quietFailure(string(k)+" save", err)
					return
				}
				s.toast(formatError(err, failMsg), toastError, "")
			})
		}
		return err
	})
}
