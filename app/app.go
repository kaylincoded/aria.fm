package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aria.fm/internal/audio"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/mpris"
	"aria.fm/internal/nowplaying"
	"aria.fm/internal/radio"
	"aria.fm/internal/settings"
	"aria.fm/internal/store"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"

	"github.com/pkg/browser"
	"golang.org/x/sync/singleflight"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// SessionLifecycle is the high-level state of the controller-mode librespot
// session. Drives the connection banner + sidebar pill.
//
//	idle           signed out / pre-session
//	connecting     StartWithToken running, awaiting SESSION_CONNECTED
//	connected      this device is the active Spotify device
//	reconnecting   session dropped; backoff retry in flight
//	disconnected   backoff exhausted; user must trigger manual retry
type SessionLifecycle string

const (
	SessionIdle         SessionLifecycle = "idle"
	SessionConnecting   SessionLifecycle = "connecting"
	SessionConnected    SessionLifecycle = "connected"
	SessionReconnecting SessionLifecycle = "reconnecting"
	SessionDisconnected SessionLifecycle = "disconnected"
	// Terminal states from the pre-flight account check (aria.fm-i31,
	// aria.fm-089); reconnecting can't fix either, so there is no backoff.
	//
	//   - premium-required: a Free account makes librespot abort the whole
	//     process, so it is detected from /v1/me's `product` first.
	//   - not-registered: the account isn't on the Spotify dev-app allowlist
	//     (development mode, 25-user cap); every Web API call 403s.
	SessionPremiumRequired SessionLifecycle = "premium-required"
	SessionNotRegistered   SessionLifecycle = "not-registered"
)

// connectDeviceBaseName is the product name shown in Spotify device pickers.
const connectDeviceBaseName = "aria.fm"

// connectDeviceName is the Spotify Connect device name this install registers,
// and what resolveAriaDeviceID matches against /v1/me/player/devices; the two
// uses must agree, hence one memoized source.
//
// It includes the hostname, "aria.fm (nova)", because librespot derives the
// device id from the name: two installs on one account with the bare name
// collapse into one device, and each can latch onto the other machine's id.
var connectDeviceName = sync.OnceValue(func() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return connectDeviceBaseName + " (" + h + ")"
	}
	return connectDeviceBaseName
})

// reconnectBackoff is the schedule (one entry per attempt). After the last
// entry, sessionState transitions to disconnected and waits for a manual
// RetryConnect.
var reconnectBackoff = []time.Duration{
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
	60 * time.Second,
}

// SessionStatePayload is the event payload emitted on every session:state
// transition. The UI uses it to render the connection banner.
type SessionStatePayload struct {
	State         SessionLifecycle `json:"state"`
	Attempt       int              `json:"attempt"`          // 1-based on reconnecting; 0 otherwise
	MaxAttempts   int              `json:"max_attempts"`     // len(reconnectBackoff)
	NextRetryInMs int64            `json:"next_retry_in_ms"` // ms until next attempt; 0 when not scheduled
}

// Emitter is the seam through which App pushes events to the UI. The native
// app (cmd/aria.fm) passes an adapter that delivers them on the UI thread.
type Emitter interface {
	Emit(event string, data any)
}

