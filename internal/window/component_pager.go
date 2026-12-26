package window

import (
	"time"

	"aria.fm/pkg/types"
)

// lib/savedTracksPager.ts and lib/useSavedTracksPager.ts: Liked Songs
// paging for the Library page (aria.fm-br8o). One store holds the items,
// the cursor, the total and the status, so every writer — the list
// scrolling to its end, the page becoming visible again, the library set
// dropping a track — keeps them consistent. It belongs to the main thread;
// the fetches come back through update.

// savedTracksPageSize is LibraryPage's PAGE_SIZE.
const savedTracksPageSize = 50

// loadMoreSavedTracks fetches the next page. It is the mount effect, the
// list's endReached and the failed-load retry alike.
func (s *Shell) loadMoreSavedTracks() {
	p := &s.songs
	if p.inFlight {
		return
	}
	if p.loaded && p.offset >= p.total {
		return
	}
	p.inFlight, p.loading = true, true
	b, off, seq := s.b, p.offset, p.seq
	background(func() {
		page, err := b.GetSavedTracks(savedTracksPageSize, off)
		s.update(func() {
			p := &s.songs
			if p.seq != seq {
				return // the store was seeded while this was out
			}
			p.inFlight, p.loading = false, false
			if err != nil {
				p.failed = true
				// A paging failure gets a toast; an initial-load failure
				// surfaces as the inline retry block instead, so it isn't
				// double-reported.
				if off > 0 {
					s.toast(formatError(err, ""), toastError, "")
				}
				return
			}
			p.failed = false
			// The cursor advances by the raw page size even where some of
			// it was already held, so it keeps moving forward (aria.fm-tvt).
			p.offset += len(page.Items)
			s.takeSavedPage(page.Items)
			p.tracks = append(p.tracks, p.notHeld(page.Items)...)
			p.total, p.loaded = page.Total, true
			p.rev++
		})
	})
}

// refreshSavedTracksTop merges tracks saved since the last fetch in at the
// top, as the page becoming visible does. Background work: a failure is
// logged and leaves the list as it was.
func (s *Shell) refreshSavedTracksTop() { s.refreshTopUnless(func() bool { return false }) }

// refreshAfterLike does the same for a song just liked, which the list
// would otherwise not have until the page was left and came back
// (aria.fm-6kl5). A page that lands after the like was taken back still
// has the song, and is dropped.
func (s *Shell) refreshAfterLike(id string) {
	if !s.songs.loaded {
		return // its first page is still to come
	}
	s.refreshTopUnless(func() bool {
		saved, known := s.isSaved(libTrack, id)
		return known && !saved
	})
}

// refreshTopUnless fetches the top page and merges it in, unless stale says
// at its landing that it is out of date.
func (s *Shell) refreshTopUnless(stale func() bool) {
	b, epoch := s.b, s.epoch
	s.run("saved tracks refreshTop", func() error {
		page, err := b.GetSavedTracks(savedTracksPageSize, 0)
		if err != nil {
			return err
		}
		s.update(func() {
			if s.epoch != epoch || stale() {
				return // another session's list by now, or an old page
			}
			p := &s.songs
			s.takeSavedPage(page.Items)
			if fresh := p.notHeld(page.Items); len(fresh) > 0 {
				p.tracks = append(fresh, p.tracks...)
				// The list keeps the rows in view where they are. At the
				// very top that would leave the new ones above it, unseen.
				if l := s.songsScroll(); l.Y() < 1 {
					l.ScrollTo(0, 0)
				}
			}
			p.total = page.Total
			p.rev++
			// The filter's and the palette's copy, if one has been read.
			if _, ok := peek[[]types.SavedTrack](s, "user:tracks"); ok {
				addSaved(s, "user:tracks", page.Items, savedTrackID)
			}
		})
		return nil
	})
}

// removeUnsavedTracks drops rows the library set reports unsaved (a
// right-click → Remove from Liked Songs), keeping the total in step.
func (s *Shell) removeUnsavedTracks() {
	p := &s.songs
	kept := p.tracks[:0]
	for i := range p.tracks {
		if saved, known := s.isSaved(libTrack, p.tracks[i].ID); known && !saved {
			continue
		}
		kept = append(kept, p.tracks[i])
	}
	removed := len(p.tracks) - len(kept)
	if removed == 0 {
		return
	}
	p.tracks = kept
	// The removed rows were all before the cursor, and the server dropped
	// them too, so the rest of the list slid up by `removed`. Pull the
	// cursor back with it or the next page skips that many tracks.
	p.offset = max(0, p.offset-removed)
	p.total = max(0, p.total-removed)
	p.rev++
}

// notHeld is the pager's: Liked Songs is newest-first, so a save shifts
// everything down one and the next offset-paged fetch re-returns a boundary
// track already on screen (aria.fm-tvt).
func (p *likedSongs) notHeld(incoming []types.SavedTrack) []types.Track {
	held := make(map[string]bool, len(p.tracks))
	for i := range p.tracks {
		held[p.tracks[i].ID] = true
	}
	out := make([]types.Track, 0, len(incoming))
	for _, it := range incoming {
		if !held[it.Track.ID] {
			out = append(out, it.Track)
		}
	}
	return out
}

// takeSavedPage is the pager's onPage: every track on it is Liked, so seed
// the library set now; otherwise the row menu says "Save to Liked Songs"
// until the contains roundtrip resolves.
func (s *Shell) takeSavedPage(items []types.SavedTrack) {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.Track.ID)
	}
	s.preloadSaved(libTrack, ids)
}

// sweepUnsaved is LibraryPage's subscribe(librarySet): the sweep runs when
// the library set has changed since the last one, not every frame.
func (s *Shell) sweepUnsaved() {
	if s.songs.sweptRev == s.lib.rev {
		return
	}
	s.songs.sweptRev = s.lib.rev
	s.removeUnsavedTracks()
}

// retrySavedTracksOnConnect is the auto-recovery effect: the cold-start
// fetch can fire before the web API token is ready, so a failed initial
// load retries when the session reaches "connected".
func (s *Shell) retrySavedTracksOnConnect() {
	p := &s.songs
	connected := s.acct.session == "connected"
	if connected && !p.wasConnected && p.failed && len(p.tracks) == 0 {
		s.loadMoreSavedTracks()
	}
	p.wasConnected = connected
}

// libraryShown is LibraryPage's visible effect. The first visit owns the
// initial fetch; every visit after it refetches the top page, so tracks
// liked meanwhile show up (aria.fm-epux.5).
//
// A visit is the Library coming back into view: App.tsx gives the page
// visible={nav.current.kind === "library"}, so it is the stack returning to
// the Library from a detail page, or the primary switching back to it from
// Search, and not each push and pop above it. Library → album → album →
// Back → Back refetched four times here where the 0.8.x app did once, on
// the return (aria.fm-i24e.19.28). This page is built under a detail page
// but not under Search, nor under lyrics, which hid nothing from the 0.8.x
// app's page; so the leaving is read after every write (housekeep,
// reactive.go) and only the coming back here.
func (s *Shell) libraryShown() {
	p := &s.songs
	visible := s.nav.current().kind == "library"
	was := p.visible
	p.visible = visible
	if !visible || was {
		return
	}
	first := !p.started
	p.started = true
	switch {
	case first, p.failed && len(p.tracks) == 0:
		s.loadMoreSavedTracks()
	case len(p.tracks) > 0:
		s.refreshSavedTracksTop()
	}
}

// debounce is the filter's 120ms pause, as LibraryPage's effect waits
// before it runs the pools.
const filterDebounce = 120 * time.Millisecond
