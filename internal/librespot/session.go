package librespot

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ErrAlreadyRunning signals that a librespot session is already active.
// The Rust side rejects re-entry; the caller should treat this as benign
// (existing session continues; no need to schedule a reconnect).
var ErrAlreadyRunning = errors.New("librespot: session already running")

// ErrSessionNotReady signals the librespot session isn't connected yet so
// spclient calls can't be issued. Caller should wait for
// EventSessionConnected and retry.
var ErrSessionNotReady = errors.New("librespot: session not ready")

// ErrLyricsNotFound signals that Spotify has no lyrics for the requested
// track (color-lyrics returned 404). Callers should render an empty
// state rather than an error.
var ErrLyricsNotFound = errors.New("librespot: lyrics not found")

// ErrNoStation signals that Spotify has no autoplay/radio station for the
// requested seed (empty context / 404). Callers should surface "can't
// start radio here" rather than a hard error.
var ErrNoStation = errors.New("librespot: no autoplay station for seed")

// ErrAutoplayUnsupported signals that the loaded cdylib predates the
// lrs_get_autoplay_context export (librespot-ffi < 0.1.3). Callers should
// degrade gracefully (hide the radio action) rather than fail.
var ErrAutoplayUnsupported = errors.New("librespot: autoplay not supported by this librespot-ffi build")

// ErrSetAutoplayUnsupported signals that the loaded cdylib predates the
// lrs_set_autoplay export (librespot-ffi < 0.1.6). The account's own autoplay
// setting stands and the preference can't be enforced.
var ErrSetAutoplayUnsupported = errors.New("librespot: setting autoplay not supported by this librespot-ffi build")

// ErrLoadTracksUnsupported signals that the loaded cdylib has no
// lrs_load_tracks export (the FFI library < 0.1.12). The caller plays the list
// through the Web API instead (aria.fm-4n0l.2).
var ErrLoadTracksUnsupported = errors.New("loading a track list is not supported by this FFI build")

// ErrSetNormalisationUnsupported signals that the loaded cdylib predates the
// lrs_set_normalisation export (librespot-ffi < 0.1.8). The setting still
// applies, but only from the next session; the caller has to restart to
// honor it (aria.fm-oy56).
var ErrSetNormalisationUnsupported = errors.New("librespot: setting normalisation live not supported by this librespot-ffi build")

// ErrInvalidArgument is LRS_ERR_INVALID_ARG: the cdylib rejected an argument
// rather than acting on it. librespot-ffi validates arguments before the init
// gate, so cmd/ffi-smoke tells this apart from ErrNotInitialized to check
// argument marshalling offline.
var ErrInvalidArgument = errors.New("librespot: invalid argument")

// ErrCredentialsUnsupported signals that the loaded cdylib predates
// lrs_start_with_credentials (librespot-ffi 0.1.6). The caller falls back to
// the OAuth grant rather than failing: a stored credential is an optimization
// over a browser consent, never the only way in (aria.fm-xzbk.3).
var ErrCredentialsUnsupported = errors.New("librespot: starting from stored credentials not supported by this librespot-ffi build")

// ErrDiscoveryUnsupported signals the same for lrs_discovery_start/stop.
var ErrDiscoveryUnsupported = errors.New("librespot: zeroconf discovery not supported by this librespot-ffi build")

// ErrNotInitialized is LRS_ERR_NOT_INITIALIZED: the call was well-formed but
// lrs_init has not run.
var ErrNotInitialized = errors.New("librespot: not initialized")

// AutoplayMode is what happens when a context runs out.
type AutoplayMode int32

const (
	// AutoplayAccount defers to the account's own setting.
	AutoplayAccount AutoplayMode = -1
	// AutoplayOff stops when the album, playlist or queue ends.
	AutoplayOff AutoplayMode = 0
	// AutoplayOn keeps playing similar tracks.
	AutoplayOn AutoplayMode = 1
)

// NormalisationMode is how librespot normalizes playback loudness
// (librespot-ffi >= 0.1.7, aria.fm-3v0o).
//
// aria.fm pins the Connect volume to u16::MAX and attenuates locally, so
// without normalization a loud master's decode overshoot hard-clamps upstream
// of our volume control. Normalizing toward -14 LUFS is a negative gain on a
// loud master, and that is the headroom.
type NormalisationMode int32

