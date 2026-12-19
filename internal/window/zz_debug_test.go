package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestZZDebugTicks(t *testing.T) {
	_, tt, calls := devicesShell(t, 1280, 800)
	on, held := place(t, tt, "This computer"), place(t, tt, "Office speaker")
	t.Log(on, held)
	drain(calls)
	tt.ClickAt(ui.Point{X: held.X + held.W/2, Y: held.Y + held.H/2})
	arrive(tt)
	t.Log("held", called(calls))
	tt.ClickAt(ui.Point{X: on.X + on.W/2, Y: on.Y + on.H/2})
	arrive(tt)
	t.Log("on", called(calls))
}