// App is the player core. The UI (cmd/aria.fm) calls its exported methods
// directly, in-process, through its Backend interface. All subsystems are
// injected (internal/boot) so the boundaries stay testable.
//
// Subsystems may be nil, and callers guard so the UI degrades instead of
// crashing:
//   - librespot is nil when the cdylib couldn't be loaded.
//   - audio is nil when the platform audio backend won't open.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	emit   Emitter
	// clk is nil in production (real time); tests inject a fake.
	clk clock

	auth authenticator
	// sessionAuth holds the second grant, minted by librespot's client-id
	// and used ONLY to start the librespot session. See auth.SessionClientID.
	sessionAuth authenticator
	// sessionCreds holds the reusable librespot credential that lets later
	// launches skip the second consent (aria.fm-xzbk.3). Nil is supported;
	// the OAuth grant is the fallback.
	sessionCreds credentialStore

	// signIn is the provider's Auth role, as the host hands it out (guarded).
	// openURL opens a consent page in the system browser; a field so tests
	// don't launch one.
	signIn    sdk.AuthService
	openURL   func(string) error
	api       spotifyAPI
	librespot player
	audio     *audio.Player
	// liveEQ takes the EQ in place of audio's; a field so a test can see
	// what the player is handed without an audio device.
	liveEQ    func(gains []float64)
	cacheRoot string
	settings  *settings.Store
	metaStore *store.Store
	mpris     *mpris.Server
	// raiseWindow and quitApp are the host's (ConnectWindow), nil without a
	// window.
	raiseWindow, quitApp func()
	// nowplaying is handed over by AttachNowPlaying (darwin) and read from
	// the emitLoop goroutine, so it's atomic.
	nowplaying atomic.Pointer[nowplaying.Presenter]

	// Collapses concurrent pathfinder queryArtistOverview fetches for the
	// same artist (monthly listeners + related artists ride one flight).
	overviewFlight singleflight.Group

	// Cached Spotify user ID, for the Liked Songs context URI
	// (spotify:user:<id>:collection). Lazy-fetched on first use.
	spotifyUserID string
	// Cached country code from /v1/me, required by
	// /v1/artists/{id}/top-tracks. Filled by the same fetch.
	spotifyUserCountry string

	// Trailing-edge throttle for persisting the slider's volume to
	// settings.json — a 60Hz drag would otherwise hammer the disk.
	// volumeSet: SetVolume ran this run, and pendingVolume is the volume in
	// effect, saved yet or not.
	pendingVolume      int
	volumeSet          bool
	volumePersistTimer *time.Timer

	mu        sync.RWMutex
	lastState *types.PlaybackState
	// lastStateJSON is lastState's encoding, so the change check marshals
	// only the new snapshot (aria.fm-lsf). Write both via setLastStateLocked.
	lastStateJSON []byte
	lastTrackURI  string
	ariaDeviceID  string

	// pendingQueue holds tracks queued while no playback session was live.
	// Spotify's queue belongs to an ACTIVE session: a queue POST with nothing
	// playing gets 200 and is dropped (aria.fm-bq4w). Parked tracks are
	// replayed in order once a session exists. Guarded by mu.
	pendingQueue []types.Track
	// cloudActive is whether Spotify reports a live playback session on THIS
	// device. Not derived from lastState, which survives a freeze
	// (aria.fm-2ve) exactly when the session is gone. Guarded by mu.
	cloudActive bool
	// flushing keeps two polls from replaying the parked queue at once.
	// Guarded by mu.
	flushing bool

	// playerStopped tracks whether the LOCAL player is stopped rather than
	// paused, as when librespot runs off the end of its track list. The cloud
	// still reports a track, but a plain resume has nothing loaded and plays
	// no audio. Guarded by mu.
	playerStopped bool
	// advanceAt is when playback was last asked to move to another track (a
	// Next, or a track playing out). A stop right after one is a list running
	// out; a stop without one is the silent stop (aria.fm-2ve). Guarded by mu.
	advanceAt time.Time
	// listEnded latches once a track list runs out. The cloud keeps reporting
	// the finished track as PLAYING for a poll or two, so its state is
	// ignored while this is set (aria.fm-bq4w). Guarded by mu.
	listEnded bool
	// stoppedURI is the track that was loaded when the local player stopped.
	// The cloud answers an exhausted list by resetting its cursor to the
	// FIRST track of that list, paused at 0 — a different URI, and not
	// playback at all. Guarded by mu.
	stoppedURI string
	// queueRetired marks a finished track list. Spotify keeps answering
	// /me/player/queue with the whole finished list, so no queue is reported
	// until something plays again or a new add arrives. Guarded by mu.
	queueRetired bool
	// userQueued counts, by URI, the tracks this app put in the queue on
	// purpose. Spotify's queue endpoint can't tell a hand-queued track from
	// the next track of the album you started, so aria.fm remembers its own
	// adds and reports only those. Cleared whenever a new context supersedes
	// the queue. Guarded by mu.
	userQueued map[string]int
	// queueSettleUntil / queueSettleTarget suppress the transient empty queue
	// between "play from here" and Spotify reporting the new context. Once
	// the cloud plays the target track, its answer stands even if empty.
	// Guarded by mu.
	queueSettleUntil  time.Time
	queueSettleTarget string

	// Active radio station, non-nil while a "Start radio" session is
	// playing. pollPlayback tops up the Spotify queue from it as the queue
	// drains; any explicit Play clears it. Guarded by mu.
	radioStation *radio.Station
	// Seed URI of the active station; "" when no radio is active. Guarded by
	// mu.
	radioSeed string
	// stationCache holds the resolved station snapshots GetStation serves,
	// keyed by the requested seed (aria.fm-q5bs). Own mutex, not mu.
	stationCache *stationCache

	// playbackFrozen marks lastState as a synthetic paused snapshot, pinned
	// when playback stopped out from under us with a track loaded
	// (aria.fm-2ve). Resume restarts the pinned track at the pinned position.
	// Cleared whenever a real cloud state lands in pollPlayback.
	playbackFrozen bool

	// localPos is librespot's own position reading for the local player.
	// Resume prefers it over lastState.ProgressMs, a poll of the cloud's
	// view that can lag by hundreds of ms (aria.fm-bcl6). Guarded by mu.
	localPos localPosition

	// Playback captured when a session drop is first detected, consumed on
	// the next EventSessionConnected to resume at the saved position.
	resumeOnReconnect *resumeSnapshot

	// unplayed is the last play issued that has not reached player:playing
	// yet. A session that drops in between replays it after the reconnect
	// (aria.fm-llxm.2).
	unplayed *issuedPlay

	// reconnectGen is bumped whenever the reconnect intent changes (retry,
	// sign-in, sign-out, connect) so an in-flight backoff goroutine can see
	// it is stale and bail.
	sessionState     SessionLifecycle
	reconnectGen     uint64
	reconnectAttempt int
	signingOut       bool
	// accountVerified is set once the pre-flight account check passes
	// (registered + premium), so reconnects skip the /v1/me round-trip.
	// Cleared on sign-out. (aria.fm-i31)
	accountVerified bool
	// lastVolumePin is when the Spotify-side volume was last pinned, so a
	// device that refuses the change is not asked on every 2s poll
	// (aria.fm-zcpt).
	lastVolumePin time.Time
	// credentialStartUnproven is set while a session started from a stored
	// credential has not yet been accepted by the Access Point. See
	// noteCredentialStartUnproven for why an async rejection needs a flag.
	credentialStartUnproven bool

	// Reachability: whether Spotify answers this process at all, separate
	// from whether the librespot session is up. See app/reachability.go
	// (aria.fm-o8dt).
	reachState ReachState
	// reachLastOK is when a poll last got an answer from Spotify.
	reachLastOK time.Time
	// reachPollingSince is when polling last became expected, so a session
	// that has just connected is not declared unreachable for not having
	// replied yet.
	reachPollingSince time.Time
	reachFailures     int
	reachLastErr      string
	// nowFn is the wall clock, injectable for the watchdog's tests. Nil in
	// production.
	nowFn func() time.Time

	// pendingApplyRestart is set while a user-initiated session restart is
	// in flight; the next EventPlaybackEnded goes to fastRestart instead of
	// the reconnect backoff. pendingClearAudio also wipes the audio dir
	// between Stop and the next Start.
	pendingApplyRestart bool
	pendingClearAudio   bool
}

