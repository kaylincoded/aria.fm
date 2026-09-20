package app

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// The rule the old code could not express: a volume pin only lands when this
// device is the active one, so the decision needs the poll snapshot
// (aria.fm-zcpt).

func TestShouldPinVolume(t *testing.T) {
	const ariaID = "aria-device-id"
	long := volumePinCooldown + time.Second

	cases := []struct {
		name   string
		device types.Device
		aria   string
		since  time.Duration
		want   bool
	}{
		{
			"aria is active and turned down",
			types.Device{ID: ariaID, VolumePercent: 43}, ariaID, long, true,
		},
		{
			// The case that produced the warning on every launch: nothing to
			// pin, because the volume is already where we want it.
			"aria is active and already at unity",
			types.Device{ID: ariaID, VolumePercent: 100}, ariaID, long, false,
		},
		{
			// A command aimed at someone else's device is dropped by spirc,
			// and their volume is not ours to set.
			"another device is active",
			types.Device{ID: "phone", VolumePercent: 20}, ariaID, long, false,
		},
		{
			// Before resolveAriaDeviceID answers there is nothing to compare
			// against, and "" == "" would match every device on the account.
			"our device id is not known yet",
			types.Device{ID: "", VolumePercent: 20}, "", long, false,
		},
		{
			// A device that refuses remote commands will refuse this one.
			"volume control is restricted",
			types.Device{ID: ariaID, VolumePercent: 20, IsRestricted: true}, ariaID, long, false,
		},
		{
			// The poll runs every 2s. Without the cooldown, a cloud that
			// ignores the pin would be asked thirty times a minute forever.
			"pinned a moment ago",
			types.Device{ID: ariaID, VolumePercent: 20}, ariaID, time.Second, false,
		},
		{
			"cooldown elapsed exactly",
			types.Device{ID: ariaID, VolumePercent: 20}, ariaID, volumePinCooldown, true,
		},
	}
	for _, tc := range cases {
		if got := shouldPinVolume(tc.device, tc.aria, tc.since); got != tc.want {
			t.Errorf("%s: shouldPinVolume = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The first poll of a session has never pinned anything, and must not be
// made to wait out a cooldown that never started.
func TestFirstPollPinsImmediately(t *testing.T) {
	a := &App{librespot: &fakePlayer{}, ariaDeviceID: "aria-device-id"}
	ps := &types.PlaybackState{Device: types.Device{ID: "aria-device-id", VolumePercent: 30}}

	a.maybePinSpotifyVolume(ps)

	if a.lastVolumePin.IsZero() {
		t.Fatal("never attempted a pin on the first poll of a turned-down device")
	}
}

// ...and the second poll two seconds later must not fire again.
func TestSecondPollWithinCooldownDoesNotPinAgain(t *testing.T) {
	a := &App{librespot: &fakePlayer{}, ariaDeviceID: "aria-device-id"}
	ps := &types.PlaybackState{Device: types.Device{ID: "aria-device-id", VolumePercent: 30}}

	a.maybePinSpotifyVolume(ps)
	first := a.lastVolumePin
	a.maybePinSpotifyVolume(ps)

	if !a.lastVolumePin.Equal(first) {
		t.Error("pinned twice inside the cooldown — the 2s poll would hammer a device that refuses the change")
	}
}

// A snapshot with no device, and an app with no player, must both be
// survivable: pollPlayback calls this on every poll, including the ones
// where librespot failed to open at all.
func TestMaybePinVolumeToleratesNothing(t *testing.T) {
	(&App{}).maybePinSpotifyVolume(nil)
	(&App{}).maybePinSpotifyVolume(&types.PlaybackState{})
	a := &App{ariaDeviceID: "aria-device-id"} // no librespot
	a.maybePinSpotifyVolume(&types.PlaybackState{Device: types.Device{ID: "aria-device-id", VolumePercent: 10}})
	if !a.lastVolumePin.IsZero() {
		t.Error("recorded a pin attempt with no player to pin with")
	}
}
