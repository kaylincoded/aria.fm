package app

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

// A play pressed as the app opens waits for the connection, and does not
// report a missing device a moment before it arrives (aria.fm-se5c).

func TestAPlayWaitsForTheSessionComingUp(t *testing.T) {
	for _, c := range []struct {
		name  string
		state SessionLifecycle
		// connected is when the session connects and the lookup starts, and
		// found when the id lands; zero is never.
		connected, found time.Duration
		want             string
		took             time.Duration
	}{
		{"the launch that toasted", SessionConnecting, 1550 * time.Millisecond, 2350 * time.Millisecond, "dev", 2350 * time.Millisecond},
		{"a slow connection", SessionConnecting, 6 * time.Second, 9 * time.Second, "dev", 9 * time.Second},
		{"a connection that never ends", SessionConnecting, 0, 0, "", deviceWaitLimit},
		{"connected, and no id coming", SessionConnected, 0, 0, "", 2 * time.Second},
		{"disconnected", SessionDisconnected, 0, 0, "", 2 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				a := &App{ctx: ctx, sessionState: c.state}
				// A wait that ends early leaves the connection to finish.
				defer time.Sleep(c.found)
				if c.connected > 0 {
					go func() {
						time.Sleep(c.connected)
						a.resolvingDevice.Add(1)
						defer a.resolvingDevice.Add(-1)
						a.mu.Lock()
						a.sessionState = SessionConnected
						a.mu.Unlock()
						time.Sleep(c.found - c.connected)
						a.mu.Lock()
						a.ariaDeviceID = "dev"
						a.mu.Unlock()
					}()
				}
				start := time.Now()
				got := a.waitForDevice(2 * time.Second)
				if got != c.want {
					t.Errorf("device %q, want %q", got, c.want)
				}
				if took := time.Since(start); took < c.took || took > c.took+100*time.Millisecond {
					t.Errorf("answered after %v, want about %v", took, c.took)
				}
			})
		})
	}
}
