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
	if a.askPlayback(func() bool { return true }) {
		a.noteRefused(false)
	}
}

// askPlayback asks whether the account is refused, and keeps the answer. No
// answer keeps what was known, and counts as not refused; so does one that
// comes when still says it is about nobody any more.
func (a *App) askPlayback(still func() bool) bool {
	refused, err := a.librespot.CheckPlayback()
	if err != nil {
		playbackLog.Warn("could not tell whether this account can play", "err", err)
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !still() {
		return false
	}
	a.refused, a.playbackProven = refused, !refused
	return refused
}

// recheckPlayback learns, after Soloist was removed, whether the account
// plays without it: a run that began with Soloist never asked. Nothing is
// said, since who removed it was told; the next play says it.
func (a *App) recheckPlayback() {
	// Signing out unsets it, and the answer was the last account's.
	a.askPlayback(func() bool { return a.settings.Get().Playback.SoloistAsked })
	a.emitEvent(SoloistChanged{a.Soloist()})
}

// knownRefused is an account already found to be refused, with nothing
// playing for it. A song that will not load is then no song's fault
// (aria.fm-hlxw.13).
func (a *App) knownRefused() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.refused && !a.soloistWanted()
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
