package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	// Terminal states from the pre-flight account check (aria.fm-i31,
	// aria.fm-089). Neither is recoverable by reconnecting, so the banner
	// shows an explanation and the lifecycle stops here — no backoff loop.
	//
	//   - premium-required: the account is Spotify Free. librespot refuses
	//     free accounts and, worse, aborts the whole process when it hits
	//     one mid-session — so we never start librespot for a free account;
	//     we detect it from /v1/me's `product` first.
	//   - not-registered: the account isn't on aria's Spotify dev-app
	//     allowlist (dev app is in development mode, 25-user cap). Every
	//     Web API call 403s "The user is not registered for this
	//     application."
	SessionPremiumRequired SessionLifecycle = "premium-required"
	SessionNotRegistered   SessionLifecycle = "not-registered"
)

// connectDeviceBaseName is the product name shown in Spotify device pickers.
const connectDeviceBaseName = "aria.fm"

// connectDeviceName is the Spotify Connect device name this install registers —
// what other Spotify clients show in their device picker, and what
// resolveAriaDeviceID matches against /v1/me/player/devices (the two uses must
// agree, hence one memoized source).
//
// It is qualified with the machine's hostname — "aria.fm (nova)" — because
// librespot derives the Connect device id from the name, so two aria.fm
// installs on the same account with the bare name "aria.fm" collapse into a
// SINGLE Connect device: they show as one entry, and each instance's
// resolveAriaDeviceID can latch onto the OTHER machine's id, so playing on the
// laptop actually drives the desktop and the laptop stays silent. Per-host
// names keep the devices distinct and each instance bound to its own.
var connectDeviceName = sync.OnceValue(func() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return connectDeviceBaseName + " (" + h + ")"
	}
	return connectDeviceBaseName
})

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
	State         SessionLifecycle `json:"state"`
	Attempt       int              `json:"attempt"`          // 1-based on reconnecting; 0 otherwise
	MaxAttempts   int              `json:"max_attempts"`     // len(reconnectBackoff)
	NextRetryInMs int64            `json:"next_retry_in_ms"` // ms until next attempt; 0 when not scheduled
}

// App is the Wails service layer. Frontend-callable methods are exposed
// via Call.ByName("aria.fm/app.App.Method", args). All subsystems are
// injected from main.go so the boundaries stay testable.
//
// Subsystems may be nil:
//   - librespot is nil when the cdylib couldn't be loaded (dev without
//     `cargo build --release` in librespot-ffi/).
//   - audio is nil when the platform audio backend won't open (no reachable
//     output device; on linux that means libasound couldn't be loaded or the
//     default PCM wouldn't open).
//
// Callers in this file guard accordingly so the UI surface degrades but
// doesn't crash.
// Emitter is the seam through which App pushes events to the frontend,
// decoupling event emission from Wails. The Wails entrypoint passes an
// adapter that forwards to the Wails runtime; the headless HTTP server
// passes a WebSocket hub (internal/wshub).
type Emitter interface {
	Emit(event string, data any)
}

