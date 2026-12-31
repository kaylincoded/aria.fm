package librespot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// Event-type tags. Must match the LRS_EVENT_* constants in
// librespot-ffi/src/events.rs; scripts/check-librespot-events.sh checks them
// against the pinned version. An undeclared tag arrives as "unknown", which
// is where a credential blob can leak into the log (aria.fm-d15g).
const (
	EventInitialized = 1
	// Tags 2 and 4 are mDNS discovery (ffi >= 0.1.6), so the phone's Spotify
	// app can hand this device a session (aria.fm-xzbk.3). Nothing calls
	// lrs_discovery_start yet; they are bound so the events have somewhere
	// to land.
	EventDiscoveryStarted    = 2
	EventCredentialsReceived = 3
	EventDiscoveryStopped    = 4
	EventSessionConnected    = 5
	EventPlaybackStarted     = 6
	EventPlaybackEnded       = 7
	EventPlayerPaused        = 8
	EventPlayerPlaying       = 9
	// Full PlayerEvent forwarding, ffi >= 0.1.2 (aria.fm-2ve): stops, load
	// failures, and session-level signals.
	EventPlayerStopped       = 10
	EventPlayerEndOfTrack    = 11
	EventPlayerUnavailable   = 12
	EventSessionDisconnected = 13
	EventPlayerTrackChanged  = 14
	EventPlayerOther         = 15
	// Reusable session credentials, emitted after every successful login
	// (ffi >= 0.1.6). The payload is a serialized librespot Credentials
	// object whose auth_data is a bearer-equivalent: it logs the account in
	// with no OAuth token at all. Treat it like a password — see
	// credentialBearing in app/librespot_events.go, which keeps it out of
	// the log and out of the event the UI receives.
	EventCredentialsStored = 16
	// EventAccountRefused: this account is given no audio keys, so the
	// player stopped (ffi >= 0.1.16, aria.fm-c7r6).
	EventAccountRefused = 17
	// Audio keys kept between sessions (ffi feat/remember-keys,
	// aria.fm-dpa4.9). EventKeyLearned carries a key in hex: it is handled
	// before anything is logged or emitted (app/audio_keys.go).
	EventKeyLearned   = 18
	EventKeyForgotten = 19
	EventError        = 99
)

// FFI return codes. Match LRS_OK + LRS_ERR_* on the Rust side.
const (
	ffiOK                = 0
	ffiErrNotInitialized = 1
	ffiErrInvalidArg     = 2
	ffiErrInternal       = 3
	ffiErrAlreadyRunning = 4
	ffiErrNotFound       = 5
	ffiErrAccountRefused = 6
)

