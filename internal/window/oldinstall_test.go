package window

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/srctest"
)

// electronEntry is the uninstall entry as the 0.8.2 installer wrote it
// (electron-builder 26.8.1, installer.nsh's registryAddInstallInfo, with
// this app's perMachine and uninstallDisplayName).
func electronEntry() map[string]string {
	return map[string]string{
		"DisplayName":          "aria.fm",
		"DisplayVersion":       "0.8.2",
		"UninstallString":      `"C:\Program Files\aria.fm\Uninstall aria.fm.exe" /allusers`,
		"QuietUninstallString": `"C:\Program Files\aria.fm\Uninstall aria.fm.exe" /allusers /S`,
		"Publisher":            "Cmdly",
	}
}

// registryWith is a registry holding entries by key, and the keys asked for.
func registryWith(entries map[string]map[string]string, asked *[]string) func(string) (map[string]string, bool) {
	return func(key string) (map[string]string, bool) {
		if asked != nil {
			*asked = append(*asked, key)
		}
		v, ok := entries[key]
		return v, ok
	}
}

// launchWithOldInstall is what main does after the settings notice: the
// shell on a ui.json in dir, told what the registry holds.
func launchWithOldInstall(t *testing.T, dir string, read func(string) (map[string]string, bool)) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if dir != "" {
		s.update(func() {
			s.uiPrefs = loadUIPrefs(filepath.Join(dir, "ui.json"))
			s.applyUIPrefs()
		})
	}
	old, found := findOldInstall(read)
	s.update(func() { s.noticeOldInstall(old, found) })
	settle(tt)
	return s, tt
}

// The per-machine 0.8.x install is still there after the per-user native
// installer ran: the app says so in the window, with the version that tells
// the two Settings entries apart and where to remove it, and says it once
// (aria.fm-i24e.11). Before this nothing in the app knew: the old app, its
// Start menu entry and its shortcuts stayed with no word about them.
func TestTheOldWindowsInstallIsAnnouncedOnce(t *testing.T) {
	dir := t.TempDir()
	var asked []string
	read := registryWith(map[string]map[string]string{electronUninstallKey: electronEntry()}, &asked)

	_, tt := launchWithOldInstall(t, dir, read)
	const start = "The old aria.fm (version 0.8.2) is still installed"
	if !settleUntil(tt, func() bool { return len(toastTexts(tt, start)) == 1 }) {
		t.Fatalf("no notice of the old install on screen: %q", tt.Texts())
	}
	shot(t, tt, "old-install-notice")
	got := toastTexts(tt, start)[0]
	for _, want := range []string{"beside this one", "Windows Settings ▸ Apps", "uninstall the aria.fm entry that says 0.8.2"} {
		if !strings.Contains(got, want) {
			t.Errorf("the notice lacks %q: %q", want, got)
		}
	}
	if len(asked) != 1 || asked[0] != electronUninstallKey {
		t.Errorf("read %q, want the 0.8.x installer's uninstall key alone", asked)
	}
	// Remembered where the sidebar and zoom are.
	raw, err := os.ReadFile(filepath.Join(dir, "ui.json"))
	var stored map[string]any
	if err != nil || json.Unmarshal(raw, &stored) != nil || stored["oldInstallNoticed"] != true {
		t.Fatalf("ui.json after the notice: %q (%v), want oldInstallNoticed", raw, err)
	}

	// The next launch, the old install still there: nothing more is said,
	// and a changed sidebar or zoom doesn't forget that it was.
	s2, tt2 := launchWithOldInstall(t, dir, read)
	if n := len(toastTexts(tt2, "The old aria.fm")); n != 0 || len(s2.toasts.items) != 0 {
		t.Errorf("the second launch raised the notice again: %q", tt2.Texts())
	}
	s2.update(func() { s2.zoomStep(+1, ui.Current().Now()) })
	settle(tt2)
	s3, tt3 := launchWithOldInstall(t, dir, read)
	if len(s3.toasts.items) != 0 || s3.zoom().factor != 1.1 {
		t.Errorf("after a zoom change: %d notices and zoom %v, want none and 1.1: %q", len(s3.toasts.items), s3.zoom().factor, tt3.Texts())
	}
}

// With nowhere to keep the mark (no user-data directory), it is still said.
func TestTheOldWindowsInstallIsAnnouncedWithNoPlaceToRememberIt(t *testing.T) {
	entry := electronEntry()
	delete(entry, "DisplayVersion")
	_, tt := launchWithOldInstall(t, "", registryWith(map[string]map[string]string{electronUninstallKey: entry}, nil))
	if !settleUntil(tt, func() bool { return len(toastTexts(tt, "An older aria.fm is still installed")) == 1 }) {
		t.Fatalf("no notice: %q", tt.Texts())
	}
	if got := toastTexts(tt, "An older aria.fm")[0]; !strings.Contains(got, "uninstall the older of the two aria.fm entries") {
		t.Errorf("with no version to name, the notice reads %q", got)
	}
}