const (
	// NormalisationOff leaves the stream at unity; also the default when the
	// preference is unset.
	NormalisationOff NormalisationMode = 0
	// NormalisationAuto uses album gain in an album context and track gain
	// otherwise. librespot's own default and what the Spotify clients do.
	NormalisationAuto NormalisationMode = 1
	// NormalisationAlbum always uses album gain.
	NormalisationAlbum NormalisationMode = 2
	// NormalisationTrack always uses track gain.
	NormalisationTrack NormalisationMode = 3
)

// NormalisationPregainDefault is the Spotify-equivalent pregain. A real value,
// not a sentinel: positive values hand back the headroom normalisation just
// bought, so raise it deliberately or not at all.
const NormalisationPregainDefault = 0.0

// NormalisationThresholdDefault asks librespot for its own limiter threshold
// (-2.0 dBFS today). Zero is free to mean "default" because a limiter
// threshold at full scale cannot limit anything, and deferring keeps this from
// drifting out of step with the library it configures.
const NormalisationThresholdDefault = 0.0

// Normalisation is the three arguments the FFI start calls take. The zero
// value is off.
type Normalisation struct {
	Mode          NormalisationMode
	PregainDB     float64
	ThresholdDBFS float64
}

// EventHandler is the Go-side receiver for Rust events. Type indicates
// which kind (see EventInitialized, EventCredentialsReceived, ...), and
// Payload is JSON whose shape depends on Type.
//
// Implementations must return quickly — the callback runs on a Rust
// Tokio worker thread crossed into Go via purego. Hand off any heavy
// work to a goroutine + channel.
type EventHandler func(eventType int, payload string)

// Session is the Go-facing handle to the loaded cdylib. One per process
// — the Rust side is single-session by design.
type Session struct {
	libPath   string
	libHandle uintptr
	r         *raw

	mu         sync.Mutex
	handler    EventHandler
	pcmHandler PCMHandler
	// markHandler takes PCM marks (pcm.go).
	markHandler MarkHandler
}

// global is used so the C trampoline (which has no closure state) can
// route events back to the active Session. There's only ever one
// Session per process; if Open is called twice the second wins.
var (
	globalMu sync.RWMutex
	global   *Session
)

// Open locates the cdylib, dlopens it, and binds the FFI surface.
// Does not call lrs_init — caller must call Init separately so they
// can wire RegisterEventHandler first (and see EventInitialized).
func Open() (*Session, error) {
	path, err := Locate()
	if err != nil {
		return nil, err
	}
	handle, err := dlopen(path)
	if err != nil {
		return nil, err
	}
	s := &Session{
		libPath:   path,
		libHandle: handle,
		r:         bind(handle),
	}

	globalMu.Lock()
	global = s
	globalMu.Unlock()
	return s, nil
}

// Path returns the resolved cdylib path. Useful for diagnostics.
func (s *Session) Path() string { return s.libPath }

// Version returns the FFI crate version string (CARGO_PKG_VERSION of
// librespot-ffi).
func (s *Session) Version() string {
	p := s.r.version()
	return cString(p)
}

// RegisterEventHandler installs the Go callback for FFI events. Replaces
// any prior handler. Pass nil to unregister.
//
// Each call registers a new purego.NewCallback trampoline.
func (s *Session) RegisterEventHandler(fn EventHandler) {
	s.mu.Lock()
	s.handler = fn
	s.mu.Unlock()

	cb := purego.NewCallback(eventTrampoline)
	s.r.registerEventCallback(cb)
}

// Init initializes the FFI runtime (Tokio + Session config). Idempotent.
func (s *Session) Init() error {
	if code := s.r.init(); code != ffiOK {
		return fmt.Errorf("librespot.Init: %s", ffiErrorString(code))
	}
	return nil
}

