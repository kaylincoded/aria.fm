package repocheck

import (
	"strings"
	"testing"
)

// The parity ledger has a row for every file the Electron shell had
// (aria.fm-i24e.19.52). electron/build/* and electron/package.json had none,
// so nothing recorded what became of the icons, the installer hooks or the
// packaging configuration; and gap 5 said the crash output is always set,
// which is not what applog.go does.
func TestParityLedgerCoversTheElectronBuildFiles(t *testing.T) {
	ledger := read(t, "internal/window/PARITY.md")
	_, electron, ok := strings.Cut(ledger, "\n## electron/\n")
	if !ok {
		t.Fatal("PARITY.md has no electron/ table")
	}
	electron, _, _ = strings.Cut(electron, "\n## ")
	// v0.8.2's electron/build and package.json, by file.
	for _, file := range []string{
		"build/icon.png", "build/icon.icns", "build/icon.ico",
		"build/aria-monogram.svg", "build/aria-monogram-plate.svg",
		"build/installer.nsh", "package.json",
	} {
		if !strings.Contains(electron, "`"+file+"`") {
			t.Errorf("PARITY.md's electron/ table has no row for %s", file)
		}
	}
	if strings.Contains(ledger, "`debug.SetCrashOutput` always") {
		t.Errorf("PARITY.md gap 5 says debug.SetCrashOutput is always set; it is set with a terminal only")
	}
}