// Only the 0.8.x installer's own entry counts, and nothing is said without
// it: a machine that never had the Electron app, one where it was removed,
// the native app's own entry, another product on that key, an entry with
// no uninstaller, and every system that is not Windows.
func TestNoOldInstallNoNotice(t *testing.T) {
	nativeKey := `Software\Microsoft\Windows\CurrentVersion\Uninstall\fm.aria.desktop`
	other := electronEntry()
	other["DisplayName"] = "Some Other Player"
	broken := electronEntry()
	broken["UninstallString"] = "  "
	for _, tc := range []struct {
		name string
		read func(string) (map[string]string, bool)
	}{
		{"no entry", registryWith(nil, nil)},
		{"the native app's own entry", registryWith(map[string]map[string]string{nativeKey: electronEntry()}, nil)},
		{"another product on the key", registryWith(map[string]map[string]string{electronUninstallKey: other}, nil)},
		{"an entry with no uninstaller", registryWith(map[string]map[string]string{electronUninstallKey: broken}, nil)},
		{"no registry", nil},
	} {
		dir := t.TempDir()
		s, tt := launchWithOldInstall(t, dir, tc.read)
		if len(s.toasts.items) != 0 {
			t.Errorf("%s: a notice was raised: %q", tc.name, tt.Texts())
		}
		if _, err := os.Stat(filepath.Join(dir, "ui.json")); err == nil {
			t.Errorf("%s: ui.json was written with nothing to remember", tc.name)
		}
	}
	if (machineUninstallEntry != nil) != (runtime.GOOS == "windows") {
		t.Errorf("machineUninstallEntry set: %v on %s; only Windows has the registry", machineUninstallEntry != nil, runtime.GOOS)
	}
}

// The key is the one electron-builder derives for this app: a version 5
// UUID of the appId in electron-builder's namespace (NsisTarget.js:
// UUID.v5(appInfo.id, ELECTRON_BUILDER_NS_UUID)), under the uninstall list.
func TestTheElectronUninstallKeyIsDerivedFromTheAppID(t *testing.T) {
	want := `Software\Microsoft\Windows\CurrentVersion\Uninstall\` +
		uuidV5("50e065bc-3134-11e6-9bab-38c9862bdaf3", "fm.aria.desktop")
	if electronUninstallKey != want {
		t.Errorf("electronUninstallKey = %q, want %q", electronUninstallKey, want)
	}
	// The identifier the native build keeps on purpose (mygo.json) is the
	// appId that UUID was made from.
	raw, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var conf struct {
		Identifier string `json:"identifier"`
		Windows    struct {
			InstallerInclude string `json:"installerInclude"`
		} `json:"windows"`
	}
	if err := json.Unmarshal(raw, &conf); err != nil || conf.Identifier != "fm.aria.desktop" {
		t.Errorf("mygo.json's identifier is %q (%v); the key above is derived from fm.aria.desktop", conf.Identifier, err)
	}
	// The installer hook that would run the old uninstaller has never run
	// anywhere (packaging/README.md). Wiring one in is a decision that
	// follows a run on Windows, not a line added in passing.
	if conf.Windows.InstallerInclude != "" {
		t.Errorf("mygo.json includes %q in the Windows installer; packaging/README.md says what must be run on Windows first, and this test changes with that record", conf.Windows.InstallerInclude)
	}
}

// main tells the shell for the real app only, after ui.json is loaded, and
// the Windows side only reads.
func TestMainLooksForTheOldInstall(t *testing.T) {
	fixture, real := srctest.FuncSource(t, "open.go", "OpenFixture"), srctest.FuncSource(t, "open.go", "OpenLive")
	if strings.Contains(fixture, "noticeOldInstall(") {
		t.Error("the fixture run looks for an old install")
	}
	load := strings.Index(real, "s.uiPrefs = loadUIPrefs(")
	find := strings.Index(real, "findOldInstall(machineUninstallEntry)")
	notice := strings.Index(real, "s.noticeOldInstall(old, found)")
	if load < 0 || find < 0 || notice < 0 || load >= find || find >= notice {
		t.Errorf("main.go: ui.json loaded at %d, findOldInstall at %d, noticeOldInstall at %d; want them in that order", load, find, notice)
	}

	win, err := os.ReadFile("oldinstall_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(win)
	for _, write := range []string{"CreateKey", "DeleteKey", "DeleteValue", "SetStringValue", "SetDWordValue", "ALL_ACCESS", "SET_VALUE", "WRITE", "exec.", "ShellExecute"} {
		if strings.Contains(code, write) {
			t.Errorf("oldinstall_windows.go uses %s; the app only reads the old install's entry", write)
		}
	}
	if !strings.Contains(code, "registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE|view)") {
		t.Error("oldinstall_windows.go no longer opens the key under HKEY_LOCAL_MACHINE to query its values")
	}
}

// uuidV5 is RFC 4122's name-based UUID over SHA-1.
func uuidV5(namespace, name string) string {
	ns, err := hex.DecodeString(strings.ReplaceAll(namespace, "-", ""))
	if err != nil {
		panic(err)
	}
	sum := sha1.Sum(append(ns, name...))
	u := sum[:16]
	u[6] = u[6]&0x0f | 0x50
	u[8] = u[8]&0x3f | 0x80
	x := hex.EncodeToString(u)
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}