// StartWithToken launches the Spotify Connect session in controller mode
// using the user's OAuth access token. This device registers under `name` and
// becomes the active playback device on the account, with no Zeroconf or
// device-picker handshake. Non-blocking; events drive the rest.
//
// cacheDir, when non-empty, enables librespot's audio + volume cache rooted
// at that path. Empty string disables caching (every track re-streams from
// Spotify). Caller is responsible for ensuring the directory exists.
//
// audioCacheLimitBytes caps the LRU-evicted audio cache. 0 means unlimited
// (librespot keeps everything until the disk fills); ignored when
// cacheDir is empty.
//
// Returns ErrAlreadyRunning when a session is already active — callers
// should treat that as benign rather than triggering a reconnect.
func (s *Session) StartWithToken(name, accessToken, cacheDir string, audioCacheLimitBytes uint64, norm Normalisation) error {
	code := s.r.startWithToken(name, accessToken, cacheDir, audioCacheLimitBytes,
		int32(norm.Mode), norm.PregainDB, norm.ThresholdDBFS)
	switch code {
	case ffiOK:
		return nil
	case ffiErrAlreadyRunning:
		return ErrAlreadyRunning
	case ffiErrInvalidArg:
		return ErrInvalidArgument
	case ffiErrNotInitialized:
		return ErrNotInitialized
	default:
		return fmt.Errorf("librespot.StartWithToken(%q): %s", name, ffiErrorString(code))
	}
}

// StartWithCredentials launches the same session StartWithToken does, from a
// reusable librespot credential instead of an OAuth access token
// (aria.fm-xzbk.3). credentialsJSON is a serialized librespot Credentials
// object exactly as the FFI delivered it — the payload of an
// EventCredentialsStored, or of a non-empty EventCredentialsReceived from a
// zeroconf handoff. Every other argument, and the event sequence that
// follows, match StartWithToken.
//
// The argument is a login secret. It is never logged here, and callers must
// keep it out of their own logs and out of the events they emit: see
// safePayload in app/librespot_events.go (aria.fm-d15g).
//
// Returns ErrCredentialsUnsupported against a cdylib older than 0.1.6, and
// ErrInvalidArgument when the JSON is not a Credentials object or carries an
// empty auth_data. A credential the Access Point REJECTS — revoked, expired,
// bound to another device — cannot be caught here: the start call succeeds
// and the refusal arrives later as EventError, so the caller must be able to
// discard the credential and fall back on that event rather than on this
// return value.
func (s *Session) StartWithCredentials(name, credentialsJSON, cacheDir string, audioCacheLimitBytes uint64, norm Normalisation) error {
	if s.r.startWithCredentials == nil {
		return ErrCredentialsUnsupported
	}
	code := s.r.startWithCredentials(name, credentialsJSON, cacheDir, audioCacheLimitBytes,
		int32(norm.Mode), norm.PregainDB, norm.ThresholdDBFS)
	switch code {
	case ffiOK:
		return nil
	case ffiErrAlreadyRunning:
		return ErrAlreadyRunning
	case ffiErrInvalidArg:
		return ErrInvalidArgument
	case ffiErrNotInitialized:
		return ErrNotInitialized
	default:
		// The credential itself stays out of the message — this string ends
		// up in the log.
		return fmt.Errorf("librespot.StartWithCredentials(%q): %s", name, ffiErrorString(code))
	}
}

// DiscoveryStart advertises this device on the LAN as a Spotify Connect
// target (zeroconf: mDNS + a small HTTP server on an ephemeral port), so the
// Spotify app on a phone can hand it a session. The handoff arrives as an
// EventCredentialsReceived with a NON-EMPTY payload, which
// StartWithCredentials then consumes — that is the whole point of it: it is
// the grant-2 path for a machine with no usable browser (aria.fm-xzbk.3).
//
// Independent of the playback session: safe with no session running or
// alongside a live one, and it keeps advertising after a handoff until
// DiscoveryStop. Returns ErrDiscoveryUnsupported against a cdylib older than
// 0.1.6, ErrAlreadyRunning when discovery is already advertising, and
// ErrNotInitialized before Init. A failure of the responder AFTER a
// successful start arrives as EventDiscoveryStopped with a reason, not as an
// error here.
func (s *Session) DiscoveryStart(name string) error {
	if s.r.discoveryStart == nil {
		return ErrDiscoveryUnsupported
	}
	switch code := s.r.discoveryStart(name); code {
	case ffiOK:
		return nil
	case ffiErrAlreadyRunning:
		return ErrAlreadyRunning
	case ffiErrInvalidArg:
		return ErrInvalidArgument
	case ffiErrNotInitialized:
		return ErrNotInitialized
	default:
		return fmt.Errorf("librespot.DiscoveryStart(%q): %s", name, ffiErrorString(code))
	}
}

