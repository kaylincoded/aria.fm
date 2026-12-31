package app

import (
	"encoding/json"

	"aria.fm/pkg/types"
)

// aria.fm-dpa4.11. The player on this computer can move off a song by
// itself: it gave a load up, or the list ran on. The Web API learns of it
// late, and went on naming the song left while another played. The player
// is the truth about what plays here, as it is in Spotifast; an answer
// naming a song the player just left is behind it.
//
// Only a song the player left is overruled. The service naming any other
// song may be ahead of the player, as when a song is started from another
// device and the player has not heard yet, and is shown.

// leftKeep is how many songs the player moved off are remembered.
const leftKeep = 4

// leftSong is a song the player moved off, by its uri and, when the player
// named it, its name.
type leftSong struct{ uri, name string }

// noteLeftLocked remembers that the player moved off uri. Caller holds mu.
func (a *App) noteLeftLocked(uri, name string) {
	if uri == "" {
		return
	}
	a.left = append(a.left, leftSong{uri, name})
	if len(a.left) > leftKeep {
		a.left = a.left[len(a.left)-leftKeep:]
	}
}

// noteLeftFor takes player:track-changed: the song the player had, and the
// one it was loading if that is not the new one, are left. The new song is
// no longer a song left.
func (a *App) noteLeftFor(payload string) {
	var p struct{ Track, Name string }
	if json.Unmarshal([]byte(payload), &p) != nil || p.Track == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loadedTrack != p.Track {
		a.noteLeftLocked(a.loadedTrack, a.loadedName)
	}
	if a.loadingURI != p.Track {
		a.noteLeftLocked(a.loadingURI, "")
	}
	kept := a.left[:0]
	for _, l := range a.left {
		if l.uri != p.Track {
			kept = append(kept, l)
		}
	}
	a.left = kept
}

// leftLocked reports whether t is a song the player moved off. Caller holds
// mu.
func (a *App) leftLocked(t types.Track) bool {
	for _, l := range a.left {
		if sameSong(t, l.uri, l.name) {
			return true
		}
	}
	return false
}

// engineTruth is ps with the song the player here plays in place of one it
// moved off, or ps as it is.
func (a *App) engineTruth(ps *types.PlaybackState) *types.PlaybackState {
	a.mu.RLock()
	uri := a.localPos.uri
	behind := ps != nil && ps.Item != nil && a.librespot != nil && a.remote == nil &&
		a.ariaDeviceID != "" && ps.Device.ID == a.ariaDeviceID &&
		uri != "" && a.localPos.valid && !a.playerStopped && !a.isLoadedLocked(ps.Item) && a.localPos.uri == a.loadedTrack &&
		!sameSong(*ps.Item, a.loadingURI, "") && a.leftLocked(*ps.Item)
	name := a.loadedName
	song := a.engineSong
	a.mu.RUnlock()
	if !behind {
		return ps
	}
	if song == nil || song.URI != uri {
		t, err := a.trackOf(uri)
		if err != nil || t == nil {
			t = &types.Track{ID: trackID(uri), URI: uri, Name: name}
		}
		song = t
		a.mu.Lock()
		a.engineSong = song
		a.mu.Unlock()
		playbackLog.Info("the service names a song the player left; showing the one it plays",
			"named", ps.Item.Name, "playing", song.Name)
	}
	out := *ps
	out.Item = song
	a.mu.RLock()
	out.IsPlaying = a.localPos.playing
	out.ProgressMs, _ = a.localPositionForLocked(uri, song.DurationMs)
	a.mu.RUnlock()
	return &out
}
