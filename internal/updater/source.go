package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// InstallSource is who installed this copy of the app, when it was not the
// app itself (aria.fm-pekr.8). A package manager's install cannot follow
// the in-app update channel, so Preferences shows the command that moves it
// to the other channel instead of the Stable / Beta control.
type InstallSource struct {
	// Manager is "aur", "copr", "apt", "flatpak" or "homebrew", or
	// "unknown" for a managed install that left no marker.
	Manager string `json:"manager"`
	// Package is the package the manager installed, e.g. "aria-fm-bin".
	Package string `json:"package"`
	// Channel is the channel the package follows: its beta variant
	// ("aria-fm-beta-bin") follows beta, everything else stable.
	Channel Channel `json:"channel"`
	// OtherPackage is the package of the other channel, where one exists.
	OtherPackage string `json:"other_package"`
	// SwitchCommand moves the install to OtherPackage, for the user to run
	// in a terminal; empty when no channel exists for this manager yet, or
	// no helper that can run it was found.
	SwitchCommand string `json:"switch_command"`
}

// installSourceFile is the marker each package writes: one line,
// "<manager> <package>", e.g. "aur aria-fm-bin". AUR and RPM install the
// same tarball to the same paths, so nothing about the binary itself can
// tell them apart, and asking pacman/rpm/dpkg who owns it is slow and
// different on every distro. A var only so tests can point it elsewhere.
var installSourceFile = "/usr/share/aria-fm/install-source"

// dpkgList is the file dpkg keeps for the installed aria-fm deb. Neither
// deb (electron-builder's, mygo build's) carries the marker above, and
// this needs no query: dpkg writes it on install and removes it on
// removal.
var dpkgList = "/var/lib/dpkg/info/aria-fm.list"

// caskrooms are where Homebrew keeps an installed cask's metadata; the app
// itself is moved to /Applications, so the cask is found by its name here.
var caskrooms = []string{"/opt/homebrew/Caskroom/aria-fm", "/usr/local/Caskroom/aria-fm"}

// lookPath finds a helper on PATH; a var so tests can choose what exists.
var lookPath = exec.LookPath

// betaPackages maps each manager's stable package to its beta one. Only
// AUR has a beta package so far (aria.fm-pekr.9); the others follow in
// aria.fm-pekr.10, and until then their installs get no switch command.
var betaPackages = map[string][2]string{
	"aur": {"aria-fm-bin", "aria-fm-beta-bin"},
}

// DetectInstallSource reports who installed this copy, given whether it
// is managed (app.IsManagedInstall: it lives where a package manager owns
// it). A self-updating install reports the zero InstallSource.
func DetectInstallSource(managed bool) InstallSource {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return describeSource("flatpak", id)
	}
	if runtime.GOOS == "darwin" {
		for _, dir := range caskrooms {
			if _, err := os.Stat(dir); err == nil {
				return describeSource("homebrew", "aria-fm")
			}
		}
	}
	if !managed {
		return InstallSource{}
	}
	if b, err := os.ReadFile(installSourceFile); err == nil {
		if f := strings.Fields(string(b)); len(f) == 2 {
			return describeSource(f[0], f[1])
		}
	}
	if _, err := os.Stat(dpkgList); err == nil {
		return describeSource("apt", "aria-fm")
	}
	return InstallSource{Manager: "unknown", Channel: ChannelStable}
}

// describeSource fills in the channel and the way to the other channel.
func describeSource(manager, pkg string) InstallSource {
	s := InstallSource{Manager: manager, Package: pkg, Channel: ChannelStable}
	pair, ok := betaPackages[manager]
	if !ok {
		return s
	}
	switch pkg {
	case pair[0]:
		s.OtherPackage = pair[1]
	case pair[1]:
		s.Channel, s.OtherPackage = ChannelBeta, pair[0]
	default:
		return s
	}
	if manager == "aur" {
		// The two packages conflict with and provide each other, so one
		// install is the whole switch: the helper offers to remove the
		// other. paru first, as the one that is a pacman wrapper by name.
		for _, helper := range []string{"paru", "yay"} {
			if p, err := lookPath(helper); err == nil {
				s.SwitchCommand = filepath.Base(p) + " -S " + s.OtherPackage
				break
			}
		}
	}
	return s
}
