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

// macOS updates replace an .app BUNDLE, not a file (aria.fm-qcdr), delivered
// as a zip because mounting a dmg to copy out of it is not an atomic replace.
//
// THE DOWNLOAD IS VERIFIED TWICE, on purpose:
//
//  1. minisign over the zip bytes, before anything is unpacked
//     (downloadVerified): the release-integrity chain.
//  2. the UNPACKED bundle must satisfy the Developer ID requirement: the
//     macOS chain. A correctly signed zip of a wrongly signed app passes (1)
//     and fails (2).
//
// The second check uses the requirement form because a bare
// `codesign --verify` passes ad-hoc signatures (aria.fm-9fwz).

// developerIDRequirement is the anchor the downloaded bundle must satisfy.
// Built from the same team identifier the running binary was signed with, so
// an update can only ever replace this app with one signed by the same team.
// THE LEADING "=" IS LOAD-BEARING: without it `codesign -R` treats the
// argument as a file path and rejects every bundle as unsigned.
const developerIDRequirement = `=anchor apple generic and certificate leaf[subject.OU] = "JUY86U46YQ"`

// appBundleFor walks up from a path inside a .app to the bundle root.
// Returns ok=false when the path is not inside a bundle at all, which is the
// normal case for a `go test` binary or a dev build run from build/bin.
func appBundleFor(exe string) (string, bool) {
	// The path itself is checked first, so a .app answers with itself.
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
// Deliberately NOT `codesign --verify --deep --strict`, which passes bundles
// containing unsigned binaries (aria.fm-amj2).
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
// The bytes are already minisign-verified, so this guards against a bad build
// of our own, not a forged archive.
func validateZipEntries(src, dest string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("updater: open update zip: %w", err)
	}
	defer func() { _ = zr.Close() }()

	for _, f := range zr.File {
		// A release zip never contains "..".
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
// EXTRACTION GOES THROUGH ditto, NOT archive/zip: the signature covers
// extended attributes and resource forks, which archive/zip drops, failing
// verification with "a sealed resource is missing or invalid". ditto also
// created the archive on the release side.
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
// Both renames stay in one directory, hence one filesystem, which keeps them
// atomic. Staging in /tmp would make this a copy that can fail halfway.
func swapBundle(staged, live string) error {
	backup := live + ".old"
	_ = os.RemoveAll(backup)

	if err := os.Rename(live, backup); err != nil {
		return fmt.Errorf("updater: move the running bundle aside: %w", err)
	}
	if err := os.Rename(staged, live); err != nil {
		// Put it back: a failed update is recoverable, a missing app is not.
		if rbErr := os.Rename(backup, live); rbErr != nil {
			return fmt.Errorf("updater: install failed (%w) AND rollback failed (%v) — "+
				"the previous bundle is at %s", err, rbErr, backup)
		}
		return fmt.Errorf("updater: install the new bundle: %w", err)
	}
	_ = os.RemoveAll(backup)
	return nil
}

// applyBundle downloads a zipped .app, verifies it twice, and swaps it over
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
	defer func() { _ = os.RemoveAll(staging) }()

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
