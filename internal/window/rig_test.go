package window

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/liveproof"
)

// lockedBuf is a bytes.Buffer the backend's goroutines and the test can
// share.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) log(t *testing.T) *liveproof.Log {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	lg, err := liveproof.ReadLog(bytes.NewReader(l.b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return lg
}

// rigShell is the test shell with the rig log on, written to buf on the
// tester's clock. The probe is in place before the view mounts, as
// openRigLog puts it before the app's window opens: a 1.0 view writes its
// readings as what shows them changes, and the first are written as it
// mounts (rig.go, aria.fm-gt8g).
func rigShell(t *testing.T) (*Shell, *ui.Tester, *lockedBuf) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	buf := &lockedBuf{}
	var tt *ui.Tester
	clock := func() time.Time { return testNow(tt) }
	sink := liveproof.NewSink(buf, clock)
	s.rig = &rigProbe{sink: sink}
	s.b = rigBackend{Backend: s.b, sink: sink, now: clock}
	tt, start := newTesterNow(t, s.view, 1280, 800)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, buf
}

// lastSample is what the sampler writes now.
func lastSample(t *testing.T, s *Shell, tt *ui.Tester, buf *lockedBuf) liveproof.Sample {
	t.Helper()
	s.rig.sample(testNow(tt))
	lg := buf.log(t)
	if len(lg.Samples) == 0 {
		t.Fatal("the sampler wrote no ui line")
	}
	return lg.Samples[len(lg.Samples)-1]
}

// The outage rig reads the banner and the time readout from these lines,
// and the transport and soak rigs the bar; each must be what the frame
// drew (aria.fm-i24e.12).
func TestRigLogSamplesWhatTheFrameDrew(t *testing.T) {
	s, tt, buf := rigShell(t)
	shot(t, tt, "rig-live")
	u := lastSample(t, s, tt, buf)
	if !u.SignedIn || u.Title != "Pale Moonlight" || u.Artists != "Dayseeker" {
		t.Errorf("bar: signed_in=%v title=%q artists=%q", u.SignedIn, u.Title, u.Artists)
	}
	if u.Play != "Pause" {
		t.Errorf("play label %q, the fixture is playing", u.Play)
	}
	if !strings.HasPrefix(u.Time, "2:30 / 3:40") {
		t.Errorf("time readout %q", u.Time)
	}
	if u.Banner != "" || u.Volume == nil || *u.Volume != int(s.st.volume+0.5) {
		t.Errorf("banner %q volume %v, the slider is at %v", u.Banner, deref(u.Volume), s.st.volume)
	}
	if u.Frame != testNow(tt).UnixMilli() {
		t.Errorf("frame %d, the last frame was drawn at %d", u.Frame, testNow(tt).UnixMilli())
	}

	// The cable pull: the strip goes up, the readout withholds the time.
	pbEmitter(s).Emit(app.WireEvent("reach:state", lostReach(tt)))
	settle(tt)
	shot(t, tt, "rig-unreachable")
	u = lastSample(t, s, tt, buf)
	if u.Banner != stripUnreachable || u.BannerText != reachBannerLabel(12_000, true) {
		t.Errorf("banner %q %q", u.Banner, u.BannerText)
	}
	if !strings.HasPrefix(u.Time, unvouchedTime+" / ") {
		t.Errorf("time readout %q during the outage", u.Time)
	}

	// The network back: the strip goes, and the line says so rather than
	// keeping the last frame's banner.
	pbEmitter(s).Emit(app.WireEvent("reach:state", app.ReachStatePayload{State: app.ReachOK, LastOKUnixMs: testNow(tt).UnixMilli()}))
	settle(tt)
	if u = lastSample(t, s, tt, buf); u.Banner != "" || u.BannerText != "" {
		t.Errorf("banner %q %q after the network came back", u.Banner, u.BannerText)
	}

	// Lyrics: the state and what the view was given to draw.
	poke(s, func() { s.lyricsOpen = true })
	settle(tt)
	u = lastSample(t, s, tt, buf)
	if u.Lyrics == nil || u.Lyrics.State != "lines" || u.Lyrics.Lines < 4 || u.Lyrics.First != "Pale moonlight on the water" {
		t.Errorf("lyrics %+v", u.Lyrics)
	}
	poke(s, func() { s.lyricsOpen = false })
	settle(tt)
	if u = lastSample(t, s, tt, buf); u.Lyrics != nil {
		t.Errorf("lyrics %+v after closing them", u.Lyrics)
	}

	// The cache-capacity rig reads the Apply toast.
	poke(s, func() { s.toast("Cache cap applied — restarting session", toastInfo, "spinner") })
	settle(tt)
	if u = lastSample(t, s, tt, buf); len(u.Toasts) != 1 || u.Toasts[0] != "Cache cap applied — restarting session" {
		t.Errorf("toasts %q", u.Toasts)
	}
}