func New(
	authMgr authenticator,
	sessionAuthMgr authenticator,
	api *webapi.Client,
	lrs *librespot.Session,
	audioPlayer *audio.Player,
	cacheRoot string,
	settingsStore *settings.Store,
) *App {
	ctx, cancel := context.WithCancel(context.Background())

	// Local metadata cache (SQLite), read-through for the entity getters.
	// Nil on failure; getters fall back to the direct API (aria.fm-kjs).
	var metaStore *store.Store
	if cacheRoot != "" {
		if s, err := store.Open(filepath.Join(cacheRoot, "metadata.db")); err != nil {
			cacheLog.Warn("store.Open failed — metadata cache disabled", "err", err)
		} else {
			metaStore = s
		}
	}

	a := &App{
		ctx:          ctx,
		cancel:       cancel,
		auth:         authMgr,
		sessionAuth:  sessionAuthMgr,
		api:          api,
		audio:        audioPlayer,
		cacheRoot:    cacheRoot,
		settings:     settingsStore,
		metaStore:    metaStore,
		stationCache: newStationCache(),
		sessionState: SessionIdle,
		reachState:   ReachUnknown,
		openURL:      browser.OpenURL,
	}
	// A nil *librespot.Session stored in the interface would be non-nil and
	// defeat every `a.librespot == nil` guard.
	if lrs != nil {
		a.librespot = lrs
	}
	return a
}

// ConnectSignIn connects the sign-in provider's Auth role and its librespot
// credential store. A function, not a method: it is the host's wiring, done
// once at startup by internal/boot, and stays out of the method set the
// window calls. The store is reached directly until playback
// moves into the provider (aria.fm-lf48); its failures are non-fatal and
// handled in credentials.go.
func ConnectSignIn(a *App, role sdk.AuthService, creds credentialStore) {
	a.signIn = role
	a.sessionCreds = creds
}

// SetEmitter installs the event emitter. Call before Startup. Optional —
// emitEvent is a no-op until an emitter is set, so a headless App without
// a UI still functions.
func (a *App) SetEmitter(e Emitter) {
	a.emit = e
}

// emitEvent forwards an event to the installed Emitter, if any. Nil-safe so
// App can run headless (no UI attached yet) without panicking.
func (a *App) emitEvent(event string, data any) {
	if a.emit != nil {
		a.emit.Emit(event, data)
	}
}

// autoplayPreference reads the autoplay setting, defaulting when there is no
// settings store to read. "" is the default mode, which applyAutoplay maps to
// AutoplayAccount — the account's own setting stands.
func (a *App) autoplayPreference() string {
	if a.settings == nil {
		return ""
	}
	return a.settings.Get().Playback.Autoplay
}

// normalisationPreference reads the loudness-normalization setting and maps it
// to what the FFI start call takes. A nil settings store is supported.
//
// Unset and unrecognized values map to off, not "auto": a settings file
// written by a newer build should not change what this one sounds like.
func (a *App) normalisationPreference() librespot.Normalisation {
	mode := librespot.NormalisationOff
	if a.settings != nil {
		switch a.settings.Get().Playback.Normalisation {
		case "auto":
			mode = librespot.NormalisationAuto
		case "album":
			mode = librespot.NormalisationAlbum
		case "track":
			mode = librespot.NormalisationTrack
		}
	}
	return librespot.Normalisation{
		Mode:          mode,
		PregainDB:     librespot.NormalisationPregainDefault,
		ThresholdDBFS: librespot.NormalisationThresholdDefault,
	}
}

// audioCacheLimit returns the user-configured LRU cap, or
// settings.DefaultAudioLimitBytes when there is no settings store.
func (a *App) audioCacheLimit() uint64 {
	if a.settings == nil {
		return settings.DefaultAudioLimitBytes
	}
	return a.settings.Get().Cache.AudioLimitBytes
}

func (a *App) Startup() {
	appLog.Info("aria.fm starting up")
	if a.librespot != nil {
		a.librespot.RegisterEventHandler(a.handleLibrespotEvent)
		if a.audio != nil {
			a.librespot.RegisterPCMCallback(func(pcm []byte) {
				_, _ = a.audio.Write(pcm)
			})
		}
		if err := a.librespot.Init(); err != nil {
			appLog.Error("librespot.Init failed", "err", err)
		}
		// Already signed in: start the playback session without a user
		// gesture.
		if a.auth.IsSignedIn() {
			go a.startSessionAsync()
		}
	}
	// Restore the last local volume before any audio flows. The cloud side
	// is held at 100% (maybePinSpotifyVolume) so this isn't doubled.
	if a.audio != nil && a.settings != nil {
		s := a.settings.Get()
		a.audio.SetVolume(float64(s.Audio.VolumePercent) / 100.0)
		a.applyEQ(s.Audio.EQ)
	}
	a.startMPRIS()
	go a.emitLoop()
	go a.reachLoop()
	go a.autoCheckUpdates()
}

func (a *App) Shutdown() {
	appLog.Info("aria.fm shutting down")
	if a.mpris != nil {
		_ = a.mpris.Close()
	}
	if np := a.nowplaying.Load(); np != nil {
		_ = np.Close()
	}
	if a.metaStore != nil {
		_ = a.metaStore.Close()
	}
	a.cancel()
}

func (a *App) GetVersion() string {
	return version
}

// GetCacheStats returns the cache footprint (audio, images, metadata) for
// the sidebar readout. Walks the cache dirs on every call. Enabled=false
// when no cache root was resolved at startup; the UI hides the
// readout.
func (a *App) GetCacheStats() types.CacheStats {
	limit := a.audioCacheLimit()
	if a.cacheRoot == "" {
		return types.CacheStats{Enabled: false, LimitBytes: limit}
	}
	audioDir := cache.AudioDir(a.cacheRoot)
	audioBytes, audioCount, err := cache.Usage(audioDir)
	if err != nil {
		cacheLog.Warn("GetCacheStats: walk failed", "dir", audioDir, "err", err)
	}

	// Cover art and the metadata database count too (aria.fm-5eld).
	imagesDir := cache.ImagesDir(a.cacheRoot)
	imageBytes, imageCount, err := cache.Usage(imagesDir)
	if err != nil {
		cacheLog.Warn("GetCacheStats: walk failed", "dir", imagesDir, "err", err)
	}
	metaBytes, metaCount := cache.FileUsage(cache.MetadataFiles(a.cacheRoot)...)

	parts := []types.CachePart{
		{Name: "audio", UsedBytes: audioBytes, FileCount: audioCount, LimitBytes: limit},
		{Name: "images", UsedBytes: imageBytes, FileCount: imageCount, LimitBytes: uint64(imgproxy.DefaultMaxBytes)},
		{Name: "metadata", UsedBytes: metaBytes, FileCount: metaCount},
	}
	var total uint64
	var files int
	for _, p := range parts {
		total += p.UsedBytes
		files += p.FileCount
	}

	return types.CacheStats{
		Enabled:    true,
		UsedBytes:  total,
		FileCount:  files,
		LimitBytes: limit,
		Path:       a.cacheRoot,
		Parts:      parts,
	}
}