type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	emit   Emitter
	// clk is nil in production (real time); tests inject a fake.
	clk clock

	auth authenticator
	// sessionAuth holds the second grant, minted by librespot's client-id
	// and used ONLY to start the librespot session — the Web API refuses
	// to serve it at any useful rate, and spclient refuses the Web API's
	// token. See auth.SessionClientID for the full why.
	sessionAuth authenticator
	// sessionCreds holds the reusable librespot credential that lets later
	// launches skip the second consent entirely (aria.fm-xzbk.3). Nil is a
	// supported state — the OAuth grant is the fallback for every machine
	// that has no keyring, no stored blob, or an FFI too old to replay one.
	sessionCreds credentialStore

	// signIn is the provider's Auth role, as the host hands it out (guarded).
	// openURL opens a consent page in the system browser; a field so tests
	// don't launch one.
	signIn    sdk.AuthService
	openURL   func(string) error
	api       spotifyAPI
	librespot player
	audio     *audio.Player
	cacheRoot string
	settings  *settings.Store
	metaStore *store.Store
	mpris     *mpris.Server
	// nowplaying is created on the main thread by RunNowPlaying (darwin) but
	// read from the emitLoop goroutine, so it's atomic.
	nowplaying atomic.Pointer[nowplaying.Server]

	// Collapses concurrent pathfinder queryArtistOverview fetches for the
	// same artist (monthly listeners + related artists ride one flight).
	// Zero value is ready to use. See overview.go.
	overviewFlight singleflight.Group

	// Cached Spotify user ID. Used to construct the per-user Liked Songs
	// context URI (spotify:user:<id>:collection) so Library playback
	// auto-advances through the rest of the library instead of stopping
	// after one track. Lazy-fetched + memoised on first use.
	spotifyUserID string
	// Cached ISO 3166-1 alpha-2 country code from /v1/me. Required by
	// /v1/artists/{id}/top-tracks (artist pages). Filled by the same
	// /v1/me fetch that populates spotifyUserID.
	spotifyUserCountry string

	// Trailing-edge throttle for persisting the slider's volume to
	// settings.json — a 60Hz drag would otherwise hammer the disk.
	pendingVolume      int
	volumePersistTimer *time.Timer

	mu        sync.RWMutex
	lastState *types.PlaybackState
	// lastStateJSON is lastState's encoding, kept beside it so the poll's
	// change check marshals only the NEW snapshot instead of both
	// (aria.fm-lsf). Two fields with one lifetime: every write goes through
	// setLastStateLocked, because a stale encoding would make a real change
	// look like no change and the UI would simply stop updating.
	lastStateJSON []byte
	lastTrackURI  string
	ariaDeviceID  string

	// pendingQueue holds tracks queued while no playback session was live.
	// Spotify's queue belongs to an ACTIVE session, not to a registered
	// device: a POST to /v1/me/player/queue with nothing playing is
	// answered 200 and then dropped, so "queue this, then press play" lost
	// the track silently and the panel read back empty (aria.fm-bq4w).
	// Aria parks them here, serves them to the queue panel immediately, and
	// replays them into Spotify's queue in order once a session exists.
	// Guarded by mu.
	pendingQueue []types.Track
	// cloudActive is whether Spotify reports a live playback session on THIS
	// device — the condition under which its queue is real. Deliberately not
	// derived from lastState: that survives a freeze (aria.fm-2ve) exactly
	// when the session is gone, which is when a queue add would be dropped.
	// Guarded by mu.
	cloudActive bool
	// flushing keeps two polls from replaying the parked queue at once.
	// Guarded by mu.
	flushing bool

	// playerStopped tracks whether the LOCAL player is stopped rather than
	// paused — librespot halts like this when it runs off the end of its
	// track list ("Not playing next track because there are no more tracks
	// left in queue"). The cloud still reports a track, so the bar shows one
	// and looks resumable, but there is nothing loaded to un-pause: a plain
	// resume produces "Player::seek called from invalid state: Stopped" and
	// no audio. Guarded by mu.
	playerStopped bool
	// advanceAt is when playback was last asked to move to another track —
	// a Next, or a track playing itself out. A stop that lands right after
	// one of those is a list running out; a stop with no advance behind it is
	// the silent-stop shape (aria.fm-2ve), which freezes instead. Guarded by
	// mu.
	advanceAt time.Time
	// listEnded latches once a track list runs out. The cloud keeps reporting
	// the finished track as PLAYING for a poll or two afterwards, and each of
	// those emits put the bar and the pink row straight back with the
	// progress ticker running (aria.fm-bq4w). Nothing here is playing until
	// something is actually loaded again, so while this is set the cloud's
	// account of it is ignored. Guarded by mu.
	listEnded bool
	// stoppedURI is the track that was loaded when the local player stopped.
	// The cloud answers an exhausted list by resetting its cursor to the
	// FIRST track of that list, paused at 0 — a different URI, and not
	// playback at all. Guarded by mu.
	stoppedURI string
	// queueRetired marks a finished track list. Spotify keeps answering
	// /me/player/queue with that whole list after it runs out — its cursor
	// reset into it — so a refresh would hand the user back the queue they
	// just listened through. Once retired, aria reports no queue at all until
	// something plays again or a new add arrives. Guarded by mu.
	queueRetired bool
	// userQueued counts, by URI, the tracks this app put in the queue on
	// purpose. Spotify's queue endpoint can't tell a hand-queued track from
	// the next track of the album you started, so aria.fm remembers its own
	// adds and reports only those. Cleared whenever a new context supersedes
	// the queue. Guarded by mu.
	userQueued map[string]int
	// queueSettleUntil / queueSettleTarget suppress the transient blank
	// between "play from here" and Spotify reporting the new context: for a
	// beat its queue endpoint answers with nothing, and publishing that
	// blanked the panel before everything flashed back in. The target is what
	// makes this a window rather than a gag — once the cloud is playing the
	// track we switched to, its answer is the truth however empty it is,
	// which is exactly the case when the row played was the queue's last.
	// Guarded by mu.
	queueSettleUntil  time.Time
	queueSettleTarget string

	// Active radio station, non-nil while a "Start radio" session is
	// playing. pollPlayback tops up the Spotify queue from it as the queue
	// drains (endless radio); any explicit Play clears it. Guarded by mu.
	radioStation *radio.Station
	// Seed URI of the active station (matches the radio:started payload);
	// the RADIO badge in the now-playing bar navigates to the station page
	// for it. "" when no radio is active. Guarded by mu.
	radioSeed string
	// stationCache holds the resolved station snapshots GetStation serves,
	// keyed by the requested seed (aria.fm-q5bs). Own mutex, not mu.
	stationCache *stationCache

	// playbackFrozen marks lastState as a synthetic paused snapshot,
	// pinned when playback stopped out from under us (player:stopped or
	// the cloud reporting nothing playing) while a track was loaded
	// (aria.fm-2ve). The UI keeps the bar/metadata/progress instead of
	// blanking; Resume restarts the pinned track at the pinned position.
	// Cleared whenever a real cloud state lands in pollPlayback.
	playbackFrozen bool

	// localPos is librespot's own position reading for the local player,
	// fed by player:paused / player:playing and pinned on player:stopped.
	// Resume prefers it over lastState.ProgressMs, which is a poll of the
	// CLOUD's view and can lag the local player by hundreds of ms — the
	// rewind of aria.fm-bcl6. Guarded by mu.
	localPos localPosition

	// Snapshot of (track URI, progress, was-playing) captured at the
	// moment a session drop is first detected. Consumed on the next
	// EventSessionConnected to resume playback at the saved position so
	// the user experiences zero-drop reconnects for already-buffered
	// tracks. Cleared after use.
	resumeOnReconnect *resumeSnapshot

	// session lifecycle bookkeeping. reconnectGen is bumped any time the
	// reconnect intent changes (user retry, sign-in, sign-out, successful
	// connect) so any in-flight backoff goroutine can detect it's stale
	// by comparing against the current value and bail out without acting.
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

	// Reachability bookkeeping — the SECOND connectivity axis, tracking
	// whether Spotify answers this process at all, as distinct from whether
	// the librespot session is up. See app/reachability.go for why the two
	// cannot be the same field (aria.fm-o8dt).
	reachState ReachState
	// reachLastOK is when a poll last got an answer from Spotify.
	reachLastOK time.Time
	// reachPollingSince is when polling last became expected, so a session
	// that has just connected is not declared unreachable for not having
	// replied yet.
	reachPollingSince time.Time
	reachFailures     int
	reachLastErr      string
	// nowFn is the wall clock, injectable so the watchdog's staleness
	// arithmetic can be driven in a test without spending its seconds. Nil
	// in production, like every other seam on App.
	nowFn func() time.Time

	// pendingApplyRestart is set when a user-initiated session restart is
	// in flight (Preferences "Apply" or "Clear Cache"). The next
	// EventPlaybackEnded routes through fastRestart instead of the
	// reconnect backoff so the UX feels like a quick blink rather than a
	// network-drop recovery. pendingClearAudio extends this — when set
	// alongside pendingApplyRestart, the audio dir is wiped + recreated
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

	// Local metadata cache (SQLite). Read-through for the entity getters so
	// repeated navigation reads local rows instead of re-hitting Spotify;
	// graceful nil on failure (getters fall back to the direct API). See
	// docs/research/webkit-hyprland-performance.md (aria.fm-kjs).
	var metaStore *store.Store
	if cacheRoot != "" {
		if s, err := store.Open(filepath.Join(cacheRoot, "metadata.db")); err != nil {
			log.Printf("aria: store.Open: %v — metadata cache disabled", err)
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
	// librespot is an interface now, and a nil *librespot.Session assigned
	// straight into an interface field would NOT be nil: an interface holding
	// a nil pointer is itself non-nil. All nine `a.librespot == nil` guards
	// would silently become false, and every one of them would panic on a
	// machine where librespot failed to open — which is a supported state,
	// since cmd/aria-server nil-guards exactly that. Convert only when there
	// is something to convert.
	if lrs != nil {
		a.librespot = lrs
	}
	return a
}

// ConnectSignIn connects the sign-in provider: its Auth role, guarded by the
// host, and the store it keeps the librespot credential in. A function, not
// a method: every exported method on App is an HTTP endpoint, and this must
// never be one. Sign-in and
// sign-out go through the role (plan D3: App delegates through the host);
// the credential store is reached directly until playback moves into the
// provider (aria.fm-lf48). Its failures are all non-fatal and handled at the
// call sites in credentials.go.
func ConnectSignIn(a *App, role sdk.AuthService, creds credentialStore) {
	a.signIn = role
	a.sessionCreds = creds
}

// SetEmitter installs the event emitter. Call before Startup. Optional —
// emitEvent is a no-op until an emitter is set, so a headless App without
// a frontend still functions.
func (a *App) SetEmitter(e Emitter) {
	a.emit = e
}

// emitEvent forwards an event to the installed Emitter, if any. Nil-safe so
// App can run headless (no frontend attached yet) without panicking.
func (a *App) emitEvent(event string, data any) {
	if a.emit != nil {
		a.emit.Emit(event, data)
	}
}

// audioCacheLimit returns the user-configured LRU cap (or
// settings.DefaultAudioLimitBytes when the Store is unavailable for any
// reason). Centralized so every caller — StartWithToken, GetCacheStats,
// PreferencesModal — reads the same source of truth.
// autoplayPreference reads the autoplay setting, defaulting when there is no
// settings store to read. "" is the default mode, which applyAutoplay maps to
// AutoplayAccount — the account's own setting stands.
func (a *App) autoplayPreference() string {
	if a.settings == nil {
		return ""
	}
	return a.settings.Get().Playback.Autoplay
}

// normalisationPreference reads the loudness-normalisation setting and maps it
// to what the FFI start call takes. Nil-guarded like every other settings read
// here: a nil store is a supported state (cmd/aria-server logs "preferences
// will not persist" and carries on).
//
// Unset maps to off, the behaviour of every build through librespot-ffi 0.1.6.
// An unrecognised value maps to off as well rather than to "auto": a settings
// file written by a newer build should not silently change what this one
// sounds like.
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
	// Restore the user's last local volume to the audio backend before any
	// audio flows.
	// The cloud side is held at 100% by the poll's reconciliation
	// (maybePinSpotifyVolume) so this local attenuation isn't doubled.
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
	log.Println("aria shutting down")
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
	audioBytes, audioCount, err := cache.Usage(audioDir)
	if err != nil {
		log.Printf("aria: GetCacheStats: walk %q: %v", audioDir, err)
	}

	// Cover art and the metadata database live in the same cache root and
	// were both missing from this report. On this developer's machine the
	// image cache alone was 634 MB while the panel showed the audio figure
	// and called it "used" (aria.fm-5eld).
	imagesDir := cache.ImagesDir(a.cacheRoot)
	imageBytes, imageCount, err := cache.Usage(imagesDir)
	if err != nil {
		log.Printf("aria: GetCacheStats: walk %q: %v", imagesDir, err)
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
	return a.requestSessionRestart(false)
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
		a.clearNonAudioCaches()
		return nil
	}
	return a.requestSessionRestart(true)
}

