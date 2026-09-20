package app

import (
	"log"
	"time"

	"aria.fm/pkg/types"
)

// Holding the Spotify-side volume at unity, so aria's local volume is the
// only attenuation in the chain (aria.fm-zcpt).
//
// pinSpotifyVolume used to be fire-and-forget on EventSessionConnected, and
// that call cannot work: librespot drops every SpircCommand while the device
// is not the ACTIVE Connect device
//
//	_ if !self.connect_state.is_active() => warn!("SpircCommand::{cmd:?} will be ignored while Not Active")
//
// and at SESSION_CONNECTED aria has never been active yet. The FFI returns OK
// either way, so nothing in Go could tell that the pin had been thrown away —
// the only evidence was a WARN line from a Rust crate, on every launch,
// saying the thing we had just asked for would not happen.
//
// What replaces it is a reconciliation, not a better-timed command. The 2s
// playback poll already carries the active device's volume_percent, and when
// that device is aria the session is by definition active — which is exactly
// when a pin is accepted. So: notice the volume is wrong, fix it, and notice
// again if it comes back wrong. That also covers the case the original
// comment claimed and never handled, another client turning this device down.

// volumePinTarget is unity: full-amplitude PCM out of librespot, with all
// user-facing attenuation done locally (see SetVolume).
const volumePinTarget = 100

// volumePinCooldown is the shortest gap between two pin attempts. A device
// that refuses the change — restricted volume control, a cloud that ignores
// it — must not be asked every 2 seconds for the rest of the session.
const volumePinCooldown = 30 * time.Second

// shouldPinVolume decides whether this poll should re-pin. Pure, because the
// bug it replaces was invisible precisely because nothing here was decidable
// on its own.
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
	if ps == nil || a.librespot == nil {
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

	log.Printf("aria: Spotify-side volume is %d%% on this device — pinning to %d%% so local volume is the only attenuation",
		ps.Device.VolumePercent, volumePinTarget)
	go a.pinSpotifyVolume()
}
