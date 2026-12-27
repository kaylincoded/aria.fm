package app

import (
	"context"

	"aria.fm/internal/soloist"
	"aria.fm/internal/work"
)

// The equalizer, mono audio and normalization with Soloist (aria.fm-hlxw.4).
// Its audio never comes through App, so the first two are done to it on its
// way to the speakers, where the system can; the last it does itself.

// soloSound is what the settings ask to be done to Soloist's audio.
func (a *App) soloSound() soloist.Sound {
	if a.settings == nil {
		return soloist.Sound{}
	}
	s := soloist.Sound{Mono: a.settings.Get().Audio.Mono}
	if eq := a.settings.Get().Audio.EQ; eq.Enabled {
		s.Gains = eq.Gains
	}
	return s
}

// openSoloRoute makes the way Soloist's audio takes, and returns what
// closes it. Without one Soloist plays as it is.
func (a *App) openSoloRoute(ctx context.Context, h soloist.Home) func() {
	r, err := h.OpenRoute(ctx, a.soloSound(), a.noteSoloBlocked, a.noteSoloQuiet)
	if err != nil {
		playbackLog.Warn("soloist: plays without the equalizer and mono audio", "err", err)
	}
	a.mu.Lock()
	a.soloRoute, a.soloRouteFailed = r, r == nil
	a.mu.Unlock()
	a.shapeSoloist() // the settings may have changed meanwhile
	a.levelSoloist()
	return func() {
		a.mu.Lock()
		a.soloRoute, a.soloRouteFailed, a.soloBlocked, a.soloQuiet = nil, false, false, false
		a.mu.Unlock()
		r.Close()
	}
}

// noteSoloBlocked keeps whether the listener has not let aria.fm have
// Soloist's audio, which macOS asks them, and tells the window.
func (a *App) noteSoloBlocked(blocked bool) {
	playbackLog.Info("soloist: the system keeps its audio from the equalizer", "blocked", blocked)
	a.mu.Lock()
	a.soloBlocked = blocked
	a.mu.Unlock()
	a.emitEvent(SoloistChanged{a.Soloist()})
}

// noteSoloQuiet turns Soloist down while the route plays its audio at the
// listener's volume, and back up after (soloist.QuietVolume).
func (a *App) noteSoloQuiet(quiet bool) {
	a.mu.Lock()
	a.soloQuiet, a.soloQuietAt = quiet, a.now()
	a.mu.Unlock()
	work.Go(playbackLog, "setStandInVolume", a.setStandInVolume)
}

// levelSoloist tells the route how loud Soloist plays and how loud the
// listener wants it.
func (a *App) levelSoloist() {
	a.mu.RLock()
	r, s := a.soloRoute, a.soloLast
	a.mu.RUnlock()
	if s.Active {
		r.Volume(s.Volume, a.GetLocalVolume())
	}
}

// soloVolume is what Soloist's own volume is to be.
func (a *App) soloVolume() int {
	a.mu.RLock()
	quiet := a.soloQuiet
	a.mu.RUnlock()
	if quiet {
		return min(soloist.QuietVolume, a.GetLocalVolume())
	}
	return a.GetLocalVolume()
}

// shapeSoloist hands the settings to the route there is.
func (a *App) shapeSoloist() {
	a.mu.RLock()
	r := a.soloRoute
	a.mu.RUnlock()
	r.Set(a.soloSound())
}

// soloLoudness is the normalization settings in Soloist's words.
func (a *App) soloLoudness() string {
	if a.settings == nil {
		return "off"
	}
	switch p := a.settings.Get().Playback; {
	case p.Normalisation == "" || p.Normalisation == "off":
		return "off"
	case p.VolumeLevel == "loud" || p.VolumeLevel == "quiet":
		return p.VolumeLevel
	}
	return "normal"
}

// applySoloLoudness starts Soloist again when it runs with another
// loudness: it takes one only as it starts. The song goes on from where it
// was, as after any stop (soloistStopped).
func (a *App) applySoloLoudness() {
	want := a.soloLoudness()
	a.mu.Lock()
	again := a.soloAgain
	if again == nil || a.soloLoud == want {
		a.mu.Unlock()
		return
	}
	a.soloAgain = nil
	a.mu.Unlock()
	work.Go(playbackLog, "applySoloLoudness", again)
}
