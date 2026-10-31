package app

import (
	"fmt"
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
// A package-manager install must never be overwritten by an in-app update;
// IsManagedInstall gates the update UI.

// version is the build version. Release builds override it via
// -ldflags "-X aria.fm/app.version=vX.Y.Z" (see scripts/package-linux.sh
// + CI). The dev default makes the self-updater treat any real release
// as newer.
var version = "0.0.0-dev"

// CheckForUpdate queries the GitLab releases API for a newer version on
// this install's channel. Backs the Preferences ▸ About "Check for
// updates" button.
func (a *App) CheckForUpdate() (*updater.UpdateInfo, error) {
	return updater.CheckForUpdate(a.ctx, a.GetVersion(), a.updateChannel())
}

// updateChannel is the channel this install follows: the one chosen in
// Preferences, else the one its build came from.
func (a *App) updateChannel() updater.Channel {
	return updater.EffectiveChannel(a.settings.Get().Update.Channel, a.GetVersion())
}

// GetUpdateChannel reports the channel this install follows, "stable" or
// "beta" (aria.fm-pekr.2), for the Preferences Updates control.
func (a *App) GetUpdateChannel() string {
	return string(a.updateChannel())
}

// SetUpdateChannel persists the channel, "stable" or "beta", and checks
// again on it, so switching to beta surfaces a waiting candidate at once.
// Switching back to stable never downgrades: an install on a candidate
// stays there until a release at least as new ships.
func (a *App) SetUpdateChannel(ch string) error {
	switch updater.Channel(ch) {
	case updater.ChannelStable, updater.ChannelBeta:
	default:
		return fmt.Errorf("update channel %q: want %q or %q", ch, updater.ChannelStable, updater.ChannelBeta)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Update.Channel = ch
	}); err != nil {
		return err
	}
	go a.checkAndNotify()
	return nil
}

// ApplyUpdate downloads the given release asset and applies it: on unix by
// swapping the binary (effective next launch), on windows by launching the
// installer (see UpdateInfo.Method).
func (a *App) ApplyUpdate(downloadURL string) error {
	_, err := updater.DownloadAndApply(a.ctx, downloadURL)
	if err != nil {
		log.Printf("aria: ApplyUpdate: %v", err)
	}
	return err
}

// IsManagedInstall reports whether the binary lives somewhere a package
// manager owns it (a system prefix, or a directory the user can't write to),
// where the self-updater would fail.
func (a *App) IsManagedInstall() bool {
	// Windows installs fail the write probe below, but the updater re-runs
	// the installer, which elevates itself. Only Store (MSIX) packages under
	// \WindowsApps\ are managed.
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

// GetInstallSource reports who installed this copy when it was not the app
// itself (aria.fm-pekr.8): Preferences shows a package-managed install the
// command that moves it to the other channel, in place of the Stable / Beta
// control, which only a self-updating install can follow.
func (a *App) GetInstallSource() updater.InstallSource {
	return updater.DetectInstallSource(a.IsManagedInstall())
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
	a.checkAndNotify()
}

// checkAndNotify checks on this install's channel and emits
// update:available when there is something to apply.
func (a *App) checkAndNotify() {
	// Before Startup there is no context to check under.
	if a.ctx == nil {
		return
	}
	// Package-manager installs update through the package manager; an
	// in-app nudge the user can't act on would just be noise.
	if a.IsManagedInstall() {
		return
	}
	info, err := a.CheckForUpdate()
	if err != nil {
		log.Printf("aria: auto update check: %v", err)
		return
	}
	switch {
	case info.Available:
		log.Printf("aria: update available: %s", info.Version)
		a.emitEvent("update:available", info)
	case info.Status == updater.StatusNoAsset:
		// No toast, but the log must distinguish this from being current
		// (aria.fm-dsvh).
		log.Printf("aria: update %s exists but no asset applies to this install — "+
			"self-update cannot proceed here", info.Version)
	}
}
