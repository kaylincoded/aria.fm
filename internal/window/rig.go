package window

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"aria.fm/app"
	"aria.fm/internal/liveproof"
	"aria.fm/internal/tick"
	"aria.fm/pkg/types"

	"github.com/egoist/mygo/ui"
)

// The rig log ($ARIA_RIG_LOG, internal/liveproof): what the live proof rigs
// read of a running aria.fm in place of the 0.8.x app's websocket and DOM
// (aria.fm-i24e.12). Three kinds of line go to it:
//
//   - every event the backend emits, its payload narrowed (liveproof.Narrow);
//   - every rigSampleEvery, what the window's last presented frame drew
//     (rigProbe);
//   - every transport and settings call the window makes on the listener's
//     behalf, timed at the call (rigBackend).
//
// Unset, none of it exists: s.rig is nil, every hook below returns at its
// nil check, and neither the backend nor the emitter is wrapped.

// rigSampleEvery is how often the window's state is written: the 0.8.x
// rigs sampled the DOM at 2 Hz.
const rigSampleEvery = 500 * time.Millisecond

// rigProbe keeps what the window shows (cur, main thread only) and the
// last presented frame's copy of it (shown) for the sampler.
//
// In v0.11 every frame cleared cur and the view wrote what it drew into
// it. A 1.0 view runs once, so each reading is written when what shows it
// changes, by a watch or a mount (component_bar.go, component_banner.go,
// component_toast.go, page_lyrics.go, reach.go), and goes with the scope
// that wrote it: a reading written in a watch's apply or a component's
// body is taken back when that apply runs again or that component goes
// (ui.OnCleanup), so what no longer shows is not on screen. After each
// frame the window presents, frame copies cur into shown (ui.AfterFrame,
// shell.go): the sampler writes the last frame drawn, and a window that
// stops drawing keeps its time (liveproof.UI.Frame) (aria.fm-gt8g).
type rigProbe struct {
	sink  *liveproof.Sink
	cur   liveproof.UI
	mu    sync.Mutex
	shown liveproof.UI
	// gen counts the writes of each reading, so a scope's cleanup takes
	// back only its own; toasts are the toasts' messages by write.
	gen    map[string]uint64
	toasts []rigToast
	next   uint64
}

// rigToast is one toast's message, by the write that put it there.
type rigToast struct {
	id  uint64
	msg string
}

// openRigLog turns the rig log on for s when $ARIA_RIG_LOG names a file:
// the backend is wrapped so the window's calls are recorded, the sampler
// starts, and the returned function wraps the emitter. Off, it changes
// nothing and the function returns its argument.
func openRigLog(ctx context.Context, s *Shell) func(app.Emitter) app.Emitter {
	path := os.Getenv(liveproof.Env)
	if path == "" {
		return func(e app.Emitter) app.Emitter { return e }
	}
	sink, err := liveproof.Open(path)
	if err != nil {
		rigLog.Warn("no rig log", liveproof.Env, path, "err", err)
		return func(e app.Emitter) app.Emitter { return e }
	}
	rigLog.Info("writing the rig log", "path", path)
	s.rig = &rigProbe{sink: sink}
	s.b = rigBackend{Backend: s.b, sink: sink, now: time.Now}
	go tick.Run(ctx, rigLog, tick.Tick{Name: "rig sample", Every: rigSampleEvery, Run: func() { s.rig.sample(time.Now()) }})
	return func(e app.Emitter) app.Emitter { return rigEmitter{next: e, sink: sink} }
}

// sample writes what the last presented frame drew.
func (r *rigProbe) sample(t time.Time) {
	r.mu.Lock()
	u := r.shown
	r.mu.Unlock()
	r.sink.Sample(t, u)
}

// frame makes what shows now the readings the sampler writes, stamped with
// the time the frame was drawn: ui.AfterFrame calls it after each frame
// the window presents (shell.go).
func (r *rigProbe) frame(now time.Time, signedIn bool) {
	if r == nil {
		return
	}
	u := r.cur
	u.Frame, u.SignedIn = now.UnixMilli(), signedIn
	if r.cur.Volume != nil {
		v := *r.cur.Volume
		u.Volume = &v
	}
	u.Toasts = nil
	for _, t := range r.toasts {
		u.Toasts = append(u.Toasts, t.msg)
	}
	r.mu.Lock()
	r.shown = u
	r.mu.Unlock()
}

// owned notes a write of reading and, where a scope is being made or run
// (a component's body, a watch's apply), has the scope take it back with
// clear when it goes or runs again, unless a later write replaced it.
func (r *rigProbe) owned(reading string, clear func()) {
	if r.gen == nil {
		r.gen = map[string]uint64{}
	}
	r.gen[reading]++
	g := r.gen[reading]
	ui.OnCleanup(func() {
		if r.gen[reading] == g {
			clear()
		}
	})
}

func (r *rigProbe) banner(kind, text string) {
	if r == nil {
		return
	}
	r.cur.Banner, r.cur.BannerText = kind, text
	r.owned("banner", func() { r.cur.Banner, r.cur.BannerText = "", "" })
}