// DiscoveryStop withdraws the advertisement. Stopping when nothing is
// advertising is not an error on either side of the boundary — the caller's
// job is to end up not advertising, and it already has.
func (s *Session) DiscoveryStop() error {
	if s.r.discoveryStop == nil {
		return ErrDiscoveryUnsupported
	}
	switch code := s.r.discoveryStop(); code {
	case ffiOK, ffiErrNotFound:
		return nil
	case ffiErrNotInitialized:
		return ErrNotInitialized
	default:
		return fmt.Errorf("librespot.DiscoveryStop: %s", ffiErrorString(code))
	}
}

// GetLyricsJSON fetches the raw color-lyrics JSON blob for a track via
// librespot's spclient. trackIDB62 is the bare base62 track id (NOT a
// "spotify:track:" URI).
//
// Goes through librespot's session.spclient().get_lyrics, which supplies the
// login5 bearer and the `client-token` header color-lyrics requires; a
// hand-rolled Go call would have to reproduce both.
//
// Returns ErrSessionNotReady when no session is connected yet.
// Returns ErrLyricsNotFound when Spotify has no lyrics for the track
// (color-lyrics 404). Other failures return wrapped errors.
//
// 256 KiB buffer is well above typical lyrics blob size (a few KiB even
// for long tracks); the FFI surfaces a "buffer too small" path that this
// wrapper does not currently exercise.
func (s *Session) GetLyricsJSON(trackIDB62 string) ([]byte, error) {
	buf := make([]byte, 256*1024)
	var outLen uint64
	code := s.r.getLyrics(trackIDB62, unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen))
	switch code {
	case ffiOK:
		out := make([]byte, outLen)
		copy(out, buf[:outLen])
		return out, nil
	case ffiErrNotInitialized:
		return nil, ErrSessionNotReady
	case ffiErrNotFound:
		return nil, ErrLyricsNotFound
	default:
		return nil, fmt.Errorf("librespot.GetLyricsJSON: %s", ffiErrorString(code))
	}
}

// creditsURL is the spclient view the desktop client reads track credits
// from (aria.fm-mtcj). "experimental" is Spotify's word, in their path:
// treat a failure here as "no credits", never as a broken app.
const creditsURL = "https://spclient.wg.spotify.com/track-credits-view/v0/experimental/%s/credits"

// GetTrackCreditsJSON fetches the raw credits view for a base62 track id.
//
// Goes through AuthedGet rather than a typed librespot call because
// librespot has no binding for this endpoint — it is not part of the
// public API surface at all. Requires a live session for the client-token,
// same as GetLyricsJSON.
func (s *Session) GetTrackCreditsJSON(trackIDB62 string) ([]byte, error) {
	if trackIDB62 == "" {
		return nil, fmt.Errorf("librespot: empty track id")
	}
	return s.AuthedGet(fmt.Sprintf(creditsURL, trackIDB62))
}

// AuthedGet issues an authenticated GET to a full URL through the live
// session (login5 bearer + client-token), returning the raw response body.
// Used to reach api-partner endpoints — e.g. the pathfinder GraphQL that
// carries an artist's monthlyListeners — that spclient's typed surface
// can't be aimed at. Returns ErrSessionNotReady when no session is
// connected. 4 MiB buffer; larger responses surface as a generic error.
func (s *Session) AuthedGet(url string) ([]byte, error) {
	buf := make([]byte, 4*1024*1024)
	var outLen uint64
	code := s.r.authedGet(url, unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen))
	switch code {
	case ffiOK:
		out := make([]byte, outLen)
		copy(out, buf[:outLen])
		return out, nil
	case ffiErrNotInitialized:
		return nil, ErrSessionNotReady
	case ffiErrNotFound:
		return nil, fmt.Errorf("librespot.AuthedGet: 404: %s", url)
	default:
		return nil, fmt.Errorf("librespot.AuthedGet: %s", ffiErrorString(code))
	}
}

// ErrAuthedRequestUnsupported is an engine build without AuthedRequest.
var ErrAuthedRequestUnsupported = errors.New("this engine build cannot send signed requests")

// ErrRequestRefused is a request the engine would not send: a method, a
// header or a host it does not allow. A caller bug, not the network.
var ErrRequestRefused = errors.New("engine refused the request")

// CanAuthedRequest reports whether the loaded library has AuthedRequest.
func (s *Session) CanAuthedRequest() bool { return s.r.authedRequest != nil }

// authedRequestBuf is the first buffer an answer is read into; a larger
// answer is asked for again at its own size.
const authedRequestBuf = 1 << 20

