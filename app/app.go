package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"aria.fm/internal/audio"
	"aria.fm/internal/auth"
	"aria.fm/internal/cache"
	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// SessionLifecycle is the high-level state of Aria's controller-mode
// librespot session. Drives the connection banner + sidebar pill.
//
//	idle           signed out / pre-session
//	connecting     StartWithToken running, awaiting SESSION_CONNECTED
//	connected      Aria is the active Spotify device
//	reconnecting   session dropped; backoff retry in flight
//	disconnected   backoff exhausted; user must trigger manual retry
type SessionLifecycle string

const (
	SessionIdle         SessionLifecycle = "idle"
	SessionConnecting   SessionLifecycle = "connecting"
	SessionConnected    SessionLifecycle = "connected"
	SessionReconnecting SessionLifecycle = "reconnecting"
	SessionDisconnected SessionLifecycle = "disconnected"
)

// reconnectBackoff is the schedule (one entry per attempt). After the last
// entry, sessionState transitions to disconnected and waits for a manual
// RetryConnect. Picked from memory aria-session-drop-reconnect-precondition.
var reconnectBackoff = []time.Duration{
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
	60 * time.Second,
}

// SessionStatePayload is the event payload emitted on every session:state
// transition. Frontend uses it to render the connection banner.
type SessionStatePayload struct {
	State          SessionLifecycle `json:"state"`
	Attempt        int              `json:"attempt"`         // 1-based on reconnecting; 0 otherwise
	MaxAttempts    int              `json:"max_attempts"`    // len(reconnectBackoff)
	NextRetryInMs  int64            `json:"next_retry_in_ms"` // ms until next attempt; 0 when not scheduled
}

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
	cacheRoot string
	settings  *settings.Store

	mu           sync.RWMutex
	lastState    *types.PlaybackState
	lastTrackURI string
	ariaDeviceID string

	// session lifecycle bookkeeping. reconnectGen is bumped any time the
	// reconnect intent changes (user retry, sign-in, sign-out, successful
	// connect) so any in-flight backoff goroutine can detect it's stale
	// by comparing against the current value and bail out without acting.
	sessionState   SessionLifecycle
	reconnectGen   uint64
	reconnectAttempt int
	signingOut     bool

	// pendingApplyRestart is set when a user-initiated session restart is
	// in flight (Preferences "Apply" or "Clear Cache"). The next
	// EventPlaybackEnded routes through fastRestart instead of the
	// reconnect backoff so the UX feels like a quick blink rather than a
	// network-drop recovery. pendingClearAudio extends this — when set
	// alongside pendingApplyRestart, the audio dir is wiped + recreated
	// between Stop and the next Start.
	pendingApplyRestart   bool
	pendingClearAudio     bool
}

func New(
	wailsApp *application.App,
	mainWindow *application.WebviewWindow,
	authMgr *auth.Manager,
	api *webapi.Client,
	lrs *librespot.Session,
	audioPlayer *audio.Player,
	cacheRoot string,
	settingsStore *settings.Store,
) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{
		ctx:          ctx,
		cancel:       cancel,
		wailsApp:     wailsApp,
		mainWindow:   mainWindow,
		auth:         authMgr,
		api:          api,
		librespot:    lrs,
		audio:        audioPlayer,
		cacheRoot:    cacheRoot,
		settings:     settingsStore,
		sessionState: SessionIdle,
	}
}

// audioCacheLimit returns the user-configured LRU cap (or
// settings.DefaultAudioLimitBytes when the Store is unavailable for any
// reason). Centralized so every caller — StartWithToken, GetCacheStats,
// PreferencesModal — reads the same source of truth.
func (a *App) audioCacheLimit() uint64 {
	if a.settings == nil {
		return settings.DefaultAudioLimitBytes
	}
	return a.settings.Get().Cache.AudioLimitBytes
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
		// Fresh sign-in resets reconnect bookkeeping so any in-flight
		// backoff from a previous session can't fire stale.
		a.resetReconnect()
		go a.startSessionAsync()
	}
	return nil
}

