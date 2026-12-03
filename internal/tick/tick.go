// Package tick runs work that repeats for as long as the app does,
// declared with a name and an interval in the shape of Laravel's ticks
// (aria.fm-supe.6):
//
//	go tick.Run(ctx, playbackLog, tick.Tick{Name: "playback poll", Every: 2 * time.Second, Run: a.pollPlayback})
//
// A tick's runs never overlap: one goroutine runs them in turn, and a run
// that outlasts the interval delays the next instead of starting a second
// beside it. It stops when ctx is done, and logs that it started and
// stopped under its name.
//
// A tick is long-lived work, so a panic in a run is not recovered: it ends
// the app, with the crash in aria.log, rather than leave the app up with a
// loop that stopped (aria.fm-supe.4).
package tick

import (
	"context"
	"log/slog"
	"time"
)

// Tick is one piece of repeating work.
type Tick struct {
	// Name is what the log calls it.
	Name string
	// Every is the interval between runs.
	Every time.Duration
	// Immediately runs it once at start, before the first interval.
	Immediately bool
	// Run is one run.
	Run func()
}

// Run runs t until ctx is done. It blocks: start it with go.
func Run(ctx context.Context, log *slog.Logger, t Tick) {
	log.Info("tick started", "tick", t.Name, "every", t.Every)
	defer log.Info("tick stopped", "tick", t.Name)
	if t.Immediately {
		t.Run()
	}
	ticker := time.NewTicker(t.Every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.Run()
		}
	}
}