// clearNonAudioCaches empties the cover-art directory and the metadata
// database. Both are best-effort and neither failure is returned: the audio
// cache — the large one, and the one the user is usually reclaiming space
// from — is already gone by the time this runs, and failing the whole call
// over a cover-art file that would not delete would report a clear that did
// not happen as an error when most of it did (aria.fm-5eld).
//
// Both re-populate on demand. Nothing here is user data.
func (a *App) clearNonAudioCaches() {
	if dir := cache.ImagesDir(a.cacheRoot); dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("aria: ClearCache: remove image cache: %v", err)
		} else if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("aria: ClearCache: recreate image cache dir: %v", err)
		}
	}
	if a.metaStore != nil {
		if err := a.metaStore.Clear(); err != nil {
			log.Printf("aria: ClearCache: clear metadata cache: %v", err)
		}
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

// CurrentPlaybackSnapshot returns the state the app is already holding, with
// no round-trip to Spotify.
//
// pollPlayback emits playback:state only when the state DIFFERS from the last
// snapshot, so a client that connects between changes is never told anything
// and renders no now-playing bar until the next change — which is
// aria.fm-31dr, and which also blocks headless screenshot verification of the
// transport. The snapshot the client should have been handed is the one held
// here.
//
// Deliberately not GetPlaybackState: that asks Spotify, which costs a round
// trip on every cold load and fails during a dropout — exactly when
// pollPlayback is holding the last-known state on purpose so the bar keeps
// its metadata.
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
// Aria is the active Connect device; falls back to the Web API otherwise.
func (a *App) Pause() error {
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Pause(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: local Pause failed, falling back to Web API: %v", err)
		}
	}
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice, a.api.Pause)
}