// AuthedRequest sends one signed request through the live session (the
// session's bearer and client token) and returns the answer with its
// status, so a retired query hash (412) and a rate limit (429) reach the
// caller as themselves (aria.fm-q0ea). Only the service's own hosts are
// allowed. headers are sent as given; the engine sets the auth itself.
//
// status, body and retryAfter (the service's Retry-After, zero when it sent
// none) are the answer, whatever its status. An error means no answer: ErrAuthedRequestUnsupported on an older engine,
// ErrSessionNotReady with no session, ErrRequestRefused for a request the
// engine will not send, otherwise the network failed.
func (s *Session) AuthedRequest(method, url string, headers map[string]string, body []byte) (status int, answer []byte, retryAfter time.Duration, err error) {
	if s.r.authedRequest == nil {
		return 0, nil, 0, ErrAuthedRequestUnsupported
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var hdr strings.Builder
	for _, k := range names {
		if strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(headers[k], "\r\n") {
			return 0, nil, 0, fmt.Errorf("AuthedRequest: header %q: %w", k, ErrRequestRefused)
		}
		hdr.WriteString(k + ": " + headers[k] + "\n")
	}
	var bodyPtr unsafe.Pointer
	if len(body) > 0 {
		bodyPtr = unsafe.Pointer(&body[0])
	}
	size := authedRequestBuf
	for attempt := 0; ; attempt++ {
		buf := make([]byte, size)
		var outLen uint64
		var st int32
		var retry uint32
		code := s.r.authedRequest(method, url, hdr.String(), bodyPtr, uint64(len(body)),
			unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen), unsafe.Pointer(&st), unsafe.Pointer(&retry))
		switch code {
		case ffiOK:
			return int(st), append([]byte(nil), buf[:outLen]...), time.Duration(retry) * time.Second, nil
		case ffiErrNotInitialized:
			return 0, nil, 0, ErrSessionNotReady
		case ffiErrInvalidArg:
			// Too big for the buffer: the answer came, and says how big.
			if outLen > uint64(len(buf)) && attempt == 0 {
				size = int(outLen)
				continue
			}
			return 0, nil, 0, fmt.Errorf("AuthedRequest %s: %w", method, ErrRequestRefused)
		default:
			return 0, nil, 0, fmt.Errorf("AuthedRequest %s: %s", method, ffiErrorString(code))
		}
	}
}

// SendCommand sends a player command to a device of the account as its own
// apps do, without the Web API and its quota (aria.fm-bgo2). An empty device
// is this session's own.
func (s *Session) SendCommand(device string, command map[string]any) error {
	if s.r.playerCommand == nil {
		return errors.New("SendCommand: not in this engine build")
	}
	raw, err := json.Marshal(command)
	if err != nil {
		return err
	}
	switch code := s.r.playerCommand(device, string(raw)); code {
	case ffiOK:
		return nil
	case ffiErrNotInitialized:
		return ErrSessionNotReady
	default:
		return fmt.Errorf("SendCommand: %s", ffiErrorString(code))
	}
}

// checkTracks are the songs CheckPlayback asks for the keys of. One refusal
// says nothing about an account, so there are two.
const checkTracks = "spotify:track:56Tl3UgyZTqfZtvFNS31wm,spotify:track:1IQA1li1Io3D5WY6RNekD6"

// CheckPlayback asks, without a sound, whether the signed-in account is
// refused every audio key, so that nothing will play here whatever the song
// (aria.fm-c7r6). An error is no answer. It takes a few round trips.
func (s *Session) CheckPlayback() (refused bool, err error) {
	if s.r.checkPlayback == nil {
		return false, errors.New("CheckPlayback: not in this engine build")
	}
	switch code := s.r.checkPlayback(checkTracks); code {
	case ffiOK:
		return false, nil
	case ffiErrAccountRefused:
		return true, nil
	case ffiErrNotInitialized:
		return false, ErrSessionNotReady
	default:
		return false, fmt.Errorf("CheckPlayback: %s", ffiErrorString(code))
	}
}

