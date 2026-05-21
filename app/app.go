package app

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App is the Wails service layer. All frontend-callable methods hang off
// *App and are exposed via Call.ByName("aria.fm/app.App.Method", args).
//
// Internal subsystems (playback engine, auth, library, etc.) will be
// injected as fields once their packages exist. Today this is the bare
// skeleton — it boots, ticks an emitLoop, and exposes one health method.
type App struct {
	ctx        context.Context
	cancel     context.CancelFunc
	wailsApp   *application.App
	mainWindow *application.WebviewWindow
	mu         sync.RWMutex
}

func New(wailsApp *application.App, mainWindow *application.WebviewWindow) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{
		ctx:        ctx,
		cancel:     cancel,
		wailsApp:   wailsApp,
		mainWindow: mainWindow,
	}
}

func (a *App) Startup() {
	log.Println("aria starting up")
	go a.emitLoop()
}

func (a *App) Shutdown() {
	log.Println("aria shutting down")
	a.cancel()
}

// emitLoop pushes periodic state to the frontend. Mirrors wbit's 2s
// ticker. Today it emits a heartbeat only; once playback lands, it will
// emit playback:state, playback:position, library:updated, etc.
func (a *App) emitLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case t := <-ticker.C:
			a.wailsApp.Event.Emit("aria:heartbeat", t.Unix())
		}
	}
}

// GetVersion returns the build version. Replaced by a build-time -ldflags
// injection once we wire up Taskfile build targets.
func (a *App) GetVersion() string {
	return "0.0.0-dev"
}
