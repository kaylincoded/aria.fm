package window

import (
	"reflect"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
)

// testNow is the tester's clock, what v0.11's tt.Now() read: mygo 1.0's
// Tester keeps it unexported, and the tests that tell dates and
// countdowns from it need it exactly, not the wall clock it started at
// (aria.fm-gt8g).
func testNow(tt *ui.Tester) time.Time {
	f := reflect.ValueOf(tt).Elem().FieldByName("now")
	return *(*time.Time)(unsafe.Pointer(f.UnsafeAddr()))
}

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
