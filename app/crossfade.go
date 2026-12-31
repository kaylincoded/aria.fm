package app

import (
	"fmt"
	"time"

	"aria.fm/internal/audio"
	"aria.fm/internal/settings"
	"aria.fm/pkg/types"
)

// Crossfade (Preferences ▸ Playback, aria.fm-0hrx.12): the end of one song
// under the start of the next, mixed in internal/audio from the marks the
// engine tells in order with the samples. Off, or 1 to 12 seconds; never
// inside one album, which plays gapless; a skip cuts at once.

// CrossfadeNote says why crossfade can't work here, "" when it can: the
// engine is too old to tell where its tracks end, or Soloist plays.
func (a *App) CrossfadeNote() string {
	p := a.engine()
	own := p != nil && a.audio != nil
	return crossfadeNote(own, own && p.CanMarkPCM(), a.standIn() != nil)
}

// crossfadeNote is CrossfadeNote from what it reads: whether this computer
// has its own player and output, whether its engine tells marks, and
// whether Soloist plays.
func crossfadeNote(own, marks, soloist bool) string {
	switch {
	case !own:
		return "Crossfade needs this computer's own player."
	case !marks:
		return "Crossfade needs a newer version of aria.fm's player."
	case soloist:
		return "Crossfade doesn't work while Soloist plays."
	}
	return ""
}

// SetCrossfade stores and applies how long one song fades into the next:
// 0 for not at all, up to audio.MaxCrossfade seconds.
func (a *App) SetCrossfade(seconds int) error {
	if seconds < 0 || seconds > audio.MaxCrossfade {
		return fmt.Errorf("app: crossfade of %d s is outside 0 to %d", seconds, audio.MaxCrossfade)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Playback.Crossfade = seconds
	}); err != nil {
		return err
	}
	a.applyCrossfade(seconds)
	return nil
}

// applyCrossfade hands the length to the audio output.
func (a *App) applyCrossfade(seconds int) {
	if a.audio != nil {
		a.audio.SetCrossfade(time.Duration(seconds)*time.Second, a.wantCrossfade)
	}
}

// wantCrossfade says, near the end of a song, whether the next fades in
// over it. Asked once a song, on the sound's own thread: it reads what is
// at hand and fetches nothing.
func (a *App) wantCrossfade() bool {
	p := a.engine()
	if a.standIn() != nil || p == nil {
		return false
	}
	a.mu.Lock()
	repeat := ""
	if a.lastState != nil {
		repeat = a.lastState.RepeatState
	}
	a.mu.Unlock()
	return crossfadeNext(repeat, p.UpcomingTracks(), a.knownAlbum)
}

// knownAlbum is the album of the song with uri as far as the app already
// knows it, "" when it doesn't.
func (a *App) knownAlbum(uri string) string {
	if t, ok := a.queueMeta.Load(uri); ok {
		if tr, _ := t.(*types.Track); tr != nil {
			return tr.Album.ID
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lastState != nil && a.lastState.Item != nil && a.lastState.Item.URI == uri {
		return a.lastState.Item.Album.ID
	}
	return ""
}

// crossfadeNext is whether the song after the one playing fades in over
// it: upcoming is the song playing, then those after it. Not when none
// follows, not when the song repeats, and not inside one album. An album
// not known reads as another: the engine's mark, which names both albums,
// still keeps one album gapless.
func crossfadeNext(repeat string, upcoming []string, album func(uri string) string) bool {
	if repeat == "track" || len(upcoming) < 2 {
		return false
	}
	cur, next := album(upcoming[0]), album(upcoming[1])
	return cur == "" || next == "" || cur != next
}

// markPCM hands a mark the engine tells, on the sound's thread between two
// writes, to the audio output.
func (a *App) markPCM(kind int, album string, durationMs, positionMs uint32) {
	a.audio.Mark(audio.Mark{Kind: kind, Album: album, DurationMs: durationMs, PositionMs: positionMs})
}

// engine is this computer's player, nil without one.
func (a *App) engine() player { return a.librespot }

// outputLead is how long until the song that started last is heard: up to
// a second while a crossfade brings it in, else nothing.
func (a *App) outputLead() time.Duration {
	if a.audio == nil || a.standIn() != nil {
		return 0
	}
	return a.audio.Lead()
}
