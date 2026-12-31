package window

import (
	"aria.fm/internal/theme"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Shell's state is plain fields; one revision signal makes it
// reactive (PORTING.md, aria.fm-gt8g). Every write to the state bumps
// rev, through update or act, and every binding that reads the state
// reads rev first, through the helpers below. Bindings rerun on each
// revision and change nothing when their value did not; structure remounts
// only when its condition or key changes.

// touch bumps the revision, waking every binding that reads Shell state.
// Writes go through update or act, which call it; call it directly only
// from code that already runs on the main thread outside both, as the
// tests' settle does.
func (s *Shell) touch() {
	if s.rev == nil || s.inTouch {
		return
	}
	s.inTouch = true
	s.housekeep()
	s.inTouch = false
	s.rev.Update(func(n uint64) uint64 { return n + 1 })
}

// housekeep is what the v0.11 root ran on every frame, run after every
// write instead, before the revision that shows it (PORTING.md). Each
// step changes state only when it has something to do, writes fields
// directly, and never calls touch: the revision after it shows its writes
// too. A step that needs time to pass rather than a write asks the clock.
func (s *Shell) housekeep() {
	// A session that has ended takes its state with it (session.go).
	s.watchSession()
	// The Library is in view while it is the page in front (libraryShown).
	if len(s.nav.stack) > 0 && s.nav.current().kind != "library" {
		s.songs.visible = false
	}
	s.warmAccount()
	s.noteHeard()
	s.noteLibrary()
	// The steps below need the window: its clock and timers, its
	// clipboard. win.Update runs a write with no window current when its
	// window is not connected, as on the way out, and ui.Current panics
	// there (aria.fm-gt8g.30). They wait for the next write that has one.
	c, ok := currentWindow()
	if !ok {
		return
	}
	s.evictPendingPlay(c)
	s.revealLoad(c)
	s.retryReads(c)
	if s.pendingClipboard != "" {
		c.WriteClipboard(s.pendingClipboard)
		s.pendingClipboard = ""
	}
}

// currentWindow is ui.Current, or false where no window is current.
func currentWindow() (c *ui.Context, ok bool) {
	defer func() {
		if recover() != nil {
			c, ok = nil, false
		}
	}()
	return ui.Current(), true
}

// act wraps a handler that changes Shell state, so the change is seen:
// .OnClick(s.act(func() { s.queueOpen = true })).
func (s *Shell) act(fn func()) func() {
	return func() {
		// Everything a handler does is anchored to the instant it ran, as
		// the frame's clock anchored it in v0.11 (aria.fm-epux.9).
		s.now = ui.Current().Now()
		fn()
		s.touch()
	}
}

// tickClock moves the Shell's clock (s.now) and, while something plays,
// asks to run again at the bar's next tick: the timestamp beside the seek
// line changes once a second, and paused nothing moves (aria.fm-yvdb).
// The root starts it when playback starts; the seek line itself glides
// from its Draw, which reads the clock at paint time.
func (s *Shell) tickClock() {
	if !s.st.clk.running || s.st.dragging {
		return
	}
	c := ui.Current()
	s.now = c.Now()
	s.syncGlide(s.now)
	c.After(s.st.clk.untilTick(s.now, float64(s.st.durationMs())), s.act(s.tickClock))
}

// follow subscribes the binding running to the Shell's state.
func (s *Shell) follow() {
	if s.rev != nil {
		s.rev.Get()
	}
}

// bind wraps fn, which reads Shell state, into a binding that follows it.
func bind[T any](s *Shell, fn func() T) func() T {
	return func() T {
		s.follow()
		return fn()
	}
}

// text is bind for a text's binding.
func (s *Shell) text(fn func() string) func() string { return bind(s, fn) }

// when is bind for a condition: ui.Show(s.when(func() bool { … }), …).
func (s *Shell) when(fn func() bool) func() bool { return bind(s, fn) }

// color is bind for a color, the form every theme token takes in a style
// (the tokens move as a theme fades in): s.TextColor(s.color(func()
// s.Color { return k.MutedForeground })).
func (s *Shell) color(fn func() style.Color) func() style.Color { return bind(s, fn) }

// newRev makes the revision signal; newShell calls it.
func newRev() *ui.Signal[uint64] { return ui.NewSignal[uint64](0) }

// tokenOf is a theme token as a binding, and tokenAlpha one at an alpha:
// the tokens move while a theme fades in, so the colors given this way
// follow them (aria.fm-gt8g). c points at a field of s.k.
func (s *Shell) tokenOf(c *style.Color) func() style.Color {
	return s.color(func() style.Color { return *c })
}

func (s *Shell) tokenAlpha(c *style.Color, a float32) func() style.Color {
	return s.color(func() style.Color { return theme.WithAlpha(*c, a) })
}

// fixed is a binding of a value that does not change, for a helper that
// takes a binding where the caller's value is made again with its
// component (inside a ui.DynamicOn keyed by it) (aria.fm-gt8g).
func fixed[T any](v T) func() T { return func() T { return v } }
