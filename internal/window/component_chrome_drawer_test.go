package window

import (
	"testing"
)

// Below xs the nav is a drawer over the page, and "every action closes it,
// or it eats the next tap" (App.tsx:618-654): its Preferences button opens
// Preferences and closes the drawer (`setPreferencesOpen(true);
// setNavOpen(false)`), where the drawer used to stay open under the modal
// and cover the page once it closed (aria.fm-i24e.19.50).
func TestDrawerPreferencesClosesTheDrawer(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 760, false)
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.navOpen {
		t.Fatal("the drawer did not open")
	}
	if err := tt.Click("Preferences (" + modKeyName() + "+,)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.preferencesOpen {
		t.Fatal("Preferences did not open")
	}
	shot(t, tt, "drawer-preferences-420")
	if s.navOpen {
		t.Error("the nav drawer is still open under Preferences")
	}
	s.update(func() { s.closePreferences() })
	settle(tt)
	if _, ok := tt.Find("Close navigation"); ok {
		t.Error("with Preferences closed again, the drawer's scrim covers the page")
	}
}
