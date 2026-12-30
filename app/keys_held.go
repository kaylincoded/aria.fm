package app

import (
	"time"

	"aria.fm/internal/work"
)

// keysHeldEvery is how often a load asks the player whether the service is
// holding audio keys back. The first refusal is a wait of at least 3 s.
const keysHeldEvery = 500 * time.Millisecond

// watchKeysHeld asks the player, while a load is on, whether the service is
// holding audio keys back, and says so when that changes (KeysHeld): the
// bar explains the wait at once instead of after it has run long
// (aria.fm-dpa4.8). One watch at a time; it ends with the load, saying
// the keys are no longer held if it said they were.
func (a *App) watchKeysHeld() {
	a.mu.Lock()
	if a.keysWatch || a.librespot == nil {
		a.mu.Unlock()
		return
	}
	a.keysWatch = true
	a.mu.Unlock()
	work.Go(playbackLog, "watchKeysHeld", func() {
		held := false
		defer func() {
			a.mu.Lock()
			a.keysWatch = false
			a.mu.Unlock()
			if held {
				a.emitEvent(KeysHeld{Held: false})
			}
		}()
		for {
			a.mu.Lock()
			loading := a.loadingURI != ""
			a.mu.Unlock()
			if !loading {
				return
			}
			if now := a.librespot.KeysHeld(); now != held {
				held = now
				playbackLog.Info("audio keys held", "held", held)
				a.emitEvent(KeysHeld{Held: held})
			}
			// Ends with the load, which a stopped session settles too.
			<-a.after(keysHeldEvery)
		}
	})
}
