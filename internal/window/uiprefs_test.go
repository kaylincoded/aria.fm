package window

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// App.tsx's aria.sidebarMode and lib/zoom's key: the sidebar width and the
// zoom are the listener's choices and survive a restart. A default is the
// absence of a choice, not a stored value, so a future default reaches
// everyone who never chose (lib/zoom's removeItem).
func TestUIPrefsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() {
		s.uiPrefs = loadUIPrefs(path)
		s.applyUIPrefs()
	})
	settle(tt)
	if err := tt.Click("Collapse sidebar"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.update(func() { s.zoomStep(+1, ui.Current().Now()) })
	settle(tt)

	again, tt2, _ := newTestShell(t, 1280, 800, false)
	again.update(func() {
		again.uiPrefs = loadUIPrefs(path)
		again.applyUIPrefs()
	})
	settle(tt2)
	if again.sidebarMode != "rail" {
		t.Errorf("sidebar %q after a restart, want rail", again.sidebarMode)
	}
	if z := again.zoom(); z.factor != 1.1 || !z.announced.IsZero() {
		t.Errorf("zoom %v (announced %v) after a restart, want 1.1 applied silently", z.factor, z.announced)
	}

	// Back to the defaults: nothing stays stored.
	again.update(func() {
		again.sidebarMode = "auto"
		again.saveUIPrefs()
		again.zoomReset(ui.Current().Now())
	})
	settle(tt2)
	raw, _ := os.ReadFile(path)
	if string(raw) != "{}\n" {
		t.Errorf("defaults stored as %q", raw)
	}
}

// A mode the file doesn't know reads as auto, as App.tsx's guard does.
func TestUIPrefsUnknownSidebarMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	if err := os.WriteFile(path, []byte(`{"sidebarMode":"sideways"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := loadUIPrefs(path); p.sidebarMode() != "auto" {
		t.Errorf("a bad mode read as %q", p.sidebarMode())
	}
}