// Resume resumes playback. Prefers the local Spirc path when Aria is the
// active Connect device; falls back to Web API Play (which also handles
// the "no active device, transfer first" case via playWithRetry).
func (a *App) Resume() error {
	// A frozen snapshot, or a local player that stopped at the end of its
	// track list (aria.fm-bq4w), means playback stopped out from under us
	// (aria.fm-2ve) — there is nothing loaded for spirc to un-pause, so
	// restart the pinned track at the pinned position instead (the same
	// move resumeAfterReconnect makes; the audio chunks are typically
	// still cached, so this is near-instant). The next poll's real state
	// clears the frozen flag.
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
		log.Printf("play: local spirc resume issued by %s", callerName(2))
		if err := a.librespot.Play(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: local Resume failed, falling back to Web API: %v", err)
		}
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	return a.playWithRetry(webapi.PlayOptions{DeviceID: id})
}

// frozenResumeOptions is the Play that restarts a frozen snapshot, or nil
// when the snapshot does not need restarting. Split out of Resume so the
// position choice below is reachable from a test without standing up a
// device, an API and a retry path — the seam aria.fm-bcl6 slipped through
// (aria.fm-2bjk).
func (a *App) frozenResumeOptions() *webapi.PlayOptions {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !needsRestart(a.playbackFrozen, a.playerStopped, a.stoppedURI, a.lastState) {
		return nil
	}
	// Position, carefully: lastState is a poll of the CLOUD's view and at
	// a freeze it can sit behind where the local player actually got to —
	// 3931ms against librespot's 4204ms in the capture, a rewind the user
	// hears (aria.fm-bcl6). librespot's own reading wins when it has one
	// for this track.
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
//
// Fetches + caches the user's Spotify ID on first call. The Liked Songs
// context URI shape is "spotify:user:<id>:collection".
func (a *App) PlayFromLibrary(trackURI string) error {
	defer a.reconcilePlayback()
	log.Printf("PlayFromLibrary: %s", trackURI)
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
// Ordering matters and is the opposite of intuition: /shuffle is
// rejected with "Restriction violated" unless a context is already
// active, so we must start playback first. The collection context also
// only resolves when handed a starting offset (the same reason
// PlayFromLibrary always passes one) — and whatever we anchor on plays
// FIRST, before shuffle kicks in. Anchoring on item 0 meant every
// shuffle session opened with the newest liked song, so the anchor is a
// uniformly random saved track instead: the first song is part of the
// shuffle too.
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

// Play starts playback on Aria. See types.PlayRequest for the body shape.
//
//   - req.ContextURI set: play an album/playlist/artist. OffsetURI or
//     OffsetPosition selects the starting track.
//   - req.URIs set: play an explicit list of tracks.
//   - Both empty: resume the current context.
func (a *App) Play(req types.PlayRequest) error {
	defer a.reconcilePlayback()
	log.Printf("Play: context=%q uris=%d offset=%q position=%d",
		req.ContextURI, len(req.URIs), req.OffsetURI, req.PositionMs)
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
	return a.playWithRetry(opts)
}

// Seek jumps to positionMs within the currently-playing track. Local
// Spirc when Aria is the active device; Web API fallback otherwise.
func (a *App) Seek(positionMs int) error {
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Seek(positionMs); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: local Seek failed, falling back to Web API: %v", err)
		}
	}
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice,
		func(ctx context.Context, id string) error { return a.api.Seek(ctx, positionMs, id) })
}

