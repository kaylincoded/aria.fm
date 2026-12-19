package window

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/nowplaying"
	"aria.fm/internal/srctest"
)

// fakeMedia is mygo.NowPlaying as the app uses it.
type fakeMedia struct {
	infos    []mygo.NowPlayingInfo
	playback []string
	cleared  int
	onCmd    func(mygo.MediaCommand, time.Duration)
}

func (m *fakeMedia) Set(info mygo.NowPlayingInfo) { m.infos = append(m.infos, info) }
func (m *fakeMedia) SetPlayback(s mygo.PlaybackState, pos time.Duration) {
	m.playback = append(m.playback, pos.String()+map[mygo.PlaybackState]string{
		mygo.PlaybackPlaying: " playing", mygo.PlaybackPaused: " paused", mygo.PlaybackStopped: " stopped"}[s])
}
func (m *fakeMedia) Clear() { m.cleared++ }
func (m *fakeMedia) OnCommand(fn func(mygo.MediaCommand, time.Duration)) func() {
	m.onCmd = fn
	return func() {}
}

// fakePlayer is app.App's side: it records the transport calls and keeps
// the presenter it is handed.
type fakePlayer struct {
	calls     []string
	presenter *nowplaying.Presenter
}

func (p *fakePlayer) NowPlayingCallbacks() nowplaying.Callbacks {
	note := func(s string) func() { return func() { p.calls = append(p.calls, s) } }
	return nowplaying.Callbacks{
		Play: note("play"), Pause: note("pause"), Next: note("next"), Previous: note("previous"),
		Seek: func(micros int64) {
			p.calls = append(p.calls, "seek "+(time.Duration(micros)*time.Microsecond).String())
		},
	}
}
func (p *fakePlayer) AttachNowPlaying(np *nowplaying.Presenter) { p.presenter = np }

// *mygo.NowPlayingModule is what fakeMedia stands in for.
var _ mediaModule = mygo.NowPlaying

// On macOS the app shows what it plays in the system's Now Playing and
// answers its controls (aria.fm-i24e.19.12): the media keys, Control
// Center, a headset. Nothing started it, so there was no entry and F7, F8
// and F9 went to another app.
func TestNowPlayingReachesTheSystemAndBack(t *testing.T) {
	media, player := &fakeMedia{}, &fakePlayer{}
	startNowPlaying(player, media, nil)
	if player.presenter == nil || media.onCmd == nil {
		t.Fatalf("not connected: presenter %v, command handler set %v", player.presenter != nil, media.onCmd != nil)
	}

	// What plays goes out, with the controls the 0.8.x sidecar offered.
	player.presenter.Update(nowplaying.State{
		Status: nowplaying.StatusPlaying, Title: "Pale Moonlight", Artist: "Dayseeker", Album: "Dark Sun",
		DurationMicros: 220_000_000, PositionMicros: 42_000_000,
	})
	want := mygo.NowPlayingInfo{
		Title: "Pale Moonlight", Artist: "Dayseeker", Album: "Dark Sun",
		Duration: 220 * time.Second, Position: 42 * time.Second,
		State:    mygo.PlaybackPlaying,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	}
	if len(media.infos) != 1 || !reflect.DeepEqual(media.infos[0], want) {
		t.Fatalf("the system was shown %+v, want %+v", media.infos, want)
	}
	if want.Commands&mygo.MediaStop != 0 {
		t.Error("Stop is offered; the player has no stop")
	}

	// The controls come back: each one is one transport call.
	for _, c := range []struct {
		cmd mygo.MediaCommand
		pos time.Duration
	}{
		{mygo.MediaPause, 43 * time.Second},
		{mygo.MediaPlay, 43 * time.Second},
		{mygo.MediaNext, 0},
		{mygo.MediaPrevious, 0},
		{mygo.MediaSeek, 95 * time.Second},
		{mygo.MediaStop, 0},
	} {
		media.onCmd(c.cmd, c.pos)
	}
	if want := []string{"pause", "play", "next", "previous", "seek 1m35s", "pause"}; !reflect.DeepEqual(player.calls, want) {
		t.Errorf("transport calls %q, want %q", player.calls, want)
	}

	// Paused, then nothing loaded.
	player.presenter.Update(nowplaying.State{
		Status: nowplaying.StatusPaused, Title: "Pale Moonlight", Artist: "Dayseeker", Album: "Dark Sun",
		DurationMicros: 220_000_000, PositionMicros: 42_000_000,
	})
	player.presenter.Update(nowplaying.State{})
	if len(media.playback) != 1 || !strings.HasSuffix(media.playback[0], " paused") || media.cleared != 1 {
		t.Errorf("playback %q, cleared %d", media.playback, media.cleared)
	}
}

