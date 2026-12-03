package main

import (
	"context"

	"github.com/egoist/mygo"

	"aria.fm/app"
	"aria.fm/internal/platform"
	"aria.fm/internal/window"
)

// bootstrap is everything aria.fm starts once MyGo is ready, in order, and
// the one place to read to know what runs (aria.fm-supe.4): the backend
// and the shell (openLive, or openFixture for -fixture), the window
// (showWindow), then the backend's events, loops and live data
// (startBackend). main does what has to happen before MyGo is ready: the
// arguments, the single-instance lock, the log, the Electron hand-over.
//
// The window exists before anything that updates it starts: App's events
// and the library load update it from their goroutines. front is that
// window: the first, or on macOS the one the Dock opened after it was
// closed (window.go).
func bootstrap(args platform.LaunchArgs) {
	// ctx is the app's run, ended on quit: the window's ticks stop with it.
	ctx, quit := context.WithCancel(context.Background())
	mygo.App.OnQuit(quit)
	front := window.NewFront()
	var a *app.App
	var s *window.Shell
	var rigEvents func(app.Emitter) app.Emitter
	if args.Fixture {
		s = window.OpenFixture(front)
	} else {
		var ok bool
		if a, s, rigEvents, ok = window.OpenLive(ctx, front); !ok {
			return
		}
	}
	window.Show(front, s)
	if a != nil {
		window.StartBackend(ctx, a, s, front, rigEvents)
	}
}