// SetVolume sets Aria's local playback volume in [0,100]. Out-of-range
// values are clamped.
//
// LOCAL ONLY. The Spotify-cloud-side volume is held at 100% by the playback
// poll (see maybePinSpotifyVolume) so the source PCM arrives at
// full amplitude — this method attenuates at the audio device layer,
// post-buffer, for instant audible feedback. No Spirc call, no Web API
// call, no rate-limit exposure.
//
// Persisted to settings.json (trailing-edge throttled — see
// scheduleVolumePersist) so the slider position survives restart.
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
	// Echo to the UI so MPRIS-driven, media-key-driven, and future
	// programmatic SetVolume calls keep the slider in sync. The slider
	// debounces self-echo via volumeInteractRef so its own click->set
	// round-trip doesn't fight the user's drag.
	a.emitEvent("volume:local", percent)
	return nil
}

// GetLocalVolume returns the persisted local playback volume in [0,100].
// This is the value the slider should reflect — NOT
// PlaybackState.Device.VolumePercent, which is the Spotify-cloud-side
// volume that Aria pins to 100% per session.
func (a *App) GetLocalVolume() int {
	if a.settings == nil {
		return settings.DefaultVolumePercent
	}
	return a.settings.Get().Audio.VolumePercent
}

// scheduleVolumePersist writes the latest volume to settings.json on a
// trailing-edge timer so a drag at 60Hz doesn't hammer the disk. The
// final value always commits (timer resets on every call, fires the last
// pending value 300ms after activity stops).
func (a *App) scheduleVolumePersist(percent int) {
	if a.settings == nil {
		return
	}
	a.mu.Lock()
	a.pendingVolume = percent
	if a.volumePersistTimer != nil {
		a.volumePersistTimer.Stop()
	}
	a.volumePersistTimer = time.AfterFunc(300*time.Millisecond, func() {
		a.mu.Lock()
		v := a.pendingVolume
		a.mu.Unlock()
		if err := a.settings.Update(func(s *settings.Settings) {
			s.Audio.VolumePercent = v
		}); err != nil {
			log.Printf("app: persist volume: %v", err)
		}
	})
	a.mu.Unlock()
}

