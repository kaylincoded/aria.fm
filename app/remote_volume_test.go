package app

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// While aria.fm is the remote of another device, its volume is that
// device's (aria.fm-0hrx.43): the slider sets it there and shows it, and
// this computer's own volume is left as it was for when the sound comes
// back.

func tvAt(volume int) *types.PlaybackState {
	return &types.PlaybackState{Device: types.Device{ID: "tv", Name: "Living Room TV", IsActive: true, VolumePercent: volume}, IsPlaying: true}
}

func lastVolume(t *testing.T, em *recordingEmitter) int {
	t.Helper()
	data, ok := em.last("volume:local")
	if !ok {
		t.Fatal("the window heard no volume")
	}
	v, _ := data.(int)
	return v
}

func TestTheVolumeIsTheRemoteDevicesWhileRemote(t *testing.T) {
	a, _, em, _ := lifecycleApp(t)
	f := newFakeAPI()
	a.api = f
	a.mu.Lock()
	a.sessionState, a.ariaDeviceID = SessionConnected, "dev"
	a.pendingVolume, a.volumeSet = 35, true
	a.mu.Unlock()
	now := time.Unix(1_800_000_000, 0)
	a.nowFn = func() time.Time { return now }

	// Becoming the tv's remote shows the tv's volume.
	pollRemote(a, tvAt(40))
	if got := lastVolume(t, em); got != 40 {
		t.Errorf("as the tv's remote the slider shows %d, want the tv's 40", got)
	}

	// The slider sets the tv's volume, not this computer's.
	if err := a.SetVolume(70); err != nil {
		t.Fatal(err)
	}
	if !contains(f.log(), "SetVolume(70, tv)") {
		t.Errorf("the slider asked %v, want SetVolume(70, tv)", f.log())
	}
	if got := a.GetLocalVolume(); got != 35 {
		t.Errorf("this computer's volume went to %d, want its 35 kept", got)
	}

	// A poll that still reads the old volume does not pull the slider back.
	n := em.count()
	pollRemote(a, tvAt(40))
	if em.count() != n {
		if v := lastVolume(t, em); v != 70 {
			t.Errorf("a poll just after the change moved the slider to %d", v)
		}
	}

	// Changed on the tv itself, later, the slider follows.
	now = now.Add(10 * time.Second)
	pollRemote(a, tvAt(55))
	if got := lastVolume(t, em); got != 55 {
		t.Errorf("after the tv went to 55 the slider shows %d", got)
	}

	// The sound back here: the slider is this computer's again.
	pollRemote(a, &types.PlaybackState{Device: types.Device{ID: "dev"}, IsPlaying: true})
	if got := lastVolume(t, em); got != 35 {
		t.Errorf("back here the slider shows %d, want this computer's 35", got)
	}
}
