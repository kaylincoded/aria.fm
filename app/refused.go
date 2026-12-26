package app

// Some accounts are given no audio keys by the service, whatever client id
// they sign in with, so nothing plays on this device (aria.fm-c7r6). The
// rest of the app works, and so do the account's other devices.

// checkPlayback finds out whether the account can play here as soon as the
// session is up, rather than at the first song. It asks at each connection
// until the answer has been yes once.
func (a *App) checkPlayback() {
	a.mu.RLock()
	proven := a.playbackProven
	a.mu.RUnlock()
	if proven || a.soloistWanted() {
		return
	}
	refused, err := a.librespot.CheckPlayback()
	if err != nil {
		playbackLog.Warn("could not tell whether this account can play", "err", err)
		return
	}
	if refused {
		a.noteRefused(false)
		return
	}
	a.mu.Lock()
	a.playbackProven = true
	a.mu.Unlock()
}

// noteRefused tells the window, and whether it was a play that found out. The
// player has stopped by itself.
func (a *App) noteRefused(played bool) {
	if a.soloistWanted() {
		return // Soloist plays for it.
	}
	playbackLog.Warn("this account is refused every audio key; nothing will play on this device")
	a.mu.Lock()
	a.refused = true
	a.mu.Unlock()
	_, supported := a.soloistHome()
	a.emitEvent(AccountRefused{Soloist: supported, Asked: supported && a.settings.Get().Playback.SoloistAsked, Played: played})
}