// A window that stops drawing keeps its last frame on screen; its samples
// keep that frame's time, which is how a hung UI tells itself apart from a
// quiet one.
func TestRigSamplesCarryTheFrameTheyCameFrom(t *testing.T) {
	s, tt, buf := rigShell(t)
	drawn := testNow(tt).UnixMilli()
	later := testNow(tt).Add(5 * time.Second) // and no frame drawn since
	s.rig.sample(later)
	lg := buf.log(t)
	if u := lg.Samples[len(lg.Samples)-1]; u.Frame != drawn || u.T != later.UnixMilli() {
		t.Errorf("sample at %d says frame %d; want the frame from %d", u.T, u.Frame, drawn)
	}
}

// The transport rig waits for each control the person clicks and times the
// backend and the bar from the call.
func TestRigLogRecordsTheCallsTheWindowMakes(t *testing.T) {
	s, tt, buf := rigShell(t)
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	poke(s, func() { s.lyricsOpen = true })
	settle(tt)
	want := map[string]bool{"pause": false, "next": false, "lyrics": false}
	deadline := time.Now().Add(5 * time.Second)
	var cmds []liveproof.CmdAt
	for time.Now().Before(deadline) {
		settle(tt)
		cmds = buf.log(t).Cmds
		for _, c := range cmds {
			want[c.Name] = true
		}
		if want["pause"] && want["next"] && want["lyrics"] {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("no %q cmd line; got %+v", name, cmds)
		}
	}
	for _, c := range cmds {
		if c.Name == "lyrics" && (c.Lyrics == nil || c.Lyrics.Lines < 4 || c.Lyrics.First != "Pale moonlight on the water" || c.URI == "") {
			t.Errorf("lyrics outcome %+v", c)
		}
	}
}

func TestRigLogIsOffUnlessAsked(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	t.Setenv(liveproof.Env, "")
	b := s.b
	e := pbEmitter(s)
	if got := openRigLog(t.Context(), s)(e); got != app.Emitter(e) || s.rig != nil || s.b != b {
		t.Fatal("with the variable unset, something was wrapped")
	}

	path := filepath.Join(t.TempDir(), "rig.jsonl")
	t.Setenv(liveproof.Env, path)
	wrap := openRigLog(t.Context(), s)
	if s.rig == nil {
		t.Fatal("no probe")
	}
	if _, ok := s.b.(rigBackend); !ok {
		t.Fatalf("backend %T is not recorded", s.b)
	}
	wrap(e).Emit(app.WireEvent("volume:local", 40))
	settle(tt)
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"event":"volume:local","data":40`) {
		t.Fatalf("rig log %q (%v)", raw, err)
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// scripts/live-proof-run.sh waits for the person's clicks by name
// (`await cmd:pause`, `click "…" next`). A name the window never records
// would leave a real run waiting three minutes and failing on a good
// click, which only a live run would find, so the names are held to what
// rigBackend writes.
func TestRunScriptWaitsOnlyForCallsTheWindowRecords(t *testing.T) {
	src, err := os.ReadFile("../../scripts/live-proof-run.sh")
	if err != nil {
		t.Fatal(err)
	}
	buf := &lockedBuf{}
	b := rigBackend{Backend: newFixture(), sink: liveproof.NewSink(buf, time.Now), now: time.Now}
	_ = b.Pause()
	_ = b.Resume()
	_ = b.Next()
	_ = b.Previous()
	_ = b.Seek(1)
	_ = b.SetVolume(1)
	_ = b.UpdateCacheLimit(1)
	_, _ = b.GetLyrics(fixtureSongs[3].URI)
	recorded := map[string]bool{}
	for _, c := range buf.log(t).Cmds {
		recorded[c.Name] = true
	}
	waited := map[string]bool{}
	for _, re := range []*regexp.Regexp{regexp.MustCompile(`cmd:([a-z-]+)`), regexp.MustCompile(`click "[^"]*" ([a-z-]+)`)} {
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			waited[m[1]] = true
		}
	}
	if len(waited) < 6 {
		t.Fatalf("found %d waited-for names in the script; the patterns no longer match it", len(waited))
	}
	for name := range waited {
		if !recorded[name] {
			t.Errorf("live-proof-run.sh waits for cmd %q, which rigBackend never records (it records %v)", name, recorded)
		}
	}
}
