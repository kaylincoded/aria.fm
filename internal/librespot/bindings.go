package librespot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// Event-type tags. Must match the LRS_EVENT_* constants in
// librespot-ffi/src/events.rs — keep these two lists in sync.
// Tags 2 and 4 were used by the old speaker-mode scaffold and remain
// reserved to keep the numeric slots stable.
const (
	EventInitialized         = 1
	EventCredentialsReceived = 3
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
	EventError               = 99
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
	startWithToken     func(name string, accessToken string, cacheDir string, audioCacheLimitBytes uint64, normalisation int32, pregainDB float64, thresholdDBFS float64) int32
	stop               func() int32
	setVolume          func(volume uint16) int32
	setAutoplay        func(mode int32) int32
	pause              func() int32
	play               func() int32
	next               func() int32
	prev               func() int32
	seekMs             func(positionMs uint32) int32
	getLyrics          func(trackIDB62 string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	authedGet          func(url string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
	getAutoplayContext func(seedURI string, outBuf unsafe.Pointer, outCap uint64, outLen unsafe.Pointer) int32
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