// startSessionAsync grabs the OAuth access token and brings up the
// controller-mode librespot session. Drives the session lifecycle:
// transitions to connecting before calling into the FFI; on a StartWithToken
// error (auth refresh failure, FFI already-running, etc.) hands off to the
// reconnect scheduler. Safe to call multiple times — the Rust side rejects
// re-entry with LRS_ERR_ALREADY_RUNNING which we treat as benign.
func (a *App) startSessionAsync() {
	a.setSessionState(SessionConnecting, 0, 0)
	token, err := a.auth.GetAccessToken(a.ctx)
	if err != nil {
		log.Printf("aria: startSession: get access token: %v", err)
		a.wailsApp.Event.Emit("connect:error", fmt.Sprintf("auth: %v", err))
		a.scheduleReconnect()
		return
	}
	if err := a.librespot.StartWithToken("Aria", token, a.cacheRoot, a.audioCacheLimit()); err != nil {
		log.Printf("aria: startSession: %v", err)
		if errors.Is(err, librespot.ErrAlreadyRunning) {
			// Existing session continues; nothing to do. State will sync
			// when the live spirc emits SESSION_CONNECTED again or, if it's
			// genuinely stuck, when it eventually ends and the natural
			// PLAYBACK_ENDED reconnect path takes over.
			return
		}
		a.wailsApp.Event.Emit("connect:error", err.Error())
		a.scheduleReconnect()
	}
}

// SignOut clears the persisted refresh token from the OS keyring. Sets the
// signingOut sentinel so the next EventPlaybackEnded (which fires when the
// librespot session winds down) doesn't kick a reconnect.
func (a *App) SignOut() error {
	a.mu.Lock()
	a.signingOut = true
	a.mu.Unlock()
	err := a.auth.SignOut()
	a.resetReconnect()
	a.setSessionState(SessionIdle, 0, 0)
	a.mu.Lock()
	a.signingOut = false
	a.mu.Unlock()
	return err
}

// RetryConnect is the frontend escape hatch for the disconnected state.
// Resets backoff and re-runs startSessionAsync. No-op if not signed in or
// already connecting/connected.
func (a *App) RetryConnect() error {
	if !a.auth.IsSignedIn() {
		return errors.New("not signed in")
	}
	if a.librespot == nil {
		return errors.New("librespot unavailable")
	}
	a.mu.RLock()
	st := a.sessionState
	a.mu.RUnlock()
	if st == SessionConnecting || st == SessionConnected {
		return nil
	}
	a.resetReconnect()
	go a.startSessionAsync()
	return nil
}

// IsSignedIn reports whether a refresh token is loaded. Cheap; safe to
// poll from the UI.
func (a *App) IsSignedIn() bool {
	return a.auth.IsSignedIn()
}

// GetCacheStats returns a snapshot of the librespot audio cache footprint
// for the sidebar readout. Walks the cache audio dir on every call —
// cheap at typical caps. Enabled=false when no cache root was resolved
// at startup (e.g. UserCacheDir failed); the frontend hides the
// readout.
func (a *App) GetCacheStats() types.CacheStats {
	limit := a.audioCacheLimit()
	if a.cacheRoot == "" {
		return types.CacheStats{Enabled: false, LimitBytes: limit}
	}
	audioDir := cache.AudioDir(a.cacheRoot)
	bytes, count, err := cache.Usage(audioDir)
	if err != nil {
		log.Printf("aria: GetCacheStats: walk %q: %v", audioDir, err)
	}
	return types.CacheStats{
		Enabled:    true,
		UsedBytes:  bytes,
		FileCount:  count,
		LimitBytes: limit,
		Path:       a.cacheRoot,
	}
}

// GetSettings returns the current Settings snapshot. Frontend calls
// this on PreferencesModal mount.
func (a *App) GetSettings() settings.Settings {
	if a.settings == nil {
		return settings.Defaults()
	}
	return a.settings.Get()
}

// SettingsPath returns the absolute path of settings.json. Surfaced in
// the Preferences modal footer for "settings stored at …".
func (a *App) SettingsPath() string {
	if a.settings == nil {
		return ""
	}
	return a.settings.Path()
}

