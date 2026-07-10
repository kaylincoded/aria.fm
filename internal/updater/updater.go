// Package updater implements Aria's self-update against the GitLab
// releases API. The apply step is per-platform:
//
//   - unix: the release asset is a bare binary; download it and rename
//     it over the running executable (safe — the kernel keeps the old
//     inode open for the live process). Takes effect on next launch.
//   - windows: the install is an NSIS tree under Program Files that a
//     bare-binary swap can't update (and the user can't write without
//     elevation). The release asset is the signed installer
//     (aria-setup-<tag>.exe); download it to the temp dir and launch it
//     via ShellExecute so the installer's own UAC elevation kicks in.
//     The installer closes the running app and reinstalls in place.
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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
const projectAPI = "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm"

// assetMatch identifies the platform binary asset attached to each
// release by the CI release job (M6.4): the first non-archive link
// whose name contains the target GOOS.
var assetMatch = runtime.GOOS

var httpClient = &http.Client{Timeout: 60 * time.Second}

// UpdateInfo is the result of a check. Available is true only when a
// newer version exists AND a downloadable platform asset was found.
type UpdateInfo struct {
	Available   bool   `json:"available"`
	Version     string `json:"version"`      // newest release tag, e.g. "v0.1.0"
	Notes       string `json:"notes"`        // release description (markdown)
	DownloadURL string `json:"download_url"` // platform binary asset URL
	Method      string `json:"method"`       // how ApplyUpdate lands: "swap" | "installer"
}

// applyMethod is what UpdateInfo.Method reports for this platform; the
// frontend uses it to word the post-apply prompt (restart vs. follow
// the launched installer).
func applyMethod() string {
	if runtime.GOOS == "windows" {
		return "installer"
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
		return &UpdateInfo{Available: false}, nil
	}

	latest := rels[0]
	if !semverGreater(parseSemver(latest.TagName), parseSemver(currentVersion)) {
		return &UpdateInfo{Available: false, Version: latest.TagName}, nil
	}

	url := pickAsset(latest)
	return &UpdateInfo{
		Available:   url != "",
		Version:     latest.TagName,
		Notes:       latest.Description,
		DownloadURL: url,
		Method:      applyMethod(),
	}, nil
}

// pickAsset returns the URL of the platform's applyable asset. On
// windows that's the NSIS installer — the only .exe the release links
// (aria-setup-<tag>.exe, whose name does NOT contain "windows"). On
// unix it's a link whose name contains the GOOS but isn't an archive
// (the release also ships a .tar.gz, which the updater can't swap in
// directly). Prefers the direct asset URL.
func pickAsset(r gitlabRelease) string {
	for _, l := range r.Assets.Links {
		name := strings.ToLower(l.Name)
		if runtime.GOOS == "windows" {
			if !strings.HasSuffix(name, ".exe") {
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
const (
	assetHost       = "gitlab.com"
	assetPathPrefix = "/cmdly/aria.fm/"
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
	if u.Scheme != "https" {
		return fmt.Errorf("updater: refusing non-https asset URL (scheme %q)", u.Scheme)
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
// doc). On unix it downloads the new binary beside the running
// executable and renames it over — effective on next launch, so the
// caller should prompt a restart — returning the executable's path. On
// windows it downloads and launches the installer, which takes over
// from there.
func DownloadAndApply(ctx context.Context, url string) (string, error) {
	if err := validateAssetURL(url); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return applyViaInstaller(ctx, url)
	}

	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("updater: locate executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Dir(exe)

	tmpName, err := downloadTo(ctx, url, dir, ".aria-update-*")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: chmod update: %w", err)
	}
	if err := swapBinary(tmpName, exe); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: swap binary: %w", err)
	}
	return exe, nil
}

// downloadTo streams url into a fresh temp file in dir (pattern as in
// os.CreateTemp) and returns its path.
func downloadTo(ctx context.Context, url, dir, pattern string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("updater: download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("updater: download status %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", fmt.Errorf("updater: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: write update: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: close update: %w", err)
	}
	return tmpName, nil
}

// semver is a parsed major.minor.patch triple. Pre-release/build
// suffixes are ignored (only the leading integer of each field is read).
type semver struct{ major, minor, patch int }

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
	}
	return v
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

func semverGreater(a, b semver) bool {
	if a.major != b.major {
		return a.major > b.major
	}
	if a.minor != b.minor {
		return a.minor > b.minor
	}
	return a.patch > b.patch
}
