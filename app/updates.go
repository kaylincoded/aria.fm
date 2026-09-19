package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"aria.fm/internal/settings"
	"aria.fm/internal/updater"
)

// Version reporting and self-update: what the app thinks it is, whether a
// newer build exists, and whether this install is allowed to replace itself.
//
// IsManagedInstall is the load-bearing one — a package-manager install must
// never be overwritten by an in-app update, and the update UI is gated on it.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// GetVersion returns the build version. Replaced by a build-time -ldflags
// injection once we wire up Taskfile build targets.
// version is the build version. Release builds override it via
// -ldflags "-X aria.fm/app.version=vX.Y.Z" (see scripts/package-linux.sh
// + CI). The dev default makes the self-updater treat any real release
// as newer.
var version = "0.0.0-dev"

// CheckForUpdate queries the GitLab releases API for a newer version.
// Backs the Preferences ▸ About "Check for updates" button.
func (a *App) CheckForUpdate() (*updater.UpdateInfo, error) {
	return updater.CheckForUpdate(a.ctx, a.GetVersion())
}

// ApplyUpdate downloads the given release asset and applies it: on unix
// a swap over the running binary (effective next launch — the frontend
// prompts a restart), on windows a launched installer that takes over
// (the frontend says so; see UpdateInfo.Method).
func (a *App) ApplyUpdate(downloadURL string) error {
	_, err := updater.DownloadAndApply(a.ctx, downloadURL)
	if err != nil {
		log.Printf("aria: ApplyUpdate: %v", err)
	}
	return err
}

// IsManagedInstall reports whether the binary lives somewhere a package
// manager owns it — a system prefix, or a directory the user can't write
// to. The in-app self-updater is meaningless (and would fail) there:
// updates flow through pacman/apt/etc. The About tab uses this to swap
// the update controls for a "managed by your package manager" note.
func (a *App) IsManagedInstall() bool {
	// Windows installs (NSIS, perMachine under Program Files) fail the
	// write probe below, but no package manager owns them — the updater
	// re-runs the installer, which brings its own UAC elevation. The
	// exception is a Microsoft Store (MSIX) package: those live under
	// \WindowsApps\ and update through the Store.
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return false
		}
		return strings.Contains(strings.ToLower(exe), `\windowsapps\`)
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if strings.HasPrefix(exe, "/usr/") || strings.HasPrefix(exe, "/opt/") {
		return true
	}
	// Probe write access to the install dir — a non-writable location
	// can't be self-updated regardless of prefix.
	dir := filepath.Dir(exe)
	probe, err := os.CreateTemp(dir, ".aria-wtest-")
	if err != nil {
		return true
	}
	name := probe.Name()
	probe.Close()
	os.Remove(name)
	return false
}

// SetAutoCheckUpdates persists the auto-check-on-launch preference
// (Preferences ▸ General toggle).
func (a *App) SetAutoCheckUpdates(on bool) error {
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.AutoCheck = on
	})
}

// autoCheckUpdates runs a one-shot update check on launch when the
// preference is on, emitting update:available so the UI can surface an
// unobtrusive notice. Fire-and-forget; failures are logged only.
func (a *App) autoCheckUpdates() {
	if !a.settings.Get().Update.AutoCheck {
		return
	}
	// Package-manager installs update through the package manager; an
	// in-app nudge the user can't act on would just be noise.
	if a.IsManagedInstall() {
		return
	}
	info, err := updater.CheckForUpdate(a.ctx, a.GetVersion())
	if err != nil {
		log.Printf("aria: auto update check: %v", err)
		return
	}
	switch {
	case info.Available:
		log.Printf("aria: update available: %s", info.Version)
		a.emitEvent("update:available", info)
	case info.Status == updater.StatusNoAsset:
		// No toast: there is nothing the user can act on at launch. But the
		// log has to distinguish this from being current, because those
		// reading the same was the whole cost of aria.fm-dsvh.
		log.Printf("aria: update %s exists but no asset applies to this install — "+
			"self-update cannot proceed here", info.Version)
	}
}
