package app

import (
	"time"

	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// Holding the Spotify-side volume at unity, so the app's local volume is the
// only attenuation in the chain (aria.fm-zcpt).
//
// This is a reconciliation from the playback poll, not a command at connect:
// librespot drops every SpircCommand while the device is not the ACTIVE
// Connect device, and the FFI still returns OK.
//
//	_ if !self.connect_state.is_active() => warn!("SpircCommand::{cmd:?} will be ignored while Not Active")
//
// When the poll reports this device as active, a pin is accepted. Re-checking
// each poll also catches another client turning this device down.

// volumePinTarget is unity: full-amplitude PCM out of librespot, with all
// user-facing attenuation done locally (see SetVolume).
const volumePinTarget = 100

// volumePinCooldown is the shortest gap between two pin attempts. A device
// that refuses the change — restricted volume control, a cloud that ignores
// it — must not be asked every 2 seconds for the rest of the session.
const volumePinCooldown = 30 * time.Second

// shouldPinVolume decides whether this poll should re-pin.
//
//	device        the ACTIVE device from /v1/me/player
//	ariaDeviceID  this process's Connect device, "" before it resolves
//	sinceLastPin  time since the last attempt
func shouldPinVolume(device types.Device, ariaDeviceID string, sinceLastPin time.Duration) bool {
	if ariaDeviceID == "" || device.ID != ariaDeviceID {
		// Someone else's device. Its volume is the user's business, and a
		// command aimed at it would be dropped anyway.
		return false
	}
	if device.VolumePercent == volumePinTarget {
		return false
	}
	if device.IsRestricted {
		// The device says it does not take remote commands. Asking is noise.
		return false
	}
	return sinceLastPin >= volumePinCooldown
}

// maybePinSpotifyVolume reconciles the active device's volume from a poll
// snapshot. Called on every playback poll; does nothing on almost all of
// them.
func (a *App) maybePinSpotifyVolume(ps *types.PlaybackState) {
	// Soloist has no volume of App's after it: its own is the listener's.
	if ps == nil || a.librespot == nil || a.standIn() != nil {
		return
	}

	a.mu.Lock()
	ariaDeviceID := a.ariaDeviceID
	since := time.Duration(1<<63 - 1) // never pinned: always due
	if !a.lastVolumePin.IsZero() {
		since = time.Since(a.lastVolumePin)
	}
	if !shouldPinVolume(ps.Device, ariaDeviceID, since) {
		a.mu.Unlock()
		return
	}
	a.lastVolumePin = time.Now()
	a.mu.Unlock()

	playbackLog.Info("Spotify-side volume is off target on this device — pinning it so local volume is the only attenuation",
		"percent", ps.Device.VolumePercent, "pin", volumePinTarget)
	work.Go(playbackLog, "pinSpotifyVolume", a.pinSpotifyVolume)
}
