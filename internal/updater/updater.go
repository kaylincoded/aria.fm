// Package updater implements Aria's self-update against the GitLab
// releases API. The apply step is per-platform:
//
//   - unix: the release asset is a bare binary; download it and rename
//     it over the running executable (safe — the kernel keeps the old
//     inode open for the live process). Takes effect on next launch.
//   - windows: the install is an NSIS tree under Program Files that a
//     bare-binary swap can't update (and the user can't write without
//     elevation). The release asset is the installer
//     (aria-fm-setup-<tag>.exe); download it to the temp dir and launch it
//     via ShellExecute so the installer's own UAC elevation kicks in.
//     The installer closes the running app and reinstalls in place.
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// projectAPI is the GitLab v4 API base for cmdly/aria.fm (path-encoded
// project id). Public project — no token needed.
//
// A var rather than a const ONLY so a test can point the releases lookup at
// an httptest server; nothing in the shipping binary reassigns it and it
// stays unexported. Same seam, and the same reason, as assetHost below: while
// this was a const the only way to reach CheckForUpdate was the live
// gitlab.com, so every test stopped at pickAsset/selectArtifact and the
// status it reports — the whole point of StatusNoAsset — was never asserted
// end to end (aria.fm-mnat).
var projectAPI = "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm"

// assetMatch identifies the platform binary asset attached to each
// release by the CI release job (M6.4): the first non-archive link
// whose name contains the target GOOS. archMatch is the mirror for
// AppImage assets, whose names carry the GOARCH (aria.fm-<ver>-arm64)
// rather than the GOOS. Both are overridable in tests.
var (
	assetMatch = runtime.GOOS
	archMatch  = runtime.GOARCH
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

// Status distinguishes the two ways a check can come back with nothing to
// offer. Collapsing them into Available=false is what made the macOS updater
// defect invisible for as long as it was: the app said "You're up to date"
// to every Mac, which is indistinguishable from being up to date
// (aria.fm-dsvh, aria.fm-bubl). Standing constraint: a path that cannot
// succeed has to say so.
type Status string

const (
	// StatusUpToDate — the newest release is not newer than what is running.
	StatusUpToDate Status = "up_to_date"
	// StatusAvailable — a newer release exists and an applyable asset for
	// this install was found.
	StatusAvailable Status = "available"
	// StatusNoAsset — a newer release exists, and nothing in it can be
	// applied to this install. Currently every macOS install and every
	// non-AppImage linux install. Not an error, and not "up to date".
	StatusNoAsset Status = "no_asset"
)

// UpdateInfo is the result of a check. Available is true only when a
// newer version exists AND a downloadable platform asset was found; Status
// says which of the three outcomes produced that.
type UpdateInfo struct {
	Available   bool   `json:"available"`
	Status      Status `json:"status"`
	Version     string `json:"version"`      // newest release tag, e.g. "v0.1.0"
	Notes       string `json:"notes"`        // release description (markdown)
	DownloadURL string `json:"download_url"` // platform binary asset URL
	Method      string `json:"method"`       // how ApplyUpdate lands: "swap" | "installer"
}

// applyMethod is what UpdateInfo.Method reports for this platform; the
// frontend uses it to word the post-apply prompt (restart vs. follow
// the launched installer).
func applyMethod() string {
	switch runtime.GOOS {
	case "windows":
		return "installer"
	case "darwin":
		// The whole bundle is replaced and the app restarts into it, which is
		// a different user-facing story from swapping a binary that takes
		// effect on next launch — the frontend words the prompt from this.
		return "bundle"
	}
	return "swap"
}

type gitlabRelease struct {
	TagName     string `json:"tag_name"`
	Description string `json:"description"`
	Assets      struct {
		Links []struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		} `json:"links"`
	} `json:"assets"`
}