// raw holds the resolved fn pointers from the cdylib. Populated once at
// open(); all higher-level calls dispatch through these.
type raw struct {
	version               func() unsafe.Pointer
	init                  func() int32
	registerEventCallback func(uintptr)
	registerPCMCallback   func(uintptr)
	// The last three are the normalization arguments (ffi >= 0.1.7). A wrong
	// calling convention for the f64s is a wrong value, not a missing symbol,
	// so cmd/ffi-smoke step 5 makes the real call and checks a NaN pregain is
	// rejected.
	startWithToken func(name string, accessToken string, cacheDir string, audioCacheLimitBytes uint64, normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	// Same shape as startWithToken with a serialized librespot Credentials
	// object in the token's place (ffi >= 0.1.6).
	startWithCredentials func(name string, credentialsJSON string, cacheDir string, audioCacheLimitBytes uint64, normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	// Same three arguments as the start calls, applied to the RUNNING player
	// (librespot-ffi >= 0.1.8).
	setNormalisation func(normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	discoveryStart   func(name string) int32
	discoveryStop    func() int32
	stop             func() int32
	setVolume        func(volume uint16) int32
	setAutoplay      func(mode int32) int32
	setHidden        func(hidden int32) int32
	pause            func() int32
	play             func() int32
	next             func() int32
	prev             func() int32
	seekMs           func(positionMs uint32) int32
	// Optional (the FFI library >= 0.1.12, aria.fm-4n0l.2): newline-separated
	// URIs, start index or -1, position in the start track.
	loadTracks func(uris string, startIndex int32, positionMs uint32) int32
	getLyrics  func(trackIDB62 string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	authedGet  func(url string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	// Optional (aria.fm-q0ea): any method, the answer's status, body and
	// Retry-After kept whatever the status.
	authedRequest func(method, url, headers string, body unsafe.Pointer, bodyLen uint64, outBuf unsafe.Pointer, outCap uint64, outLen, outStatus, outRetryAfter unsafe.Pointer) int32
	// Optional (ffi >= 0.1.16, aria.fm-c7r6): comma-separated track URIs.
	checkPlayback      func(uris string) int32
	playerCommand      func(device, command string) int32
	getAutoplayContext func(seedURI string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	// Optional (ffi >= 0.1.21, aria.fm-dpa4.8): 1 while the session waits
	// out a refused audio key, 0 otherwise, or an error code.
	audioKeyBackingOff func() int32
	upcomingTracks     func(outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	// Optional (aria.fm-dpa4.9): hands over kept audio keys.
	rememberKeys func(keys unsafe.Pointer, n uint64) int32
	// Optional (aria.fm-0hrx.9): the hand-queued tracks, one uid<TAB>uri a
	// line, and setting them, a uid or a uri a line.
	queuedTracks func(outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	setQueue     func(entries string) int32
	// registerPCMMarks is optional: where in the samples a track starts,
	// ends or jumps (aria.fm-0hrx.12).
	registerPCMMarks func(uintptr)
}

func bind(handle uintptr) *raw {
	r := &raw{}
	purego.RegisterLibFunc(&r.version, handle, "lrs_version")
	purego.RegisterLibFunc(&r.init, handle, "lrs_init")
	purego.RegisterLibFunc(&r.registerEventCallback, handle, "lrs_register_event_callback")
	purego.RegisterLibFunc(&r.registerPCMCallback, handle, "lrs_register_pcm_callback")
	purego.RegisterLibFunc(&r.startWithToken, handle, "lrs_start_with_token")
	purego.RegisterLibFunc(&r.stop, handle, "lrs_stop")
	purego.RegisterLibFunc(&r.setVolume, handle, "lrs_set_volume")
	purego.RegisterLibFunc(&r.pause, handle, "lrs_pause")
	purego.RegisterLibFunc(&r.play, handle, "lrs_play")
	purego.RegisterLibFunc(&r.next, handle, "lrs_next")
	purego.RegisterLibFunc(&r.prev, handle, "lrs_prev")
	purego.RegisterLibFunc(&r.seekMs, handle, "lrs_seek_ms")
	purego.RegisterLibFunc(&r.getLyrics, handle, "lrs_get_lyrics")
	purego.RegisterLibFunc(&r.authedGet, handle, "lrs_authed_get")
	// Optional: present only in librespot-ffi >= 0.1.3. Bound leniently so a
	// newer build still loads against an older pinned cdylib; the symbol stays
	// nil and GetAutoplayContext reports it unsupported.
	optionalBind(&r.getAutoplayContext, handle, "lrs_get_autoplay_context")
	// Optional: present only in librespot-ffi >= 0.1.6. Absent on an older
	// pinned cdylib, where SetAutoplay reports it unsupported and the
	// account's own autoplay setting stands.
	optionalBind(&r.setAutoplay, handle, "lrs_set_autoplay")
	// Optional: 0.1.17 (aria.fm-hlxw.5). Without it the device stays listed.
	optionalBind(&r.setHidden, handle, "lrs_set_hidden")
	// Optional: present only in librespot-ffi >= 0.1.8 (aria.fm-oy56). Absent
	// on an older pinned cdylib, where SetNormalisation reports it unsupported
	// and the caller restarts the session to apply the change instead.
	optionalBind(&r.setNormalisation, handle, "lrs_set_normalisation")
	// Optional: present only in librespot-ffi >= 0.1.6 (aria.fm-xzbk.3).
	// Absent, the stored-credential path reports itself unsupported and
	// sign-in falls back to the OAuth grant.
	optionalBind(&r.startWithCredentials, handle, "lrs_start_with_credentials")
	optionalBind(&r.discoveryStart, handle, "lrs_discovery_start")
	optionalBind(&r.discoveryStop, handle, "lrs_discovery_stop")
	// Optional: present only in the FFI library >= 0.1.12 (aria.fm-4n0l.2).
	// Absent, LoadTracks reports it unsupported and lists play through the
	// Web API, with its album replay on a refusal.
	optionalBind(&r.loadTracks, handle, "lrs_load_tracks")
	// Optional: ffi >= 0.1.16 (aria.fm-c7r6). Absent, CheckPlayback says it
	// can't tell, and the first song played finds out.
	optionalBind(&r.checkPlayback, handle, "lrs_check_playback")
	// Optional: ffi >= 0.1.18 (aria.fm-bgo2). Absent, a used-up quota refuses
	// the listener's commands too.
	optionalBind(&r.playerCommand, handle, "lrs_player_command")
	// Optional: ffi >= 0.1.21 (aria.fm-dpa4.8). Absent, a load waiting on a
	// refused key explains itself only once it has run long.
	optionalBind(&r.audioKeyBackingOff, handle, "lrs_audio_key_backing_off")
	// ffi >= 0.1.21: the tracks the player has ahead (aria.fm-dpa4.13).
	optionalBind(&r.upcomingTracks, handle, "lrs_upcoming_tracks")
	// Kept audio keys (aria.fm-dpa4.9). Absent, every key is asked for.
	optionalBind(&r.rememberKeys, handle, "lrs_remember_keys")
	// Queue editing (aria.fm-0hrx.9). Absent, the queue panel says the
	// queue cannot be changed here and draws no edit controls.
	optionalBind(&r.queuedTracks, handle, "lrs_queued_tracks")
	optionalBind(&r.setQueue, handle, "lrs_set_queue")
	optionalBind(&r.registerPCMMarks, handle, "lrs_register_pcm_mark_callback")
	// Signed requests with their status (aria.fm-q0ea). Absent, the reads
	// that need it stay on the Web API.
	optionalBind(&r.authedRequest, handle, "lrs_authed_request")
	return r
}

// optionalBind resolves a symbol that may be absent from older cdylibs.
// purego.RegisterLibFunc panics when the symbol is missing (on both the unix
// dlsym and the windows GetProcAddress paths); recover turns that into a
// nil fn pointer the caller guards on, instead of aborting open().
func optionalBind(fptr any, handle uintptr, name string) {
	defer func() { _ = recover() }()
	purego.RegisterLibFunc(fptr, handle, name)
}

func ffiErrorString(code int32) string {
	switch code {
	case ffiOK:
		return "ok"
	case ffiErrNotInitialized:
		return "ffi: not initialized"
	case ffiErrInvalidArg:
		return "ffi: invalid argument"
	case ffiErrInternal:
		return "ffi: internal error"
	case ffiErrAlreadyRunning:
		return "ffi: already running"
	case ffiErrNotFound:
		return "ffi: not found"
	default:
		return "ffi: unknown error code"
	}
}