// UpdateCacheLimit persists a new audio-cache cap (in bytes; 0 =
// unlimited) and, if a librespot session is currently live, signals it
// to shut down so the next session comes up under the new cap. The
// pending-restart sentinel routes the eventual PLAYBACK_ENDED through
// fastRestart instead of the reconnect backoff.
//
// When no session is running (signed out, or already disconnected) the
// new cap is just persisted; it takes effect on the next sign-in.
func (a *App) UpdateCacheLimit(bytes uint64) error {
	if a.settings == nil {
		return errors.New("settings store unavailable")
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Cache.AudioLimitBytes = bytes
	}); err != nil {
		return err
	}
	a.requestSessionRestart(false)
	return nil
}

// ClearCache removes Aria's audio cache dir. If a session is running it
// is stopped first (so file handles release), the audio dir wiped +
// recreated, and the session restarted. When no session is running the
// cache is wiped synchronously and the call returns.
func (a *App) ClearCache() error {
	if a.cacheRoot == "" {
		return errors.New("cache unavailable")
	}
	if !a.hasLiveSession() {
		audioDir := cache.AudioDir(a.cacheRoot)
		if err := os.RemoveAll(audioDir); err != nil {
			return fmt.Errorf("remove audio dir: %w", err)
		}
		if _, err := cache.Resolve(); err != nil {
			return fmt.Errorf("recreate cache dirs: %w", err)
		}
		return nil
	}
	a.requestSessionRestart(true)
	return nil
}

// hasLiveSession reports whether a librespot session is currently
// connecting or connected. Reconnecting/disconnected/idle don't count —
// the FFI side has already torn down spirc_task in those states.
func (a *App) hasLiveSession() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionState == SessionConnecting || a.sessionState == SessionConnected
}

// requestSessionRestart arms the pending-apply sentinel and asks the
// FFI to stop the live Spirc. The session-ended event handler then
// transitions through fastRestart (skipping the reconnect backoff). If
// no session is live this is a no-op.
//
// withClear=true additionally wipes the audio dir between Stop and the
// next Start.
func (a *App) requestSessionRestart(withClear bool) {
	if a.librespot == nil {
		return
	}
	if !a.hasLiveSession() {
		// Nothing to restart; the new cap (or cleared cache) takes
		// effect on the next sign-in / RetryConnect.
		return
	}
	a.mu.Lock()
	a.pendingApplyRestart = true
	if withClear {
		a.pendingClearAudio = true
	}
	a.mu.Unlock()
	if err := a.librespot.Stop(); err != nil {
		log.Printf("aria: requestSessionRestart: librespot.Stop: %v", err)
		a.mu.Lock()
		a.pendingApplyRestart = false
		a.pendingClearAudio = false
		a.mu.Unlock()
	}
}

// GetSessionState returns a snapshot of the current session lifecycle.
// Frontend uses this on mount to sync state — session:state events emitted
// during Startup would otherwise be lost before the listener attaches.
func (a *App) GetSessionState() SessionStatePayload {
	a.mu.RLock()
	st := a.sessionState
	attempt := a.reconnectAttempt
	a.mu.RUnlock()
	return SessionStatePayload{
		State:       st,
		Attempt:     attempt,
		MaxAttempts: len(reconnectBackoff),
	}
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

// Pause pauses playback on Aria's librespot device.
func (a *App) Pause() error {
	return a.api.Pause(a.ctx, a.deviceID())
}

// Resume resumes playback on Aria. Equivalent to Play with an empty
// PlayRequest — kept as a convenience for the now-playing bar.
func (a *App) Resume() error {
	return a.api.Play(a.ctx, webapi.PlayOptions{DeviceID: a.deviceID()})
}

// Play starts playback on Aria. See types.PlayRequest for the body shape.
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
		DeviceID:   a.deviceID(),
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
	return a.api.Seek(a.ctx, positionMs, a.deviceID())
}

