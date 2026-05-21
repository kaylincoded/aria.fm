package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"aria.fm/internal/audio"
	"aria.fm/internal/auth"
	"aria.fm/internal/librespot"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App is the Wails service layer. Frontend-callable methods are exposed
// via Call.ByName("aria.fm/app.App.Method", args). All subsystems are
// injected from main.go so the boundaries stay testable.
//
// Subsystems may be nil:
//   - librespot is nil when the cdylib couldn't be loaded (dev without
//     `cargo build --release` in librespot-ffi/).
//   - audio is nil when oto.NewContext fails (no PulseAudio).
//
// Callers in this file guard accordingly so the UI surface degrades but
// doesn't crash.
type App struct {
	ctx        context.Context
	cancel     context.CancelFunc
	wailsApp   *application.App
	mainWindow *application.WebviewWindow

	auth      *auth.Manager
	api       *webapi.Client
	librespot *librespot.Session
	audio     *audio.Player

	mu        sync.RWMutex
	lastState *types.PlaybackState
}

func New(
	wailsApp *application.App,
	mainWindow *application.WebviewWindow,
	authMgr *auth.Manager,
	api *webapi.Client,
	lrs *librespot.Session,
	audioPlayer *audio.Player,
) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{
		ctx:        ctx,
		cancel:     cancel,
		wailsApp:   wailsApp,
		mainWindow: mainWindow,
		auth:       authMgr,
		api:        api,
		librespot:  lrs,
		audio:      audioPlayer,
	}
}

func (a *App) Startup() {
	log.Println("aria starting up")
	if a.librespot != nil {
		a.librespot.RegisterEventHandler(a.handleLibrespotEvent)
		if a.audio != nil {
			a.librespot.RegisterPCMCallback(func(pcm []byte) {
				_, _ = a.audio.Write(pcm)
			})
		}
		if err := a.librespot.Init(); err != nil {
			log.Printf("aria: librespot.Init: %v", err)
		}
	}
	go a.emitLoop()
}

func (a *App) Shutdown() {
	log.Println("aria shutting down")
	a.cancel()
}

// === Wails-callable methods ===

// GetVersion returns the build version. Replaced by a build-time -ldflags
// injection once we wire up Taskfile build targets.
func (a *App) GetVersion() string {
	return "0.0.0-dev"
}

// SignIn drives the full OAuth PKCE flow. Blocks on the browser handshake;
// frontend awaits the returned promise. Safe to call when already signed
// in (replaces the token).
func (a *App) SignIn() error {
	return a.auth.SignIn(a.ctx)
}

// SignOut clears the persisted refresh token from the OS keyring.
func (a *App) SignOut() error {
	return a.auth.SignOut()
}

// IsSignedIn reports whether a refresh token is loaded. Cheap; safe to
// poll from the UI.
func (a *App) IsSignedIn() bool {
	return a.auth.IsSignedIn()
}

// StartConnect launches the Spotify Connect zeroconf advertiser. The name
// is what shows up in the Spotify Connect device picker. Empty name
// defaults to "Aria".
func (a *App) StartConnect(name string) error {
	if a.librespot == nil {
		return errors.New("aria: librespot unavailable — cdylib failed to load")
	}
	if name == "" {
		name = "Aria"
	}
	return a.librespot.StartZeroconf(name)
}

// GetCurrentTrack returns the currently-playing track, or nil if nothing
// is playing.
func (a *App) GetCurrentTrack() (*types.Track, error) {
	return a.api.GetCurrentlyPlaying(a.ctx)
}

// GetPlaybackState returns the current player snapshot.
func (a *App) GetPlaybackState() (*types.PlaybackState, error) {
	return a.api.GetPlaybackState(a.ctx)
}

// Pause pauses playback on the active Connect device (which is us, once
// the user has tapped "Aria" in the picker).
func (a *App) Pause() error {
	return a.api.Pause(a.ctx, "")
}

// Resume resumes playback on the active device. Empty URI keeps the
// current context.
func (a *App) Resume() error {
	return a.api.Play(a.ctx, "", "")
}

// === emitLoop + helpers ===

// emitLoop polls Spotify's player state every 2s and emits playback:state
// to the frontend on change. Mirrors wbit's ticker pattern.
func (a *App) emitLoop() {
	log.Println("emitLoop: started")
	defer log.Println("emitLoop: stopped")

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case t := <-ticker.C:
			a.wailsApp.Event.Emit("aria:heartbeat", t.Unix())
			a.pollPlayback()
		}
	}
}

// pollPlayback fetches the current playback state and emits playback:state
// if it differs from the last snapshot. Silent when not signed in or no
// active device — these are normal states, not errors.
func (a *App) pollPlayback() {
	if !a.auth.IsSignedIn() {
		return
	}
	ps, err := a.api.GetPlaybackState(a.ctx)
	if err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) && !errors.Is(err, auth.ErrNotSignedIn) {
			log.Printf("emitLoop: GetPlaybackState: %v", err)
		}
		return
	}

	if !a.stateChanged(ps) {
		return
	}
	a.mu.Lock()
	a.lastState = ps
	a.mu.Unlock()
	a.wailsApp.Event.Emit("playback:state", ps)

	if ps != nil && ps.Item != nil {
		log.Printf("emitLoop: emit playback:state is_playing=%v track=%q", ps.IsPlaying, ps.Item.Name)
	} else {
		log.Println("emitLoop: emit playback:state (no active device)")
	}
}

// stateChanged compares the new snapshot to the cached one using a coarse
// JSON encoding. Cheap and avoids hand-maintaining a deep-equal that
// would drift as the Track shape grows.
func (a *App) stateChanged(next *types.PlaybackState) bool {
	a.mu.RLock()
	prev := a.lastState
	a.mu.RUnlock()
	if prev == nil || next == nil {
		return prev != next
	}
	pb, _ := json.Marshal(prev)
	nb, _ := json.Marshal(next)
	return string(pb) != string(nb)
}

// handleLibrespotEvent forwards FFI events from the Rust side to the
// frontend on the connect:* channel. Payload is the JSON string the Rust
// emitter built — frontend parses by event name.
func (a *App) handleLibrespotEvent(eventType int, payload string) {
	var name string
	switch eventType {
	case librespot.EventInitialized:
		name = "connect:initialized"
	case librespot.EventZeroconfStarted:
		name = "connect:advertising"
	case librespot.EventZeroconfStopped:
		name = "connect:advertising-stopped"
	case librespot.EventCredentialsReceived:
		name = "connect:credentials"
	case librespot.EventSessionConnected:
		name = "connect:connected"
	case librespot.EventPlaybackStarted:
		name = "connect:playing"
	case librespot.EventPlaybackEnded:
		name = "connect:ended"
	case librespot.EventError:
		name = "connect:error"
	default:
		log.Printf("aria: unknown librespot event type=%d payload=%s", eventType, payload)
		return
	}
	a.wailsApp.Event.Emit(name, payload)
}