// pinSpotifyVolume sets the Spotify-cloud-side volume to 100% so the PCM
// stream Aria receives is full-amplitude, and changes from other clients
// can't doubly attenuate our local device volume.
//
// Call it only when this device is ACTIVE: librespot drops a SpircCommand
// sent to an inactive device and still returns OK, so a badly timed call
// here fails silently. maybePinSpotifyVolume is the caller that knows —
// it reads the active device out of the playback snapshot (aria.fm-zcpt).
// Fire-and-forget beyond that; logged on failure.
func (a *App) pinSpotifyVolume() {
	if a.librespot == nil {
		return
	}
	if err := a.librespot.SetVolume(100); err != nil {
		if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: pin Spotify volume: %v", err)
		}
	}
}

// reconcilePlayback runs a short poll burst after a transport command
// that changes the current track. The audio switches instantly (local
// spirc), but the UI's metadata truth comes from the playback:state poll
// — on the regular 2s tick, title/artist/artwork visibly lag the audio.
// Bursting closes that gap to ~100-300ms. pollPlayback emits only when
// the state actually changed, so the extra polls are silent no-ops and
// overlapping bursts are harmless.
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

// Next skips to the next track. Local Spirc when Aria is the active
// device; Web API fallback otherwise.
func (a *App) Next() error {
	defer a.reconcilePlayback()
	a.noteAdvance()
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Next(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: local Next failed, falling back to Web API: %v", err)
		}
	}
	// The snapshot must predate the call — skipWithRecovery decides
	// whether a 404d skip landed by whether the item moved off it. Same
	// item afterwards means the skip was dropped, so replay it.
	return skipWithRecovery(a.ctx, a.api, a.deviceID(), a.currentItemURI(), a.replayAfterNext, a.awaitAriaDevice, a.api.Next)
}

// Previous skips back. If the track has been playing for more than a few
// seconds Spotify restarts it; otherwise it goes to the previous track.
// Local Spirc when Aria is the active device; Web API fallback otherwise.
func (a *App) Previous() error {
	defer a.reconcilePlayback()
	if a.localActive() && a.librespot != nil {
		if err := a.librespot.Prev(); err == nil {
			return nil
		} else if !errors.Is(err, librespot.ErrSessionNotReady) {
			log.Printf("app: local Previous failed, falling back to Web API: %v", err)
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

// SetShuffle toggles shuffle mode on Aria.
func (a *App) SetShuffle(on bool) error {
	return idempotentWithRecovery(a.ctx, a.deviceID(), a.awaitAriaDevice,
		func(ctx context.Context, id string) error { return a.api.SetShuffle(ctx, on, id) })
}

// LogFrontend is a diagnostic shim that pipes frontend console output
// to the wails3 dev terminal. The WebKitGTK build that ships with the
// alpha doesn't expose DevTools via F12 / Ctrl+Shift+I in this
// configuration, so when the user needs to see a console.warn/error
// from a page, this is the only path. Remove or gate behind a dev
// flag once an in-process inspector lands.
func (a *App) LogFrontend(level, msg string) {
	switch level {
	case "error":
		log.Printf("frontend ERROR: %s", msg)
	case "warn":
		log.Printf("frontend WARN: %s", msg)
	default:
		log.Printf("frontend %s: %s", level, msg)
	}
}

// GetLyrics fetches synced lyrics for a track. trackURI is a Spotify URI
// like "spotify:track:<id>" (bare ID accepted too). Returns (nil, nil)
// when Spotify has no lyrics for the track. Requires a live librespot
// session — the spclient endpoint runs through librespot's spclient
// surface which needs both the login5 user token and the client-token.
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
// Returns (nil, nil) when Spotify has no credits for the track, which is
// an ordinary answer rather than an error — plenty of tracks have none,
// and the endpoint is marked experimental in its own path, so its
// absence must not read as a failure.
//
// Requires a live librespot session for the same reason GetLyrics does:
// spclient needs both the login5 user token and the client-token.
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
			a.emitEvent("aria:heartbeat", t.Unix())
			a.pollPlayback()
		}
	}
}

