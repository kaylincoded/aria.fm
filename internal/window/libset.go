package window

import (
	"strings"
	"time"
)

// libKind is what a saved or followed id is: a track, album, artist or
// playlist (librarySet.ts's LibraryKind), or one of the spoken kinds.
type libKind string

const (
	libTrack    libKind = "track"
	libAlbum    libKind = "album"
	libArtist   libKind = "artist"
	libPlaylist libKind = "playlist"
	// Podcasts and their episodes (aria.fm-4ppe), by the names
	// the backend's calls for the three take.
	libShow    libKind = "show"
	libEpisode libKind = "episode"
)

// spoken reports a podcast or an episode.
func (k libKind) spoken() bool { return k == libShow || k == libEpisode }

// librarySet is lib/librarySet.ts: whether each track, album, artist and
// playlist is in the listener's library, known lazily and changed
// optimistically. It belongs to the main thread.
type librarySet struct {
	saved    map[libKind]map[string]bool
	inflight map[libKind]map[string]bool
	// asked is, for an id that isn't known yet, who is asking and the
	// revision each last asked in (the frame, in v0.11). A check that
	// fails leaves the id unknown, and whoever was asking then goes on
	// asking with every revision: this is
	// what keeps them from being answered with another request each time,
	// while a row or a menu that mounts later still gets one
	// (aria.fm-i24e.19.3).
	asked map[libKind]map[string]map[string]uint64
	// trackQueue batches the tracks rows ask about, as ensureKnownTrack
	// does: one CheckSavedTracks per 50, after the frame that asked.
	trackQueue []string
	flushing   bool
	// rev counts the changes to saved, which is what lib/librarySet.ts's
	// subscribers are told about (aria.fm-epux.5).
	rev int
}

func newLibrarySet() librarySet {
	l := librarySet{
		saved:    map[libKind]map[string]bool{},
		inflight: map[libKind]map[string]bool{},
		asked:    map[libKind]map[string]map[string]uint64{},
	}
	for _, k := range []libKind{libTrack, libAlbum, libArtist, libPlaylist, libShow, libEpisode} {
		l.saved[k], l.inflight[k] = map[string]bool{}, map[string]bool{}
		l.asked[k] = map[string]map[string]uint64{}
	}
	return l
}

// isSaved reports what is known: known false while it isn't.
func (s *Shell) isSaved(k libKind, id string) (saved, known bool) {
	saved, known = s.lib.saved[k][id]
	return saved, known
}

func (s *Shell) setSaved(k libKind, id string, v bool) {
	s.lib.saved[k][id] = v
	delete(s.lib.asked[k], id)
	s.lib.rev++
}

func (s *Shell) invalidateSaved(k libKind, id string) {
	delete(s.lib.saved[k], id)
	delete(s.lib.inflight[k], id)
	delete(s.lib.asked[k], id)
	s.lib.rev++
}

// preloadSaved marks ids saved, as a library listing proves them.
func (s *Shell) preloadSaved(k libKind, ids []string) {
	for _, id := range ids {
		s.lib.saved[k][id] = true
		delete(s.lib.asked[k], id)
	}
	s.lib.rev++
}

// ensureKnown asks whether id is saved, once for each mount of whatever
// shows it: tracks batched, the rest one at a time, as fetchSaved does.
//
// It is called on every frame a heart is drawn, where LikeButton's effect
// calls ensureKnownTrack once per mount. A check that fails leaves the id
// unknown ("the next ensureKnownTrack re-queues them" — the next mount), so
// the frame the failure draws must not be the one that asks again: with
// the check failing, any heart on screen re-sent it every 50ms for ever
// (aria.fm-i24e.19.3). An asker that was asking a frame ago is still
// mounted and is not answered with another request; one that wasn't is.
func (s *Shell) ensureKnown(k libKind, id string) {
	if id == "" {
		return
	}
	if _, ok := s.lib.saved[k][id]; ok {
		return
	}
	who := s.lib.asked[k][id]
	if who == nil {
		who = map[string]uint64{}
		s.lib.asked[k][id] = who
	}
	// The revision stands where v0.11 had the frame: an asker that asked
	// in the revision before this one, or in this one, is still mounted
	// and asking again only because something else moved (a failure lands
	// through update, which moves it too). One that has not asked since
	// is a new mount (aria.fm-gt8g).
	now := s.revNow()
	last, seen := who[s.asker]
	who[s.asker] = now
	if s.lib.inflight[k][id] || seen && last+1 >= now {
		return
	}
	s.lib.inflight[k][id] = true
	if k == libTrack {
		s.lib.trackQueue = append(s.lib.trackQueue, id)
		if !s.lib.flushing {
			s.lib.flushing = true
			epoch := s.epoch
			background(func() {
				time.Sleep(50 * time.Millisecond)
				s.update(func() {
					if s.epoch == epoch {
						s.flushTrackChecks()
					}
				})
			})
		}
		return
	}
	b, epoch := s.b, s.epoch
	background(func() {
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
		default:
			var out []bool
			if out, err = b.CheckSpoken(string(k), []string{id}); err == nil && len(out) == 1 {
				v = out[0]
			}
		}
		if err != nil {
			logQuiet(string(k)+" saved check", err)
		}
		s.update(func() {
			if s.epoch != epoch {
				return // the session it was asked for has ended
			}
			delete(s.lib.inflight[k], id)
			if err != nil {
				// Nothing is known that wasn't, so nobody is told, as
				// lib/librarySet notifies on a change only: a reader that
				// builds itself again when rev moves (an open menu) would
				// ask again for what just failed.
				return
			}
			s.lib.saved[k][id] = v
			delete(s.lib.asked[k], id)
			s.lib.rev++
		})
	})
}

