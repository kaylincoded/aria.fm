package app

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"strings"
	"time"

	"aria.fm/internal/webapi"
)

// Aria's own Spotify Connect device: finding its id, waiting for it to
// register, and deciding whether a vanished device is coming back.
//
// Every device-scoped Web API call needs the id this file resolves, and the
// window where it is unknown is the window where playback commands 404 —
// see play_recovery.go for what happens after one does.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// resolveAriaDeviceID polls /v1/me/player/devices after librespot
// connects, finds the connectDeviceName device, and caches its ID. Subsequent
// Play / Pause / etc. calls target that ID explicitly. The bring-up
// race where /play returns NO_ACTIVE_DEVICE before Spotify promotes
// Aria active is handled by playWithRetry — eager TransferPlayback was
// tried and rejected: librespot 0.8 still logs an ERROR-level spirc 400
// "transfer-without-context", and Transfer(play=false) clobbers a
// resumed-from-previous-session track. See aria.fm-o6k.
func (a *App) resolveAriaDeviceID() {
	const (
		attempts = 10
		delay    = 300 * time.Millisecond
	)
	if id := a.pollAriaDevice(a.ctx, a.api, attempts, delay, nil); id != "" {
		log.Printf("resolveAriaDeviceID: cached %q (%s)", connectDeviceName(), id)
		return
	}
	log.Printf("resolveAriaDeviceID: device %q not found after %d attempts", connectDeviceName(), attempts)
}

// awaitAriaDevice is the recovery probe behind every device-scoped
// transport call's ErrDeviceNotFound handling: poll /devices until aria
// is registered again and hand back its id (the cache is refreshed as a
// side effect). Polling the registry instead of sleeping blind means the
// replay goes out the moment the device is back, not after a fixed delay.
//
// Budget: 8 × 500ms ≈ 4s of waiting, and only while the session is in a
// state the device can come back from. The captured dealer drop
// re-registered in ~2s, and librespot's dealer only retries immediately
// once — a failed reconnect waits RECONNECT_INTERVAL (10s) — so a device
// still unlisted at 4s is not coming back inside any wait a click can
// tolerate. When the lifecycle says the session is gone for good
// (deviceMayReturn) the poll stops before its first sleep, so a hopeless
// click fails as fast as the 404 itself. Worst case on top of the failed
// call: ~4s of polling plus one state probe and one replay when the
// session is live; nothing when it isn't (aria.fm-siet).
func (a *App) awaitAriaDevice(ctx context.Context) string {
	const (
		attempts = 8
		every    = 500 * time.Millisecond
	)
	id := a.pollAriaDevice(ctx, a.api, attempts, every, func() bool { return !a.deviceMayReturn() })
	if id == "" {
		log.Printf("awaitAriaDevice: %q not registered, giving up", connectDeviceName())
	}
	return id
}

// deviceMayReturn reports whether the session lifecycle leaves room for
// aria's Connect device to re-register on its own: a live session
// (dealer reconnects happen underneath connected), one still coming up,
// or one the backoff loop is bringing back. idle and disconnected need a
// user action first, and the account-check terminal states never
// recover — waiting on any of those only delays the failure.
func (a *App) deviceMayReturn() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	switch a.sessionState {
	case SessionConnecting, SessionConnected, SessionReconnecting:
		return true
	}
	return false
}

// currentItemURI is the item emitLoop last saw playing — the "before"
// snapshot skipWithRecovery compares against. "" when nothing is known.
func (a *App) currentItemURI() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lastTrackURI
}

// waitForDevice blocks until ariaDeviceID is cached or timeout elapses.
// resolveAriaDeviceID polls /devices every 300ms after connect:connected,
// so the cache typically lands within 300-900ms of session-connect. A 2s
// wait covers the click-before-cache case without making a missing device
// feel hung. Returns "" on timeout or context cancel.
func (a *App) waitForDevice(timeout time.Duration) string {
	if id := a.deviceID(); id != "" {
		return id
	}
	deadline := time.Now().Add(timeout)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return ""
		case <-tick.C:
			if id := a.deviceID(); id != "" {
				return id
			}
			if !time.Now().Before(deadline) {
				return ""
			}
		}
	}
}

// playWithRetry calls /play and recovers once from the two
// transient-device rejections: ErrNoActiveDevice (transfer Aria active,
// replay — the bring-up race, aria.fm-o6k) and ErrDeviceNotFound (wait
// for Aria to re-register, replay — the dealer-reconnect race,
// aria.fm-siet). Policy lives in playWithRecovery; this binds it to the
// live client and the /devices poll. Requires opts.DeviceID to be
// non-empty — callers must wait for the cache via waitForDevice first.
func (a *App) playWithRetry(opts webapi.PlayOptions) error {
	// Every play the app issues goes through here, so this is the one place
	// that can say who asked. Playback restarting on its own is a recurring
	// shape (aria.fm-bq4w) and guessing the caller from a PUT in the log
	// costs more than printing it does.
	log.Printf("play: issued by %s (uris=%d context=%q position=%d)",
		callerName(2), len(opts.URIs), opts.ContextURI, opts.PositionMs)
	// We are about to load something, so the local player is no longer
	// stopped. Clearing here rather than waiting for EventPlayerPlaying
	// closes the window where a poll lands between the request and the
	// event and reads the new track as an exhausted list (aria.fm-bq4w).
	a.setPlayerStopped(false)
	return playWithRecovery(a.ctx, a.api, opts, a.awaitAriaDevice)
}

// callerName names the function skip frames up the stack, trimmed to the
// method name. Used only for log lines about who started playback.
func callerName(skip int) string {
	pc, _, line, ok := runtime.Caller(skip)
	if !ok {
		return "unknown"
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return "unknown"
	}
	name := fn.Name()
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return fmt.Sprintf("%s:%d", name, line)
}

func (a *App) deviceID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ariaDeviceID
}

// localActive reports whether Aria's librespot session is the current
// active Connect device — i.e. whether local Spirc transport calls will
// actually do anything. Used to gate the FFI-first / Web-API-fallback
// branch in Pause/Resume/Seek/Next/Previous.
//
// The signal is derived from the most recent Web API GetPlaybackState
// snapshot (lastState). When emitLoop hasn't yet seen a state — fresh
// boot, before first 2s poll — localActive returns false and we route
// through the Web API, which is conservative and correct.
//
// When the user transfers playback to another device (phone, web player),
// emitLoop picks up the device-ID change within 2s and subsequent
// transport calls naturally route to Web API. The 2s window is tolerable
// — the Spirc call would silently no-op anyway, and the Web API call
// would already have been the only option in the old code path.
func (a *App) localActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.lastState == nil || a.ariaDeviceID == "" {
		return false
	}
	return a.lastState.Device.ID == a.ariaDeviceID
}
