package app

import (
	"encoding/json"
	"strings"
	"time"

	"aria.fm/internal/settings"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// Explicit content (aria.fm-0hrx.14). With "Allow explicit content" off, a
// song the service marks explicit is skipped wherever it came from: a
// press, an album running on, the queue, autoplay. The player takes its
// songs from the service's own list, which the app cannot edit, so the
// app answers the song arriving instead: it moves on and says why.
//
// Two things tell it a song has arrived. The player's own word of a track
// change comes first and names only the song, so it is checked against the
// songs the queue last said were next. The account's snapshot comes within
// a poll and carries the mark itself, and stands behind the first.
//
// This is aria.fm's own switch. The account's, set in the service's own
// apps, is honored by the player library without the app's help: it
// reports such a song as one it could not play (player:unavailable).

// explicitGrace is how long a skip is given to take before the same song
// still playing means it did not.
const explicitGrace = 4 * time.Second

// explicitState is the skipping's memory. Guarded by App.mu.
type explicitState struct {
	// ahead is the songs marked explicit among those the queue last said
	// come next, by id.
	ahead map[string]types.Track
	// skipped is the id of the song last moved off, and at is when.
	skipped string
	at      time.Time
}

// SetAllowExplicit persists whether songs marked explicit are played
// (Preferences ▸ Playback). Switched off while one is playing, it is
// skipped at the next snapshot, which is asked for now.
func (a *App) SetAllowExplicit(on bool) error {
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Playback.ExplicitOff = !on
	}); err != nil {
		return err
	}
	if !on {
		a.reconcilePlayback()
	}
	return nil
}

// explicitOff reports whether songs marked explicit are to be skipped.
func (a *App) explicitOff() bool {
	return a.settings != nil && a.settings.Get().Playback.ExplicitOff
}

// trackID is the id at the end of a track's URI, which is how the player
// library and the service name the same song.
func trackID(uri string) string {
	return uri[strings.LastIndexByte(uri, ':')+1:]
}

// noteExplicitAhead remembers which of the songs coming next are marked
// explicit, from a queue snapshot.
func (a *App) noteExplicitAhead(q *types.Queue) {
	ahead := map[string]types.Track{}
	if q != nil {
		for _, t := range q.Queue {
			if t.Explicit {
				ahead[trackID(t.URI)] = t
			}
		}
	}
	a.mu.Lock()
	a.explicit.ahead = ahead
	a.mu.Unlock()
}

// explicitChanged takes the player's word that it moved to another song
// (player:track-changed, whose payload names it): one the queue marked
// explicit is skipped without waiting for the account to say so.
func (a *App) explicitChanged(payload string) {
	if !a.explicitOff() {
		return
	}
	// Presses going past it: the bar never showed it, and the skips after
	// it are on their way (aria.fm-dpa4.1).
	if a.skipKnown() {
		return
	}
	var ev struct {
		Track string `json:"track"`
	}
	if json.Unmarshal([]byte(payload), &ev) != nil || ev.Track == "" {
		return
	}
	a.mu.RLock()
	t, marked := a.explicit.ahead[trackID(ev.Track)]
	a.mu.RUnlock()
	if marked {
		a.skipExplicitTrack(t)
	}
}

// skipExplicit is the poll's check of a snapshot. True means the snapshot
// is of a song being skipped and is not to be shown: the bar keeps the
// song before it until the one after arrives.
func (a *App) skipExplicit(ps *types.PlaybackState) bool {
	if ps == nil || ps.Item == nil {
		return false
	}
	if !ps.Item.Explicit || !a.explicitOff() {
		a.mu.Lock()
		a.explicit.skipped = ""
		a.mu.Unlock()
		return false
	}
	if !ps.IsPlaying {
		// Paused on it, by the hold below or by hand: nothing sounds.
		return false
	}
	a.skipExplicitTrack(*ps.Item)
	return true
}

// skipExplicitTrack moves playback off a song marked explicit and tells
// the window. Seen again inside explicitGrace, the skip is still on its
// way. Still playing after that, skipping does not move off it (the only
// song of a list on repeat, or a skip that was dropped), so playback is
// paused on it instead, as often as it is started again.
func (a *App) skipExplicitTrack(t types.Track) {
	id, now := trackID(t.URI), a.now()
	a.mu.Lock()
	st := &a.explicit
	again := st.skipped == id
	if again && now.Sub(st.at) < explicitGrace {
		a.mu.Unlock()
		return
	}
	st.skipped, st.at = id, now
	a.mu.Unlock()

	a.emitEvent(ExplicitSkipped{Track: t})
	move, what := a.skipNext, "skip"
	if again {
		move, what = a.Pause, "pause"
	}
	if err := move(); err != nil {
		playbackLog.Warn("explicit song not moved off", "how", what, "err", err)
	}
}

// explicitOnTrackChange runs explicitChanged off the player library's
// thread, which must not wait on a skip.
func (a *App) explicitOnTrackChange(payload string) {
	work.Go(playbackLog, "explicitChanged", func() { a.explicitChanged(payload) })
}
