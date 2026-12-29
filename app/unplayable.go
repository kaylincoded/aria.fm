package app

import "aria.fm/internal/work"

// unplayableLimit is how many songs in a row the player library may fail
// to load before playback is paused. The library skips a song it cannot
// load, and while the service is failing the next one fails too: one press
// ran through three songs in under a second (aria.fm-onez).
const unplayableLimit = 2

// noteUnplayable counts a song the player library could not load and
// skipped. The second in a row pauses playback, so the library stops
// skipping through the list, and tells the window why.
func (a *App) noteUnplayable() {
	a.mu.Lock()
	a.unplayableRun++
	hold := a.unplayableRun >= unplayableLimit
	if hold {
		// Counted again from here: started again by hand and failing
		// again, it is paused again.
		a.unplayableRun = 0
	}
	a.mu.Unlock()
	if !hold {
		return
	}
	playbackLog.Warn("songs in a row would not load; pausing instead of skipping on", "count", unplayableLimit)
	a.emitEvent(PlaybackHeld{})
	// Off the library's thread: a pause can fall back to the Web API.
	work.Go(playbackLog, "pauseAfterUnplayable", func() {
		if err := a.Pause(); err != nil {
			playbackLog.Warn("pause after songs that would not load failed", "err", err)
		}
	})
}

// noteLoaded is a song playing: the count of songs in a row that would not
// load starts again.
func (a *App) noteLoaded() {
	solo := a.standIn() != nil
	a.mu.Lock()
	a.unplayableRun = 0
	if !solo {
		a.playbackProven, a.refused = true, false
	}
	a.mu.Unlock()
}
