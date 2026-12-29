package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Undo and redo in a search field search for the text they bring back
// (aria.fm-6mlc). Until MyGo v1.0.0-beta.18 they changed the field without
// its OnChange (egoist/mygo#4635), so the results stayed those of the text
// that was gone.
func TestUndoSearchesAgain(t *testing.T) {
	check := func(t *testing.T, tt *ui.Tester, query func() string) {
		t.Helper()
		typed := query()
		if typed == "" {
			t.Fatal("nothing was typed, so nothing is tested")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		settle(tt)
		undone := query()
		if undone == typed {
			t.Errorf("after undo the query is still %q", undone)
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		settle(tt)
		if got := query(); got != typed {
			t.Errorf("after redo the query is %q, want %q", got, typed)
		}
	}
	t.Run("palette", func(t *testing.T) {
		s, tt, _ := openPalette(t, 1280, 800, "night")
		check(t, tt, func() string { return s.paletteState().query })
	})
	t.Run("search page", func(t *testing.T) {
		s, tt, _ := openSearch(t, 1280, 800)
		typeSearch(tt, "night", searchDebounce)
		check(t, tt, func() string { return pageState(s, route{kind: "search"}, func() *searchState { return nil }).query })
	})
}