// GetSettings returns the current Settings snapshot. The UI calls
// this when Preferences opens.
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

// SettingsRecovery reports what the settings store did instead of loading
// settings.json: an unloadable file set aside, or a config dir that cannot
// be written. Nil when it loaded as usual. The window shows it once
// (aria.fm-i24e.19.13).
func (a *App) SettingsRecovery() *settings.Recovery {
	if a.settings == nil {
		return nil
	}
	return a.settings.Recovery()
}

// errNoSettings is what a setter answers when there is no store to save to.
var errNoSettings = errors.New("settings store unavailable")

// updateSettings persists an edit. Every setter without a guard of its own
// goes through it, so none dereferences a missing store
// (aria.fm-i24e.19.13).
func (a *App) updateSettings(fn func(*settings.Settings)) error {
	if a.settings == nil {
		return errNoSettings
	}
	return a.settings.Update(fn)
}

// UpdateCacheLimit persists a new audio-cache cap (in bytes; 0 =
// unlimited) and restarts a live session so it comes up under the new cap.
// With no session running, the cap takes effect on the next sign-in.
func (a *App) UpdateCacheLimit(bytes uint64) error {
	if a.settings == nil {
		return errors.New("settings store unavailable")
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Cache.AudioLimitBytes = bytes
	}); err != nil {
		return err
	}
	return a.requestSessionRestart(false)
}

// ClearCache empties the audio, cover-art and metadata caches. A running
// session is stopped first so file handles release, then restarted;
// otherwise the wipe is synchronous.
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
		a.clearNonAudioCaches()
		return nil
	}
	return a.requestSessionRestart(true)
}

// clearNonAudioCaches empties the cover-art directory and the metadata
// database. Best-effort: failures are logged, not returned, because the
// audio cache is already gone by now and most of the clear happened
// (aria.fm-5eld). Both re-populate on demand.
func (a *App) clearNonAudioCaches() {
	if dir := cache.ImagesDir(a.cacheRoot); dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			cacheLog.Warn("ClearCache: remove image cache", "err", err)
		} else if err := os.MkdirAll(dir, 0o755); err != nil {
			cacheLog.Warn("ClearCache: recreate image cache dir", "err", err)
		}
	}
	if a.metaStore != nil {
		if err := a.metaStore.Clear(); err != nil {
			cacheLog.Warn("ClearCache: clear metadata cache", "err", err)
		}
	}
}

// GetPlaybackState returns the current player snapshot.
func (a *App) GetPlaybackState() (*types.PlaybackState, error) {
	return a.api.GetPlaybackState(a.ctx)
}

// CurrentPlaybackSnapshot returns the state the app is already holding, with
// no round-trip to Spotify. pollPlayback emits only on change, so a window
// that opens between changes needs this to render the bar (aria.fm-31dr).
// Not GetPlaybackState: that fails during a dropout, exactly when the held
// state matters.
func (a *App) CurrentPlaybackSnapshot() (*types.PlaybackState, error) {
	a.mu.RLock()
	ps := a.lastState
	a.mu.RUnlock()
	if ps == nil {
		return nil, nil
	}
	// Copy: the caller must not be able to mutate the shared snapshot.
	snapshot := *ps
	return &snapshot, nil
}

// Pause pauses playback. Prefers the local Spirc path (sub-50ms) when
// this is the active Connect device; falls back to the Web API otherwise.
func (a *App) Pause() error {
	// A pause asked for before a pending play started cancels it: a
	// reconnect must not start what the listener has since stopped.
	a.mu.Lock()
	a.unplayed = nil
	a.mu.Unlock()
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Pause(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("local Pause failed, falling back to Web API", "err", err)
		}
	}
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice, a.api.Pause)
}