// pollPlayback fetches the current playback state and emits playback:state
// if it differs from the last snapshot. Silent when not signed in or no
// active device — these are normal states, not errors.
func (a *App) pollPlayback() {
	// Gather, decide, act. The policy is decidePoll in playback_poll.go,
	// which is pure and table tested; what remains here is the reading of
	// state under the lock and the effects each decision implies
	// (aria.fm-3a7s).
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
			log.Printf("emitLoop: GetPlaybackState: %v", in.fetchErr)
		}
	}
	// What this poll learned about reachability, filed before the decision
	// below discards it. decidePoll folds every fetch error into pollSkip —
	// correct for the now-playing bar, which must hold its last state rather
	// than blank across a dropout, but it is also the exact line at which the
	// knowledge that the network is gone used to stop (aria.fm-o8dt).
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

	// A session on this device exists: Spotify's queue is real again, so
	// anything parked while it wasn't can go out (aria.fm-bq4w). Cheap to
	// call every poll — it returns immediately with nothing parked.
	a.mu.Lock()
	a.cloudActive = true
	a.mu.Unlock()
	go a.flushPendingQueue()

	// The snapshot names the ACTIVE device and its volume. When that device
	// is aria the spirc session accepts commands, which is the only moment a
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
		log.Printf("emitLoop: emit playback:state is_playing=%v track=%q", ps.IsPlaying, ps.Item.Name)
	} else {
		log.Println("emitLoop: emit playback:state (no item)")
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
	// The bar keeps the track, but the SESSION is gone — which is precisely
	// when a queue add would be accepted and dropped, so park instead
	// (aria.fm-bq4w).
	a.cloudActive = false
	a.mu.Unlock()

	log.Printf("aria: playback stopped with %q loaded — freezing as paused (aria.fm-2ve)", frozen.Item.Name)
	a.emitEvent("playback:state", &frozen)
	a.pushMPRISState(&frozen)
}

// blankPlayback clears the now-playing UI when the active player is another
// device (see pollPlayback). Emits an empty snapshot once — the frontend hides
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

	log.Println("emitLoop: active device is remote — cleared now-playing")
	a.emitEvent("playback:state", &types.PlaybackState{})
	a.pushMPRISState(nil)
}

