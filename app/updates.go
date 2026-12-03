package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"aria.fm/internal/settings"
	"aria.fm/internal/updater"
	"aria.fm/internal/work"
)

// Version reporting and self-update: what the app thinks it is, whether a
// newer build exists, and whether this install is allowed to replace itself.
// A package-manager install must never be overwritten by an in-app update;
// IsManagedInstall gates the update UI.

// version is the build version. Release builds override it via
// -ldflags "-X aria.fm/app.version=vX.Y.Z" (see scripts/package-native.sh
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
	return updater.EffectiveChannel(a.GetSettings().Update.Channel, a.GetVersion())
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
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Update.Channel = ch
	}); err != nil {
		return err
	}
	work.Go(updateLog, "checkAndNotify", a.checkAndNotify)
	return nil
}

// ApplyUpdate downloads the given release asset and applies it: on unix by
// swapping the binary (effective next launch), on windows by launching the
// installer (see UpdateInfo.Method).
func (a *App) ApplyUpdate(downloadURL string) error {
	_, err := updater.DownloadAndApply(a.ctx, downloadURL)
	if err != nil {
		updateLog.Warn("ApplyUpdate", "err", err)
	}
	return err
}

// IsManagedInstall reports whether the binary lives somewhere a package
// manager owns it (a system prefix, or a directory the user can't write to),
// where the self-updater would fail.
//
// An executable that can't be located is not known to be anyone's, so the
// answer is no and the update controls show. What they then say agrees with
// that (aria.fm-i24e.33): the updater reports such an install as one that
// can't update itself, on a check and on an apply alike
// (updater.UnknownExecutableError), where the apply used to fail with
// "locate executable" after the check had offered the update.
func (a *App) IsManagedInstall() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return managedInstall(runtime.GOOS, exe, os.Getenv)
}

// managedInstall is IsManagedInstall for a given executable and environment.
func managedInstall(goos, exe string, getenv func(string) string) bool {
	// Windows installs fail the write probe below, but the updater re-runs
	// the installer, which elevates itself. Only Store (MSIX) packages under
	// \WindowsApps\ are managed.
	if goos == "windows" {
		return strings.Contains(strings.ToLower(exe), `\windowsapps\`)
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if strings.HasPrefix(exe, "/usr/") || strings.HasPrefix(exe, "/opt/") {
		return true
	}
	// An AppImage's executable is inside its read-only squashfs mount, so
	// the probe beside it always failed and the one self-updating Linux
	// install read as managed. What the updater replaces is the .AppImage
	// file: probe where that lives (aria.fm-i24e.19.10).
	if goos == "linux" {
		if image := runningAppImage(exe, getenv); image != "" {
			// Moved or renamed while it runs: there is no file to probe
			// beside, and it is no package's. The updater refuses the
			// update and says why (aria.fm-i24e.33).
			var moved *updater.AppImageMovedError
			if errors.As(updater.AppImageInPlace(image), &moved) {
				return false
			}
			return !canWriteDir(filepath.Dir(image))
		}
	}
	return !canWriteDir(filepath.Dir(exe))
}

// runningAppImage is the .AppImage file a process with this executable and
// environment was started from, or "" when it wasn't started from one. The
// updater owns the answer (updater.AppImageOf), so the probe here, the file
// an update replaces and the file "Restart now" starts are always the same
// one (aria.fm-i24e.21).
func runningAppImage(exe string, getenv func(string) string) string {
	return updater.AppImageOf(exe, getenv)
}

// RunningAppImage is the .AppImage file this process was started from, or ""
// when it wasn't started from one: what "Restart now" has to start after an
// update, in place of the executable inside the old mount
// (aria.fm-i24e.19.11).
func RunningAppImage() string {
	return updater.RunningAppImage()
}

// canWriteDir reports whether a file can be made in dir, which is what
// replacing a file there takes.
func canWriteDir(dir string) bool {
	probe, err := os.CreateTemp(dir, ".aria-wtest-")
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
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
	return a.updateSettings(func(s *settings.Settings) {
		s.Update.AutoCheck = on
	})
}

// autoCheckUpdates runs a one-shot update check on launch when the
// preference is on, emitting update:available so the UI can surface an
// unobtrusive notice. Fire-and-forget; failures are logged only.
func (a *App) autoCheckUpdates() {
	if !a.GetSettings().Update.AutoCheck {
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
		updateLog.Warn("auto update check", "err", err)
		return
	}
	switch {
	case info.Available:
		updateLog.Info("update available", "version", info.Version)
		a.emitEvent("update:available", info)
	case info.Status == updater.StatusNoAsset:
		// No toast, but the log must distinguish this from being current
		// (aria.fm-dsvh).
		updateLog.Info("update exists but no asset applies to this install — self-update cannot proceed here",
			"version", info.Version)
	}
}

// Version is the build's version, for a caller with no App yet (the
// command line's --version).
func Version() string { return version }
