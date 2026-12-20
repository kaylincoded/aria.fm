package app

import (
	"testing"

	"aria.fm/pkg/types"
)

// While another device is the account's active one, aria.fm is its remote,
// as the service's own apps are (aria.fm-0hrx.42): a play, the transport and
// the queue go to that device, and nothing moves the sound here unless the
// device picker does. It was found with two aria.fm copies on one account:
// a play on the second took the sound from the first.

// remoteApp is a session on device "dev" whose last poll found the sound on
// the device tv, playing or paused.
func remoteApp(t *testing.T, playing bool) (*App, *refusingPlayer, *fakePlayer) {
	t.Helper()
	a, p, lrs := localListApp(t)
	pollRemote(a, &types.PlaybackState{Device: types.Device{ID: "tv", Name: "Living Room TV", IsActive: true}, IsPlaying: playing})
	return a, p, lrs
}

// pollRemote is what a poll finding ps does to where the sound is.
func pollRemote(a *App, ps *types.PlaybackState) {
	in := pollInputs{signedIn: true, sessionState: SessionConnected, ps: ps, hasLocalPlayer: true, ariaDeviceID: "dev"}
	a.noteElsewhere(decidePoll(in), in)
}

func TestAPlayGoesToTheDeviceThatIsPlaying(t *testing.T) {
	for _, c := range []struct {
		name string
		play func(a *App) error
	}{
		{"an album", func(a *App) error {
			return a.Play(types.PlayRequest{ContextURI: al("first"), OffsetURI: tr("one")})
		}},
		{"a list of tracks", func(a *App) error {
			return a.Play(types.PlayRequest{URIs: []string{tr("one"), tr("two")}})
		}},
		{"a song from Liked Songs", func(a *App) error { return a.PlayFromLibrary(tr("two")) }},
	} {
		for _, playing := range []bool{true, false} {
			a, p, lrs := remoteApp(t, playing)
			if err := c.play(a); err != nil {
				t.Errorf("%s (tv playing=%v): %v", c.name, playing, err)
				continue
			}
			if got := lastPlay(t, p); got.DeviceID != "tv" {
				t.Errorf("%s (tv playing=%v) went to %q, want the tv: %+v", c.name, playing, got.DeviceID, got)
			}
			if n := len(lrs.trackLoads()); n != 0 {
				t.Errorf("%s (tv playing=%v): this computer's player loaded %d lists", c.name, playing, n)
			}
		}
	}
}

func TestTheTransportActsOnTheDeviceThatIsPlaying(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(a *App) error
		want string
	}{
		{"pause", func(a *App) error { return a.Pause() }, "Pause(tv)"},
		{"next", func(a *App) error { return a.Next() }, "Next(tv)"},
		{"previous", func(a *App) error { return a.Previous() }, "Previous(tv)"},
		{"seek", func(a *App) error { return a.Seek(42_000) }, "Seek(42000, tv)"},
		{"shuffle", func(a *App) error { return a.SetShuffle(true) }, "SetShuffle(true, tv)"},
		{"repeat", func(a *App) error { return a.SetRepeat("context") }, "SetRepeat(context, tv)"},
		{"add to queue", func(a *App) error { return a.AddToQueue(tr("three")) }, "AddToQueue(" + tr("three") + ", tv)"},
	} {
		a, p, lrs := remoteApp(t, true)
		if err := c.do(a); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !contains(p.log(), c.want) {
			t.Errorf("%s asked %v, want %s", c.name, p.log(), c.want)
		}
		if next, pause := lrs.moves(); next+pause != 0 {
			t.Errorf("%s moved this computer's player", c.name)
		}
	}
	// Resume, with the tv paused: a play with nothing in it, on the tv. The
	// plain fake: refusingPlayer refuses every play without a context, and
	// a resume has none.
	a, p, _ := remoteApp(t, false)
	a.api = p.fakeAPI
	if err := a.Resume(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := lastPlay(t, p); got.DeviceID != "tv" || got.ContextURI != "" || len(got.URIs) != 0 || got.Offset != nil {
		t.Errorf("resume played %+v, want the tv resumed", got)
	}
}

// The sound comes back here when nothing else is active, when this computer
// is the active one, and when the active device cannot be controlled.
func TestAPlayStaysHereWhenNoOtherDeviceCanTakeIt(t *testing.T) {
	for _, c := range []struct {
		name string
		ps   *types.PlaybackState
	}{
		{"nothing active", nil},
		{"this computer active", &types.PlaybackState{Device: types.Device{ID: "dev"}, IsPlaying: true}},
		{"a restricted device", &types.PlaybackState{Device: types.Device{ID: "tv", IsRestricted: true}, IsPlaying: true}},
	} {
		a, p, _ := remoteApp(t, true)
		pollRemote(a, c.ps)
		if err := a.Play(types.PlayRequest{ContextURI: al("first"), OffsetURI: tr("one")}); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := lastPlay(t, p); got.DeviceID != "dev" {
			t.Errorf("%s: the play went to %q, want this computer", c.name, got.DeviceID)
		}
	}
}

func contains(log []string, want string) bool {
	for _, l := range log {
		if l == want {
			return true
		}
	}
	return false
}