// GetAutoplayContext resolves Spotify's autoplay/radio station for a seed
// context and returns the raw Context JSON. seedURI is a full context URI
// (spotify:track|artist|album|playlist:ID). This is the same engine the
// desktop client's "Start radio" and end-of-context autoplay use — the
// station's tracks are generated on demand, so this typed POST is the only
// way to obtain them (a plain GET of the seed_to_playlist station URI
// yields an empty shell).
//
// The JSON shape is Spotify's Context protobuf serialized to JSON:
//
//	{"uri":…,"pages":[{"nextPageUrl":…,"tracks":[{"uri":"spotify:track:…"}]}]}
//
// A page may carry only pageUrl/nextPageUrl with an empty tracks array; the
// caller resolves that page via AuthedGet. Returns ErrSessionNotReady when
// no session is connected, ErrNoStation when the seed has no station,
// ErrAutoplayUnsupported against a pre-0.1.3 cdylib. 4 MiB buffer.
func (s *Session) GetAutoplayContext(seedURI string) ([]byte, error) {
	if s.r.getAutoplayContext == nil {
		return nil, ErrAutoplayUnsupported
	}
	buf := make([]byte, 4*1024*1024)
	var outLen uint64
	code := s.r.getAutoplayContext(seedURI, unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen))
	switch code {
	case ffiOK:
		out := make([]byte, outLen)
		copy(out, buf[:outLen])
		return out, nil
	case ffiErrNotInitialized:
		return nil, ErrSessionNotReady
	case ffiErrNotFound:
		return nil, ErrNoStation
	default:
		return nil, fmt.Errorf("librespot.GetAutoplayContext(%s): %s", seedURI, ffiErrorString(code))
	}
}

// KeysHeld reports whether the service is holding audio keys back: the session
// waits out a refused key before it asks again, so a load waits seconds
// (aria.fm-dpa4.8). False with no session, or against a cdylib older than
// 0.1.21.
func (s *Session) KeysHeld() bool {
	if s.r.audioKeyBackingOff == nil {
		return false
	}
	return s.r.audioKeyBackingOff() == 1
}

// ErrRememberKeysUnsupported is a cdylib that cannot take kept audio keys
// (aria.fm-dpa4.9).
var ErrRememberKeysUnsupported = errors.New("this player build cannot take kept audio keys")

// RememberKeys hands over audio keys kept from earlier sessions: records of
// a 20-byte file id followed by its 16-byte key. The engine checks each
// against its file before use (aria.fm-dpa4.9).
func (s *Session) RememberKeys(records []byte) error {
	if s.r.rememberKeys == nil {
		return ErrRememberKeysUnsupported
	}
	if len(records) == 0 {
		return nil
	}
	if code := s.r.rememberKeys(unsafe.Pointer(&records[0]), uint64(len(records))); code != ffiOK {
		return errors.New(ffiErrorString(code))
	}
	return nil
}

// UpcomingTracks is the uri of the track the player has, then those of up
// to 80 tracks after it, as it last told the service: what a run of skips walks
// through, past what the Web API's queue names (aria.fm-dpa4.13). Nil with
// no player, before it has a track, or against a cdylib older than 0.1.21.
func (s *Session) UpcomingTracks() []string {
	if s.r.upcomingTracks == nil {
		return nil
	}
	buf := make([]byte, 16*1024)
	var outLen uint64
	if s.r.upcomingTracks(unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen)) != ffiOK || outLen == 0 {
		return nil
	}
	return strings.Split(string(buf[:outLen]), "\n")
}

// ErrQueueEditUnsupported is a cdylib without queue editing (aria.fm-0hrx.9).
var ErrQueueEditUnsupported = errors.New("this player build cannot change the queue")

// CanEditQueue reports whether the loaded library can read and set the queue.
func (s *Session) CanEditQueue() bool {
	return s.r.queuedTracks != nil && s.r.setQueue != nil
}

// QueuedTracks is the hand-queued tracks in the order they play, as the
// player last told the service (aria.fm-0hrx.9): each one's id, which names
// the one entry (a song queued twice is two), and its uri. Nil with nothing
// queued.
func (s *Session) QueuedTracks() (ids, uris []string, err error) {
	if s.r.queuedTracks == nil {
		return nil, nil, ErrQueueEditUnsupported
	}
	buf := make([]byte, 16*1024)
	var outLen uint64
	switch code := s.r.queuedTracks(unsafe.Pointer(&buf[0]), uint64(len(buf)), unsafe.Pointer(&outLen)); code {
	case ffiOK:
	case ffiErrNotInitialized:
		return nil, nil, ErrSessionNotReady
	default:
		return nil, nil, fmt.Errorf("queued tracks: %s", ffiErrorString(code))
	}
	ids, uris = parseQueued(string(buf[:outLen]))
	return ids, uris, nil
}

