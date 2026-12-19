package window

import "github.com/egoist/mygo/ui"

// onShell runs fn, a change the test makes to the shell's state, on the
// shell's window as a handler does, with the revision after it, and runs
// the frame that shows it: what a v0.11 test's plain write and the frame
// after it were, now that a view follows only what bumps the revision
// (aria.fm-gt8g). A write a settle follows anyway can go through s.update
// instead, which the settle lands.
func onShell(s *Shell, tt *ui.Tester, fn func()) {
	s.post(s.act(fn))
	tt.Frame()
}
