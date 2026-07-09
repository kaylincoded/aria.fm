// Package updater implements Aria's self-update against the GitLab
// releases API. Because the cdylib is embedded (see internal/librespot),
// a release is a single binary, so updating is: find the newest release,
// download its platform binary asset, and swap it over the running
// executable. On unix a rename over a running binary is safe — the
// kernel keeps the old inode open for the live process. On windows the
// running exe is first renamed aside to <exe>.old (permitted for a
// running image), then the new file takes its path; a stale .old from a
// prior update is removed best-effort. Either way the new binary is
// used on next launch.
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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
	}, nil
}

// pickAsset returns the URL of the bare platform binary asset: a link
// whose name contains assetMatch but isn't an archive (the release also
// ships a .tar.gz, which the updater can't swap in directly). Prefers
// the direct asset URL.
func pickAsset(r gitlabRelease) string {
	for _, l := range r.Assets.Links {
		name := strings.ToLower(l.Name)
		if !strings.Contains(name, assetMatch) {
			continue
		}
		if strings.HasSuffix(name, ".tar.gz") ||
			strings.HasSuffix(name, ".tgz") ||
			strings.HasSuffix(name, ".zip") {
			continue
		}
		if l.DirectAssetURL != "" {
			return l.DirectAssetURL
		}
		return l.URL
	}
	return ""
}

// DownloadAndApply downloads the new binary to a temp file beside the
// running executable, makes it executable, and renames it over the
// current binary. The change takes effect on the next launch; the
// caller should prompt the user to restart. Returns the path of the
// (now updated) executable.
func DownloadAndApply(ctx context.Context, url string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("updater: locate executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Dir(exe)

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

	tmp, err := os.CreateTemp(dir, ".aria-update-*")
	if err != nil {
		return "", fmt.Errorf("updater: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: write update: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o755); err != nil {
			tmp.Close()
			os.Remove(tmpName)
			return "", fmt.Errorf("updater: chmod update: %w", err)
		}
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: close update: %w", err)
	}
	if err := swapBinary(tmpName, exe); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("updater: swap binary: %w", err)
	}
	return exe, nil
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