// parseQueued reads QueuedTracks' lines; one without its tab is no entry.
func parseQueued(text string) (ids, uris []string) {
	for _, line := range strings.Split(text, "\n") {
		id, uri, ok := strings.Cut(line, "\t")
		if !ok || id == "" || uri == "" {
			continue
		}
		ids, uris = append(ids, id), append(uris, uri)
	}
	return ids, uris
}

// SetQueue sets the hand-queued tracks to entries, in that order
// (aria.fm-0hrx.9): a queued track by its QueuedTrack.ID, or a new one by
// its uri. Queued tracks left out are removed; one that started playing
// meanwhile is skipped. The player applies it only while it is the device
// playing, so the caller checks that, and reads QueuedTracks to see it land.
func (s *Session) SetQueue(entries []string) error {
	if s.r.setQueue == nil {
		return ErrQueueEditUnsupported
	}
	for _, e := range entries {
		if strings.ContainsAny(e, "\n\x00") {
			return fmt.Errorf("queue entry %q", e)
		}
	}
	switch code := s.r.setQueue(strings.Join(entries, "\n")); code {
	case ffiOK:
		return nil
	case ffiErrNotInitialized:
		return ErrSessionNotReady
	default:
		return fmt.Errorf("set queue: %s", ffiErrorString(code))
	}
}

// SetHidden keeps this device out of the lists the service's apps show, or
// puts it back, now and in later sessions (aria.fm-hlxw.5). Does nothing
// against a cdylib older than 0.1.17.
func (s *Session) SetHidden(hidden bool) {
	if s.r.setHidden == nil {
		return
	}
	var h int32
	if hidden {
		h = 1
	}
	s.r.setHidden(h)
}

// SetAutoplay decides whether Spotify keeps playing similar tracks once a
// context runs out (aria.fm-bq4w). Applies to the running session from
// librespot-ffi 0.1.8 (aria.fm-oy56), only from the next session before that.
// Normally called before the session starts: the host seeds the preference
// and then connects.
//
// Returns ErrSetAutoplayUnsupported against a cdylib older than 0.1.6, where
// the account's own setting stands.
func (s *Session) SetAutoplay(mode AutoplayMode) error {
	if s.r.setAutoplay == nil {
		return ErrSetAutoplayUnsupported
	}
	if code := s.r.setAutoplay(int32(mode)); code != ffiOK {
		return fmt.Errorf("librespot.SetAutoplay(%d): %s", mode, ffiErrorString(code))
	}
	return nil
}

// SetNormalisation applies a loudness-normalization change to the running
// player with no restart (aria.fm-oy56); the change is heard on the track
// already loaded. Takes the same Normalisation the start calls take
// (built by App.normalisationPreference).
//
// Returns ErrSetNormalisationUnsupported against a cdylib older than 0.1.8.
// The preference is already persisted; the caller falls back to a session
// restart.
func (s *Session) SetNormalisation(norm Normalisation) error {
	if s.r.setNormalisation == nil {
		return ErrSetNormalisationUnsupported
	}
	code := s.r.setNormalisation(int32(norm.Mode), norm.PregainDB, norm.ThresholdDBFS)
	if code != ffiOK {
		return fmt.Errorf("librespot.SetNormalisation(%d): %s", norm.Mode, ffiErrorString(code))
	}
	return nil
}

// SetVolume sets playback volume locally via Spirc. percent is in 0-100,
// converted to librespot's native u16 scale. Routes through Spirc so the
// SoftMixer, Connect state, and on-disk volume cache update in lockstep.
//
// Returns ErrSessionNotReady when no librespot session is running; the
// caller should fall back to the Web API path.
func (s *Session) SetVolume(percent int) error {
	switch {
	case percent < 0:
		percent = 0
	case percent > 100:
		percent = 100
	}
	// 0..100 → 0..65535. Use float intermediate so 100 maps to exactly
	// u16::MAX and 0 maps to exactly 0 without rounding drift.
	vol := uint16((float64(percent) / 100.0) * 65535.0)
	code := s.r.setVolume(vol)
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.SetVolume(%d): %s", percent, ffiErrorString(code))
	}
	return nil
}

