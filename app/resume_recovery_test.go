package app

import (
	"testing"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// aria.fm-a6f3. The resume after a reconnect goes through playWithRetry:
// the device id outlives its registration, so the resume can land on a
// device the service does not know yet, and the 404 is waited out and the
// play replayed against the id the service lists, as every other play's is.
func TestTheResumeAfterAReconnectWaitsOutADeviceNotFound(t *testing.T) {
	a, api, now := lostPlayApp(t)
	connectName := connectDeviceName()
	api.fails("Play", webapi.ErrDeviceNotFound).
		returns("GetDevices", []types.Device{{ID: "dev-again", Name: connectName, Type: "Computer"}})
	*now = now.Add(time.Second)
	// Playing from a list when the session dropped, so the reconnect
	// resumes it with a Web API play (a context is not the player's to load).
	dropSession(a, &types.PlaybackState{
		IsPlaying: true, ProgressMs: 42_000, Item: &types.Track{URI: "svc:track:t"},
		Context: &types.PlaybackContext{URI: lostPlayCollection, Type: "collection"},
	})

	a.resumeAfterReconnect()

	plays := playsAfter(api, 0)
	if len(plays) != 2 {
		t.Fatalf("the resume issued %d play(s), want 2: the first, then one replay after the 404; calls %v", len(plays), api.log())
	}
	if plays[1].DeviceID != "dev-again" {
		t.Errorf("the replay went to %q, want the id the service lists, dev-again", plays[1].DeviceID)
	}
}