// CheckForUpdate fetches the newest release and compares its tag to
// currentVersion. A dev build ("0.0.0-dev") treats any release as newer.
func CheckForUpdate(ctx context.Context, currentVersion string) (*UpdateInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, projectAPI+"/releases?per_page=1", nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("updater: releases API status %d", resp.StatusCode)
	}

	var rels []gitlabRelease
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return nil, fmt.Errorf("updater: decode releases: %w", err)
	}
	if len(rels) == 0 {
		return &UpdateInfo{Available: false, Status: StatusUpToDate}, nil
	}

	latest := rels[0]
	if !semverGreater(parseSemver(latest.TagName), parseSemver(currentVersion)) {
		return &UpdateInfo{Available: false, Status: StatusUpToDate, Version: latest.TagName}, nil
	}

	// Prefer the signed manifest. It declares what each artifact is, rather
	// than leaving the updater to infer it from a filename — the inference
	// that has now shipped the same defect twice (aria.fm-x6ja).
	if url, applyable, ok := resolveFromManifest(ctx, latest); ok {
		if !applyable {
			log.Printf("updater: %s declares no applyable artifact for this install (%s/%s/%s); "+
				"reporting no_asset", latest.TagName, runtime.GOOS, runtime.GOARCH, installKind())
			return &UpdateInfo{
				Available: false,
				Status:    StatusNoAsset,
				Version:   latest.TagName,
				Notes:     latest.Description,
				Method:    applyMethod(),
			}, nil
		}
		return &UpdateInfo{
			Available:   true,
			Status:      StatusAvailable,
			Version:     latest.TagName,
			Notes:       latest.Description,
			DownloadURL: url,
			Method:      applyMethod(),
		}, nil
	}

	// No manifest: every tag through v0.7.3 predates them, so those releases
	// have to keep working. Substring matching is the legacy path now, not
	// the primary one.
	url := pickAsset(latest)
	if url == "" {
		// A newer release exists and none of its assets can be applied here.
		// Say that, rather than reporting the same thing as being current.
		log.Printf("updater: %s is newer than %s, but no asset matched this install (%s/%s); "+
			"reporting no_asset", latest.TagName, currentVersion, runtime.GOOS, runtime.GOARCH)
		return &UpdateInfo{
			Available: false,
			Status:    StatusNoAsset,
			Version:   latest.TagName,
			Notes:     latest.Description,
			Method:    applyMethod(),
		}, nil
	}
	return &UpdateInfo{
		Available:   true,
		Status:      StatusAvailable,
		Version:     latest.TagName,
		Notes:       latest.Description,
		DownloadURL: url,
		Method:      applyMethod(),
	}, nil
}

// isAppImageInstall reports whether the running app is an AppImage on
// linux. The AppImage runtime exports APPIMAGE as the .AppImage file
// path; under it os.Executable() resolves into the read-only squashfs
// mount under /tmp/.mount_*, which a rename-over swap can't touch. Only
// AppImage installs can apply an AppImage asset — a bare-binary install
// can't, and vice versa.
func isAppImageInstall() bool {
	return runtime.GOOS == "linux" && os.Getenv("APPIMAGE") != ""
}

// pickAsset returns the URL of the platform's applyable asset. On
// windows that's the NSIS installer — the only .exe the release links
// (aria-fm-setup-<tag>.exe, whose name does NOT contain "windows"). On
// a linux AppImage install it's the .AppImage matching the GOARCH (the
// release ships a generic x86_64 one plus an -arm64 one). On any other
// unix it's a link whose name contains the GOOS but isn't an archive
// (the release also ships .tar.gz tarballs, which the updater can't swap
// in directly). Prefers the direct asset URL.
func pickAsset(r gitlabRelease) string {
	for _, l := range r.Assets.Links {
		name := strings.ToLower(l.Name)
		if runtime.GOOS == "windows" {
			if !strings.HasSuffix(name, ".exe") {
				continue
			}
		} else if isAppImageInstall() {
			if !strings.HasSuffix(name, ".appimage") {
				continue
			}
			// The generic AppImage is x86_64; the arm64 one is named
			// with the arch. Prefer the one matching the running arch.
			if archMatch == "arm64" && !strings.Contains(name, "arm64") {
				continue
			}
			if archMatch != "arm64" && strings.Contains(name, "arm64") {
				continue
			}
		} else {
			if !strings.Contains(name, assetMatch) {
				continue
			}
			if strings.HasSuffix(name, ".tar.gz") ||
				strings.HasSuffix(name, ".tgz") ||
				strings.HasSuffix(name, ".zip") {
				continue
			}
		}
		if l.DirectAssetURL != "" {
			return l.DirectAssetURL
		}
		return l.URL
	}
	return ""
}

// assetHost and assetPathPrefix pin an update asset to this project's own
// GitLab releases. Host alone is insufficient — an attacker can host a
// malicious binary under their own gitlab.com project — so the URL must also
// live under the cmdly/aria.fm project path.
// Vars rather than consts ONLY so a test can point them at an httptest
// server; nothing in the shipping binary reassigns them, and both stay
// unexported. Same pattern as assetMatch above.
var (
	assetHost       = "gitlab.com"
	assetPathPrefix = "/cmdly/aria.fm/"
	assetScheme     = "https"
)

