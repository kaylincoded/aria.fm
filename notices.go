// Package ariafm is the repository's root as a Go package, so that the
// executable can embed a file that lives here: the third-party notices
// (aria.fm-i24e.19.52), beside LICENSE, where a reader of the repository
// looks for them. They hold the license of every Go module the app links,
// of the playback library, of the two embedded fonts, of the icon set and of
// the code the palette extraction was ported from, and the color themes'
// credits.
//
// The executable is the one thing every package has, whatever its layout
// (a tarball, an AppImage, a deb, an installer, a macOS bundle, and the AUR,
// RPM and Flatpak packages built from the tarball), so embedding is how the
// notices reach all of them; Preferences ▸ About opens this text. Every
// package gets NoticesFile as a file too (scripts/package-native.sh).
//
// The Rust crates the librespot-ffi library is built from are in them too,
// from a tracked list made for the pinned version of that library
// (scripts/gen-crate-notices.sh; packaging/README.md, "Third-party
// notices").
//
// THIRD-PARTY-NOTICES.txt is generated. After changing a dependency, a font,
// docs/THEME-CREDITS.md or the pinned librespot-ffi version:
//
//	go test . -run TestNoticesAreCurrent -update
//
// The same test, without -update, fails while the file is stale.
package ariafm

import (
	_ "embed"
	"os"
	"path/filepath"
)

// NoticesFile is the notices file's name wherever it is written or shipped.
const NoticesFile = "THIRD-PARTY-NOTICES.txt"

// Notices is the third-party notices, as generated.
//
//go:embed THIRD-PARTY-NOTICES.txt
var Notices string

// WriteNotices writes the notices into dir, creating it, and returns the
// file's path: what About hands to the system's text viewer.
func WriteNotices(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, NoticesFile)
	if err := os.WriteFile(path, []byte(Notices), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
