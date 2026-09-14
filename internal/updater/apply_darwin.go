//go:build darwin

package updater

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// macOS updates replace an .app BUNDLE, not a file (aria.fm-qcdr).
//
// Every other platform swaps one executable: an AppImage is a single file, a
// tarball install is a single binary, and Windows hands off to an installer.
// A Mac install is a directory, and it cannot be delivered as a dmg either —
// a disk image is read-only and mounting one to copy out of it is not an
// atomic replace. So the release publishes a zip of the .app and this applies
// it.
//
// THE DOWNLOAD IS VERIFIED TWICE, on purpose:
//
//  1. minisign over the zip bytes, before anything is unpacked
//     (downloadVerified) — that is the release-integrity chain.
//  2. the UNPACKED bundle must satisfy the Developer ID requirement — that is
//     the macOS chain, and it is a different question. A correctly signed zip
//     of a wrongly signed app passes (1) and fails (2).
//
// The second check uses the requirement form rather than a bare
// `codesign --verify`, which returns success on an ad-hoc signature and on
// bundles Apple refuses to notarize (aria.fm-9fwz).

// developerIDRequirement is the anchor the downloaded bundle must satisfy.
// Built from the same team identifier the running binary was signed with, so
// an update can only ever replace this app with one signed by the same team.
// THE LEADING "=" IS LOAD-BEARING. `codesign -R` treats its argument as a FILE
// PATH unless the string starts with "=", so without it every check failed
// with "No such file or directory / invalid requirement specification" — and
// since that is an error, a bundle that was perfectly well signed was rejected
// as unsigned. Shipped in v0.7.5 and caught by the first real macOS update
// run: the update refused to apply, which is at least the safe direction.
const developerIDRequirement = `=anchor apple generic and certificate leaf[subject.OU] = "JUY86U46YQ"`

// appBundleFor walks up from a path inside a .app to the bundle root.
// Returns ok=false when the path is not inside a bundle at all, which is the
// normal case for a `go test` binary or a dev build run from build/bin.
func appBundleFor(exe string) (string, bool) {
	// Checks the path itself before walking up, so being handed a bundle
	// answers with that bundle rather than with its parent directory's — a
	// function called appBundleFor should not return false for a .app.
	dir := filepath.Clean(exe)
	for {
		if strings.HasSuffix(dir, ".app") {
			return dir, true
		}
		next := filepath.Dir(dir)
		if next == dir {
			return "", false
		}
		dir = next
	}
}

// runningAppBundle is the .app containing this executable.
func runningAppBundle() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return appBundleFor(exe)
}

// verifyBundleSignature refuses a bundle that is not signed by our team.
//
// Deliberately NOT `codesign --verify --deep --strict`: that returned exit 0
// on a bundle containing six unsigned binaries, which Apple then refused to
// notarize (aria.fm-amj2). The requirement form is what actually discriminates.
func verifyBundleSignature(ctx context.Context, bundle string) error {
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign",
		"--verify", "--strict", "-R", developerIDRequirement, bundle)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("updater: downloaded bundle is not signed by this team: %w: %s",
			err, strings.TrimSpace(string(out)))
	}
	return nil
}

// validateZipEntries refuses an archive whose entries would write outside dest,
// BEFORE anything is extracted. Kept as its own pass because extraction itself
// is delegated to ditto (see unzipBundle), which gives no per-entry hook.
//
// The bytes are minisign-verified by the time this runs, so this guards against
// our own build producing something wrong rather than against a forged archive
// — it costs nothing and the failure would otherwise be silent.
func validateZipEntries(src, dest string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("updater: open update zip: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		// A release zip has no business containing "..", so one that does is
		// not a release zip.
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("updater: refusing zip entry %q", f.Name)
		}
		target := filepath.Join(dest, f.Name) // #nosec G305 — guarded above
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("updater: zip entry escapes the destination: %q", f.Name)
		}
	}
	return nil
}

// unzipBundle extracts a zip into dest and returns the single .app inside it.
//
// EXTRACTION GOES THROUGH ditto, NOT archive/zip. A signed .app seals more than
// its file contents: extended attributes and resource forks are covered by the
// signature, and Go's archive/zip restores none of them. A bundle unpacked with
// it looks complete and fails verification with "a sealed resource is missing
// or invalid" — which is exactly what the first real macOS update run produced.
// ditto is the platform's own tool for this and is what created the archive on
// the release side, so the round trip is symmetric.
func unzipBundle(src, dest string) (string, error) {
	if err := validateZipEntries(src, dest); err != nil {
		return "", err
	}
	cmd := exec.Command("/usr/bin/ditto", "-x", "-k", src, dest)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("updater: extract update zip: %w: %s",
			err, strings.TrimSpace(string(out)))
	}

	entries, err := os.ReadDir(dest)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			return filepath.Join(dest, e.Name()), nil
		}
	}
	return "", fmt.Errorf("updater: no .app found in the update zip")
}

// swapBundle replaces live with staged, keeping the old bundle until the new
// one is in place so a failure leaves a working app rather than no app.
//
// Both renames are within the same directory and therefore on the same
// filesystem, which is what makes them atomic. Staging elsewhere — /tmp, say —
// would turn this into a copy that can fail halfway.
func swapBundle(staged, live string) error {
	backup := live + ".old"
	_ = os.RemoveAll(backup)

	if err := os.Rename(live, backup); err != nil {
		return fmt.Errorf("updater: move the running bundle aside: %w", err)
	}
	if err := os.Rename(staged, live); err != nil {
		// Put it back. An app that failed to update is recoverable; an app
		// that is simply gone is not.
		if rbErr := os.Rename(backup, live); rbErr != nil {
			return fmt.Errorf("updater: install failed (%w) AND rollback failed (%v) — "+
				"the previous bundle is at %s", err, rbErr, backup)
		}
		return fmt.Errorf("updater: install the new bundle: %w", err)
	}
	_ = os.RemoveAll(backup)
	return nil
}

// applyMacBundle downloads a zipped .app, verifies it twice, and swaps it over
// the running bundle. Returns the bundle path; the caller relaunches.
func applyBundle(ctx context.Context, url string) (string, error) {
	live, ok := runningAppBundle()
	if !ok {
		return "", fmt.Errorf("updater: this install is not an .app bundle, so there is nothing to replace")
	}
	parent := filepath.Dir(live)

	// Staged beside the live bundle so the rename is atomic. Also means a
	// full-disk failure happens during download rather than mid-swap.
	staging, err := os.MkdirTemp(parent, ".aria-update-*")
	if err != nil {
		return "", fmt.Errorf("updater: staging dir: %w", err)
	}
	defer os.RemoveAll(staging)

	zipPath, err := downloadVerified(ctx, url, staging, "update-*.zip")
	if err != nil {
		return "", err
	}
	staged, err := unzipBundle(zipPath, staging)
	if err != nil {
		return "", err
	}
	if err := verifyBundleSignature(ctx, staged); err != nil {
		return "", err
	}
	if err := swapBundle(staged, live); err != nil {
		return "", err
	}
	return live, nil
}