// Off macOS there is no module and nothing is attached: Linux has its own
// MPRIS service, which a second one would shadow.
func TestNowPlayingIsMacOnly(t *testing.T) {
	player := &fakePlayer{}
	startNowPlaying(player, nil, nil)
	if player.presenter != nil {
		t.Error("a presenter was attached with no system module")
	}
	if got := systemNowPlaying() != nil; got != (runtime.GOOS == "darwin") {
		t.Errorf("on %s the system module is there: %v; only darwin has one", runtime.GOOS, got)
	}
}

// A command with no callback behind it is ignored, not a nil call: the
// main thread delivers these.
func TestDispatchMediaToleratesMissingCallbacks(t *testing.T) {
	for _, cmd := range []mygo.MediaCommand{mygo.MediaPlay, mygo.MediaPause, mygo.MediaStop, mygo.MediaNext, mygo.MediaPrevious, mygo.MediaSeek, 0} {
		dispatchMedia(nowplaying.Callbacks{}, cmd, time.Second)
	}
}

// The cover the system shows comes through the shell's own loader.
func TestCoverFetchReportsAFailure(t *testing.T) {
	s, _, _ := newTestShell(t, 800, 600, false)
	if _, err := s.art.coverFetch(context.Background(), "not a url"); err == nil {
		t.Error("an unloadable cover returned no error")
	}
}

// It is mounted, in the way the bead asks: main starts it for the real app
// before the player starts, on macOS the module is MyGo's (registered on
// the main thread, delivered by AppKit's loop), and nothing in the tree
// runs a loop of its own or changes the process type, which would take the
// Dock icon.
func TestNowPlayingIsMountedWithoutItsOwnRunLoop(t *testing.T) {
	main := srctest.FuncSource(t, "open.go", "StartBackend")
	start := strings.Index(main, "startNowPlaying(a, systemNowPlaying(), s.art.coverFetch)")
	startup := strings.Index(main, "go a.Startup()")
	if start < 0 || startup < 0 || start > startup {
		t.Errorf("startBackend does not start Now Playing before a.Startup (at %d, Startup at %d)", start, startup)
	}
	darwin, err := os.ReadFile("nowplaying_darwin.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(darwin), "func systemNowPlaying() mediaModule { return mygo.NowPlaying }") {
		t.Error("nowplaying_darwin.go does not hand out MyGo's NowPlaying")
	}
	for _, dir := range []string{".", "../../app", "../../internal/nowplaying"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, banned := range []string{"TransformProcessType(", "CFRunLoopRun", "RunNowPlaying("} {
				if strings.Contains(string(src), banned) {
					t.Errorf("%s uses %s", f, banned)
				}
			}
		}
	}
}

// testCtx is the root context of the last Shell's view, which ttNow reads
// the tester's clock through.
var testCtx *ui.Context

func init() {
	made := viewMade
	viewMade = func(s *Shell) {
		if made != nil {
			made(s)
		}
		testCtx = ui.Current()
	}
}

// ttNow is the tester's clock, what v0.11's tt.Now() read: outside a
// frame a context's Now is its window's clock, which every tester step
// leaves at its last frame (aria.fm-gt8g).
func ttNow(_ *ui.Tester) time.Time { return testCtx.Now() }

// edit runs fn as a handler in s's window, as a click's would, and the
// frame after: a test's write straight to the Shell's fields is seen
// through the revision then, where in v0.11 the next frame built read it
// (aria.fm-gt8g).
func edit(s *Shell, tt *ui.Tester, fn func()) {
	s.post(s.act(fn))
	tt.Frame()
}

// advance moves the tester's clock by d in all, as v0.11's Advance did:
// 1.0's Advance moves it by d and then runs a frame, 16 ms more, which a
// loop of small steps adds up (aria.fm-gt8g).
func advance(tt *ui.Tester, d time.Duration) {
	const frame = 16 * time.Millisecond
	if d <= frame {
		tt.Frame()
		return
	}
	tt.Advance(d - frame)
}

// advanceTo moves the tester's clock on to at, where a test measures from
// an instant: 1.0's every step moves the clock 16 ms, which v0.11's frames
// did not, so a span counted from the steps runs long (aria.fm-gt8g).
func advanceTo(tt *ui.Tester, at time.Time) { advance(tt, at.Sub(ttNow(tt))) }