// setLastStateLocked replaces the cached snapshot and its encoding together.
// Caller holds a.mu.
//
// The ONLY writer of either field. Assigning lastState directly would leave
// lastStateJSON describing a snapshot that is no longer there, and the next
// change check would compare against the wrong thing — silently, and in the
// direction that loses updates.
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
// Returns the new snapshot's encoding so the caller can hand it to
// setLastStateLocked rather than marshalling it a second time. The previous
// snapshot's encoding is not recomputed at all: it was kept when it was
// stored (aria.fm-lsf).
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
	// The name mapping lives in librespotEventName, which is pure and table
	// tested. This switch is only the side effects (aria.fm-2obp).
	name := librespotEventName(eventType)
	if name == "" {
		// The payload is withheld, not printed: tag 16 arrived here once
		// carrying a reusable credential and the old line put it in the log
		// (aria.fm-d15g). An unhandled event is by definition one nobody has
		// read, so its contents cannot be assumed safe to write down.
		log.Printf("aria: unknown librespot event type=%d %s — the pinned librespot-ffi emits a tag this build does not bind (scripts/check-librespot-events.sh)",
			eventType, safePayload(eventType, payload))
		return
	}

	switch eventType {
	case librespot.EventInitialized:
	case librespot.EventSessionConnected:
		// The Access Point accepted whatever we logged in with. If that was
		// a stored credential, it is now proven and a LATER error must not
		// cost the user their credential (aria.fm-xzbk.3).
		a.noteCredentialStartUnproven(false)
		// Cache Aria's device_id so control endpoints can target it
		// explicitly. The first Play with device_id implicitly transfers
		// playback to Aria — no pre-emptive PUT /v1/me/player needed (and
		// avoids the spurious 400 librespot::spirc would emit when handed
		// a transfer-without-context).
		go a.resolveAriaDeviceID()
		// NOT pinned here any more. A SpircCommand sent while this device
		// is not the active one is dropped by librespot, and at
		// SESSION_CONNECTED it never is — so the call that used to live
		// here could only ever produce the WARN line it produced on every
		// launch. The pin now happens from the playback poll, when the
		// snapshot proves aria is active (aria.fm-zcpt, app/volume_pin.go).
		a.resetReconnect()
		a.setSessionState(SessionConnected, 0, 0)
		// If we have a pre-disconnect snapshot, resume from where the
		// user left off. The aggressive librespot read-ahead means the
		// track's encrypted chunks are already on disk; the new session
		// only needs to fetch a fresh audio key (no PCM round-trip),
		// then the decoder reads from cache.
		go a.resumeAfterReconnect()
	case librespot.EventCredentialsReceived:
	case librespot.EventCredentialsStored:
		// A reusable credential for this account, which is what lets the
		// NEXT launch skip the librespot consent (aria.fm-xzbk.3). The RAW
		// payload is what gets stored — lrs_start_with_credentials wants the
		// blob byte-for-byte — while the log below only ever sees the
		// redacted form. Off the FFI thread: keyring writes hit D-Bus.
		go a.rememberSessionCredentials(payload)
	case librespot.EventDiscoveryStarted:
	case librespot.EventDiscoveryStopped:
	case librespot.EventPlaybackStarted:
	case librespot.EventPlayerPaused:
		// A pause means a track is still loaded — the opposite of stopped.
		a.setPlayerStopped(false)
		// Exact, and it stays exact: a paused player does not move.
		a.noteLocalPosition(payload, false)
		// Drop ~100ms of pre-pause PCM sitting in the backend's device
		// queue so the next
		// resume doesn't replay the burst before librespot's fade-in
		// (aria.fm-zh8). Resume() runs on EventPlayerPlaying below.
		if a.audio != nil {
			a.audio.Drain()
		}
		a.pushMPRISFromLocal(false)
	case librespot.EventPlayerPlaying:
		a.setPlayerStopped(false)
		// The point playback resumed from; it advances from here until the
		// next state change, so noteLocalPosition timestamps it.
		a.noteLocalPosition(payload, true)
		if a.audio != nil {
			a.audio.Resume()
		}
		a.pushMPRISFromLocal(true)
	case librespot.EventPlayerStopped:
		// The "silent stop" signal (aria.fm-2ve): playback halted without
		// a pause and without spirc dying. Drain the ring like a pause,
		// then freeze the last snapshot so the UI reads as paused (bar,
		// metadata, and progress stay) instead of blanking on the next
		// poll. Resume restarts the frozen track.
		if a.audio != nil {
			a.audio.Drain()
		}
		// player:stopped carries no position, so resolve the running
		// reading NOW and hold it still — otherwise it would keep
		// advancing for the length of the freeze (aria.fm-bcl6).
		a.pinLocalPosition()
		a.setPlayerStopped(true)
		if a.listRanOut() && a.autoplayWanted() {
			// Spotify continues a finished context with picks of its own,
			// but only when the context ends on its own — an explicit Next
			// off the end just stops. That difference is invisible to the
			// user and indefensible: the same gesture should reach the same
			// place. Freeze the bar while the station resolves so it holds
			// the last track instead of flashing idle in between
			// (aria.fm-bq4w).
			a.freezePlayback()
			go a.continueWithAutoplay()
		} else if a.listRanOut() {
			a.mu.Lock()
			a.listEnded = true
			a.mu.Unlock()
			// Asked for the next track and got silence: that was the end of
			// the list. Nothing is loaded and nothing follows, so the bar
			// goes to its idle strip and the queue retires — keeping a
			// paused-looking track here is the phantom this avoids
			// (aria.fm-bq4w). A single-track list ends on the same URI the
			// cloud then reports, so pollPlayback's URI comparison can't see
			// this one; the advance is what tells us.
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
		// Session-level disconnect that does NOT necessarily kill the
		// spirc task (that case arrives as EventPlaybackEnded). Logged
		// for aria.fm-2ve diagnosis; no reconnect here until evidence
		// says this precedes the silent stops.
	case librespot.EventPlayerTrackChanged:
		a.setPlayerStopped(false)
	case librespot.EventPlayerOther:
	case librespot.EventPlaybackEnded:
		// A session that ends without ever having connected, started from a
		// stored credential, is a credential the Access Point would not
		// take. Discard it so the reconnect below falls back to the consent
		// instead of replaying a dead secret forever (aria.fm-xzbk.3).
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
		// The asynchronous half of a credential's rejection: revoked,
		// expired, or bound to a device this no longer is. It returns OK
		// from the start call and fails here (aria.fm-xzbk.3).
		a.discardCredentialsIfUnproven("refused by Spotify")
		a.scheduleReconnect()
	}
	// Both the log and the wire get the redacted form. The frontend has no
	// use for a credential blob, and the WebSocket is one more place it would
	// exist (aria.fm-d15g).
	safe := safePayload(eventType, payload)
	log.Printf("librespot event: %s payload=%s", name, safe)
	a.emitEvent(name, safe)
}
