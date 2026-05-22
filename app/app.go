package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	mu           sync.RWMutex
	lastState    *types.PlaybackState
	lastTrackURI string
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
		// If we already have a refresh token, kick off the playback session
		// immediately. Aria-as-controller comes up without any user gesture.
		if a.auth.IsSignedIn() {
			go a.startSessionAsync()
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
// in (replaces the token). On success, kicks off the librespot playback
// session in the background so Aria becomes the active Connect device
// without any further user gesture.
func (a *App) SignIn() error {
	if err := a.auth.SignIn(a.ctx); err != nil {
		return err
	}
	if a.librespot != nil {
		go a.startSessionAsync()
	}
	return nil
}

// startSessionAsync grabs the OAuth access token and brings up the
// controller-mode librespot session. Errors surface as connect:error
// events via the FFI event handler. Safe to call multiple times — the
// Rust side rejects re-entry with LRS_ERR_ALREADY_RUNNING which we log
// and ignore.
func (a *App) startSessionAsync() {
	token, err := a.auth.GetAccessToken(a.ctx)
	if err != nil {
		log.Printf("aria: startSession: get access token: %v", err)
		a.wailsApp.Event.Emit("connect:error", fmt.Sprintf("auth: %v", err))
		return
	}
	if err := a.librespot.StartWithToken("Aria", token); err != nil {
		log.Printf("aria: startSession: %v", err)
		a.wailsApp.Event.Emit("connect:error", err.Error())
	}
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

// Resume resumes playback on the active device. Equivalent to Play with
// an empty PlayRequest — kept as a convenience for the now-playing bar's
// resume button.
func (a *App) Resume() error {
	return a.api.Play(a.ctx, webapi.PlayOptions{})
}

// Play starts playback. See types.PlayRequest for the body shape.
//
//   - req.ContextURI set: play an album/playlist/artist. OffsetURI or
//     OffsetPosition selects the starting track.
//   - req.URIs set: play an explicit list of tracks.
//   - Both empty: resume the current context.
func (a *App) Play(req types.PlayRequest) error {
	opts := webapi.PlayOptions{
		ContextURI: req.ContextURI,
		URIs:       req.URIs,
		PositionMs: req.PositionMs,
	}
	if req.OffsetURI != "" {
		opts.Offset = &webapi.PlayOffset{URI: req.OffsetURI}
	} else if req.OffsetPosition > 0 {
		opts.Offset = &webapi.PlayOffset{Position: req.OffsetPosition}
	}
	return a.api.Play(a.ctx, opts)
}

// Seek jumps to positionMs within the currently-playing track.
func (a *App) Seek(positionMs int) error {
	return a.api.Seek(a.ctx, positionMs, "")
}

// SetVolume sets the active device's volume in [0,100]. Out-of-range
// values are clamped.
func (a *App) SetVolume(percent int) error {
	return a.api.SetVolume(a.ctx, percent, "")
}

// Next skips to the next track in the queue/context.
func (a *App) Next() error {
	return a.api.Next(a.ctx, "")
}

// Previous skips back. If the track has been playing for more than a few
// seconds Spotify restarts it; otherwise it goes to the previous track.
func (a *App) Previous() error {
	return a.api.Previous(a.ctx, "")
}

// SetRepeat sets the repeat mode. state is "track", "context", or "off".
func (a *App) SetRepeat(state string) error {
	return a.api.SetRepeat(a.ctx, state, "")
}

// SetShuffle toggles shuffle mode on the active device.
func (a *App) SetShuffle(on bool) error {
	return a.api.SetShuffle(a.ctx, on, "")
}

// GetSavedTracks returns one page of the user's Liked Songs.
func (a *App) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	return a.api.GetSavedTracks(a.ctx, limit, offset)
}

// GetMyPlaylists returns one page of the user's playlists.
func (a *App) GetMyPlaylists(limit, offset int) (*types.PlaylistsPage, error) {
	return a.api.GetMyPlaylists(a.ctx, limit, offset)
}

// Search queries Spotify's catalog. kinds is a subset of
// {"track","album","artist","playlist"}; empty means all four.
func (a *App) Search(query string, kinds []string, limit, offset int) (*types.SearchResults, error) {
	return a.api.Search(a.ctx, query, kinds, limit, offset)
}

// GetQueue returns the now-playing track plus the upcoming queue, or nil
// if there is no active playback context.
func (a *App) GetQueue() (*types.Queue, error) {
	return a.api.GetQueue(a.ctx)
}

// AddToQueue appends a track URI to the user's queue. URI shape:
// "spotify:track:<id>" or "spotify:episode:<id>".
func (a *App) AddToQueue(uri string) error {
	return a.api.AddToQueue(a.ctx, uri, "")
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

	var newURI string
	if ps != nil && ps.Item != nil {
		newURI = ps.Item.URI
	}

	a.mu.Lock()
	prevURI := a.lastTrackURI
	a.lastState = ps
	a.lastTrackURI = newURI
	a.mu.Unlock()

	a.wailsApp.Event.Emit("playback:state", ps)

	if ps != nil && ps.Item != nil {
		log.Printf("emitLoop: emit playback:state is_playing=%v track=%q", ps.IsPlaying, ps.Item.Name)
	} else {
		log.Println("emitLoop: emit playback:state (no active device)")
	}

	// Track changed → refresh queue out-of-band. Progress ticks don't
	// trigger this, which keeps the queue endpoint from being hammered.
	if newURI != prevURI {
		go a.refreshQueue()
	}
}

// refreshQueue fetches the live queue and emits queue:state. Silent on
// the not-signed-in / no-active-device paths since those are normal idle
// states, not errors.
func (a *App) refreshQueue() {
	q, err := a.api.GetQueue(a.ctx)
	if err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) && !errors.Is(err, auth.ErrNotSignedIn) {
			log.Printf("refreshQueue: %v", err)
		}
		return
	}
	a.wailsApp.Event.Emit("queue:state", q)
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

