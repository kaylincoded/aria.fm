package librespot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// Event-type tags. Must match the LRS_EVENT_* constants in
// librespot-ffi/src/events.rs — keep these two lists in sync.
// scripts/check-librespot-events.sh relates the two lists against the
// version pinned in librespot-ffi.version, because nothing else can: a tag
// the Rust side emits and this list never declares arrives as "unknown", and
// the unknown branch is where a credential blob once got printed to the log
// (aria.fm-d15g).
const (
	EventInitialized = 1
	// Tags 2 and 4 were ZEROCONF_STARTED / STOPPED in the old speaker-mode
	// scaffold and are the same thing again since ffi 0.1.6: mDNS discovery,
	// so the phone's Spotify app can hand this device a session
	// (aria.fm-xzbk.3). Aria does not call lrs_discovery_start yet — they are
	// bound so that the day it does, the events have somewhere to land.
	EventDiscoveryStarted    = 2
	EventCredentialsReceived = 3
	EventDiscoveryStopped    = 4
	EventSessionConnected    = 5
	EventPlaybackStarted     = 6
	EventPlaybackEnded       = 7
	EventPlayerPaused        = 8
	EventPlayerPlaying       = 9
	// Full PlayerEvent forwarding, ffi >= 0.1.2 (aria.fm-2ve): visibility
	// into stops, load failures, and session-level signals that previously
	// died in the Rust side's catch-all arm.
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
	// the log and off the wire.
	EventCredentialsStored = 16
	EventError             = 99
)

// FFI return codes. Match LRS_OK + LRS_ERR_* on the Rust side.
const (
	ffiOK                = 0
	ffiErrNotInitialized = 1
	ffiErrInvalidArg     = 2
	ffiErrInternal       = 3
	ffiErrAlreadyRunning = 4
	ffiErrNotFound       = 5
)

// raw holds the resolved fn pointers from the cdylib. Populated once at
// open(); all higher-level calls dispatch through these.
type raw struct {
	version               func() unsafe.Pointer
	init                  func() int32
	registerEventCallback func(uintptr)
	registerPCMCallback   func(uintptr)
	// The last three are the normalisation arguments added in librespot-ffi
	// 0.1.7, and the two f64 are the first non-integer arguments in this
	// surface. Resolving the symbol does not prove they arrive intact — a
	// wrong calling convention is a wrong value, not a missing symbol — so
	// cmd/ffi-smoke step 5 makes the real call against the real cdylib and
	// checks a NaN pregain is rejected.
	startWithToken func(name string, accessToken string, cacheDir string, audioCacheLimitBytes uint64, normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	// Same shape as startWithToken with a serialized librespot Credentials
	// object in the token's place (ffi >= 0.1.6).
	startWithCredentials func(name string, credentialsJSON string, cacheDir string, audioCacheLimitBytes uint64, normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	// Same three arguments as the start calls, applied to the RUNNING player
	// (librespot-ffi >= 0.1.8).
	setNormalisation func(normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	discoveryStart       func(name string) int32
	discoveryStop        func() int32
	stop                 func() int32
	setVolume            func(volume uint16) int32
	setAutoplay          func(mode int32) int32
	pause                func() int32
	play                 func() int32
	next                 func() int32
	prev                 func() int32
	seekMs               func(positionMs uint32) int32
	getLyrics            func(trackIDB62 string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	authedGet            func(url string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	getAutoplayContext   func(seedURI string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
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
	// newer aria still loads against an older pinned cdylib — the symbol just
	// stays nil and GetAutoplayContext reports it unsupported.
	optionalBind(&r.getAutoplayContext, handle, "lrs_get_autoplay_context")
	// Optional: present only in librespot-ffi >= 0.1.6. Absent on an older
	// pinned cdylib, where SetAutoplay reports it unsupported and the
	// account's own autoplay setting stands.
	optionalBind(&r.setAutoplay, handle, "lrs_set_autoplay")
	// Optional: present only in librespot-ffi >= 0.1.8 (aria.fm-oy56). Absent
	// on an older pinned cdylib, where SetNormalisation reports it unsupported
	// and the caller restarts the session to apply the change instead.
	optionalBind(&r.setNormalisation, handle, "lrs_set_normalisation")
	// Optional: present only in librespot-ffi >= 0.1.6 (aria.fm-xzbk.3).
	// Absent on an older pinned cdylib, where the stored-credential path
	// reports itself unsupported and sign-in falls back to the OAuth grant
	// it has always used.
	optionalBind(&r.startWithCredentials, handle, "lrs_start_with_credentials")
	optionalBind(&r.discoveryStart, handle, "lrs_discovery_start")
	optionalBind(&r.discoveryStop, handle, "lrs_discovery_stop")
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
