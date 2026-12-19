package window

import "github.com/egoist/mygo/ui"

// The Shell's state is plain fields; one revision signal makes it
// reactive (PORTING-1.0.md, aria.fm-gt8g). Every write to the state bumps
// rev, through update or act, and every binding that reads the state
// reads rev first, through the helpers below. Bindings rerun on each
// revision and change nothing when their value did not; structure remounts
// only when its condition or key changes.

// touch bumps the revision, waking every binding that reads Shell state.
// Writes go through update or act, which call it; call it directly only
// from code that already runs on the main thread outside both, as the
// tests' settle does.
func (s *Shell) touch() {
	if s.rev != nil {
		s.rev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// act wraps a handler that changes Shell state, so the change is seen:
// .OnClick(s.act(func() { s.queueOpen = true })).
func (s *Shell) act(fn func()) func() {
	return func() {
		fn()
		s.touch()
	}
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

// newRev makes the revision signal; newShell calls it.
func newRev() *ui.Signal[uint64] { return ui.NewSignal[uint64](0) }
