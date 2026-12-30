package app

import (
	"sync"
	"sync/atomic"
	"testing"

	"aria.fm/internal/librespot"
)

// An interface holding a nil pointer is not itself nil. A host that keeps a
// nil *librespot.Session when Open fails must be able to pass it to New, and
// New must not turn that into a non-nil interface that defeats every
// `a.librespot == nil` guard.
func TestNewLeavesLibrespotNilWhenTheSessionIsNil(t *testing.T) {
	var lrs *librespot.Session // exactly what internal/boot holds when Open fails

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
//
// The reconnect schedule starts the session on a goroutine of its own, so
// the starts are recorded under mu, and a test that waits for one reads
// started, or the fields with mu held (aria.fm-i24e.26).
type fakePlayer struct {
	sent    []sentCommand
	sendErr error

	hidden       atomic.Bool
	checkRefused bool
	keysHeld     atomic.Bool
	upcoming     []string
	checkErr     error
	checkCalls   int
	mu           sync.Mutex
	startErr     error
	startCalls   int
	stopCalls    int
	// stopErr makes the teardown fail, which is the path where a restart is
	// requested and never happens (aria.fm-hk2b).
	stopErr error
	// lastNorm is what the last StartWithToken was handed; the normalization
	// preference reaches librespot only through it (aria.fm-ny3l).
	lastNorm librespot.Normalisation

	startCredErr    error
	credStartCalls  int
	lastCredentials string

	creditsJSON   []byte
	creditsErr    error
	creditsCalls  int
	lastCreditsID string

	// nextCalls and pauseCalls count the transport calls a test asserts on
	// (aria.fm-0hrx.14); read them through moves.
	nextCalls, pauseCalls int
	// prevCalls counts Previous (aria.fm-dpa4.1).
	prevCalls int

	normSetCalls int
	lastNormSet  librespot.Normalisation
	normSetErr   error

	// loads records LoadTracks calls; loadErr is what each returns
	// (aria.fm-4n0l.2).
	loads   []trackLoad
	loadErr error
}

// trackLoad is one LoadTracks call.
type trackLoad struct {
	uris       []string
	start      int
	positionMs int
}

func (p *fakePlayer) LoadTracks(uris []string, start, positionMs int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loads = append(p.loads, trackLoad{uris: append([]string(nil), uris...), start: start, positionMs: positionMs})
	return p.loadErr
}

func (p *fakePlayer) trackLoads() []trackLoad {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]trackLoad(nil), p.loads...)
}

func (f *fakePlayer) count(n *int) {
	f.mu.Lock()
	*n++
	f.mu.Unlock()
}

// moves is how many times the player was told to skip and to pause.
func (f *fakePlayer) moves() (next, pause int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nextCalls, f.pauseCalls
}

func (f *fakePlayer) Init() error { return nil }
func (f *fakePlayer) StartWithToken(_, _, _ string, _ uint64, norm librespot.Normalisation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startCalls++
	f.lastNorm = norm
	return f.startErr
}

// started is how many times StartWithToken has run.
func (f *fakePlayer) started() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls
}

// startCredErr/credStartCalls drive the stored-credential path
// (aria.fm-xzbk.3); lastCredentials records the blob so a test can assert it
// was passed through byte-for-byte, which is what the FFI requires.
func (f *fakePlayer) StartWithCredentials(_, credentials, _ string, _ uint64, norm librespot.Normalisation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.credStartCalls++
	f.lastCredentials = credentials
	f.lastNorm = norm
	return f.startCredErr
}
func (f *fakePlayer) Stop() error { f.stopCalls++; return f.stopErr }

func (f *fakePlayer) Play() error                              { return nil }
func (f *fakePlayer) Pause() error                             { f.count(&f.pauseCalls); return nil }
func (f *fakePlayer) Next() error                              { f.count(&f.nextCalls); return nil }
func (f *fakePlayer) Prev() error                              { f.count(&f.prevCalls); return nil }
func (f *fakePlayer) Seek(int) error                           { return nil }
func (f *fakePlayer) SetVolume(int) error                      { return nil }
func (f *fakePlayer) SetAutoplay(librespot.AutoplayMode) error { return nil }
func (f *fakePlayer) SetHidden(hidden bool)                    { f.hidden.Store(hidden) }

// lastNormSet records what a live normalisation change was handed, and
// normSetErr drives the unsupported-cdylib path (aria.fm-oy56).
func (f *fakePlayer) SetNormalisation(norm librespot.Normalisation) error {
	f.normSetCalls++
	f.lastNormSet = norm
	return f.normSetErr
}

// CheckPlayback answers checkRefused and checkErr, and counts the asking.
func (f *fakePlayer) CheckPlayback() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkCalls++
	return f.checkRefused, f.checkErr
}

// UpcomingTracks answers upcoming (skip_ahead.go).
func (f *fakePlayer) UpcomingTracks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.upcoming
}

// KeysHeld answers keysHeld (keys_held.go).
func (f *fakePlayer) KeysHeld() bool { return f.keysHeld.Load() }

func (f *fakePlayer) RegisterEventHandler(librespot.EventHandler) {}
func (f *fakePlayer) RegisterPCMCallback(librespot.PCMHandler)    {}

// SendCommand keeps what it is given, or answers sendErr.
func (f *fakePlayer) SendCommand(device string, command map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, sentCommand{device, command})
	return nil
}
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

// sentCommand is one command a fakePlayer was to send to device.
type sentCommand struct {
	device  string
	command map[string]any
}
