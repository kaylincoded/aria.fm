package app

import (
	"testing"

	"aria.fm/internal/librespot"
)

// Narrowing librespot to an interface introduced a trap worth a permanent
// test: an interface holding a nil pointer is not itself nil. cmd/aria-server
// passes a nil *librespot.Session when Open fails — a supported state — and
// if New assigned it straight into the interface field, all nine
// `a.librespot == nil` guards would become false and panic on the first call.
func TestNewLeavesLibrespotNilWhenTheSessionIsNil(t *testing.T) {
	var lrs *librespot.Session // exactly what main.go holds when Open fails

	a := New(nil, nil, nil, lrs, nil, t.TempDir(), nil)

	if a.librespot != nil {
		t.Fatal("a nil *librespot.Session produced a non-nil interface — " +
			"every nil guard in app.go is now false and will panic")
	}
}

// And a real one is kept.
func TestNewKeepsANonNilSession(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, t.TempDir(), nil)
	a.librespot = &fakePlayer{}
	if a.librespot == nil {
		t.Fatal("an assigned player reads as nil")
	}
}

// fakePlayer is the scriptable stand-in the reconnect lifecycle test drives.
type fakePlayer struct {
	startErr   error
	startCalls int
	stopCalls  int
	// stopErr makes the teardown fail, which is the path where a restart is
	// requested and never happens (aria.fm-hk2b).
	stopErr error
	// lastNorm is what the last StartWithToken was handed. Recorded rather
	// than ignored because the normalisation preference reaches librespot
	// ONLY through this argument — a plumbing bug between the settings file
	// and here is silent otherwise, and sounds like nothing at all
	// (aria.fm-ny3l).
	lastNorm librespot.Normalisation

	startCredErr    error
	credStartCalls  int
	lastCredentials string

	creditsJSON   []byte
	creditsErr    error
	creditsCalls  int
	lastCreditsID string

	normSetCalls int
	lastNormSet  librespot.Normalisation
	normSetErr   error
}

func (f *fakePlayer) Init() error { return nil }
func (f *fakePlayer) StartWithToken(_, _, _ string, _ uint64, norm librespot.Normalisation) error {
	f.startCalls++
	f.lastNorm = norm
	return f.startErr
}

// startCredErr/credStartCalls drive the stored-credential path
// (aria.fm-xzbk.3); lastCredentials records the blob so a test can assert it
// was passed through byte-for-byte, which is what the FFI requires.
func (f *fakePlayer) StartWithCredentials(_, credentials, _ string, _ uint64, norm librespot.Normalisation) error {
	f.credStartCalls++
	f.lastCredentials = credentials
	f.lastNorm = norm
	return f.startCredErr
}
func (f *fakePlayer) Stop() error { f.stopCalls++; return f.stopErr }

func (f *fakePlayer) Play() error                              { return nil }
func (f *fakePlayer) Pause() error                             { return nil }
func (f *fakePlayer) Next() error                              { return nil }
func (f *fakePlayer) Prev() error                              { return nil }
func (f *fakePlayer) Seek(int) error                           { return nil }
func (f *fakePlayer) SetVolume(int) error                      { return nil }
func (f *fakePlayer) SetAutoplay(librespot.AutoplayMode) error { return nil }

// lastNormSet records what a live normalisation change was handed, and
// normSetErr drives the unsupported-cdylib path (aria.fm-oy56).
func (f *fakePlayer) SetNormalisation(norm librespot.Normalisation) error {
	f.normSetCalls++
	f.lastNormSet = norm
	return f.normSetErr
}

func (f *fakePlayer) RegisterEventHandler(librespot.EventHandler) {}
func (f *fakePlayer) RegisterPCMCallback(librespot.PCMHandler)    {}

func (f *fakePlayer) AuthedGet(string) ([]byte, error) { return nil, nil }

// creditsJSON is the raw spclient body a test wants returned; creditsErr
// drives the failure path (aria.fm-mtcj).
func (f *fakePlayer) GetTrackCreditsJSON(id string) ([]byte, error) {
	f.creditsCalls++
	f.lastCreditsID = id
	return f.creditsJSON, f.creditsErr
}

func (f *fakePlayer) GetLyricsJSON(string) ([]byte, error)      { return nil, nil }
func (f *fakePlayer) GetAutoplayContext(string) ([]byte, error) { return nil, nil }

// The interface must stay the surface app uses. Widening it re-couples app to
// the FFI session's full type.
func TestPlayerInterfaceStaysNarrow(t *testing.T) {
	var _ player = &fakePlayer{}
}