// Resume resumes playback. Prefers the local Spirc path when this is the
// active Connect device; falls back to Web API Play (which also handles
// the "no active device, transfer first" case via playWithRetry).
func (a *App) Resume() error {
	// A frozen snapshot or a stopped local player (aria.fm-2ve,
	// aria.fm-bq4w) has nothing loaded for spirc to un-pause, so restart
	// the pinned track at the pinned position instead.
	frozenPlay := a.frozenResumeOptions()
	if frozenPlay != nil {
		id := a.waitForDevice(2 * time.Second)
		if id == "" {
			return webapi.ErrNoActiveDevice
		}
		frozenPlay.DeviceID = id
		return a.playWithRetry(*frozenPlay)
	}

	if a.localActive() && a.librespot != nil {
		playbackLog.Info("play: local spirc resume", "by", callerName(2))
		if err := a.librespot.Play(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("local Resume failed, falling back to Web API", "err", err)
		}
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	return a.playWithRetry(webapi.PlayOptions{DeviceID: id})
}

// frozenResumeOptions is the Play that restarts a frozen snapshot, or nil
// when the snapshot does not need restarting. Separate from Resume so the
// position choice is testable (aria.fm-2bjk).
func (a *App) frozenResumeOptions() *webapi.PlayOptions {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !needsRestart(a.playbackFrozen, a.playerStopped, a.stoppedURI, a.lastState) {
		return nil
	}
	// lastState is the cloud's view and can sit behind the local player, an
	// audible rewind (aria.fm-bcl6). librespot's own reading wins when it
	// has one for this track.
	pos := a.lastState.ProgressMs
	if ms, ok := a.localPositionForLocked(a.lastState.Item.URI, a.lastState.Item.DurationMs); ok {
		pos = ms
	}
	opts := resumeOptions(a.lastState.Item.URI, pos, a.lastState.Context)
	return &opts
}

// PlayFromLibrary plays the given track within the user's Liked Songs
// context, so Next/Previous auto-advance through library order instead of
// dead-ending after one track. trackURI is a Spotify URI like
// "spotify:track:<id>".
func (a *App) PlayFromLibrary(trackURI string) error {
	defer a.reconcilePlayback()
	playbackLog.Info("PlayFromLibrary", "uri", trackURI)
	uid, err := a.getSpotifyUserID()
	if err != nil {
		return err
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	return a.playWithRetry(webapi.PlayOptions{
		ContextURI: "spotify:user:" + uid + ":collection",
		Offset:     &webapi.PlayOffset{URI: trackURI},
		DeviceID:   id,
	})
}

// ShuffleLibrary starts the user's Liked Songs collection with shuffle
// on. Backs the "Shuffle" button on the Library page.
//
// Playback starts before /shuffle, which is rejected with "Restriction
// violated" unless a context is active. The collection context only
// resolves with a starting offset, and that track plays first, so the
// anchor is a random saved track rather than the newest one.
func (a *App) ShuffleLibrary() error {
	uid, err := a.getSpotifyUserID()
	if err != nil {
		return err
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}

	// First page gives the collection size; a second one-item fetch at a
	// random offset picks the opening track.
	page, err := a.api.GetSavedTracks(a.ctx, 1, 0)
	if err != nil {
		return err
	}
	if page == nil || len(page.Items) == 0 {
		return errors.New("app: no liked songs to shuffle")
	}
	anchor := page.Items[0].Track.URI
	if page.Total > 1 {
		if p, err := a.api.GetSavedTracks(a.ctx, 1, rand.IntN(page.Total)); err == nil &&
			p != nil && len(p.Items) > 0 {
			anchor = p.Items[0].Track.URI
		}
		// On error keep the first track — a predictable opener beats a
		// failed shuffle.
	}

	if err := a.playWithRetry(webapi.PlayOptions{
		ContextURI: "spotify:user:" + uid + ":collection",
		Offset:     &webapi.PlayOffset{URI: anchor},
		DeviceID:   id,
	}); err != nil {
		return err
	}

	// Context is live now, but Spotify's player state lags the play call
	// by a few hundred ms — during that window /shuffle 403s with
	// "Restriction violated". The webapi retry layer only covers 5xx/429,
	// so ride out the 403 here with a short bounded retry.
	var shufErr error
	for attempt := 0; attempt < 5; attempt++ {
		shufErr = a.api.SetShuffle(a.ctx, true, id)
		if shufErr == nil {
			return nil
		}
		var apiErr *webapi.APIError
		if !errors.As(shufErr, &apiErr) || apiErr.Status != 403 {
			return shufErr // not the transient restriction — surface it
		}
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return shufErr
}

// Play starts playback on this device. See types.PlayRequest for the body
// shape.
//
//   - req.ContextURI set: play an album/playlist/artist. OffsetURI or
//     OffsetPosition selects the starting track.
//   - req.URIs set: play an explicit list of tracks.
//   - Both empty: resume the current context.
func (a *App) Play(req types.PlayRequest) error {
	defer a.reconcilePlayback()
	playbackLog.Info("Play", "context", req.ContextURI, "uris", len(req.URIs),
		"offset", req.OffsetURI, "position", req.PositionMs)
	// Any explicit playback supersedes an active radio station — and the
	// hand-queued tracks that belonged to the playback being replaced.
	a.clearRadio()
	a.clearUserQueued()
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	opts := webapi.PlayOptions{
		ContextURI: req.ContextURI,
		URIs:       req.URIs,
		PositionMs: req.PositionMs,
		DeviceID:   id,
	}
	if req.OffsetURI != "" {
		opts.Offset = &webapi.PlayOffset{URI: req.OffsetURI}
	} else if req.OffsetPosition > 0 {
		opts.Offset = &webapi.PlayOffset{Position: req.OffsetPosition}
	}
	err := a.playWithRetry(opts)
	// Tracks the player refused play in the starting track's album
	// (lone_track.go).
	if alt, ok := refusedTracksInAlbum(a.ctx, a.api, opts, err); ok {
		playbackLog.Warn("play: the player refused the tracks; playing the track in its context",
			"tracks", len(opts.URIs), "err", err, "uri", alt.Offset.URI, "context", alt.ContextURI)
		return a.playWithRetry(alt)
	}
	return err
}

// Seek jumps to positionMs within the currently-playing track. Local
// Spirc when this is the active device; Web API fallback otherwise.
func (a *App) Seek(positionMs int) error {
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Seek(positionMs); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("local Seek failed, falling back to Web API", "err", err)
		}
	}
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice,
		func(ctx context.Context, id string) error { return a.api.Seek(ctx, positionMs, id) })
}

// SetVolume sets the local playback volume in [0,100]; out-of-range values
// are clamped. LOCAL ONLY: the cloud-side volume is pinned at 100%
// (maybePinSpotifyVolume) and this attenuates at the audio device for
// instant feedback. Persisted via scheduleVolumePersist.
func (a *App) SetVolume(percent int) error {
	if percent < 0 {
		percent = 0
	} else if percent > 100 {
		percent = 100
	}
	if a.audio != nil {
		a.audio.SetVolume(float64(percent) / 100.0)
	}
	a.scheduleVolumePersist(percent)
	// Echo so MPRIS and media-key changes move the slider; the slider
	// ignores its own echo (takeVolume in cmd/aria.fm/bar.go).
	a.emitEvent("volume:local", percent)
	return nil
}

// GetLocalVolume returns the local playback volume in [0,100]: the one set
// this run, and until one is, the persisted one the run started from. Not
// the store's once a volume has been set: the write trails the change by
// the debounce, and one that fails leaves the store at the old value while
// the sound stays at the new (aria.fm-i24e.21).
// The slider reflects this, NOT PlaybackState.Device.VolumePercent, which is
// the cloud-side volume pinned to 100%.
func (a *App) GetLocalVolume() int {
	a.mu.RLock()
	v, set := a.pendingVolume, a.volumeSet
	a.mu.RUnlock()
	if set {
		return v
	}
	if a.settings == nil {
		return settings.DefaultVolumePercent
	}
	return a.settings.Get().Audio.VolumePercent
}

