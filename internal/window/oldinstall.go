package window

import "strings"

// The 0.8.x install that the native one does not replace on Windows
// (aria.fm-i24e.11).
//
// The Electron releases' installer was electron-builder's NSIS one, per
// machine: Program Files, an uninstall entry under HKEY_LOCAL_MACHINE, an
// elevation prompt. The native installer is MyGo's, per user:
// %LOCALAPPDATA%\Programs\aria.fm, an entry under HKEY_CURRENT_USER, no
// prompt. So the upgrade installs beside the old app and leaves it there,
// with its Start menu entry and shortcuts still opening it.
//
// The native app can't remove it (that takes elevation, and an installer
// run nobody has watched), but it can tell that it is there and say so,
// once, with what to do. The installer hook that would remove it is
// written up, not shipped: packaging/README.md, "Windows: the per-machine
// Electron install".

// electronUninstallKey is where the 0.8.x installer registered itself, under
// HKEY_LOCAL_MACHINE: electron-builder names the key after a UUID it derives
// from the appId (v5, in its own namespace
// 50e065bc-3134-11e6-9bab-38c9862bdaf3), which for fm.aria.desktop is this
// one. The native app's own entry is named fm.aria.desktop and is under
// HKEY_CURRENT_USER; the two never meet.
const electronUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\788db0e7-d915-59cd-8f13-b900c46771d2`

// oldInstall is the Electron install that is still on the machine.
type oldInstall struct {
	version string // its DisplayVersion, "" if the entry has none
}

// machineUninstallEntry reads the values of an uninstall entry under
// HKEY_LOCAL_MACHINE; ok is false when there is no such key. Windows sets
// it (oldinstall_windows.go); it is nil everywhere else, where no package
// was ever installed beside its successor.
var machineUninstallEntry func(key string) (values map[string]string, ok bool)

// findOldInstall reports the Electron install if its uninstall entry is
// still there, which is also what lists it in Settings ▸ Apps. An entry
// with no uninstaller to run, or under another product's name, is not it.
func findOldInstall(read func(key string) (map[string]string, bool)) (oldInstall, bool) {
	if read == nil {
		return oldInstall{}, false
	}
	values, ok := read(electronUninstallKey)
	if !ok || strings.TrimSpace(values["UninstallString"]) == "" {
		return oldInstall{}, false
	}
	// uninstallDisplayName was "${productName}"; a per-user install of the
	// same build would carry a suffix after it.
	if !strings.HasPrefix(values["DisplayName"], "aria.fm") {
		return oldInstall{}, false
	}
	return oldInstall{version: strings.TrimSpace(values["DisplayVersion"])}, true
}

// oldInstallNoticeText says the old version is still installed and how to
// remove it. Both entries in Settings ▸ Apps are named aria.fm, so the
// version is what tells them apart.
func oldInstallNoticeText(old oldInstall) string {
	if old.version == "" {
		return "An older aria.fm is still installed beside this one, with its own Start menu entry. To remove it, open Windows Settings ▸ Apps and uninstall the older of the two aria.fm entries."
	}
	return "The old aria.fm (version " + old.version + ") is still installed beside this one, with its own Start menu entry. To remove it, open Windows Settings ▸ Apps and uninstall the aria.fm entry that says " + old.version + "."
}

// noticeOldInstall says that once: a toast that waits for the listener, as
// the settings notice does, and a mark in ui.json so that later launches
// stay quiet while the old install is still there. With no place to keep
// the mark it is said at each launch.
func (s *Shell) noticeOldInstall(old oldInstall, found bool) {
	if !found {
		return
	}
	if p := s.uiPrefs; p != nil {
		if p.file.OldInstallNoticed {
			return
		}
		p.file.OldInstallNoticed = true
		s.saveUIPrefs()
	}
	s.toastSticky(oldInstallNoticeText(old), toastWarn, "")
}