// validateAssetURL rejects any update URL that is not an https download from
// this project's GitLab releases. It is the trust anchor for the self-updater:
// the apply step downloads the URL and executes/swaps it over the running
// binary, so a caller-supplied or tampered URL is remote code execution
// (aria.fm-lcl, aria.fm-mzy). Callers pass this before any network or file I/O.
func validateAssetURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("updater: unparseable asset URL: %w", err)
	}
	if u.Scheme != assetScheme {
		return fmt.Errorf("updater: refusing non-%s asset URL (scheme %q)", assetScheme, u.Scheme)
	}
	if u.Host != assetHost {
		return fmt.Errorf("updater: refusing asset URL from unexpected host %q", u.Host)
	}
	// Clean before the prefix test so /cmdly/aria.fm/../attacker/x can't slip
	// through by literal-prefix match. The trailing slash on clean lets the
	// bare project root (/cmdly/aria.fm) match the prefix too.
	if clean := path.Clean(u.Path); !strings.HasPrefix(clean+"/", assetPathPrefix) {
		return fmt.Errorf("updater: refusing asset URL outside project path: %q", u.Path)
	}
	return nil
}

// DownloadAndApply applies the platform's update flow (see the package
// doc). On unix it downloads the new binary beside the target and renames
// it over — effective on next launch, so the caller should prompt a
// restart — returning the target's path. The target is $APPIMAGE when
// running as an AppImage (atomic replace of the .AppImage file, safe
// because the running process keeps the old squashfs mount open) and the
// running executable otherwise. On windows it downloads and launches the
// installer, which takes over from there.
func DownloadAndApply(ctx context.Context, url string) (string, error) {
	if err := validateAssetURL(url); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return applyViaInstaller(ctx, url)
	}
	if runtime.GOOS == "darwin" {
		// A Mac install is a directory, not a file: see apply_darwin.go.
		return applyBundle(ctx, url)
	}

	target, err := updateTarget()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(target)

	tmpName, err := downloadVerified(ctx, url, dir, ".aria-update-*")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: chmod update: %w", err)
	}
	if err := swapBinary(tmpName, target); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: swap binary: %w", err)
	}
	return target, nil
}

// updateTarget is the file DownloadAndApply replaces: the $APPIMAGE path
// when running as an AppImage (see isAppImageInstall), else the running
// executable with symlinks resolved.
func updateTarget() (string, error) {
	if appImage := os.Getenv("APPIMAGE"); appImage != "" {
		if abs, err := filepath.Abs(appImage); err == nil {
			appImage = abs
		}
		return appImage, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("updater: locate executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// semver is a parsed major.minor.patch triple. Pre-release/build
// suffixes are ignored (only the leading integer of each field is read).
// semver carries the pre-release suffix as well as the triple, because
// dropping it makes a release candidate indistinguishable from the release
// (aria.fm-8l18). parseSemver used to return {0,7,5} for "v0.7.5-rc1" —
// leadingInt stops at the digits and the suffix simply vanished — so cutting
// an rc tag would have offered it to every stable install as an ordinary
// update.
type semver struct {
	major, minor, patch int
	pre                 string // "" for a release; "rc1", "dev", …
}

// isPre reports whether this is a pre-release rather than a final version.
func (v semver) isPre() bool { return v.pre != "" }

func parseSemver(s string) semver {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.SplitN(s, ".", 3)
	var v semver
	if len(parts) > 0 {
		v.major = leadingInt(parts[0])
	}
	if len(parts) > 1 {
		v.minor = leadingInt(parts[1])
	}
	if len(parts) > 2 {
		v.patch = leadingInt(parts[2])
		// Everything after the digits of the patch: "-rc1", "-dev",
		// "+build.5". Kept verbatim rather than parsed — nothing here needs
		// to order two pre-releases against each other, only to know that
		// one IS a pre-release.
		if rest := parts[2][digitsLen(parts[2]):]; rest != "" {
			v.pre = strings.TrimLeft(rest, "-+")
		}
	}
	return v
}

// digitsLen is the length of the leading run of digits.
func digitsLen(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// leadingInt parses the leading run of digits ("0-dev" → 0, "3" → 3).
func leadingInt(s string) int {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

// semverGreater reports whether a is a version b should update TO.
//
// This is a release POLICY, not a total ordering, and the difference matters:
// by strict semver 0.7.5-rc1 does sort after 0.7.4, so a naive comparison
// offers every release candidate to every stable install. A stable install is
// only ever offered a stable release.
//
// A pre-release install — "0.0.0-dev", or someone running 0.7.5-rc1 — is
// offered anything newer, including further pre-releases. That is what makes
// an rc testable by the people who opted into it without leaking to everyone
// else.
func semverGreater(a, b semver) bool {
	if a.isPre() && !b.isPre() {
		return false
	}
	if a.major != b.major {
		return a.major > b.major
	}
	if a.minor != b.minor {
		return a.minor > b.minor
	}
	if a.patch != b.patch {
		return a.patch > b.patch
	}
	// Same triple: a pre-release is NOT an update to the final release of the
	// same version, and the final release IS an update to its own rc.
	return b.isPre() && !a.isPre()
}