// scheduleVolumePersist writes the latest volume to settings.json 300ms
// after the last call, so a 60Hz drag doesn't hammer the disk.
func (a *App) scheduleVolumePersist(percent int) {
	a.mu.Lock()
	a.pendingVolume, a.volumeSet = percent, true
	if a.settings == nil {
		a.mu.Unlock()
		return
	}
	if a.volumePersistTimer != nil {
		a.volumePersistTimer.Stop()
	}
	a.volumePersistTimer = time.AfterFunc(300*time.Millisecond, a.persistVolume)
	a.mu.Unlock()
}

// persistVolume writes the volume last set to settings.json.
func (a *App) persistVolume() {
	a.mu.Lock()
	v := a.pendingVolume
	a.mu.Unlock()
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Audio.VolumePercent = v
	}); err != nil {
		playbackLog.Warn("persist volume", "err", err)
	}
}

// pinSpotifyVolume sets the cloud-side volume to 100% so the PCM arrives at
// full amplitude and the local volume isn't doubly attenuated.
//
// Call only when this device is ACTIVE: librespot drops a SpircCommand sent
// to an inactive device and still returns OK. maybePinSpotifyVolume checks
// that (aria.fm-zcpt).
func (a *App) pinSpotifyVolume() {
	if a.librespot == nil {
		return
	}
	if err := a.librespot.SetVolume(100); err != nil {
		if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("pin Spotify volume", "err", err)
		}
	}
}

// reconcilePlayback runs a short poll burst after a transport command that
// changes the track, so metadata doesn't lag the audio by a 2s tick.
// pollPlayback emits only on change, so overlapping bursts are harmless.
func (a *App) reconcilePlayback() {
	go func() {
		for _, d := range []time.Duration{
			120 * time.Millisecond,
			300 * time.Millisecond,
			700 * time.Millisecond,
			1400 * time.Millisecond,
		} {
			time.Sleep(d)
			a.pollPlayback()
		}
	}()
}

// Next skips to the next track. Local Spirc when this is the active
// device; Web API fallback otherwise.
func (a *App) Next() error {
	defer a.reconcilePlayback()
	a.noteAdvance()
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Next(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("local Next failed, falling back to Web API", "err", err)
		}
	}
	// The snapshot must predate the call — skipWithRecovery decides
	// whether a 404d skip landed by whether the item moved off it. Same
	// item afterwards means the skip was dropped, so replay it.
	return skipWithRecovery(a.ctx, a.api, a.deviceID(), a.currentItemURI(), a.replayAfterNext, a.awaitAriaDevice, a.api.Next)
}

// Previous skips back. If the track has been playing for more than a few
// seconds Spotify restarts it; otherwise it goes to the previous track.
// Local Spirc when this is the active device; Web API fallback otherwise.
func (a *App) Previous() error {
	defer a.reconcilePlayback()
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Prev(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			playbackLog.Warn("local Previous failed, falling back to Web API", "err", err)
		}
	}
	// Previous may restart the current track rather than move off it, so
	// the same item afterwards is ambiguous — and a replay against a
	// just-restarted track would go back a track. Never replay on it.
	return skipWithRecovery(a.ctx, a.api, a.deviceID(), a.currentItemURI(), func() replayDecision { return replayUnsure }, a.awaitAriaDevice, a.api.Previous)
}

// SetRepeat sets the repeat mode. state is "track", "context", or "off".
func (a *App) SetRepeat(state string) error {
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice,
		func(ctx context.Context, id string) error { return a.api.SetRepeat(ctx, state, id) })
}

// SetShuffle toggles shuffle mode on this device.
func (a *App) SetShuffle(on bool) error {
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice,
		func(ctx context.Context, id string) error { return a.api.SetShuffle(ctx, on, id) })
}

// GetLyrics fetches synced lyrics for a track. trackURI is a Spotify URI
// like "spotify:track:<id>" (bare ID accepted too). Returns (nil, nil)
// when Spotify has no lyrics for the track. Requires a live librespot
// session: spclient needs both the login5 user token and the client-token.
func (a *App) GetLyrics(trackURI string) (*types.Lyrics, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	id := strings.TrimPrefix(trackURI, "spotify:track:")
	if id == "" || strings.ContainsRune(id, ':') {
		return nil, fmt.Errorf("app: bad track uri %q", trackURI)
	}
	raw, err := a.librespot.GetLyricsJSON(id)
	if err != nil {
		if errors.Is(err, librespot.ErrLyricsNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return webapi.ParseLyrics(raw)
}

// GetTrackCredits returns the performers, writers and producers behind a
// track, from the same spclient surface as lyrics (aria.fm-mtcj).
//
// Returns (nil, nil) when Spotify has no credits for the track; plenty of
// tracks have none. Requires a live librespot session, like GetLyrics.
func (a *App) GetTrackCredits(trackURI string) (*types.TrackCredits, error) {
	if a.librespot == nil {
		return nil, errors.New("app: librespot not loaded")
	}
	id := strings.TrimPrefix(trackURI, "spotify:track:")
	if id == "" || strings.ContainsRune(id, ':') {
		return nil, fmt.Errorf("app: bad track uri %q", trackURI)
	}
	raw, err := a.librespot.GetTrackCreditsJSON(id)
	if err != nil {
		return nil, err
	}
	return webapi.ParseTrackCredits(raw)
}

// === emitLoop + helpers ===

// emitLoop polls Spotify's player state every 2s and emits playback:state
// to the UI on change.
func (a *App) emitLoop() {
	playbackLog.Info("emitLoop: started")
	defer playbackLog.Info("emitLoop: stopped")

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.pollPlayback()
		}
	}
}

