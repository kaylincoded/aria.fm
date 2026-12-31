package app

import (
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// aria.fm-dpa4.13. A run of skips walks the queue the Web API names, about
// 20 songs. Presses past it went where the bar could not name: it stayed on
// the last song it knew, loading, while the presses still counted. The
// player has up to 80 songs ahead (the player library's upcoming tracks); once
// presses near the end of what is known they are read, and the bar names
// them, picking up where it stopped if the presses already went past.

// skipAheadMargin is how near the end of what is known a press reads the
// player's songs ahead.
const skipAheadMargin = 10

// readSkipAhead reads the player's songs past the intent's, once an intent,
// when a press comes near the end of them or past it.
func (a *App) readSkipAhead() {
	a.mu.Lock()
	in := &a.skip
	if a.librespot == nil || !in.active || in.ahead != 0 || len(in.seq) == 0 ||
		in.known && len(in.seq)-1-in.at > skipAheadMargin {
		a.mu.Unlock()
		return
	}
	in.ahead = 1
	gen, last := in.gen, in.seq[len(in.seq)-1]
	a.mu.Unlock()

	run := a.skipAheadGo
	if run == nil {
		run = func(f func()) { work.Go(playbackLog, "readSkipAhead", f) }
	}
	run(func() { a.extendSkip(gen, last) })
}

// extendSkip adds the songs the player has after last to the intent gen.
func (a *App) extendSkip(gen uint64, last types.Track) {
	more, ok := a.songsAfter(last)
	a.mu.Lock()
	in := &a.skip
	if !in.active || in.gen != gen || !sameSong(in.seq[len(in.seq)-1], last.URI, "") {
		a.mu.Unlock()
		return
	}
	if !ok {
		in.ahead = 0 // a later press asks again
		a.mu.Unlock()
		return
	}
	in.ahead = 2
	off := a.explicitOff()
	for _, t := range more {
		if off && t.Explicit {
			if in.blocked == nil {
				in.blocked = map[int]bool{}
			}
			in.blocked[len(in.seq)] = true
		}
		in.seq = append(in.seq, t)
	}
	// Presses already past what was known: the player went one song a
	// press from where the bar stopped, so the bar picks up there.
	var shown *types.PlaybackState
	started := false
	if !in.known && in.beyond > 0 && in.endAt+in.beyond < len(in.seq) {
		in.at = in.endAt + in.beyond
		in.extra -= in.beyond
		in.beyond, in.known = 0, true
		in.heard, in.moved = false, true
		shown = a.shownSkipLocked()
		// The player may have started the song while the read ran: a song
		// a step ahead is often loaded already. Its playing came first, so
		// a load shown now would never settle (aria.fm-kw5t.2).
		if shown != nil && !in.flushing && in.at-in.sent+in.extra == 0 &&
			sameSong(*shown.Item, a.loadedTrack, a.loadedName) {
			in.heard, started = true, true
		}
	}
	a.mu.Unlock()
	if len(more) > 0 {
		playbackLog.Debug("skip intent: the player's songs ahead read", "songs", len(more))
	}
	if shown != nil {
		if !started {
			a.emitEvent(SkipShown{URI: shown.Item.URI})
		}
		a.emitEvent(PlaybackChanged{shown})
		a.pushMPRISState(shown)
	}
}

// songsAfter is the songs the player has after last, described by the
// service; false when they could not be read.
func (a *App) songsAfter(last types.Track) ([]types.Track, bool) {
	up := a.librespot.UpcomingTracks()
	from := -1
	for i, u := range up {
		if sameSong(last, u, "") {
			from = i + 1
			break
		}
	}
	if from < 0 {
		return nil, len(up) > 0 // a list without last says nothing more
	}
	// Songs only: an episode is described elsewhere, and the bar stops at
	// it as it stops at the end of the list.
	rest := up[from:]
	for i, u := range rest {
		if (&types.Track{URI: u}).IsEpisode() {
			rest = rest[:i]
			break
		}
	}
	var out []types.Track
	for len(rest) > 0 {
		n := min(len(rest), 50)
		ids := make([]string, n)
		for i, u := range rest[:n] {
			ids[i] = trackID(u)
		}
		got, err := a.api.GetTracks(a.ctx, ids)
		if err != nil {
			playbackLog.Warn("skip intent: the player's songs ahead could not be described", "err", err)
			return out, true // what was described stands; no asking again
		}
		// The service leaves out songs it cannot describe; the bar stops
		// at the first, or every name after it would be one song off.
		if len(got) != n {
			for i := range got {
				if got[i].ID != ids[i] && trackID(got[i].URI) != ids[i] {
					return append(out, got[:i]...), true
				}
			}
			return append(out, got...), true
		}
		out = append(out, got...)
		rest = rest[n:]
	}
	return out, true
}
