package app

import (
	"time"

	"aria.fm/internal/librespot"
)

// player is the librespot surface app uses. It exists so tests can drive the
// reconnect lifecycle, which a concrete *librespot.Session made unreachable
// (aria.fm-ymmw). Declared consumer-side, like authenticator.
type player interface {
	Init() error
	StartWithToken(name, accessToken, cacheDir string, audioCacheLimitBytes uint64, norm librespot.Normalisation) error
	// The same session from a stored credential instead of an OAuth token,
	// which skips the second consent screen (aria.fm-xzbk.3).
	StartWithCredentials(name, credentialsJSON, cacheDir string, audioCacheLimitBytes uint64, norm librespot.Normalisation) error
	Stop() error

	Play() error
	Pause() error
	Next() error
	Prev() error
	Seek(positionMs int) error
	// LoadTracks plays a list on this device without asking the service to
	// resolve it (aria.fm-4n0l.2). An error, including against a cdylib
	// older than 0.1.12, sends the play the Web API way.
	LoadTracks(uris []string, start, positionMs int) error
	SetVolume(percent int) error
	SetAutoplay(mode librespot.AutoplayMode) error
	// SetHidden keeps the engine's device out of other apps' device lists.
	SetHidden(hidden bool)
	// SetNormalisation applies a loudness change to the running player
	// (aria.fm-oy56). Returns librespot.ErrSetNormalisationUnsupported
	// against a cdylib older than 0.1.8, where the caller restarts instead.
	SetNormalisation(norm librespot.Normalisation) error

	// CheckPlayback says whether the account is refused all playback here
	// (refused.go). An error is no answer.
	CheckPlayback() (refused bool, err error)
	// KeysHeld says whether the service is holding audio keys back, so a load
	// waits (keys_held.go).
	KeysHeld() bool
	// UpcomingTracks is the uri of the song the player has, then those of
	// the songs after it: what a run of skips walks past the queue the Web
	// API names (skip_ahead.go).
	UpcomingTracks() []string
	// RememberKeys hands the engine audio keys kept from earlier sessions
	// (audio_keys.go).
	RememberKeys(records []byte) error
	// CanEditQueue, QueuedTracks and SetQueue read and set the hand-queued
	// tracks (queue_edit.go, aria.fm-0hrx.9); a cdylib without them says
	// CanEditQueue false.
	CanEditQueue() bool
	QueuedTracks() (ids, uris []string, err error)
	SetQueue(entries []string) error

	RegisterEventHandler(fn librespot.EventHandler)
	RegisterPCMCallback(fn librespot.PCMHandler)
	// CanMarkPCM and RegisterPCMMarks: where in the samples tracks start
	// and end, for the crossfade (crossfade.go); an older engine has none.
	CanMarkPCM() bool
	RegisterPCMMarks(fn func(kind int, album string, durationMs, positionMs uint32)) bool

	// SendCommand sends a player command to a device of the account,
	// itself with "" (player_command.go).
	SendCommand(device string, command map[string]any) error
	AuthedGet(url string) ([]byte, error)
	// CanAuthedRequest and AuthedRequest: a signed request of any method
	// whose answer keeps its status (session_search.go, aria.fm-q0ea); an
	// older engine says CanAuthedRequest false.
	CanAuthedRequest() bool
	AuthedRequest(method, url string, headers map[string]string, body []byte) (status int, answer []byte, retryAfter time.Duration, err error)
	GetLyricsJSON(trackIDB62 string) ([]byte, error)
	// GetTrackCreditsJSON fetches the spclient credits view for a track
	// (aria.fm-mtcj). Same authenticated-GET door as lyrics.
	GetTrackCreditsJSON(trackIDB62 string) ([]byte, error)
	GetAutoplayContext(seedURI string) ([]byte, error)
}