func (s *Shell) flushTrackChecks() {
	pending := s.lib.trackQueue
	s.lib.trackQueue, s.lib.flushing = nil, false
	b, epoch := s.b, s.epoch
	background(func() {
		for i := 0; i < len(pending); i += 50 {
			chunk := pending[i:min(i+50, len(pending))]
			res, err := b.CheckSavedTracks(chunk)
			if err != nil {
				logQuiet("track saved check", err)
			}
			s.update(func() {
				if s.epoch != epoch {
					return
				}
				for j, id := range chunk {
					delete(s.lib.inflight[libTrack], id)
					if err != nil {
						// Left unknown, for the next mount to ask about.
						continue
					}
					// An answer shorter than the question reads as not
					// saved, as flushTrackChecks's !!res[idx] does.
					s.lib.saved[libTrack][id] = j < len(res) && res[j]
					delete(s.lib.asked[libTrack], id)
				}
				if err == nil {
					s.lib.rev++
				}
			})
		}
	})
}

// saveOrRemove is a menu's Save and Remove, Follow and Unfollow, for an
// album, an artist and a playlist someone else made (aria.fm-0hrx.21).
// Removing is not a question, since it can be put back: it happens, and
// once the backend has done it a toast says what left and offers Undo,
// which saves it again with the call that saves it. name is what the
// toast calls it.
func (s *Shell) saveOrRemove(k libKind, id, name string) {
	failMsg := "Could not update library"
	if k == libArtist || k == libShow {
		failMsg = "Could not update follow"
	}
	if saved, _ := s.isSaved(k, id); !saved {
		s.toggleSaved(k, id, failMsg)
		return
	}
	s.toggleSavedThen(k, id, failMsg, func() {
		s.toastAction(removedWords(k, name), toastInfo, "", "Undo", func() {
			// Saved again since, by a menu: there is nothing to put back,
			// and a toggle would take it out again.
			if saved, _ := s.isSaved(k, id); !saved {
				s.toggleSaved(k, id, failMsg)
			}
		})
	})
}

// removedWords is the toast for what saveOrRemove took out.
func removedWords(k libKind, name string) string {
	name = strings.TrimSpace(name)
	switch {
	case (k == libArtist || k == libShow) && name == "":
		return "Unfollowed."
	case k == libArtist || k == libShow:
		return "Unfollowed " + name + "."
	case name == "":
		return "Removed from your library."
	}
	return "Removed " + quoted(name) + " from your library."
}

// toggleSaved flips k's saved state for id at once and asks the backend,
// rolling back on a failure, which toasts under failMsg, or quietly (as
// runQuiet) when failMsg is "".
func (s *Shell) toggleSaved(k libKind, id, failMsg string) {
	s.toggleSavedThen(k, id, failMsg, nil)
}

// toggleSavedThen is toggleSaved, and runs then on the main thread once
// the backend has done what was asked.
func (s *Shell) toggleSavedThen(k libKind, id, failMsg string, then func()) {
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
		default:
			if cur {
				err = b.RemoveSpoken(string(k), []string{id})
			} else {
				err = b.SaveSpoken(string(k), []string{id})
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
		} else {
			s.update(func() {
				s.syncLibrary(k, id)
				if then != nil {
					then()
				}
			})
		}
		return err
	})
}

// revNow is the Shell's revision as of now, read without following it:
// what ensureKnown tells a mounted asker from a new one by.
func (s *Shell) revNow() uint64 {
	if s.rev == nil {
		return 0
	}
	return s.rev.Peek()
}
