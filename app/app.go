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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aria.fm/internal/audio"
	"aria.fm/internal/audio/eq"
	"aria.fm/internal/auth"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/mpris"
	"aria.fm/internal/nowplaying"
	"aria.fm/internal/radio"
	"aria.fm/internal/settings"
	"aria.fm/internal/store"
	"aria.fm/internal/updater"
	"aria.fm/internal/webapi"
	"aria.fm/internal/whatsnew"
	"aria.fm/pkg/types"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sync/singleflight"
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
	api         *webapi.Client
	librespot   player
	audio       *audio.Player
	cacheRoot   string
	settings    *settings.Store
	metaStore   *store.Store
	mpris       *mpris.Server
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
	authMgr *auth.Manager,
	sessionAuthMgr *auth.Manager,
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
	// pinSpotifyVolume(100) runs on EventSessionConnected to lock the
	// cloud side at full so this local attenuation isn't doubled.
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

// startMPRIS brings up the MPRIS D-Bus service so the desktop environment
// can control Aria via media keys / Bluetooth play buttons / lockscreen
// widgets. Linux-only; failure is logged and non-fatal — the rest of Aria
// works fine without MPRIS (no D-Bus session, headless test envs, etc).
func (a *App) startMPRIS() {
	cbs := mpris.Callbacks{
		Play:      func() { go a.runQuietBackground(a.Resume) },
		Pause:     func() { go a.runQuietBackground(a.Pause) },
		PlayPause: func() { go a.runQuietBackground(a.togglePlayback) },
		Stop:      func() { go a.runQuietBackground(a.Pause) },
		Next:      func() { go a.runQuietBackground(a.Next) },
		Previous:  func() { go a.runQuietBackground(a.Previous) },
		Seek: func(offsetMicros int64) {
			a.mu.RLock()
			cur := 0
			if a.lastState != nil {
				cur = a.lastState.ProgressMs
			}
			a.mu.RUnlock()
			next := cur + int(offsetMicros/1000)
			if next < 0 {
				next = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(next) })
		},
		SetPosition: func(_ dbus.ObjectPath, micros int64) {
			ms := int(micros / 1000)
			if ms < 0 {
				ms = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(ms) })
		},
		SetVolume: func(v float64) {
			pct := int(v * 100)
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			go a.runQuietBackground(func() error { return a.SetVolume(pct) })
		},
		SetShuffle: func(on bool) {
			go a.runQuietBackground(func() error { return a.SetShuffle(on) })
		},
		SetLoop: func(status string) {
			state := loopStatusToRepeat(status)
			go a.runQuietBackground(func() error { return a.SetRepeat(state) })
		},
		// Window lifecycle is owned by the Electron shell now; the Go core has
		// no handle to the window, so MPRIS Raise/Quit are no-ops. They were
		// already inert here — the aria-server path always passed nil for the
		// Wails app/window.
		Raise: func() {},
		Quit:  func() {},
	}

	server, err := mpris.NewServer("aria", "aria.fm", mpris.State{
		PlaybackStatus: "Stopped",
		LoopStatus:     "None",
		Volume:         1.0,
		CanPlay:        true,
		CanPause:       true,
		CanGoNext:      true,
		CanGoPrevious:  true,
		CanSeek:        true,
	}, cbs)
	if err != nil {
		log.Printf("mpris: disabled (%v)", err)
		return
	}
	a.mpris = server
	log.Println("mpris: D-Bus service published as org.mpris.MediaPlayer2.aria")
}

// RunNowPlaying brings up the macOS Now Playing surface (MPNowPlayingInfoCenter
// widget + MPRemoteCommandCenter media keys) and BLOCKS, pumping its run loop.
// It MUST be called on the process's main thread — MediaPlayer and
// TransformProcessType are main-thread-only (bead aria.fm-npm). cmd/aria-server
// hands over the main thread after starting the HTTP server in a goroutine.
//
// On non-darwin the stub's NewServer errors; this logs "disabled" and then
// blocks forever so main() still parks on it uniformly. The command callbacks
// reuse the same App actions MPRIS drives.
func (a *App) RunNowPlaying() {
	cbs := nowplaying.Callbacks{
		Play:       func() { go a.runQuietBackground(a.Resume) },
		Pause:      func() { go a.runQuietBackground(a.Pause) },
		TogglePlay: func() { go a.runQuietBackground(a.togglePlayback) },
		Next:       func() { go a.runQuietBackground(a.Next) },
		Previous:   func() { go a.runQuietBackground(a.Previous) },
		Seek: func(micros int64) {
			ms := int(micros / 1000)
			if ms < 0 {
				ms = 0
			}
			go a.runQuietBackground(func() error { return a.Seek(ms) })
		},
	}
	server, err := nowplaying.NewServer("aria.fm", cbs)
	if err != nil {
		// Non-darwin (or setup failure): park the main thread so the process
		// and its HTTP goroutine stay alive, but unpark on Shutdown (a.cancel)
		// so signal-driven shutdown still exits cleanly.
		log.Printf("nowplaying: disabled (%v)", err)
		<-a.ctx.Done()
		return
	}
	a.nowplaying.Store(server)
	log.Println("nowplaying: macOS Now Playing + remote commands active")
	server.Run() // blocks on the main thread until Shutdown → Close
}

// pushMPRISState translates the latest Spotify playback snapshot into
// MPRIS State and pushes it. No-op when the server failed to start.
func (a *App) pushMPRISState(ps *types.PlaybackState) {
	// Every code path that refreshes MPRIS also refreshes macOS Now Playing.
	// Do it before the MPRIS nil-guard: on darwin a.mpris is always nil
	// (MPRIS is linux-only), so anything after the guard never runs there.
	a.pushNowPlayingState(ps)
	if a.mpris == nil {
		return
	}
	a.mpris.UpdateState(mprisStateFor(ps, a.GetLocalVolume()))
}

// pushNowPlayingState translates the latest Spotify playback snapshot into
// the macOS Now Playing surface. No-op when disabled (non-darwin, or setup
// failed). Mirrors pushMPRISState's translation.
func (a *App) pushNowPlayingState(ps *types.PlaybackState) {
	np := a.nowplaying.Load()
	if np == nil {
		return
	}
	if ps == nil {
		np.Update(nowplaying.State{Status: nowplaying.StatusStopped})
		return
	}
	st := nowplaying.State{
		Status:         nowplaying.StatusPaused,
		DurationMicros: 0,
		PositionMicros: int64(ps.ProgressMs) * 1000,
	}
	if ps.IsPlaying {
		st.Status = nowplaying.StatusPlaying
	}
	if ps.Item != nil {
		artists := make([]string, 0, len(ps.Item.Artists))
		for _, ar := range ps.Item.Artists {
			artists = append(artists, ar.Name)
		}
		st.Title = ps.Item.Name
		st.Album = ps.Item.Album.Name
		st.Artist = strings.Join(artists, ", ")
		st.DurationMicros = int64(ps.Item.DurationMs) * 1000
		if imgs := ps.Item.Album.Images; len(imgs) > 0 {
			st.ArtURL = imgs[0].URL
		}
	}
	np.Update(st)
}

// pushMPRISFromLocal updates MPRIS PlaybackStatus immediately on local
// FFI player events so media-key UIs reflect the change without waiting
// for the next 2s poll. Reuses the rest of lastState for metadata.
func (a *App) pushMPRISFromLocal(playing bool) {
	// Either media surface (MPRIS on linux, Now Playing on darwin) wants the
	// fast local update; pushMPRISState fans out to both.
	if a.mpris == nil && a.nowplaying.Load() == nil {
		return
	}
	a.mu.RLock()
	ps := a.lastState
	a.mu.RUnlock()
	if ps == nil {
		return
	}
	// Clone shallow so we don't mutate the shared snapshot.
	updated := *ps
	updated.IsPlaying = playing
	a.pushMPRISState(&updated)
}

// togglePlayback is the MPRIS PlayPause receiver. Uses lastState as the
// authoritative current play status (FFI events update it within ~50ms).
func (a *App) togglePlayback() error {
	a.mu.RLock()
	playing := a.lastState != nil && a.lastState.IsPlaying
	a.mu.RUnlock()
	if playing {
		return a.Pause()
	}
	return a.Resume()
}

// runQuietBackground invokes a transport method off the main goroutine.
// Errors are logged but not surfaced — MPRIS clients don't expect rich
// error UX and the user's next emitLoop tick will reconcile anyway.
func (a *App) runQuietBackground(fn func() error) {
	if err := fn(); err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) {
			log.Printf("mpris: transport: %v", err)
		}
	}
}

// loopStatusToRepeat maps MPRIS LoopStatus values to Spotify repeat
// states. MPRIS uses "None"/"Track"/"Playlist"; Spotify uses
// "off"/"track"/"context".
func loopStatusToRepeat(s string) string {
	switch s {
	case "Track":
		return "track"
	case "Playlist":
		return "context"
	default:
		return "off"
	}
}

// repeatToLoopStatus is the inverse — used when we push state outward.
func repeatToLoopStatus(s string) string {
	switch s {
	case "track":
		return "Track"
	case "context":
		return "Playlist"
	default:
		return "None"
	}
}

// === Wails-callable methods ===

// GetVersion returns the build version. Replaced by a build-time -ldflags
// injection once we wire up Taskfile build targets.
// version is the build version. Release builds override it via
// -ldflags "-X aria.fm/app.version=vX.Y.Z" (see scripts/package-linux.sh
// + CI). The dev default makes the self-updater treat any real release
// as newer.
var version = "0.0.0-dev"

func (a *App) GetVersion() string {
	return version
}

// GetAccountProfile returns the signed-in user's /v1/me profile for the
// Preferences Account tab (display name, email, plan, avatar).
func (a *App) GetAccountProfile() (*webapi.CurrentUser, error) {
	user, err := a.api.GetCurrentUser(a.ctx)
	if err == nil {
		a.cacheUserProfile(user)
	}
	return user, err
}

// CheckForUpdate queries the GitLab releases API for a newer version.
// Backs the Preferences ▸ About "Check for updates" button.
func (a *App) CheckForUpdate() (*updater.UpdateInfo, error) {
	return updater.CheckForUpdate(a.ctx, a.GetVersion())
}

// ApplyUpdate downloads the given release asset and applies it: on unix
// a swap over the running binary (effective next launch — the frontend
// prompts a restart), on windows a launched installer that takes over
// (the frontend says so; see UpdateInfo.Method).
func (a *App) ApplyUpdate(downloadURL string) error {
	_, err := updater.DownloadAndApply(a.ctx, downloadURL)
	if err != nil {
		log.Printf("aria: ApplyUpdate: %v", err)
	}
	return err
}