// pollPlayback fetches the current playback state and emits playback:state
// if it differs from the last snapshot. Silent when not signed in or no
// active device — these are normal states, not errors.
func (a *App) pollPlayback() {
	// The policy is decidePoll in playback_poll.go (pure, table tested);
	// this reads state and applies effects (aria.fm-3a7s).
	a.mu.RLock()
	in := pollInputs{
		signedIn:       a.auth.IsSignedIn(),
		sessionState:   a.sessionState,
		hasLocalPlayer: a.librespot != nil,
		ariaDeviceID:   a.ariaDeviceID,
		listEnded:      a.listEnded,
		playerStopped:  a.playerStopped,
		stoppedURI:     a.stoppedURI,
	}
	a.mu.RUnlock()

	// The fetch sits between the cheap guards and the rest so a signed-out or
	// reconnecting app makes no request at all.
	attempted := reachPollingExpected(in.signedIn, in.sessionState)
	if attempted {
		in.ps, in.fetchErr = a.api.GetPlaybackState(a.ctx)
		if shouldLogFetchError(in.fetchErr) {
			playbackLog.Warn("emitLoop: GetPlaybackState", "err", in.fetchErr)
		}
	}
	// Recorded before decidePoll, which folds every fetch error into
	// pollSkip and would lose the reachability signal (aria.fm-o8dt).
	a.recordPollOutcome(attempted, in.fetchErr)

	switch decidePoll(in) {
	case pollSkip:
		return

	case pollFreeze:
		a.freezePlayback()
		return

	case pollBlankRemote, pollBlankEnded:
		a.blankPlayback()
		return

	case pollBlankExhausted:
		a.mu.Lock()
		a.queueRetired = true
		a.userQueued = nil
		a.mu.Unlock()
		a.blankPlayback()
		// Tell the panel too, or it sits on the snapshot it had when the
		// last track was still playing.
		a.refreshQueue()
		return
	}

	ps := in.ps

	// A session on this device exists, so parked queue adds can go out
	// (aria.fm-bq4w).
	a.mu.Lock()
	a.cloudActive = true
	a.mu.Unlock()
	go a.flushPendingQueue()

	// The snapshot proves whether this device is active, the only time a
	// volume pin can land (aria.fm-zcpt).
	a.maybePinSpotifyVolume(ps)

	// Radio is playing here: keep the queue topped up before the
	// state-change gate, since the queue drains without a track change.
	a.maybeExtendRadio()

	changed, psJSON := a.stateChanged(ps)
	if !changed {
		return
	}

	var newURI string
	if ps.Item != nil {
		newURI = ps.Item.URI
	}

	a.mu.Lock()
	prevURI := a.lastTrackURI
	a.setLastStateLocked(ps, psJSON)
	a.lastTrackURI = newURI
	a.playbackFrozen = false
	a.mu.Unlock()

	a.emitEvent("playback:state", ps)
	a.pushMPRISState(ps)

	if ps.Item != nil {
		playbackLog.Info("emitLoop: emit playback:state", "is_playing", ps.IsPlaying, "track", ps.Item.Name)
	} else {
		playbackLog.Info("emitLoop: emit playback:state (no item)")
	}

	// Track changed → refresh queue out-of-band. Progress ticks don't
	// trigger this, which keeps the queue endpoint from being hammered.
	if newURI != prevURI {
		go a.refreshQueue()
	}
}

// freezePlayback pins lastState as a synthetic paused snapshot so the
// UI keeps the now-playing bar, metadata, and progress when playback
// stops out from under us (aria.fm-2ve). Emits once per freeze; no-op
// when nothing was loaded or already frozen. Resume restarts the pinned
// track (see Resume).
func (a *App) freezePlayback() {
	a.mu.Lock()
	if a.playbackFrozen || a.lastState == nil || a.lastState.Item == nil {
		a.mu.Unlock()
		return
	}
	frozen := *a.lastState
	frozen.IsPlaying = false
	a.setLastStateLocked(&frozen, nil)
	a.playbackFrozen = true
	// The bar keeps the track but the session is gone, so queue adds park
	// (aria.fm-bq4w).
	a.cloudActive = false
	a.mu.Unlock()

	playbackLog.Info("playback stopped with a track loaded — freezing as paused (aria.fm-2ve)", "track", frozen.Item.Name)
	a.emitEvent("playback:state", &frozen)
	a.pushMPRISState(&frozen)
}

// blankPlayback clears the now-playing UI when the active player is another
// device (see pollPlayback). Emits an empty snapshot once — the UI hides
// the now-playing bar when there is no item — then dedups so remote playback
// doesn't re-emit on every 2s poll. MPRIS is set to Stopped for the same reason
// (media keys / lockscreen shouldn't show a track that's playing elsewhere).
func (a *App) blankPlayback() {
	a.mu.Lock()
	if a.lastState == nil && a.lastTrackURI == "" && !a.playbackFrozen {
		a.mu.Unlock()
		return // already blank — nothing to clear
	}
	a.setLastStateLocked(nil, nil)
	a.lastTrackURI = ""
	a.playbackFrozen = false
	// Playback is on someone else's device; our device_id isn't the active
	// session, so queue adds would go nowhere. Park them (aria.fm-bq4w).
	a.cloudActive = false
	a.mu.Unlock()

	playbackLog.Info("emitLoop: active device is remote — cleared now-playing")
	a.emitEvent("playback:state", &types.PlaybackState{})
	a.pushMPRISState(nil)
}

// setLastStateLocked replaces the cached snapshot and its encoding together.
// Caller holds a.mu. The ONLY writer of either field: a stale encoding makes
// real changes look unchanged and the UI stops updating.
func (a *App) setLastStateLocked(ps *types.PlaybackState, encoded []byte) {
	a.lastState = ps
	if ps == nil {
		a.lastStateJSON = nil
		return
	}
	if encoded == nil {
		encoded, _ = json.Marshal(ps)
	}
	a.lastStateJSON = encoded
}