// SetVolume sets Aria's volume in [0,100]. Out-of-range values are clamped.
func (a *App) SetVolume(percent int) error {
	return a.api.SetVolume(a.ctx, percent, a.deviceID())
}

// Next skips to the next track.
func (a *App) Next() error {
	return a.api.Next(a.ctx, a.deviceID())
}

// Previous skips back. If the track has been playing for more than a few
// seconds Spotify restarts it; otherwise it goes to the previous track.
func (a *App) Previous() error {
	return a.api.Previous(a.ctx, a.deviceID())
}

// SetRepeat sets the repeat mode. state is "track", "context", or "off".
func (a *App) SetRepeat(state string) error {
	return a.api.SetRepeat(a.ctx, state, a.deviceID())
}

// SetShuffle toggles shuffle mode on Aria.
func (a *App) SetShuffle(on bool) error {
	return a.api.SetShuffle(a.ctx, on, a.deviceID())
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

// AddToQueue appends a track URI to Aria's queue. URI shape:
// "spotify:track:<id>" or "spotify:episode:<id>".
func (a *App) AddToQueue(uri string) error {
	return a.api.AddToQueue(a.ctx, uri, a.deviceID())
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

// resolveAriaDeviceID polls /v1/me/player/devices after librespot
// connects, finds the device named "Aria", and caches its ID. Subsequent
// Play / Pause / etc. calls target that ID explicitly — the first Play
// implicitly transfers playback to Aria, so no pre-emptive transfer call
// (which would generate a spurious 400 inside librespot::spirc when the
// transfer arrives without a playing context).
func (a *App) resolveAriaDeviceID() {
	const (
		attempts = 10
		delay    = 300 * time.Millisecond
	)
	for i := 0; i < attempts; i++ {
		time.Sleep(delay)
		devices, err := a.api.GetDevices(a.ctx)
		if err != nil {
			log.Printf("resolveAriaDeviceID: GetDevices: %v", err)
			continue
		}
		for _, d := range devices {
			if d.Name == "Aria" {
				a.mu.Lock()
				a.ariaDeviceID = d.ID
				a.mu.Unlock()
				log.Printf("resolveAriaDeviceID: cached %q (%s)", d.Name, d.ID)
				return
			}
		}
	}
	log.Printf("resolveAriaDeviceID: Aria device not found after %d attempts", attempts)
}

func (a *App) deviceID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ariaDeviceID
}

// handleLibrespotEvent forwards FFI events from the Rust side to the
// frontend on the connect:* channel and drives the session lifecycle
// state machine. Payload is the JSON string the Rust emitter built —
// frontend parses by event name.
//
// PLAYBACK_ENDED fires when spirc_task completes — the canonical "session
// dropped" signal (Spotify periodically closes the librespot WebSocket and
// librespot 0.8 doesn't auto-reconnect). When signed in and not in a
// user-initiated signout, we schedule a backoff-driven reconnect.
func (a *App) handleLibrespotEvent(eventType int, payload string) {
	var name string
	switch eventType {
	case librespot.EventInitialized:
		name = "connect:initialized"
	case librespot.EventSessionConnected:
		name = "connect:connected"
		// Cache Aria's device_id so control endpoints can target it
		// explicitly. The first Play with device_id implicitly transfers
		// playback to Aria — no pre-emptive PUT /v1/me/player needed (and
		// avoids the spurious 400 librespot::spirc would emit when handed
		// a transfer-without-context).
		go a.resolveAriaDeviceID()
		a.resetReconnect()
		a.setSessionState(SessionConnected, 0, 0)
	case librespot.EventCredentialsReceived:
		name = "connect:credentials"
	case librespot.EventPlaybackStarted:
		name = "connect:playing"
	case librespot.EventPlayerPaused:
		name = "player:paused"
		// Drop ~100ms of pre-pause PCM sitting in oto's ring so the next
		// resume doesn't replay the burst before librespot's fade-in
		// (aria.fm-zh8). Resume() runs on EventPlayerPlaying below.
		if a.audio != nil {
			a.audio.Drain()
		}
	case librespot.EventPlayerPlaying:
		name = "player:playing"
		if a.audio != nil {
			a.audio.Resume()
		}
	case librespot.EventPlaybackEnded:
		name = "connect:ended"
		a.mu.Lock()
		pendingRestart := a.pendingApplyRestart
		clearAudio := a.pendingClearAudio
		a.pendingApplyRestart = false
		a.pendingClearAudio = false
		a.mu.Unlock()
		if pendingRestart {
			go a.fastRestart(clearAudio)
		} else {
			a.scheduleReconnect()
		}
	case librespot.EventError:
		name = "connect:error"
		a.scheduleReconnect()
	default:
		log.Printf("aria: unknown librespot event type=%d payload=%s", eventType, payload)
		return
	}
	log.Printf("librespot event: %s payload=%s", name, payload)
	a.wailsApp.Event.Emit(name, payload)
}

// === session lifecycle helpers ===

// setSessionState mutates sessionState and broadcasts session:state to
// the frontend. attempt + nextRetryInMs are populated for reconnecting.
func (a *App) setSessionState(state SessionLifecycle, attempt int, nextRetryInMs int64) {
	a.mu.Lock()
	a.sessionState = state
	a.mu.Unlock()
	a.wailsApp.Event.Emit("session:state", SessionStatePayload{
		State:         state,
		Attempt:       attempt,
		MaxAttempts:   len(reconnectBackoff),
		NextRetryInMs: nextRetryInMs,
	})
}

// fastRestart is the user-initiated counterpart to scheduleReconnect.
// Runs after a Preferences-driven librespot.Stop has flushed through
// EventPlaybackEnded. Optionally wipes + recreates the audio cache dir
// before re-establishing the Connect session. No backoff: the
// ConnectionBanner blinks through "connecting" → "ready" once.
func (a *App) fastRestart(clearAudio bool) {
	if clearAudio && a.cacheRoot != "" {
		audioDir := cache.AudioDir(a.cacheRoot)
		if err := os.RemoveAll(audioDir); err != nil {
			log.Printf("aria: fastRestart: remove %q: %v", audioDir, err)
		}
		if _, err := cache.Resolve(); err != nil {
			log.Printf("aria: fastRestart: recreate cache dirs: %v", err)
		}
	}
	if !a.auth.IsSignedIn() {
		// Sign-out raced the apply path. Settle into idle and let the
		// next sign-in pick up the new cap naturally.
		a.setSessionState(SessionIdle, 0, 0)
		return
	}
	a.resetReconnect()
	a.startSessionAsync()
}

// resetReconnect bumps the reconnect generation (so any in-flight backoff
// goroutine no-ops) and clears the attempt counter.
func (a *App) resetReconnect() {
	a.mu.Lock()
	a.reconnectGen++
	a.reconnectAttempt = 0
	a.mu.Unlock()
}

// scheduleReconnect handles a session-drop signal. No-op if signing out or
// signed out. Otherwise transitions to reconnecting and arms a timer for
// the next backoff slot; falls through to disconnected once the schedule
// is exhausted.
func (a *App) scheduleReconnect() {
	if a.librespot == nil {
		return
	}
	a.mu.Lock()
	if a.signingOut || !a.auth.IsSignedIn() {
		a.mu.Unlock()
		return
	}
	attempt := a.reconnectAttempt
	a.reconnectAttempt++
	gen := a.reconnectGen
	a.mu.Unlock()

	if attempt >= len(reconnectBackoff) {
		a.setSessionState(SessionDisconnected, attempt, 0)
		return
	}
	delay := reconnectBackoff[attempt]
	a.setSessionState(SessionReconnecting, attempt+1, delay.Milliseconds())
	log.Printf("aria: reconnect attempt %d/%d in %s", attempt+1, len(reconnectBackoff), delay)

	go func() {
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(delay):
		}
		a.mu.RLock()
		stale := a.reconnectGen != gen || a.signingOut || !a.auth.IsSignedIn()
		a.mu.RUnlock()
		if stale {
			return
		}
		a.startSessionAsync()
	}()
}