// track is the track the bar shows; nil, the bar shows none, and its play
// button claims nothing (v0.11 drew both only with a track).
func (r *rigProbe) track(t *types.Track) {
	if r == nil {
		return
	}
	if t == nil {
		r.cur.Title, r.cur.Artists, r.cur.Play = "", "", ""
		return
	}
	names := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		names = append(names, a.Name)
	}
	r.cur.Title, r.cur.Artists = t.Name, strings.Join(names, ", ")
	r.owned("track", func() { r.cur.Title, r.cur.Artists = "", "" })
}

// play is the play button's label, written from its text's binding while
// the bar has a track; track(nil) takes it back.
func (r *rigProbe) play(label string) {
	if r == nil {
		return
	}
	r.cur.Play = label
}

func (r *rigProbe) readout(text string) {
	if r == nil {
		return
	}
	r.cur.Time = text
	r.owned("readout", func() { r.cur.Time = "" })
}

func (r *rigProbe) volume(v float64) {
	if r == nil {
		return
	}
	n := int(v + 0.5)
	r.cur.Volume = &n
	r.owned("volume", func() { r.cur.Volume = nil })
}

func (r *rigProbe) lyrics(state string, ly *types.Lyrics, err error) {
	if r == nil {
		return
	}
	v := &liveproof.LyricsView{State: state}
	if ly != nil {
		v.Lines, v.First = len(ly.Lines), firstWords(ly)
	}
	if err != nil {
		v.Error = err.Error()
	}
	r.cur.Lyrics = v
	r.owned("lyrics", func() { r.cur.Lyrics = nil })
}

// toast notes a toast on screen, until the scope that noted it runs again
// or goes: the toasts' step notes every toast showing each time it runs.
func (r *rigProbe) toast(msg string) {
	if r == nil {
		return
	}
	r.next++
	id := r.next
	r.toasts = append(r.toasts, rigToast{id, msg})
	ui.OnCleanup(func() {
		for i, t := range r.toasts {
			if t.id == id {
				r.toasts = append(r.toasts[:i:i], r.toasts[i+1:]...)
				return
			}
		}
	})
}

// firstWords is the first line of a set of lyrics that has any.
func firstWords(ly *types.Lyrics) string {
	for _, l := range ly.Lines {
		if w := strings.TrimSpace(l.Words); w != "" && w != "♪" {
			return w
		}
	}
	return ""
}

// rigEmitter writes each event to the rig log before passing it on.
type rigEmitter struct {
	next app.Emitter
	sink *liveproof.Sink
}

func (e rigEmitter) Emit(ev app.Event) {
	e.sink.Event(ev.EventName(), ev.Payload())
	e.next.Emit(ev)
}

// rigBackend records the calls a rig asks a person to make through the
// window. Everything else goes straight through.
type rigBackend struct {
	Backend
	sink *liveproof.Sink
	now  func() time.Time
}

func (b rigBackend) record(name string, arg *int64, start time.Time, err error) {
	c := liveproof.Cmd{Name: name, Arg: arg}
	if err != nil {
		c.Err = err.Error()
	}
	b.sink.Command(start, c)
}

func i64(n int64) *int64 { return &n }

func (b rigBackend) Pause() error {
	at := b.now()
	err := b.Backend.Pause()
	b.record("pause", nil, at, err)
	return err
}

func (b rigBackend) Resume() error {
	at := b.now()
	err := b.Backend.Resume()
	b.record("resume", nil, at, err)
	return err
}

func (b rigBackend) Next() error {
	at := b.now()
	err := b.Backend.Next()
	b.record("next", nil, at, err)
	return err
}

func (b rigBackend) Previous() error {
	at := b.now()
	err := b.Backend.Previous()
	b.record("previous", nil, at, err)
	return err
}

func (b rigBackend) Seek(positionMs int) error {
	at := b.now()
	err := b.Backend.Seek(positionMs)
	b.record("seek", i64(int64(positionMs)), at, err)
	return err
}

func (b rigBackend) SetVolume(percent int) error {
	at := b.now()
	err := b.Backend.SetVolume(percent)
	b.record("volume", i64(int64(percent)), at, err)
	return err
}

func (b rigBackend) UpdateCacheLimit(bytes uint64) error {
	at := b.now()
	err := b.Backend.UpdateCacheLimit(bytes)
	b.record("cache-limit", i64(int64(bytes)), at, err)
	return err
}

func (b rigBackend) GetLyrics(trackURI string) (*types.Lyrics, error) {
	at := b.now()
	ly, err := b.Backend.GetLyrics(trackURI)
	c := liveproof.Cmd{Name: "lyrics", URI: trackURI}
	switch {
	case err != nil:
		c.Err = err.Error()
	case ly == nil:
		c.Lyrics = &liveproof.LyricsResult{Null: true}
	default:
		c.Lyrics = &liveproof.LyricsResult{Lines: len(ly.Lines), First: firstWords(ly), SyncType: ly.SyncType}
	}
	b.sink.Command(at, c)
	return ly, err
}