// IsManagedInstall reports whether the binary lives somewhere a package
// manager owns it — a system prefix, or a directory the user can't write
// to. The in-app self-updater is meaningless (and would fail) there:
// updates flow through pacman/apt/etc. The About tab uses this to swap
// the update controls for a "managed by your package manager" note.
func (a *App) IsManagedInstall() bool {
	// Windows installs (NSIS, perMachine under Program Files) fail the
	// write probe below, but no package manager owns them — the updater
	// re-runs the installer, which brings its own UAC elevation. The
	// exception is a Microsoft Store (MSIX) package: those live under
	// \WindowsApps\ and update through the Store.
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return false
		}
		return strings.Contains(strings.ToLower(exe), `\windowsapps\`)
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if strings.HasPrefix(exe, "/usr/") || strings.HasPrefix(exe, "/opt/") {
		return true
	}
	// Probe write access to the install dir — a non-writable location
	// can't be self-updated regardless of prefix.
	dir := filepath.Dir(exe)
	probe, err := os.CreateTemp(dir, ".aria-wtest-")
	if err != nil {
		return true
	}
	name := probe.Name()
	probe.Close()
	os.Remove(name)
	return false
}

// SetAutoCheckUpdates persists the auto-check-on-launch preference
// (Preferences ▸ General toggle).
func (a *App) SetAutoCheckUpdates(on bool) error {
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.AutoCheck = on
	})
}

// SetAutoplay persists whether Spotify keeps playing similar tracks once a
// context runs out — "" to follow the account, "off", or "on"
// (Preferences ▸ Playback, aria.fm-bq4w).
//
// librespot fixes the setting into its Session at build time, so this
// restarts the session to apply it. That is the same restart the audio-cache
// cap uses, and it resumes where playback was.
func (a *App) SetAutoplay(mode string) error {
	switch mode {
	case "", "off", "on":
	default:
		return fmt.Errorf("app: invalid autoplay mode %q", mode)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Playback.Autoplay = mode
	}); err != nil {
		return err
	}
	a.applyAutoplay(mode)
	return a.requestSessionRestart(false)
}

// SetNormalisation sets loudness normalisation — "" or "off" to leave the
// stream at unity, "auto", "album" or "track" (Preferences ▸ Playback,
// aria.fm-ny3l).
//
// Like autoplay, librespot fixes this into the player at session-build time,
// so it restarts the session to apply and resumes where playback was. Unlike
// autoplay there is no apply-now path at all: the value travels only as an
// argument to the FFI start call, so the restart IS the mechanism.
//
// Requires librespot-ffi >= 0.1.7. Against an older cdylib the argument does
// not exist; the pin is what guarantees it, not a runtime probe.
func (a *App) SetNormalisation(mode string) error {
	switch mode {
	case "", "off", "auto", "album", "track":
	default:
		return fmt.Errorf("app: invalid normalisation mode %q", mode)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Playback.Normalisation = mode
	}); err != nil {
		return err
	}
	return a.requestSessionRestart(false)
}

// applyAutoplay hands the preference to librespot. Called before a session
// starts (the value is read when the Session is built) and again on change,
// where it lands for the restart that follows.
func (a *App) applyAutoplay(mode string) {
	if a.librespot == nil {
		return
	}
	m := librespot.AutoplayAccount
	switch mode {
	case "off":
		m = librespot.AutoplayOff
	case "on":
		m = librespot.AutoplayOn
	}
	if err := a.librespot.SetAutoplay(m); err != nil {
		// An older pinned cdylib has no such export; the account's own
		// setting stands and there is nothing the user can do about it here.
		log.Printf("aria: autoplay preference not applied: %v", err)
	}
}

// SetHotkeyHints persists when the hotkey hint caps render — "always",
// "hold" (while Ctrl/⌘ is held), or "never" (Preferences ▸ General).
func (a *App) SetHotkeyHints(mode string) error {
	switch mode {
	case "always", "hold", "never":
	default:
		return fmt.Errorf("app: invalid hotkey hints mode %q", mode)
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.UI.HotkeyHints = mode
	})
}

// === What's New (aria.fm-7lx1) ===

// GetWhatsNew returns the user-facing release notes authored for the
// running version, or nil when none exist (including 0.0.0-dev builds).
// This is the on-demand path — Preferences shows it regardless of the
// auto-show toggle or whether the modal was already dismissed.
func (a *App) GetWhatsNew() *whatsnew.Notes {
	return whatsnew.For(a.GetVersion())
}

// PendingWhatsNew returns the notes to auto-show on this launch, or nil
// when the modal should stay silent: auto-show disabled, no notes
// authored for this version, or this version already seen. A fresh
// install (settings.json created this run) seeds last_seen_version here
// so the modal never greets a first run — the seed happens regardless
// of the toggle, so enabling it later doesn't surface a stale release.
func (a *App) PendingWhatsNew() *whatsnew.Notes {
	if a.settings == nil {
		return nil
	}
	v := a.GetVersion()
	if a.settings.CreatedFresh() {
		_ = a.settings.Update(func(s *settings.Settings) {
			s.Update.LastSeenVersion = v
		})
		return nil
	}
	s := a.settings.Get()
	if !s.Update.WhatsNewAutoShow || s.Update.LastSeenVersion == v {
		return nil
	}
	return whatsnew.For(v)
}

// DismissWhatsNew records the running version as seen so the auto-show
// modal fires once per version.
func (a *App) DismissWhatsNew() error {
	if a.settings == nil {
		return nil
	}
	v := a.GetVersion()
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.LastSeenVersion = v
	})
}

// SetWhatsNewAutoShow persists the auto-popup preference (Preferences ▸
// General toggle).
func (a *App) SetWhatsNewAutoShow(on bool) error {
	if a.settings == nil {
		return nil
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.WhatsNewAutoShow = on
	})
}

// autoCheckUpdates runs a one-shot update check on launch when the
// preference is on, emitting update:available so the UI can surface an
// unobtrusive notice. Fire-and-forget; failures are logged only.
func (a *App) autoCheckUpdates() {
	if !a.settings.Get().Update.AutoCheck {
		return
	}
	// Package-manager installs update through the package manager; an
	// in-app nudge the user can't act on would just be noise.
	if a.IsManagedInstall() {
		return
	}
	info, err := updater.CheckForUpdate(a.ctx, a.GetVersion())
	if err != nil {
		log.Printf("aria: auto update check: %v", err)
		return
	}
	switch {
	case info.Available:
		log.Printf("aria: update available: %s", info.Version)
		a.emitEvent("update:available", info)
	case info.Status == updater.StatusNoAsset:
		// No toast: there is nothing the user can act on at launch. But the
		// log has to distinguish this from being current, because those
		// reading the same was the whole cost of aria.fm-dsvh.
		log.Printf("aria: update %s exists but no asset applies to this install — "+
			"self-update cannot proceed here", info.Version)
	}
}

// SignIn drives the full OAuth PKCE flow. Blocks on the browser handshake;
// frontend awaits the returned promise. Safe to call when already signed
// in (replaces the token). On success, kicks off the librespot playback
// session in the background so Aria becomes the active Connect device
// without any further user gesture.
func (a *App) SignIn() error {
	log.Printf("aria: SignIn invoked from frontend")
	if err := a.auth.SignIn(a.ctx); err != nil {
		log.Printf("aria: SignIn failed: %v", err)
		return err
	}
	log.Printf("aria: SignIn succeeded (web api grant)")

	// Second consent, for the librespot grant. Sequential, not parallel:
	// both flows bind a loopback port and drive the same browser, and two
	// Spotify consent tabs racing each other is a good way to have the
	// user approve one and lose the other. The Web API grant goes first so
	// a user who abandons the second screen still has a working library —
	// they just have no playback device, which is exactly the state the
	// connection banner already knows how to describe.
	if err := a.sessionAuth.SignIn(a.ctx); err != nil {
		log.Printf("aria: SignIn failed (librespot grant): %v", err)
		return err
	}
	log.Printf("aria: SignIn succeeded (librespot grant)")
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

	// Migration path: an install that signed in before the split has the
	// Web API grant and no librespot grant. Collect it now rather than
	// failing the session — the browser consent is the only way to get it,
	// and the alternative is a device that silently never appears.
	// TODO(ux): the frontend should own this prompt; an unannounced tab is
	// a poor substitute for a "finish connecting" affordance.
	if !a.sessionAuth.IsSignedIn() {
		log.Printf("aria: startSession: no librespot grant yet — opening consent")
		if err := a.sessionAuth.SignIn(a.ctx); err != nil {
			log.Printf("aria: startSession: librespot grant sign-in failed: %v", err)
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent("connect:revoked", "aria.fm needs one more Spotify permission to play audio — please sign in again.")
			return
		}
	}

	// The librespot grant, NOT the Web API one — spclient 403s the latter.
	token, err := a.sessionAuth.GetAccessToken(a.ctx)
	if err != nil {
		if errors.Is(err, auth.ErrRefreshTokenRevoked) {
			// Dead refresh token — retrying/reconnecting can't recover it.
			// Clear it and prompt a fresh sign-in instead of looping.
			log.Printf("aria: startSession: refresh token revoked — signing out for re-auth")
			_ = a.auth.SignOut()
			_ = a.sessionAuth.SignOut()
			a.resetReconnect()
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent("connect:revoked", "Your Spotify session expired — please sign in again.")
			return
		}
		// Transient (5xx / 429 / network — postToken already retried). Let
		// the reconnect backoff handle it; the ConnectionBanner conveys the
		// reconnecting/disconnected state, so no alarming toast for a blip.
		log.Printf("aria: startSession: get access token: %v", err)
		a.scheduleReconnect()
		return
	}
	if token == "" {
		// Defence in depth behind the auth guards (aria.fm-9est): a blank
		// grant handed to spirc authenticates as nobody and the session
		// fails in a way that reads like a network blip.
		log.Printf("aria: startSession: empty librespot access token")
		a.scheduleReconnect()
		return
	}

	// Pre-flight account gate (aria.fm-i31, aria.fm-089). Runs before
	// librespot because a Free account makes the FFI abort the whole
	// process — an uncatchable crash — so a free account must never reach
	// StartWithToken. /v1/me needs only the OAuth token and returns both
	// the block signals: a 403 "not registered" (unallowlisted dev-app
	// user) and the `product` field (free vs premium). Cached per session
	// so reconnects skip the round-trip; cleared on sign-out.
	a.mu.Lock()
	verified := a.accountVerified
	a.mu.Unlock()
	if !verified {
		if state, ok := a.preflightAccount(); !ok {
			// Terminal: explain and stop. No reconnect — neither state
			// recovers by retrying.
			a.resetReconnect()
			a.setSessionState(state, 0, 0)
			return
		}
		a.mu.Lock()
		a.accountVerified = true
		a.mu.Unlock()
	}

	// Seed the autoplay preference before connecting: librespot reads it
	// when it builds the Session, so setting it afterwards would not take
	// until the session after this one (aria.fm-bq4w).
	//
	// Nil-guarded like every other settings read in this file. A nil store is
	// a supported state — cmd/aria-server logs "preferences will not persist"
	// and carries on — and this call site was the one that would have
	// panicked on that machine, on the first reconnect. Found by driving the
	// reconnect lifecycle from a test (aria.fm-ymmw).
	a.applyAutoplay(a.autoplayPreference())

	if err := a.librespot.StartWithToken(connectDeviceName(), token, a.cacheRoot,
		a.audioCacheLimit(), a.normalisationPreference()); err != nil {
		log.Printf("aria: startSession: %v", err)
		if errors.Is(err, librespot.ErrAlreadyRunning) {
			// A session is already live (e.g. SignIn called again while
			// connected). It won't re-emit SESSION_CONNECTED, so reflect
			// the connected state now instead of leaving the banner stuck
			// at "connecting". If it later drops, the PLAYBACK_ENDED path
			// drives the reconnect.
			a.setSessionState(SessionConnected, 0, 0)
			return
		}
		// Reconnect quietly — the banner shows the state.
		a.scheduleReconnect()
	}
}

// preflightAccount checks the account can actually use aria before
// librespot is started. Returns (Connecting, true) to proceed, or a
// terminal state + false to stop. Transient errors (network / 5xx / 429)
// proceed optimistically — a flaky /v1/me shouldn't wall a valid user out
// of playback; if the account is genuinely free, StartWithToken's abort is
// the backstop, and a real 403 recurs on the next reconnect's check.
func (a *App) preflightAccount() (SessionLifecycle, bool) {
	me, err := a.api.GetCurrentUser(a.ctx)
	if err != nil {
		var apiErr *webapi.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 403 &&
			strings.Contains(strings.ToLower(apiErr.Message), "not registered") {
			log.Printf("aria: preflight: account not registered for this Spotify app")
			return SessionNotRegistered, false
		}
		// Any other error (network, 5xx, 429, unexpected): don't block.
		log.Printf("aria: preflight: /v1/me check inconclusive, proceeding: %v", err)
		return SessionConnecting, true
	}
	a.cacheUserProfile(me)
	if !strings.EqualFold(me.Product, "premium") {
		log.Printf("aria: preflight: account product=%q — aria requires premium", me.Product)
		return SessionPremiumRequired, false
	}
	return SessionConnecting, true
}

// SignOut clears the persisted refresh token from the OS keyring. Sets the
// signingOut sentinel so the next EventPlaybackEnded (which fires when the
// librespot session winds down) doesn't kick a reconnect.
func (a *App) SignOut() error {
	a.mu.Lock()
	a.signingOut = true
	a.mu.Unlock()

	// Tear down the live Connect session so a later sign-in starts a
	// fresh spirc_task. Without this the session keeps running and the
	// next SignIn's StartWithToken returns ErrAlreadyRunning, leaving the
	// lifecycle stuck at "connecting" (a still-connected session never
	// re-emits SESSION_CONNECTED). The EventPlaybackEnded this triggers
	// won't kick a reconnect: scheduleReconnect early-returns once the
	// token is cleared just below.
	if a.librespot != nil {
		if err := a.librespot.Stop(); err != nil {
			log.Printf("aria: SignOut: librespot.Stop: %v", err)
		}
	}

	err := a.auth.SignOut()
	if serr := a.sessionAuth.SignOut(); serr != nil && err == nil {
		err = serr
	}
	a.resetReconnect()
	a.setSessionState(SessionIdle, 0, 0)
	a.mu.Lock()
	a.signingOut = false
	a.spotifyUserID = ""      // forget the cached ID so a different user signing in re-fetches
	a.accountVerified = false // re-run the pre-flight gate for the next account
	a.spotifyUserCountry = ""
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
func (a *App) requestSessionRestart(withClear bool) error {
	if a.librespot == nil {
		return nil
	}
	if !a.hasLiveSession() {
		// Nothing to restart; the new cap (or cleared cache) takes
		// effect on the next sign-in / RetryConnect.
		return nil
	}
	// Refuse to START a teardown that is already known to hang.
	//
	// Run 4 of aria.fm-a8t: the network was blackholed, then Apply was
	// pressed 45s in. librespot.Stop() stopped the player — CallbackSink::stop
	// and player:paused are both in the log — and then spirc_task never
	// completed. 175 seconds later there was still no connect:ended, no
	// session:state and nothing on screen. A teardown needs the access point
	// as much as a bring-up does, so during an outage this is a control that
	// returns HTTP 200 and then does nothing, forever, without saying so.
	//
	// This does not rescue a teardown already in flight — that is spirc
	// blocking inside the FFI and belongs to aria.fm-l4h5. It stops the app
	// walking into it, which is the half the user can actually see, and it is
	// AGENTS.md standing constraint 5 applied to the same signal that made
	// the outage visible in the first place.
	if a.GetReachState().State == ReachLost {
		return errors.New("can't reach Spotify right now — the session can't be restarted until the connection is back")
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
		return err
	}
	return nil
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
	a.mu.RLock()
	var frozenPlay *webapi.PlayOptions
	if needsRestart(a.playbackFrozen, a.playerStopped, a.stoppedURI, a.lastState) {
		opts := resumeOptions(a.lastState.Item.URI, a.lastState.ProgressMs, a.lastState.Context)
		frozenPlay = &opts
	}
	a.mu.RUnlock()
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

// getSpotifyUserID returns the cached user ID, fetching from /v1/me on
// first call. Thread-safe (RWMutex on the App lock).
func (a *App) getSpotifyUserID() (string, error) {
	a.mu.RLock()
	id := a.spotifyUserID
	a.mu.RUnlock()
	if id != "" {
		return id, nil
	}
	if err := a.fetchAndCacheUser(); err != nil {
		return "", err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.spotifyUserID, nil
}

// getSpotifyUserCountry returns the cached ISO 3166-1 alpha-2 market
// code, fetching /v1/me on first call. Required by GetArtistTopTracks.
func (a *App) getSpotifyUserCountry() (string, error) {
	a.mu.RLock()
	c := a.spotifyUserCountry
	a.mu.RUnlock()
	if c != "" {
		return c, nil
	}
	if err := a.fetchAndCacheUser(); err != nil {
		return "", err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.spotifyUserCountry, nil
}

func (a *App) fetchAndCacheUser() error {
	user, err := a.api.GetCurrentUser(a.ctx)
	if err != nil {
		return fmt.Errorf("app: fetch user profile: %w", err)
	}
	a.cacheUserProfile(user)
	return nil
}

// cacheUserProfile stores the user ID and market country off an already-
// fetched /v1/me response. Startup fetches /v1/me twice (preflightAccount
// and the launch-time GetAccountProfile) — feeding those results here means
// the first GetArtistTopTracks/GetArtistAlbums of the process doesn't pay
// its own serial /v1/me round trip inside the fetch gating the artist page.
func (a *App) cacheUserProfile(user *webapi.CurrentUser) {
	if user == nil || user.ID == "" {
		return
	}
	a.mu.Lock()
	a.spotifyUserID = user.ID
	a.spotifyUserCountry = user.Country
	a.mu.Unlock()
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

// Radio queue-management tuning. The initial batch fills the Spotify queue
// on start; the poll loop tops it back up toward radioRefillTo once the
// upcoming queue falls below radioLowWater, so playback never runs dry.
const (
	radioInitialBatch = 50
	radioLowWater     = 8
	radioRefillTo     = 25

	// stationViewTracks is how many rows the station page shows. Separate
	// from radioInitialBatch because that one sizes a play/queue payload
	// and this one only sizes a list — conflating them capped the page at
	// 50 for no reason on the display side.
	//
	// 100 is what a station reliably yields today: walking the
	// continuation on several seeds gives 100 unique tracks (two pages of
	// 50, zero repeats) and then 404s on the page-3 `radio-router` URL —
	// see cmd/autoplay-session-probe -n. Raise this once that page-3
	// fetch is fixed; Take just returns fewer if a station is shorter.
	stationViewTracks = 100
)

// StartRadio begins an endless radio station seeded by seedURI
// (spotify:track|artist|album|playlist:ID). It resolves the station through
// librespot's autoplay engine and plays the first batch on Aria's device;
// pollPlayback then keeps the queue topped up. A bare track with no station
// falls back to its primary artist's radio (see internal/radio.Open).
//
// Returns radio.ErrNoStation when the seed has no station,
// librespot.ErrAutoplayUnsupported against a cdylib older than 0.1.3, and
// webapi.ErrNoActiveDevice when Aria isn't a playable device.
func (a *App) StartRadio(seedURI string) error {
	defer a.reconcilePlayback()
	if a.librespot == nil {
		return librespot.ErrAutoplayUnsupported
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}

	station, err := radio.Open(a.radioBackend(), seedURI)
	if err != nil {
		return err
	}
	first, err := station.Take(radioInitialBatch)
	if err != nil {
		return err
	}
	if len(first) == 0 {
		return radio.ErrNoStation
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: first, DeviceID: id}); err != nil {
		return err
	}

	a.mu.Lock()
	a.radioStation = station
	a.radioSeed = station.Seed
	a.mu.Unlock()
	// A fresh StartRadio resolve is ordered differently from any cached
	// snapshot the page might hold — drop them so revisiting the station
	// re-resolves instead of showing a stale list. PlayStation doesn't do
	// this: it plays the displayed snapshot, so the cache stays in sync.
	a.stationCache.clear()
	a.emitEvent("radio:started", station.Seed)
	return nil
}

// GetStation resolves a radio station for seedURI and returns a browsable
// snapshot — the effective seed (after any track→artist fallback), a display
// name, and the first batch of hydrated tracks. Unlike StartRadio it does
// not play anything; it backs the "Go to radio" page. Because the station is
// endless and dynamic, this is a point-in-time view, not a stable playlist.
//
// The snapshot is cached per seed: a fresh resolve can order tracks
// differently, and the frontend wants the page to look the same every time
// it is opened (the currently-playing row is highlighted in place, not
// hoisted to the top). Caching also makes the "jump back to radio" path a
// pure map hit instead of a resolve + continuation walk + track hydration.
// The cache is dropped when a station starts via StartRadio, whose resolve
// order differs from any cached snapshot (aria.fm-q5bs).
func (a *App) GetStation(seedURI string) (*types.StationView, error) {
	if a.librespot == nil {
		return nil, librespot.ErrAutoplayUnsupported
	}
	if v := a.stationCache.get(seedURI); v != nil {
		return v, nil
	}

	station, err := radio.Open(a.radioBackend(), seedURI)
	if err != nil {
		return nil, err
	}
	uris, err := station.Take(stationViewTracks)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(uris))
	for _, u := range uris {
		ids = append(ids, u[strings.LastIndex(u, ":")+1:])
	}
	tracks, err := a.api.GetTracks(a.ctx, ids)
	if err != nil {
		return nil, err
	}
	name, image := a.stationMeta(station.Seed)
	view := &types.StationView{
		Seed:     station.Seed,
		Name:     name,
		ImageURL: image,
		Tracks:   tracks,
	}
	a.stationCache.put(seedURI, view)
	return view, nil
}

// stationMeta resolves the seed entity's display name and hero artwork in a
// single lookup: artist portrait for artist seeds, album cover for track /
// album seeds, playlist cover for playlist seeds. Name is "<entity> Radio"
// (falling back to "Radio"); ImageURL is "" when the entity has no art, so
// the page shows its icon placeholder.
func (a *App) stationMeta(seedURI string) (name, imageURL string) {
	parts := strings.Split(seedURI, ":")
	if len(parts) < 3 {
		return "Radio", ""
	}
	kind, id := parts[1], parts[2]
	switch kind {
	case "track":
		if t, err := a.api.GetTrack(a.ctx, id); err == nil {
			name = t.Name
			imageURL = firstImage(t.Album.Images)
		}
	case "artist":
		if ar, err := a.api.GetArtist(a.ctx, id); err == nil {
			name = ar.Name
			imageURL = firstImage(ar.Images)
		}
	case "album":
		if al, err := a.api.GetAlbum(a.ctx, id); err == nil {
			name = al.Name
			imageURL = firstImage(al.Images)
		}
	case "playlist":
		if pl, err := a.api.GetPlaylist(a.ctx, id); err == nil {
			name = pl.Name
			imageURL = firstImage(pl.Images)
		}
	}
	if name == "" {
		return "Radio", imageURL
	}
	return name + " Radio", imageURL
}

// firstImage returns the URL of the first (largest, per Spotify's ordering)
// image, or "" when the slice is empty.
func firstImage(imgs []types.Image) string {
	if len(imgs) == 0 {
		return ""
	}
	return imgs[0].URL
}

// PlayStation plays a station's displayed snapshot in the exact order shown
// (trackURIs, from GetStation) and continues it endlessly. Unlike StartRadio
// — which resolves a fresh station whose order differs from any snapshot the
// user is looking at — this guarantees playback matches the list on screen.
// The continuation station is opened separately and told to Exclude the
// already-queued tracks so it never repeats them.
func (a *App) PlayStation(seedURI string, trackURIs []string) error {
	defer a.reconcilePlayback()
	a.clearRadio()
	a.clearUserQueued()
	if a.librespot == nil {
		return librespot.ErrAutoplayUnsupported
	}
	if len(trackURIs) == 0 {
		return radio.ErrNoStation
	}
	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		return webapi.ErrNoActiveDevice
	}
	// The page shows more rows than we hand to play in one call: the uris
	// array has an undocumented ceiling, and 50 is the size this has always
	// shipped with. Rows past the cut aren't lost — they're still station
	// tracks, so the continuation below serves them in order once the
	// played batch drains.
	play := trackURIs
	if len(play) > radioInitialBatch {
		play = play[:radioInitialBatch]
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: play, DeviceID: id}); err != nil {
		return err
	}
	a.mu.Lock()
	a.radioSeed = seedURI
	a.mu.Unlock()
	// Best-effort endless continuation: if the station can't be reopened,
	// the snapshot still plays through — it just won't auto-extend.
	// Exclude only what's actually queued, so the untaken tail of the
	// displayed list stays available to the continuation.
	if station, err := radio.Open(a.radioBackend(), seedURI); err == nil {
		station.Exclude(play)
		a.mu.Lock()
		a.radioStation = station
		a.mu.Unlock()
	}
	a.emitEvent("radio:started", seedURI)
	return nil
}

// ActiveRadioSeed returns the seed URI of the currently-playing radio
// station, or "" when none is active. A freshly-loaded frontend calls this
// to restore the RADIO indicator without waiting for a new radio:started
// event (which only fires when a station is started, not on page load).
func (a *App) ActiveRadioSeed() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.radioSeed
}

// clearRadio ends any active radio session (idempotent).
func (a *App) clearRadio() {
	a.mu.Lock()
	had := a.radioStation != nil || a.radioSeed != ""
	a.radioStation = nil
	a.radioSeed = ""
	a.mu.Unlock()
	if had {
		a.emitEvent("radio:stopped", nil)
	}
}

// maybeExtendRadio tops up the Spotify queue from the active station when it
// runs low. Called from pollPlayback (once Aria is confirmed the active
// device), so it only issues Web API calls while radio is actually playing
// here. No-op when no station is active.
func (a *App) maybeExtendRadio() {
	a.mu.RLock()
	station := a.radioStation
	a.mu.RUnlock()
	if station == nil {
		return
	}

	q, err := a.api.GetQueue(a.ctx)
	if err != nil || q == nil {
		return
	}
	if len(q.Queue) >= radioLowWater {
		return // still plenty queued
	}

	need := radioRefillTo - len(q.Queue)
	uris, err := station.Take(need)
	if errors.Is(err, radio.ErrExhausted) {
		a.clearRadio()
		return
	}
	if err != nil {
		log.Printf("radio: extend failed: %v", err)
		return
	}
	id := a.deviceID()
	for _, u := range uris {
		if err := a.api.AddToQueue(a.ctx, u, id); err != nil {
			log.Printf("radio: AddToQueue(%s): %v", u, err)
			return // back off; retry on the next poll
		}
	}
}

// radioBackend adapts the live session + Web API client to radio.Backend.
func (a *App) radioBackend() radio.Backend { return radioBackend{a} }

type radioBackend struct{ a *App }

func (b radioBackend) GetAutoplayContext(seedURI string) ([]byte, error) {
	raw, err := b.a.librespot.GetAutoplayContext(seedURI)
	if errors.Is(err, librespot.ErrNoStation) {
		return nil, radio.ErrNoStation
	}
	return raw, err
}

func (b radioBackend) AuthedGet(pageURL string) ([]byte, error) {
	return b.a.librespot.AuthedGet(pageURL)
}

func (b radioBackend) PrimaryArtistURI(trackURI string) (string, error) {
	id := trackURI[strings.LastIndex(trackURI, ":")+1:]
	t, err := b.a.api.GetTrack(b.a.ctx, id)
	if err != nil {
		return "", err
	}
	if len(t.Artists) == 0 || t.Artists[0].ID == "" {
		return "", radio.ErrNoStation
	}
	return "spotify:artist:" + t.Artists[0].ID, nil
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
// LOCAL ONLY. The Spotify-cloud-side volume is pinned to 100% on every
// session bring-up (see pinSpotifyVolume) so the source PCM arrives at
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
// stream Aria receives is full-amplitude. Called on every session bring-up
// (EventSessionConnected) so changes from other clients can't doubly
// attenuate our local device volume. Fire-and-forget; logged on failure.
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

// GetSavedTracks returns one page of the user's Liked Songs.
func (a *App) GetSavedTracks(limit, offset int) (*types.SavedTracksPage, error) {
	return a.api.GetSavedTracks(a.ctx, limit, offset)
}

// GetSavedTracksAll returns the user's entire Liked Songs list in one call,
// fetched concurrently. Backs the Library filter, which matches against the
// whole collection locally.
func (a *App) GetSavedTracksAll() ([]types.SavedTrack, error) {
	return a.api.GetSavedTracksAll(a.ctx)
}

// GetMyPlaylistsAll returns the user's entire playlist list in one call.
// The backend fetches the pages concurrently rather than the frontend
// chaining one page per bridge round-trip.
func (a *App) GetMyPlaylistsAll() ([]types.Playlist, error) {
	return a.api.GetMyPlaylistsAll(a.ctx)
}

// GetSavedAlbumsAll returns the user's entire saved-albums library (Library
// Albums tab) in one call, fetched concurrently.
func (a *App) GetSavedAlbumsAll() ([]types.Album, error) {
	return a.api.GetSavedAlbumsAll(a.ctx)
}

// GetFollowedArtistsAll returns the user's entire followed-artists list
// (Library Artists tab) in one call. /v1/me/following is cursor-paginated,
// so the backend walks it sequentially (it can't be fanned out) — the win
// here is collapsing N bridge round-trips into one.
func (a *App) GetFollowedArtistsAll() ([]types.Artist, error) {
	return a.api.GetFollowedArtistsAll(a.ctx)
}

// GetCurrentUserID returns the signed-in user's Spotify ID (cached after
// the first /v1/me fetch). The frontend uses it to decide whether a
// playlist is owned by the user — owned playlists get edit/delete and
// hide the save toggle.
func (a *App) GetCurrentUserID() (string, error) {
	return a.getSpotifyUserID()
}

// AddTracksToPlaylist appends track URIs to a playlist. Backs the
// right-click "Add to playlist" submenu.
func (a *App) AddTracksToPlaylist(playlistID string, uris []string) error {
	return a.api.AddTracksToPlaylist(a.ctx, playlistID, uris)
}

// CreatePlaylist creates a private playlist owned by the signed-in user
// and returns it. Used by the "+ New playlist" action in the add-to-
// playlist submenu.
func (a *App) CreatePlaylist(name, description string) (*types.Playlist, error) {
	uid, err := a.getSpotifyUserID()
	if err != nil {
		return nil, err
	}
	return a.api.CreatePlaylist(a.ctx, uid, name, description, false)
}

// ChangePlaylistDetails updates name/description/public on a playlist
// the user owns. Backs the Edit details modal.
func (a *App) ChangePlaylistDetails(playlistID, name, description string, public bool) error {
	return a.api.ChangePlaylistDetails(a.ctx, playlistID, name, description, public)
}

// GetPlaylist returns full playlist metadata + the first page of tracks.
// Spotify inlines up to ~100; longer playlists need GetPlaylistTracks
// calls for the rest.
func (a *App) GetPlaylist(id string) (*types.Playlist, error) {
	return a.api.GetPlaylist(a.ctx, id)
}

// GetPlaylistTracksAll returns every playlist track from offset up to total
// in a single call. The backend fetches the remaining pages concurrently
// instead of the frontend chaining one page per bridge round-trip. total is
// the caller's known Playlist.Tracks.Total.
func (a *App) GetPlaylistTracksAll(id string, offset, total int) ([]types.PlaylistTrack, error) {
	return a.api.GetPlaylistTracksAll(a.ctx, id, offset, total)
}

// === Library / saved-state mutations (M2.X right-click context menus) ===
//
// Each CheckSavedX returns a parallel []bool aligned to the input ids.
// Save/Remove and Follow/Unfollow have no return value beyond error.
// Per-call caps (50 tracks/artists, 20 albums, 5 playlist-follow check)
// are enforced one layer down in the webapi client; callers chunk.

// CheckSavedTracks reports, for each track id, whether it's in Liked Songs.
func (a *App) CheckSavedTracks(ids []string) ([]bool, error) {
	return a.api.CheckSavedTracks(a.ctx, ids)
}

// SaveTracks adds the given tracks to Liked Songs.
func (a *App) SaveTracks(ids []string) error {
	return a.api.SaveTracks(a.ctx, ids)
}

// RemoveSavedTracks removes the given tracks from Liked Songs.
func (a *App) RemoveSavedTracks(ids []string) error {
	return a.api.RemoveSavedTracks(a.ctx, ids)
}

// CheckSavedAlbums reports, for each album id, whether it's in the
// user's saved albums.
func (a *App) CheckSavedAlbums(ids []string) ([]bool, error) {
	return a.api.CheckSavedAlbums(a.ctx, ids)
}

// SaveAlbums adds the given albums to the user's library.
func (a *App) SaveAlbums(ids []string) error {
	return a.api.SaveAlbums(a.ctx, ids)
}

// RemoveSavedAlbums removes the given albums from the user's library.
func (a *App) RemoveSavedAlbums(ids []string) error {
	return a.api.RemoveSavedAlbums(a.ctx, ids)
}

// CheckFollowingArtists reports whether the signed-in user follows each
// of the given artists.
func (a *App) CheckFollowingArtists(ids []string) ([]bool, error) {
	return a.api.CheckFollowingArtists(a.ctx, ids)
}

// FollowArtists adds the given artists to the user's followed list.
func (a *App) FollowArtists(ids []string) error {
	return a.api.FollowArtists(a.ctx, ids)
}

// UnfollowArtists removes the given artists from the user's followed list.
func (a *App) UnfollowArtists(ids []string) error {
	return a.api.UnfollowArtists(a.ctx, ids)
}

// CheckSavedPlaylist reports whether the signed-in user follows (i.e.
// has saved) the given playlist. Resolves the current user id locally
// so the frontend doesn't have to thread it through.
func (a *App) CheckSavedPlaylist(playlistID string) (bool, error) {
	uid, err := a.getSpotifyUserID()
	if err != nil {
		return false, err
	}
	out, err := a.api.CheckUsersFollowPlaylist(a.ctx, playlistID, []string{uid})
	if err != nil {
		return false, err
	}
	if len(out) == 0 {
		return false, nil
	}
	return out[0], nil
}

// FollowPlaylist saves a playlist to the user's library. The follow is
// private (matches the desktop client's default "Add to library").
func (a *App) FollowPlaylist(playlistID string) error {
	return a.api.FollowPlaylist(a.ctx, playlistID, false)
}

// UnfollowPlaylist removes a playlist from the user's library. For
// playlists the user owns, this is also Spotify's mechanism for
// deleting the playlist outright.
func (a *App) UnfollowPlaylist(playlistID string) error {
	return a.api.UnfollowPlaylist(a.ctx, playlistID)
}

// GetAlbum returns full album metadata + the first page of tracks. Spotify
// inlines up to ~50; longer albums need GetAlbumTracks calls for the rest.
func (a *App) GetAlbum(id string) (*types.Album, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("albums", id); ok {
			var al types.Album
			if json.Unmarshal([]byte(data), &al) == nil {
				return &al, nil
			}
		}
	}
	al, err := a.api.GetAlbum(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if al != nil {
		a.cacheEntity("albums", al.ID, al.Name, al)
	}
	return al, nil
}

// GetAlbumTracksAll returns every album track from offset to the end in a
// single call. The backend fetches the parent album once (deduped) and the
// remaining pages concurrently — replacing the old per-page call that
// re-fetched the whole album header on every page.
func (a *App) GetAlbumTracksAll(id string, offset int) ([]types.Track, error) {
	return a.api.GetAlbumTracksAll(a.ctx, id, offset)
}

// GetArtist returns full artist metadata (images, followers, genres,
// popularity).
func (a *App) GetArtist(id string) (*types.Artist, error) {
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artists", id); ok {
			var ar types.Artist
			if json.Unmarshal([]byte(data), &ar) == nil {
				return &ar, nil
			}
		}
	}
	ar, err := a.api.GetArtist(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if ar != nil {
		a.cacheEntity("artists", ar.ID, ar.Name, ar)
	}
	return ar, nil
}

// GetArtistMonthlyListeners and GetArtistRelated live in overview.go —
// both ride the single pathfinder queryArtistOverview flight.

// GetArtists batches up to 50 artists into a single Spotify call —
// what the frontend warm-queue uses to keep eager TrackRow prefetching
// under Spotify's per-app rate limit.
func (a *App) GetArtists(ids []string) ([]types.Artist, error) {
	if a.metaStore == nil {
		return a.api.GetArtists(a.ctx, ids)
	}
	cached, _ := a.metaStore.GetEntities("artists", ids)
	fetched := map[string]types.Artist{}
	var miss []string
	for _, id := range ids {
		if _, ok := cached[id]; !ok {
			miss = append(miss, id)
		}
	}
	if len(miss) > 0 {
		got, err := a.api.GetArtists(a.ctx, miss)
		if err != nil {
			return nil, err
		}
		for i := range got {
			a.cacheEntity("artists", got[i].ID, got[i].Name, got[i])
			fetched[got[i].ID] = got[i]
		}
	}
	out := make([]types.Artist, 0, len(ids))
	for _, id := range ids {
		if data, ok := cached[id]; ok {
			var ar types.Artist
			if json.Unmarshal([]byte(data), &ar) == nil {
				out = append(out, ar)
				continue
			}
		}
		if ar, ok := fetched[id]; ok {
			out = append(out, ar)
		}
	}
	return out, nil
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

// GetAlbums batches up to 20 albums (Spotify's per-call cap on this
// endpoint).
func (a *App) GetAlbums(ids []string) ([]types.Album, error) {
	if a.metaStore == nil {
		return a.api.GetAlbums(a.ctx, ids)
	}
	cached, _ := a.metaStore.GetEntities("albums", ids)
	fetched := map[string]types.Album{}
	var miss []string
	for _, id := range ids {
		if _, ok := cached[id]; !ok {
			miss = append(miss, id)
		}
	}
	if len(miss) > 0 {
		got, err := a.api.GetAlbums(a.ctx, miss)
		if err != nil {
			return nil, err
		}
		for i := range got {
			a.cacheEntity("albums", got[i].ID, got[i].Name, got[i])
			fetched[got[i].ID] = got[i]
		}
	}
	out := make([]types.Album, 0, len(ids))
	for _, id := range ids {
		if data, ok := cached[id]; ok {
			var al types.Album
			if json.Unmarshal([]byte(data), &al) == nil {
				out = append(out, al)
				continue
			}
		}
		if al, ok := fetched[id]; ok {
			out = append(out, al)
		}
	}
	return out, nil
}

// cacheEntity marshals v and upserts it into the local metadata cache
// (best-effort; nil-store-safe). Failures are non-fatal — the live API result
// is still returned to the caller.
func (a *App) cacheEntity(kind, id, name string, v any) {
	if a.metaStore == nil || id == "" {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := a.metaStore.PutEntity(kind, id, name, string(data)); err != nil {
		log.Printf("aria: cache %s %s: %v", kind, id, err)
	}
}

// GetArtistTopTracks returns the artist's top ~10 tracks in the
// signed-in user's market. Country is looked up lazily on first call.
func (a *App) GetArtistTopTracks(id string) ([]types.Track, error) {
	market, err := a.getSpotifyUserCountry()
	if err != nil {
		return nil, err
	}
	return a.api.GetArtistTopTracks(a.ctx, id, market)
}

// GetArtistAlbums returns one page of the artist's releases. includeGroups
// is a comma-separated subset of {album,single,appears_on,compilation};
// empty means all four. The page is scoped to the user's market: without
// it Spotify returns per-market duplicate releases that burn the 50-item
// window and silently truncate real releases past it. Best-effort — an
// unresolvable market still returns a valid (noisier) page.
func (a *App) GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error) {
	market, err := a.getSpotifyUserCountry()
	if err != nil {
		market = ""
	}
	return a.api.GetArtistAlbums(a.ctx, id, includeGroups, limit, offset, market)
}

// Search queries Spotify's catalog. kinds is a subset of
// {"track","album","artist","playlist"}; empty means all four.
func (a *App) Search(query string, kinds []string, limit, offset int) (*types.SearchResults, error) {
	return a.api.Search(a.ctx, query, kinds, limit, offset)
}

// GetQueue returns the now-playing track plus the upcoming queue, or nil
// if there is no active playback context and nothing is parked.
//
// Parked adds (see pendingQueue) are appended after whatever Spotify holds:
// they were added later and go out in that order on flush, so the panel shows
// the same sequence that will actually play.
func (a *App) GetQueue() (*types.Queue, error) {
	a.mu.RLock()
	retired := a.queueRetired
	a.mu.RUnlock()
	// A finished list is not a queue, whatever Spotify still says about it.
	// Parked adds made since then are, so they still come through.
	if retired {
		return a.withCounts(a.withPending(nil)), nil
	}
	q, err := a.api.GetQueue(a.ctx)
	if err != nil {
		return nil, err
	}
	return a.withCounts(a.withPending(q)), nil
}

// withPending appends the parked queue to a Spotify snapshot, synthesising
// one when Spotify has no session to report.
func (a *App) withPending(q *types.Queue) *types.Queue {
	a.mu.RLock()
	pending := append([]types.Track(nil), a.pendingQueue...)
	a.mu.RUnlock()
	if len(pending) == 0 {
		return q
	}
	if q == nil {
		q = &types.Queue{}
	}
	q.Queue = append(q.Queue, pending...)
	return q
}

// withCounts stamps the "beyond what you started" total onto a snapshot
// before it leaves the app.
func (a *App) withCounts(q *types.Queue) *types.Queue {
	if q == nil {
		return nil
	}
	q.Queued = a.countQueued(q)
	return q
}

// AddToQueue appends a track URI to the aria.fm queue. URI shape:
// "spotify:track:<id>" or "spotify:episode:<id>".
//
// With no live session the add can't go to Spotify — it would be accepted and
// discarded — so it is parked locally until one exists (aria.fm-bq4w).
//
// Restored after 4f6c4b4 removed it alongside parkQueueAdd while introducing
// the hand-queued counters this now feeds; the frontend never stopped calling
// POST /api/AddToQueue (aria.fm-2kfk).
func (a *App) AddToQueue(uri string) error {
	a.mu.RLock()
	live := a.cloudActive
	a.mu.RUnlock()
	if live {
		if err := a.api.AddToQueue(a.ctx, uri, a.deviceID()); err != nil {
			return err
		}
		a.mu.Lock()
		a.queueRetired = false
		a.noteUserQueuedLocked(uri)
		a.mu.Unlock()
		// Nothing else would tell the UI. queue:state is emitted on a track
		// change, and the panel reads once when it opens — so an add made
		// with the panel already open left it reporting "Queue is empty"
		// over a queue that had just grown.
		a.refreshQueueSoon()
		return nil
	}
	return a.parkQueueAdd(uri)
}

// refreshQueueSoon re-reads the queue twice, shortly after a write. Spotify's
// queue endpoint is eventually consistent with a POST to it — an immediate
// read often still shows the pre-add queue — so one read covers the fast
// case and the second covers the slow one. Both are cheap and idempotent.
func (a *App) refreshQueueSoon() {
	go func() {
		// The last read lands past any settle window, so a queue that is
		// legitimately empty — you played its final row — still gets told.
		for _, d := range []time.Duration{250 * time.Millisecond, 1200 * time.Millisecond, 2 * time.Second} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
			}
			a.refreshQueue()
		}
	}()
}

// parkQueueAdd holds a URI until a playback session exists. The track's
// metadata is fetched now so the panel shows a real row instead of a URI, and
// queue:state goes out immediately: an add has to be visible the moment it
// happens, or it reads as the silent drop this replaces.
func (a *App) parkQueueAdd(uri string) error {
	id := strings.TrimPrefix(uri, "spotify:track:")
	if id == "" || strings.ContainsRune(id, ':') {
		// Episodes have no metadata path here and no page to queue from
		// yet; say so rather than parking something the panel can't draw.
		return fmt.Errorf("app: can't queue %q with nothing playing — start a track first", uri)
	}
	t, err := a.api.GetTrack(a.ctx, id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.pendingQueue = append(a.pendingQueue, *t)
	n := len(a.pendingQueue)
	a.queueRetired = false
	// A parked add is a hand-queued track too — withPending appends it to the
	// snapshot, so the badge should count it there.
	a.noteUserQueuedLocked(uri)
	a.mu.Unlock()
	log.Printf("AddToQueue: nothing playing — parked %q (%d waiting)", t.Name, n)
	a.refreshQueue()
	return nil
}

// noteUserQueuedLocked records a deliberate add. Caller holds mu.
func (a *App) noteUserQueuedLocked(uri string) {
	if a.userQueued == nil {
		a.userQueued = make(map[string]int)
	}
	a.userQueued[uri]++
}

// clearUserQueued forgets the hand-queued tracks, for when a new context
// replaces the playback they were queued onto.
func (a *App) clearUserQueued() {
	a.mu.Lock()
	a.userQueued = nil
	a.mu.Unlock()
}

// countQueued reports how many upcoming tracks the user queued by hand.
//
// Autoplay picks are deliberately NOT counted, however many of them Spotify
// lines up: the badge answers "what did I put there", and a number that
// climbs on its own is chrome the user can't act on. Whether autoplay runs at
// all is a setting now (aria.fm-bq4w).
func (a *App) countQueued(q *types.Queue) int {
	return a.countUserQueued(q)
}

// countUserQueued reports how many entries of q were queued by hand, and
// prunes the record to what is still there — a hand-queued track that has
// played is no longer waiting, and the queue is the only thing that can tell
// us it went.
func (a *App) countUserQueued(q *types.Queue) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.userQueued) == 0 || q == nil {
		return 0
	}
	remaining := make(map[string]int, len(a.userQueued))
	for uri, n := range a.userQueued {
		remaining[uri] = n
	}
	still := make(map[string]int, len(a.userQueued))
	count := 0
	for _, t := range q.Queue {
		if remaining[t.URI] > 0 {
			remaining[t.URI]--
			still[t.URI]++
			count++
		}
	}
	a.userQueued = still
	return count
}

// queueSettling reports whether a playback switch is still in flight, during
// which an empty queue from Spotify means "not yet", not "nothing".
func (a *App) queueSettling(q *types.Queue) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !time.Now().Before(a.queueSettleUntil) {
		return false
	}
	// The switch landed: whatever the queue says now is real.
	if q != nil && q.CurrentlyPlaying != nil &&
		q.CurrentlyPlaying.URI == a.queueSettleTarget {
		return false
	}
	return true
}

// replayAfterNext answers what an unmoved item means once a 404'd Next has
// been recovered. Normally it means the skip was dropped and re-issuing it is
// right. But a Next off the END of a list also leaves the item where it was —
// there was nothing to move to — and replaying there restarts the track that
// just finished. The local player having stopped in the meantime is what
// tells the two apart (aria.fm-bq4w).
func (a *App) replayAfterNext() replayDecision {
	a.mu.RLock()
	stopped := a.playerStopped
	a.mu.RUnlock()
	if stopped {
		return replayUnsure
	}
	return replayNow
}

// autoplayWanted reports whether a finished context should carry on with
// Spotify's own picks. Empty means the account decides, which for all but a
// handful of people means yes — so only an explicit "off" stops.
func (a *App) autoplayWanted() bool {
	return a.settings.Get().Playback.Autoplay != "off"
}

// continueWithAutoplay picks up where a track list ran out, playing the
// tracks Spotify had already lined up behind it.
//
// It plays that queue rather than resolving a fresh station, because the
// queue is what the user was looking at: the panel had 19 rows in it, and a
// new resolve returns a different 19 in a different order. What plays after
// Next has to be what the panel said was next.
//
// The station is opened afterwards only to keep the music going once that
// list drains, excluding what already played so it never repeats — the same
// shape PlayStation uses for a displayed snapshot.
func (a *App) continueWithAutoplay() {
	a.mu.RLock()
	seed := a.stoppedURI
	if a.lastState != nil && a.lastState.Context != nil && a.lastState.Context.URI != "" {
		seed = a.lastState.Context.URI
	}
	a.mu.RUnlock()

	// Read Spotify's own queue directly: App.GetQueue merges parked adds and
	// honours retirement, neither of which belongs in a decision about what
	// to play next.
	var play []string
	if q, err := a.api.GetQueue(a.ctx); err == nil && q != nil {
		for _, t := range q.Queue {
			play = append(play, t.URI)
		}
	}
	if len(play) > radioInitialBatch {
		play = play[:radioInitialBatch]
	}

	// Nothing was lined up — no autoplay preview to inherit — so resolve a
	// station from the context that just ended and start there instead.
	if len(play) == 0 {
		if seed == "" {
			a.endList()
			return
		}
		station, err := radio.Open(a.radioBackend(), seed)
		if err != nil {
			log.Printf("autoplay: no station for %s: %v", seed, err)
			a.endList()
			return
		}
		first, err := station.Take(radioInitialBatch)
		if err != nil || len(first) == 0 {
			log.Printf("autoplay: station for %s yielded nothing: %v", seed, err)
			a.endList()
			return
		}
		play = first
	}

	id := a.waitForDevice(2 * time.Second)
	if id == "" {
		a.endList()
		return
	}
	if err := a.playWithRetry(webapi.PlayOptions{URIs: play, DeviceID: id}); err != nil {
		log.Printf("autoplay: %v", err)
		a.endList()
		return
	}
	log.Printf("autoplay: continuing with %d tracks Spotify had queued (seed %s)", len(play), seed)

	// Deliberately NOT registering a station here.
	//
	// A registered station keeps the queue topped up by pushing tracks into
	// Spotify's USER queue (see maybeExtendRadio), and those outrank context
	// tracks and survive a context change — there is no clear-queue endpoint.
	// The leftovers then hijack whatever the user plays next: start a
	// 199-track album afterwards and its own tracks sit behind them
	// (aria.fm-bq4w).
	//
	// Nothing is lost by leaving it off. When this batch runs out the list
	// ends the same way it just did, and autoplay continues again from there
	// — the same path, one batch at a time, injecting nothing.
}

// endList is what happens when nothing follows: the bar goes to its idle
// strip, the queue retires, and the panel closes itself.
func (a *App) endList() {
	a.mu.Lock()
	a.listEnded = true
	a.queueRetired = true
	a.userQueued = nil
	a.mu.Unlock()
	a.blankPlayback()
	a.refreshQueue()
}

// noteAdvance marks playback as having been asked to move on.
func (a *App) noteAdvance() {
	a.mu.Lock()
	a.advanceAt = time.Now()
	a.mu.Unlock()
}

// listRanOut reports whether a stop arrived on the heels of an advance —
// a Next, or a track ending — which is what running off the end of a track
// list looks like. Everything else is the silent stop of aria.fm-2ve, where
// the snapshot is worth keeping and restarting.
func (a *App) listRanOut() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.advanceAt.IsZero() && time.Since(a.advanceAt) < 5*time.Second
}

// contextForQueueRow returns the context a queue row can be played inside —
// the album or playlist already playing — or "" when the row is something the
// user queued by hand, which belongs to no context.
func (a *App) contextForQueueRow(uri string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.userQueued[uri] > 0 {
		return ""
	}
	for _, t := range a.pendingQueue {
		if t.URI == uri {
			return ""
		}
	}
	if a.lastState == nil || a.lastState.Context == nil {
		return ""
	}
	return a.lastState.Context.URI
}

// setPlayerStopped records whether the local player is stopped (nothing
// loaded) as opposed to paused (a track loaded and holding position).
func (a *App) setPlayerStopped(v bool) {
	a.mu.Lock()
	a.playerStopped = v
	if v {
		if a.lastState != nil && a.lastState.Item != nil {
			a.stoppedURI = a.lastState.Item.URI
		}
	} else {
		a.stoppedURI = ""
		// Something is loaded again, so a queue can exist again — and the
		// cloud is worth listening to again.
		a.queueRetired = false
		a.listEnded = false
	}
	a.mu.Unlock()
}

// needsRestart reports whether a resume has to re-issue playback rather than
// un-pause. Both inputs mean the same thing to the user — the bar shows a
// track and the play button is right there — and the same thing to spirc:
// nothing is loaded, so resume is a no-op with an error in the log.
//
// frozen is the silent-stop case (aria.fm-2ve); stopped is the local player
// running off the end of its track list, which survives the freeze being
// cleared by the next real cloud snapshot (aria.fm-bq4w).
func needsRestart(frozen, stopped bool, stoppedURI string, st *types.PlaybackState) bool {
	if st == nil || st.Item == nil {
		return false
	}
	if frozen {
		return true
	}
	// Only the track we actually stopped on. After an exhausted list the
	// cloud names the list's FIRST track instead, and restarting that replays
	// the entire queue the user just listened through.
	return stopped && stoppedURI != "" && st.Item.URI == stoppedURI
}

// queueExhausted reports the shape the cloud takes when a track list runs
// out: the local player stopped, and Spotify answers with its cursor reset to
// some other track in the list, paused at zero. It reads like something is
// loaded and ready to resume; nothing is. Showing it leaves a phantom track
// in the bar (aria.fm-bq4w).
func queueExhausted(stopped bool, stoppedURI string, ps *types.PlaybackState) bool {
	if !stopped || stoppedURI == "" || ps == nil || ps.Item == nil {
		return false
	}
	// Deliberately ignores is_playing and progress. Right after a list runs
	// out the cloud reports its reset track as PLAYING for a poll or two
	// before settling to paused-at-zero; believing that let one refresh
	// through, and the whole finished queue flashed back into the panel on
	// its way out. The local player is stopped — nothing is playing here,
	// whatever the cloud says about it.
	return ps.Item.URI != stoppedURI
}

// PlayQueueAt starts playback from a track in the queue: that one first, and
// everything the queue held behind it after it (aria.fm-bq4w).
//
// Spotify has no "skip to queue position" endpoint, so this doesn't move a
// cursor through the queue — it starts a new playback whose track list IS the
// queue from that point on. Items ahead of the clicked one are dropped, which
// is what "start here" means when you point at a row.
func (a *App) PlayQueueAt(uri string) error {
	log.Printf("PlayQueueAt: %s", uri)
	q, err := a.GetQueue()
	if err != nil {
		return err
	}
	idx := -1
	if q != nil {
		for i, t := range q.Queue {
			if t.URI == uri {
				idx = i
				break
			}
		}
	}
	// Gone from the queue between render and click (it played, or another
	// device drained it): the row still names a track, so play that.
	if idx < 0 {
		return a.Play(types.PlayRequest{URIs: []string{uri}})
	}

	tail := q.Queue[idx:]
	// Spotify caps a uris list at 100; the rest of a longer queue is
	// unreachable this way, and cutting it here beats a 400 from the API.
	if len(tail) > 100 {
		tail = tail[:100]
	}
	uris := make([]string, 0, len(tail))
	for _, t := range tail {
		uris = append(uris, t.URI)
	}

	// A row that belongs to what's already playing — the rest of an album,
	// a playlist — is played AS that context, offset to this track. Playing
	// it as a bare uri list would cut the context off at whatever the queue
	// endpoint happened to show (20 rows of a 199-track album), and the
	// album would end there (aria.fm-bq4w).
	//
	// Hand-queued and parked adds are not in any context, so they keep the
	// list form. So does a failed context play: Spotify rejects an offset it
	// can't find in the context, and the list still works.
	contextURI := a.contextForQueueRow(uri)

	// Everything parked is either in this list or ahead of it, so nothing
	// stays parked either way — the queue the user pointed at IS the
	// playback now.
	a.mu.Lock()
	a.pendingQueue = nil
	a.queueRetired = false
	a.userQueued = nil // this list IS the playback now, not a queue on top of it
	a.mu.Unlock()

	// Hold the panel on its current snapshot until Spotify catches up: for a
	// beat after this the queue endpoint answers empty, and publishing that
	// blanks Now playing and Next up before both flash back.
	a.mu.Lock()
	a.queueSettleUntil = time.Now().Add(3 * time.Second)
	a.queueSettleTarget = uri
	a.mu.Unlock()

	if contextURI != "" {
		err := a.Play(types.PlayRequest{ContextURI: contextURI, OffsetURI: uri})
		if err == nil {
			a.refreshQueueSoon()
			return nil
		}
		log.Printf("PlayQueueAt: context play failed (%v) — falling back to the queue list", err)
	}
	if err := a.Play(types.PlayRequest{URIs: uris}); err != nil {
		return err
	}
	a.refreshQueueSoon()
	return nil
}

// flushPendingQueue replays parked adds into Spotify's queue now that a
// session exists, in the order they were added. Each POST that lands is
// dropped from the parked list, so a failure part-way leaves the remainder
// parked for the next attempt rather than losing it.
func (a *App) flushPendingQueue() {
	a.mu.Lock()
	if a.flushing || len(a.pendingQueue) == 0 {
		a.mu.Unlock()
		return
	}
	a.flushing = true
	pending := append([]types.Track(nil), a.pendingQueue...)
	a.mu.Unlock()

	device := a.deviceID()
	sent := 0
	for _, t := range pending {
		if err := a.api.AddToQueue(a.ctx, t.URI, device); err != nil {
			log.Printf("flushPendingQueue: %v (%d of %d sent)", err, sent, len(pending))
			break
		}
		sent++
	}

	a.dropSentPending(sent)

	if sent > 0 {
		log.Printf("flushPendingQueue: sent %d parked track(s) to Spotify", sent)
		a.refreshQueue()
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

// dropSentPending removes the first sent parked tracks and releases the flush
// guard. Adds that arrived mid-flush are at the tail, so dropping a prefix
// keeps them rather than losing them to a snapshot taken before they landed.
func (a *App) dropSentPending(sent int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sent >= len(a.pendingQueue) {
		a.pendingQueue = nil
	} else {
		a.pendingQueue = a.pendingQueue[sent:]
	}
	a.flushing = false
}

// refreshQueue fetches the live queue and emits queue:state. Silent on
// the not-signed-in / no-active-device paths since those are normal idle
// states, not errors.
func (a *App) refreshQueue() {
	q, err := a.GetQueue()
	if err != nil {
		if !errors.Is(err, webapi.ErrNoActiveDevice) && !errors.Is(err, auth.ErrNotSignedIn) {
			log.Printf("refreshQueue: %v", err)
		}
		// No device is the normal idle state, and it's exactly when parked
		// adds are the only queue there is — emit those rather than leaving
		// the panel on its last snapshot.
		if pending := a.withCounts(a.withPending(nil)); pending != nil {
			a.emitEvent("queue:state", pending)
		}
		return
	}
	if a.queueSettling(q) && (q == nil || len(q.Queue) == 0) {
		return // mid-switch emptiness; the next read has the real answer
	}
	a.emitEvent("queue:state", q)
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

// resolveAriaDeviceID polls /v1/me/player/devices after librespot
// connects, finds the connectDeviceName device, and caches its ID. Subsequent
// Play / Pause / etc. calls target that ID explicitly. The bring-up
// race where /play returns NO_ACTIVE_DEVICE before Spotify promotes
// Aria active is handled by playWithRetry — eager TransferPlayback was
// tried and rejected: librespot 0.8 still logs an ERROR-level spirc 400
// "transfer-without-context", and Transfer(play=false) clobbers a
// resumed-from-previous-session track. See aria.fm-o6k.
func (a *App) resolveAriaDeviceID() {
	const (
		attempts = 10
		delay    = 300 * time.Millisecond
	)
	if id := a.pollAriaDevice(a.ctx, a.api, attempts, delay, nil); id != "" {
		log.Printf("resolveAriaDeviceID: cached %q (%s)", connectDeviceName(), id)
		return
	}
	log.Printf("resolveAriaDeviceID: device %q not found after %d attempts", connectDeviceName(), attempts)
}

// awaitAriaDevice is the recovery probe behind every device-scoped
// transport call's ErrDeviceNotFound handling: poll /devices until aria
// is registered again and hand back its id (the cache is refreshed as a
// side effect). Polling the registry instead of sleeping blind means the
// replay goes out the moment the device is back, not after a fixed delay.
//
// Budget: 8 × 500ms ≈ 4s of waiting, and only while the session is in a
// state the device can come back from. The captured dealer drop
// re-registered in ~2s, and librespot's dealer only retries immediately
// once — a failed reconnect waits RECONNECT_INTERVAL (10s) — so a device
// still unlisted at 4s is not coming back inside any wait a click can
// tolerate. When the lifecycle says the session is gone for good
// (deviceMayReturn) the poll stops before its first sleep, so a hopeless
// click fails as fast as the 404 itself. Worst case on top of the failed
// call: ~4s of polling plus one state probe and one replay when the
// session is live; nothing when it isn't (aria.fm-siet).
func (a *App) awaitAriaDevice(ctx context.Context) string {
	const (
		attempts = 8
		every    = 500 * time.Millisecond
	)
	id := a.pollAriaDevice(ctx, a.api, attempts, every, func() bool { return !a.deviceMayReturn() })
	if id == "" {
		log.Printf("awaitAriaDevice: %q not registered, giving up", connectDeviceName())
	}
	return id
}

// deviceMayReturn reports whether the session lifecycle leaves room for
// aria's Connect device to re-register on its own: a live session
// (dealer reconnects happen underneath connected), one still coming up,
// or one the backoff loop is bringing back. idle and disconnected need a
// user action first, and the account-check terminal states never
// recover — waiting on any of those only delays the failure.
func (a *App) deviceMayReturn() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	switch a.sessionState {
	case SessionConnecting, SessionConnected, SessionReconnecting:
		return true
	}
	return false
}

// currentItemURI is the item emitLoop last saw playing — the "before"
// snapshot skipWithRecovery compares against. "" when nothing is known.
func (a *App) currentItemURI() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lastTrackURI
}

// waitForDevice blocks until ariaDeviceID is cached or timeout elapses.
// resolveAriaDeviceID polls /devices every 300ms after connect:connected,
// so the cache typically lands within 300-900ms of session-connect. A 2s
// wait covers the click-before-cache case without making a missing device
// feel hung. Returns "" on timeout or context cancel.
func (a *App) waitForDevice(timeout time.Duration) string {
	if id := a.deviceID(); id != "" {
		return id
	}
	deadline := time.Now().Add(timeout)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return ""
		case <-tick.C:
			if id := a.deviceID(); id != "" {
				return id
			}
			if !time.Now().Before(deadline) {
				return ""
			}
		}
	}
}

// playWithRetry calls /play and recovers once from the two
// transient-device rejections: ErrNoActiveDevice (transfer Aria active,
// replay — the bring-up race, aria.fm-o6k) and ErrDeviceNotFound (wait
// for Aria to re-register, replay — the dealer-reconnect race,
// aria.fm-siet). Policy lives in playWithRecovery; this binds it to the
// live client and the /devices poll. Requires opts.DeviceID to be
// non-empty — callers must wait for the cache via waitForDevice first.
func (a *App) playWithRetry(opts webapi.PlayOptions) error {
	// Every play the app issues goes through here, so this is the one place
	// that can say who asked. Playback restarting on its own is a recurring
	// shape (aria.fm-bq4w) and guessing the caller from a PUT in the log
	// costs more than printing it does.
	log.Printf("play: issued by %s (uris=%d context=%q position=%d)",
		callerName(2), len(opts.URIs), opts.ContextURI, opts.PositionMs)
	// We are about to load something, so the local player is no longer
	// stopped. Clearing here rather than waiting for EventPlayerPlaying
	// closes the window where a poll lands between the request and the
	// event and reads the new track as an exhausted list (aria.fm-bq4w).
	a.setPlayerStopped(false)
	return playWithRecovery(a.ctx, a.api, opts, a.awaitAriaDevice)
}

// callerName names the function skip frames up the stack, trimmed to the
// method name. Used only for log lines about who started playback.
func callerName(skip int) string {
	pc, _, line, ok := runtime.Caller(skip)
	if !ok {
		return "unknown"
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return "unknown"
	}
	name := fn.Name()
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return fmt.Sprintf("%s:%d", name, line)
}

func (a *App) deviceID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ariaDeviceID
}

// localActive reports whether Aria's librespot session is the current
// active Connect device — i.e. whether local Spirc transport calls will
// actually do anything. Used to gate the FFI-first / Web-API-fallback
// branch in Pause/Resume/Seek/Next/Previous.
//
// The signal is derived from the most recent Web API GetPlaybackState
// snapshot (lastState). When emitLoop hasn't yet seen a state — fresh
// boot, before first 2s poll — localActive returns false and we route
// through the Web API, which is conservative and correct.
//
// When the user transfers playback to another device (phone, web player),
// emitLoop picks up the device-ID change within 2s and subsequent
// transport calls naturally route to Web API. The 2s window is tolerable
// — the Spirc call would silently no-op anyway, and the Web API call
// would already have been the only option in the old code path.
func (a *App) localActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.lastState == nil || a.ariaDeviceID == "" {
		return false
	}
	return a.lastState.Device.ID == a.ariaDeviceID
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
		log.Printf("aria: unknown librespot event type=%d payload=%s", eventType, payload)
		return
	}

	switch eventType {
	case librespot.EventInitialized:
	case librespot.EventSessionConnected:
		// Cache Aria's device_id so control endpoints can target it
		// explicitly. The first Play with device_id implicitly transfers
		// playback to Aria — no pre-emptive PUT /v1/me/player needed (and
		// avoids the spurious 400 librespot::spirc would emit when handed
		// a transfer-without-context).
		go a.resolveAriaDeviceID()
		// Pin the Spotify-cloud-side volume to 100% so any per-device
		// volume the cloud remembers doesn't doubly attenuate our local
		// device volume. Fire-and-forget; the local device volume is the
		// only user-facing knob.
		go a.pinSpotifyVolume()
		a.resetReconnect()
		a.setSessionState(SessionConnected, 0, 0)
		// If we have a pre-disconnect snapshot, resume from where the
		// user left off. The aggressive librespot read-ahead means the
		// track's encrypted chunks are already on disk; the new session
		// only needs to fetch a fresh audio key (no PCM round-trip),
		// then the decoder reads from cache.
		go a.resumeAfterReconnect()
	case librespot.EventCredentialsReceived:
	case librespot.EventPlaybackStarted:
	case librespot.EventPlayerPaused:
		// A pause means a track is still loaded — the opposite of stopped.
		a.setPlayerStopped(false)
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
		a.scheduleReconnect()
	}
	log.Printf("librespot event: %s payload=%s", name, payload)
	a.emitEvent(name, payload)
}

// resumeSnapshot holds the playback state to restore after a session
// reconnect. Captured on first scheduleReconnect (so the snapshot
// reflects the moment of disconnect, not a stale state from later
// failed retries). The aggressive read-ahead in librespot-ffi means
// the audio chunks for trackURI are typically already on disk by the
// time playback was interrupted, so the resume is effectively
// instant.
type resumeSnapshot struct {
	trackURI   string
	positionMs int
	wasPlaying bool
	context    *types.PlaybackContext
}

// resumeOptions builds the Play body that restarts a track after an
// interruption (session reconnect, frozen stop). With an offsettable
// context we restart IN context so next/previous keep walking the
// original list; artist contexts reject offsets and a nil context has
// nothing to offset into — both fall back to a bare single-track play.
func resumeOptions(trackURI string, positionMs int, pc *types.PlaybackContext) webapi.PlayOptions {
	if pc != nil && pc.URI != "" &&
		(pc.Type == "album" || pc.Type == "playlist" || pc.Type == "collection") {
		return webapi.PlayOptions{
			ContextURI: pc.URI,
			Offset:     &webapi.PlayOffset{URI: trackURI},
			PositionMs: positionMs,
		}
	}
	return webapi.PlayOptions{URIs: []string{trackURI}, PositionMs: positionMs}
}

// resumeAfterReconnect consumes a pending resumeSnapshot (if any) by
// re-issuing Play to Spotify with the saved track + position. Called
// from EventSessionConnected. Waits briefly for the device ID to land
// so the play targets Aria specifically — without this gate the play
// would either fail (no active device yet) or trigger an unwanted
// transfer prompt.
func (a *App) resumeAfterReconnect() {
	a.mu.Lock()
	snap := a.resumeOnReconnect
	a.resumeOnReconnect = nil
	a.mu.Unlock()
	if snap == nil || !snap.wasPlaying || snap.trackURI == "" {
		return
	}
	if id := a.waitForDevice(3 * time.Second); id == "" {
		log.Printf("aria: resume after reconnect: no active device after 3s, skipping")
		return
	}
	opts := resumeOptions(snap.trackURI, snap.positionMs, snap.context)
	opts.DeviceID = a.deviceID()
	if err := a.api.Play(a.ctx, opts); err != nil {
		log.Printf("aria: resume after reconnect: %v", err)
		return
	}
	log.Printf("aria: resume after reconnect: %s @ %dms", snap.trackURI, snap.positionMs)
}

// === session lifecycle helpers ===

// setSessionState mutates sessionState and broadcasts session:state to
// the frontend. attempt + nextRetryInMs are populated for reconnecting.
func (a *App) setSessionState(state SessionLifecycle, attempt int, nextRetryInMs int64) {
	a.mu.Lock()
	a.sessionState = state
	a.mu.Unlock()
	a.emitEvent("session:state", SessionStatePayload{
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
		// The same clear, on the path taken when a session was live. A
		// "Clear cache" that emptied different things depending on whether
		// music happened to be playing would be worse than one that emptied
		// too little (aria.fm-5eld).
		a.clearNonAudioCaches()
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
	// Snapshot playback at the first detected drop only — subsequent
	// retries within the same disconnect would overwrite with a stale
	// progress value. resumeOnReconnect is cleared on a successful
	// connect, so a fresh disconnect always re-captures.
	if attempt == 0 && a.resumeOnReconnect == nil && a.lastState != nil &&
		a.lastState.Item != nil {
		a.resumeOnReconnect = &resumeSnapshot{
			trackURI:   a.lastState.Item.URI,
			positionMs: a.lastState.ProgressMs,
			wasPlaying: a.lastState.IsPlaying,
			context:    a.lastState.Context,
		}
	}
	a.mu.Unlock()

	delay, keepTrying := reconnectDelay(attempt)
	if !keepTrying {
		a.setSessionState(SessionDisconnected, attempt, 0)
		return
	}
	a.setSessionState(SessionReconnecting, attempt+1, delay.Milliseconds())
	log.Printf("aria: reconnect attempt %d/%d in %s", attempt+1, len(reconnectBackoff), delay)

	go func() {
		select {
		case <-a.ctx.Done():
			return
		case <-a.after(delay):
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

// --- Parametric EQ (aria.fm-q47y) ---
//
// The EQ is a 10-band RBJ peaking-biquad cascade on the local s16le
// write path (internal/audio/eq). LOCAL ONLY, like SetVolume: it shapes
// PCM heading to oto and has no Spotify-side meaning.

// GetEQPresets returns the canonical preset list (Go owns the data; the
// frontend renders whatever this returns).
func (a *App) GetEQPresets() []eq.Preset {
	return eq.Presets()
}

// GetEQBands returns the band center frequencies (Hz) for slider labels.
func (a *App) GetEQBands() []float64 {
	return eq.BandFrequencies[:]
}

// SetEQ persists and immediately applies an EQ configuration. preset is
// display metadata ("flat"/"rock"/…/"custom") — the DSP runs off gains
// only. Gains are clamped to ±eq.MaxGainDB by the filter itself; a short
// gains slice leaves trailing bands flat. enabled=false bypasses the
// cascade entirely (bit-identical passthrough).
func (a *App) SetEQ(enabled bool, preset string, gains []float64) error {
	if preset == "" {
		preset = "custom"
	}
	next := settings.EQSettings{Enabled: enabled, Preset: preset, Gains: gains}
	a.applyEQ(next)
	if a.settings == nil {
		return nil
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.Audio.EQ = next
	})
}

// applyEQ pushes a settings EQ config into the live audio path. Disabled
// pushes flat gains (full bypass) so stale curves never linger.
func (a *App) applyEQ(cfg settings.EQSettings) {
	if a.audio == nil {
		return
	}
	if !cfg.Enabled {
		a.audio.SetEQ(nil)
		return
	}
	a.audio.SetEQ(cfg.Gains)
}
