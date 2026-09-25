package app

import "aria.fm/internal/librespot"

// player is the librespot surface app actually uses: sixteen methods out of a
// type that also owns the FFI handle, the purego bindings and the session
// goroutine.
//
// The reason it exists is narrower than "decoupling". scheduleReconnect opens
// with `if a.librespot == nil { return }`, so with a concrete *librespot.Session
// the entire reconnect lifecycle was unreachable from a test — which is why
// contract C-3's central question, whether the lifecycle actually drives the
// backoff schedule, had never been answered by anything except a human
// pulling a cable (aria.fm-ymmw).
//
// Declared consumer-side, like authenticator and the interfaces in
// play_recovery.go.
type player interface {
	Init() error
	StartWithToken(name, accessToken, cacheDir string, audioCacheLimitBytes uint64, norm librespot.Normalisation) error
	// The same session from a stored credential instead of an OAuth token,
	// which is how a second launch avoids the second consent screen
	// (aria.fm-xzbk.3).
	StartWithCredentials(name, credentialsJSON, cacheDir string, audioCacheLimitBytes uint64, norm librespot.Normalisation) error
	Stop() error

	Play() error
	Pause() error
	Next() error
	Prev() error
	Seek(positionMs int) error
	SetVolume(percent int) error
	SetAutoplay(mode librespot.AutoplayMode) error
	// SetNormalisation applies a loudness change to the running player
	// (aria.fm-oy56). Returns librespot.ErrSetNormalisationUnsupported
	// against a cdylib older than 0.1.8, where the caller restarts instead.
	SetNormalisation(norm librespot.Normalisation) error

	RegisterEventHandler(fn librespot.EventHandler)
	RegisterPCMCallback(fn librespot.PCMHandler)

	AuthedGet(url string) ([]byte, error)
	GetLyricsJSON(trackIDB62 string) ([]byte, error)
	// GetTrackCreditsJSON fetches the spclient credits view for a track
	// (aria.fm-mtcj). Same authenticated-GET door as lyrics.
	GetTrackCreditsJSON(trackIDB62 string) ([]byte, error)
	GetAutoplayContext(seedURI string) ([]byte, error)
}