// stateChanged compares the new snapshot to the cached one using a coarse
// JSON encoding. Cheap and avoids hand-maintaining a deep-equal that would
// drift as the Track shape grows.
//
// Returns the new snapshot's encoding for setLastStateLocked, so it is
// marshaled once (aria.fm-lsf).
func (a *App) stateChanged(next *types.PlaybackState) (bool, []byte) {
	a.mu.RLock()
	prev := a.lastState
	prevJSON := a.lastStateJSON
	a.mu.RUnlock()
	if prev == nil || next == nil {
		return prev != next, nil
	}
	nb, _ := json.Marshal(next)
	return !bytes.Equal(prevJSON, nb), nb
}

// handleLibrespotEvent forwards FFI events from the Rust side to the UI,
// under their event names (connect:*, player:*), and
// drives the session lifecycle state machine. The payload is the JSON
// string the Rust emitter built, redacted by safePayload before it goes
// anywhere.
//
// PLAYBACK_ENDED fires when spirc_task completes: the "session dropped"
// signal, since librespot doesn't auto-reconnect. It schedules a reconnect
// or, for a user-requested restart, fastRestart.
func (a *App) handleLibrespotEvent(eventType int, payload string) {
	// The name mapping lives in librespotEventName (pure, table tested);
	// this switch is only the side effects (aria.fm-2obp).
	name := librespotEventName(eventType)
	if name == "" {
		// Never log an unknown event's raw payload: it may carry a
		// credential (aria.fm-d15g).
		playbackLog.Warn("unknown librespot event — the pinned librespot-ffi emits a tag this build does not bind (scripts/check-librespot-events.sh)",
			"type", eventType, "payload", safePayload(eventType, payload))
		return
	}

	switch eventType {
	case librespot.EventInitialized:
	case librespot.EventSessionConnected:
		// A stored credential is now proven, so a later error must not
		// discard it (aria.fm-xzbk.3).
		a.noteCredentialStartUnproven(false)
		// Cache the device_id so control endpoints can target it. The first
		// Play with device_id transfers playback implicitly; a pre-emptive
		// transfer without context makes spirc emit a spurious 400.
		go a.resolveAriaDeviceID()
		// No volume pin here: this device is never active yet at
		// SESSION_CONNECTED, so the command would be dropped. The poll pins
		// it (aria.fm-zcpt, app/volume_pin.go).
		a.resetReconnect()
		a.setSessionState(SessionConnected, 0, 0)
		go a.resumeAfterReconnect()
	case librespot.EventCredentialsReceived:
	case librespot.EventCredentialsStored:
		// Lets the next launch skip the librespot consent (aria.fm-xzbk.3).
		// The RAW payload is stored (lrs_start_with_credentials wants it
		// byte-for-byte); the log only sees the redacted form. Off the FFI
		// thread: keyring writes hit D-Bus.
		go a.rememberSessionCredentials(payload)
	case librespot.EventDiscoveryStarted:
	case librespot.EventDiscoveryStopped:
	case librespot.EventPlaybackStarted:
	case librespot.EventPlayerPaused:
		// A pause means a track is still loaded — the opposite of stopped.
		a.setPlayerStopped(false)
		// Exact, and it stays exact: a paused player does not move.
		a.noteLocalPosition(payload, false)
		// Drop ~100ms of queued pre-pause PCM so resume doesn't replay it
		// before librespot's fade-in (aria.fm-zh8).
		if a.audio != nil {
			a.audio.Drain()
		}
		a.pushMPRISFromLocal(false)
	case librespot.EventPlayerPlaying:
		a.setPlayerStopped(false)
		a.notePlaybackStarted()
		// The point playback resumed from; it advances from here until the
		// next state change, so noteLocalPosition timestamps it.
		a.noteLocalPosition(payload, true)
		if a.audio != nil {
			a.audio.Resume()
		}
		a.pushMPRISFromLocal(true)
	case librespot.EventPlayerStopped:
		// The "silent stop" (aria.fm-2ve): playback halted without a pause
		// and without spirc dying. Freeze so the UI reads as paused.
		if a.audio != nil {
			a.audio.Drain()
		}
		// player:stopped carries no position, so resolve the running
		// reading NOW and hold it still — otherwise it would keep
		// advancing for the length of the freeze (aria.fm-bcl6).
		a.pinLocalPosition()
		a.setPlayerStopped(true)
		if a.listRanOut() && a.autoplayWanted() {
			// Spotify autoplays only when a context ends on its own; an
			// explicit Next off the end just stops. Continue either way, and
			// freeze the bar while the station resolves (aria.fm-bq4w).
			a.freezePlayback()
			go a.continueWithAutoplay()
		} else if a.listRanOut() {
			a.mu.Lock()
			a.listEnded = true
			a.mu.Unlock()
			// End of the list: blank the bar and retire the queue rather
			// than show a paused phantom (aria.fm-bq4w). A single-track list
			// ends on the same URI the cloud reports, so only the advance
			// reveals it.
			a.mu.Lock()
			a.queueRetired = true
			a.userQueued = nil
			a.mu.Unlock()
			a.blankPlayback()
			a.refreshQueue()
		} else {
			a.freezePlayback()
		}
	case librespot.EventPlayerEndOfTrack:
		// Whatever happens next — another track, or nothing — was asked for.
		a.noteAdvance()
	case librespot.EventPlayerUnavailable:
	case librespot.EventSessionDisconnected:
		// Does not necessarily kill spirc (that arrives as
		// EventPlaybackEnded). Logged only, for aria.fm-2ve.
	case librespot.EventPlayerTrackChanged:
		a.setPlayerStopped(false)
	case librespot.EventPlayerOther:
	case librespot.EventPlaybackEnded:
		// A credential-started session that never connected means the
		// credential was refused; discard it so the reconnect falls back to
		// the consent (aria.fm-xzbk.3).
		a.discardCredentialsIfUnproven("session ended before connecting")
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
		// A rejected credential returns OK from the start call and fails
		// here asynchronously (aria.fm-xzbk.3).
		a.discardCredentialsIfUnproven("refused by Spotify")
		a.scheduleReconnect()
	}
	// Both the log and the UI's event get the redacted form (aria.fm-d15g).
	safe := safePayload(eventType, payload)
	playbackLog.Info("librespot event", "name", name, "payload", safe)
	a.emitEvent(name, safe)
}