// transferPlaybackToAria finds Aria's librespot device on the user's
// account and transfers active playback to it. librespot registers the
// device with the Spotify AP shortly after SESSION_CONNECTED, but it can
// take a moment to appear in /v1/me/player/devices — retry briefly.
//
// Once transfer succeeds Aria is the active device for the user's account
// and subsequent Play/Pause/etc. without an explicit device_id flow to
// the librespot session.
func (a *App) transferPlaybackToAria() {
	const (
		attempts = 10
		delay    = 300 * time.Millisecond
	)
	for i := 0; i < attempts; i++ {
		time.Sleep(delay)
		devices, err := a.api.GetDevices(a.ctx)
		if err != nil {
			log.Printf("transferPlaybackToAria: GetDevices: %v", err)
			continue
		}
		for _, d := range devices {
			if d.Name == "Aria" {
				if err := a.api.TransferPlayback(a.ctx, d.ID, false); err != nil {
					log.Printf("transferPlaybackToAria: TransferPlayback: %v", err)
					return
				}
				log.Printf("transferPlaybackToAria: active device set to %q (%s)", d.Name, d.ID)
				return
			}
		}
	}
	log.Printf("transferPlaybackToAria: Aria device not found after %d attempts", attempts)
}

// handleLibrespotEvent forwards FFI events from the Rust side to the
// frontend on the connect:* channel. Payload is the JSON string the Rust
// emitter built — frontend parses by event name.
func (a *App) handleLibrespotEvent(eventType int, payload string) {
	var name string
	switch eventType {
	case librespot.EventInitialized:
		name = "connect:initialized"
	case librespot.EventSessionConnected:
		name = "connect:connected"
		// Spotify Web API treats a connected librespot session as
		// registered-but-not-active until something explicitly targets it.
		// Auto-transfer playback to Aria so the user's first Play click
		// doesn't hit ErrNoActiveDevice.
		go a.transferPlaybackToAria()
	case librespot.EventCredentialsReceived:
		name = "connect:credentials"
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
	log.Printf("librespot event: %s payload=%s", name, payload)
	a.wailsApp.Event.Emit(name, payload)
}