// Pause issues a local Spirc pause. Returns ErrSessionNotReady when no
// session is running; caller should fall back to the Web API. Fire-and-
// forget — Spirc silently drops the command if this device isn't the
// active Connect device. App-side gates on the cached active-device ID.
func (s *Session) Pause() error {
	code := s.r.pause()
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.Pause: %s", ffiErrorString(code))
	}
	return nil
}

// Play issues a local Spirc play. See Pause for semantics.
func (s *Session) Play() error {
	code := s.r.play()
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.Play: %s", ffiErrorString(code))
	}
	return nil
}

// Next skips to the next track via local Spirc. See Pause for semantics.
func (s *Session) Next() error {
	code := s.r.next()
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.Next: %s", ffiErrorString(code))
	}
	return nil
}

// Prev skips to the previous track via local Spirc. See Pause for semantics.
func (s *Session) Prev() error {
	code := s.r.prev()
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.Prev: %s", ffiErrorString(code))
	}
	return nil
}

// Seek seeks within the currently-playing track via local Spirc. positionMs
// is absolute. Negative values are clamped to 0. See Pause for semantics.
func (s *Session) Seek(positionMs int) error {
	if positionMs < 0 {
		positionMs = 0
	}
	code := s.r.seekMs(uint32(positionMs))
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("librespot.Seek(%d): %s", positionMs, ffiErrorString(code))
	}
	return nil
}

// LoadTracksSupported reports whether the loaded cdylib exports
// lrs_load_tracks (0.1.12 and later). cmd/ffi-smoke checks it.
func (s *Session) LoadTracksSupported() bool { return s.r.loadTracks != nil }

// LoadTracks plays a list of tracks on this device, starting at index start
// (-1 for the first) and positionMs into it (aria.fm-4n0l.2). The player
// builds the list's context here and resolves nothing with the service,
// which since 2026-11-14 refuses the same list sent as a Web API play. It
// takes playback over to this device first.
//
// Returns ErrLoadTracksUnsupported against a cdylib older than 0.1.12,
// ErrSessionNotReady with no live session, and an error for a list the
// player refuses (empty, a non-track URI, a start outside it). nil means the
// load is queued; the track starting arrives as a player event.
func (s *Session) LoadTracks(uris []string, start, positionMs int) error {
	if s.r.loadTracks == nil {
		return ErrLoadTracksUnsupported
	}
	if positionMs < 0 {
		positionMs = 0
	}
	code := s.r.loadTracks(strings.Join(uris, "\n"), int32(start), uint32(positionMs))
	if code == ffiErrNotInitialized {
		return ErrSessionNotReady
	}
	if code != ffiOK {
		return fmt.Errorf("LoadTracks(%d tracks, start %d): %s", len(uris), start, ffiErrorString(code))
	}
	return nil
}

// Stop signals the live Spirc session to shut down gracefully. Returns
// immediately; the spirc_task on the Rust side completes asynchronously
// and fires EventPlaybackEnded once done. Safe to call when no session
// is running (no-op on the Rust side).
//
// Used by the Preferences "Apply" path to restart the session under a
// new cache cap. Callers must wait for EventPlaybackEnded before
// invoking StartWithToken again — otherwise ErrAlreadyRunning will
// briefly fire while the previous session winds down.
func (s *Session) Stop() error {
	code := s.r.stop()
	if code != ffiOK {
		return fmt.Errorf("librespot.Stop: %s", ffiErrorString(code))
	}
	return nil
}

// eventTrampoline is the C-ABI shim purego registers. It dispatches to
// the active Session's handler. Must not block.
func eventTrampoline(eventType int32, payloadPtr unsafe.Pointer) uintptr {
	globalMu.RLock()
	s := global
	globalMu.RUnlock()
	if s == nil {
		return 0
	}
	s.mu.Lock()
	handler := s.handler
	s.mu.Unlock()
	if handler == nil {
		return 0
	}
	payload := cString(payloadPtr)
	handler(int(eventType), payload)
	return 0
}

// cString converts a NUL-terminated C string pointer to a Go string by
// copy. Returns "" for a nil pointer.
//
// We control both sides of the boundary and bound payloads with serde
// JSON output, so no length cap is enforced here.
func cString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	var n int
	for {
		b := *(*byte)(unsafe.Add(p, n))
		if b == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return ""
	}
	buf := make([]byte, n)
	src := unsafe.Slice((*byte)(p), n)
	copy(buf, src)
	return string(buf)
}
