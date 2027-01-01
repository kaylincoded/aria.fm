// Package updater implements aria.fm's self-update against the GitLab
// releases API. The apply step is per-platform:
//
//   - linux: download the binary or AppImage and rename it over the running
//     file (safe: the live process keeps the old inode). Takes effect on
//     next launch.
//   - darwin: replace the whole .app bundle from a zip (see apply_darwin.go).
//   - windows: the NSIS install under Program Files needs elevation, so
//     download the installer (aria-fm-setup-<tag>.exe) and launch it via
//     ShellExecute; it closes the app and reinstalls in place.
package updater

import (
	"context"
	"encoding/json"
	"fmt"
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
// project id). Public project, no token needed.
//
// A var ONLY so tests can point CheckForUpdate at an httptest server
// (aria.fm-mnat); nothing in the shipping binary reassigns it.
var projectAPI = "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm"

// assetMatch is what the legacy matcher looks for in a link name: the first
// non-archive link containing the GOOS. archMatch is the AppImage
// equivalent, whose names carry the GOARCH (aria.fm-<ver>-arm64). Both are
// overridable in tests.
var (
	assetMatch = runtime.GOOS
	archMatch  = runtime.GOARCH
)

// httpClient serves the small requests: the release list, the manifest and
// a signature. Its Timeout covers the whole exchange, body included, which
// is why the asset itself goes through downloadClient (verify.go).
var httpClient = &http.Client{Timeout: 60 * time.Second}

// Status distinguishes the two ways a check can come back with nothing to
// offer, so an install that cannot update is never told it is up to date
// (aria.fm-dsvh, aria.fm-bubl).
type Status string

const (
	// StatusUpToDate — the newest release is not newer than what is running.
	StatusUpToDate Status = "up_to_date"
	// StatusAvailable — a newer release exists and an applyable asset for
	// this install was found.
	StatusAvailable Status = "available"
	// StatusNoAsset — a newer release exists, and nothing in it can be
	// applied to this install (e.g. a linux tarball install). Not an error,
	// and not "up to date".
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
// UI uses it to word the post-apply prompt (restart vs. follow
// the launched installer).
func applyMethod() string {
	switch runtime.GOOS {
	case "windows":
		return "installer"
	case "darwin":
		// The bundle is replaced and the app restarts into it.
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

// releasesToRead is how many of the newest releases a check considers. One
// was not enough: a pre-release published after a stable one hid the stable
// one from every stable install that had not checked in between, which then
// reported "up to date" (aria.fm-pekr.1). Twenty covers any realistic run of
// candidates between two releases.
const releasesToRead = 20

// Channel is which releases an install follows (aria.fm-pekr.2): stable
// takes final releases only, beta pre-releases too.
type Channel string

const (
	ChannelStable Channel = "stable"
	ChannelBeta   Channel = "beta"
)

// EffectiveChannel is the channel an install follows: the one chosen in
// Preferences, or, with none chosen, the one its build came from. A
// pre-release or dev build follows beta, so a tester on an rc keeps getting
// the next one, as every pre-release install did before channels; a release
// follows stable.
func EffectiveChannel(chosen, currentVersion string) Channel {
	switch Channel(chosen) {
	case ChannelStable, ChannelBeta:
		return Channel(chosen)
	}
	if parseSemver(currentVersion).isPre() {
		return ChannelBeta
	}
	return ChannelStable
}

// CheckForUpdate reads the newest releases and offers the highest version
// on channel ch that is newer than currentVersion. A dev build
// ("0.0.0-dev") treats any release on its channel as newer.
func CheckForUpdate(ctx context.Context, currentVersion string, ch Channel) (*UpdateInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		projectAPI+"/releases?per_page="+strconv.Itoa(releasesToRead), nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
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

	latest, newer := pickRelease(rels, parseSemver(currentVersion), ch)
	if !newer {
		return &UpdateInfo{Available: false, Status: StatusUpToDate, Version: latest.TagName}, nil
	}

	// An install that can't locate itself can apply nothing, whatever the
	// release declares for the kind it reads as (aria.fm-i24e.33).
	if err := locatesItself(); err != nil {
		updateLog.Warn("a newer release exists, but it can't be used; reporting no_asset", "tag", latest.TagName, "current", currentVersion, "err", err)
		return &UpdateInfo{
			Available: false,
			Status:    StatusNoAsset,
			Version:   latest.TagName,
			Notes:     latest.Description,
			Method:    applyMethod(),
		}, nil
	}

	// Prefer the signed manifest over filename inference (aria.fm-x6ja).
	if url, applyable, ok := resolveFromManifest(ctx, latest); ok {
		if !applyable {
			updateLog.Info("the release declares no applyable artifact for this install; reporting no_asset",
				"tag", latest.TagName, "os", runtime.GOOS, "arch", runtime.GOARCH, "install", installKind())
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

	// No manifest: every tag through v0.7.3 predates them.
	url := pickAsset(latest)
	if url == "" {
		updateLog.Info("a newer release exists, but no asset matched this install; reporting no_asset",
			"tag", latest.TagName, "current", currentVersion, "os", runtime.GOOS, "arch", runtime.GOARCH)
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
// linux (RunningAppImage: a bare $APPIMAGE is not enough, a child of any
// AppImage has one). Under an AppImage os.Executable() resolves into the
// read-only squashfs mount under /tmp/.mount_*, which a rename-over swap
// can't touch. Only AppImage installs can apply an AppImage asset — a
// bare-binary install can't, and vice versa.
func isAppImageInstall() bool {
	return RunningAppImage() != ""
}

// pickAsset is the legacy name matcher for pre-manifest releases. On windows
// it picks the only .exe (aria-fm-setup-<tag>.exe, which does NOT contain
// "windows"); on a linux AppImage install, the .AppImage for the GOARCH;
// elsewhere, a non-archive link containing the GOOS. Prefers the direct
// asset URL.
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
// live under the cmdly/aria.fm project path. Vars ONLY so tests can point
// them at an httptest server.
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

// DownloadAndApply applies the platform's update flow (see the package doc)
// and returns the replaced path. On linux the swap takes effect on next
// launch, so the caller should prompt a restart.
func DownloadAndApply(ctx context.Context, url string) (string, error) {
	if err := validateAssetURL(url); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return applyViaInstaller(ctx, url)
	}
	if err := locatesItself(); err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		// A Mac install is a directory, not a file: see apply_darwin.go.
		return applyBundle(ctx, url)
	}

	// An AppImage that is no longer where it was started from: refused
	// before the download, with the reason (aria.fm-i24e.33).
	if image := RunningAppImage(); image != "" {
		if err := AppImageInPlace(image); err != nil {
			return "", err
		}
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
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("updater: chmod update: %w", err)
	}
	if err := swapBinary(tmpName, target); err != nil { //nolint:staticcheck // SA4023 on windows only: its swapBinary always fails, and DownloadAndApply never reaches here there (it returns through applyViaInstaller)
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("updater: swap binary: %w", err)
	}
	return target, nil
}

// updateTarget is the file DownloadAndApply replaces: the image this
// process runs from when it is an AppImage (RunningAppImage, the same answer
// isAppImageInstall gives), else the running executable with symlinks
// resolved. Never a path taken from the environment on its word: $APPIMAGE
// alone may name another program's file (aria.fm-i24e.21).
func updateTarget() (string, error) {
	if image := RunningAppImage(); image != "" {
		return image, nil
	}
	exe, err := executable()
	if err != nil {
		return "", &UnknownExecutableError{Err: err}
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// locatesItself is nil when the process knows which file it runs from, which
// replacing an install in place starts from everywhere but on Windows, where
// the installer does the replacing. Otherwise an *UnknownExecutableError:
// what a check reports as "can't update itself" and an apply refuses with.
func locatesItself() error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if _, err := executable(); err != nil {
		return &UnknownExecutableError{Err: err}
	}
	return nil
}

// pickRelease chooses among rels, in any order, the highest version on
// channel ch, and reports whether it is an update to current. Versions are
// compared, not publish dates: a stable fix tagged after a candidate, or a
// candidate after a stable release, must not decide what is "latest".
// With nothing on the channel, the newest release is returned for the
// report.
//
// Leaving beta never downgrades: on stable, an install running 0.9.0-rc2 is
// offered 0.9.0 or later, and nothing older, however recent its tag.
func pickRelease(rels []gitlabRelease, current semver, ch Channel) (gitlabRelease, bool) {
	best, found := rels[0], false
	var bestV semver
	for _, r := range rels {
		v := parseSemver(r.TagName)
		if v.isPre() && ch != ChannelBeta {
			continue
		}
		if !found || compareSemver(v, bestV) > 0 {
			best, bestV, found = r, v, true
		}
	}
	return best, found && compareSemver(bestV, current) > 0
}

// CompareVersions orders two version strings as compareSemver does: negative
// when a is the older, 0 when they are the same version.
func CompareVersions(a, b string) int { return compareSemver(parseSemver(a), parseSemver(b)) }

// compareSemver is a total order on versions, for choosing the highest: by
// triple, then a release above its own pre-releases, then pre-releases by
// their suffixes, numbers within them compared as numbers (rc2 < rc10).
// What may be offered is the channel's question (pickRelease).
func compareSemver(a, b semver) int {
	for _, d := range []int{a.major - b.major, a.minor - b.minor, a.patch - b.patch} {
		if d != 0 {
			return cmpSign(d)
		}
	}
	switch {
	case a.isPre() == b.isPre():
		return comparePre(a.pre, b.pre)
	case a.isPre():
		return -1
	}
	return 1
}

// comparePre orders two pre-release suffixes, splitting each into runs of
// digits and of everything else so the numbers in them compare as numbers.
func comparePre(a, b string) int {
	for a != "" && b != "" {
		ra, rb := preRun(a), preRun(b)
		a, b = a[len(ra):], b[len(rb):]
		if digitsLen(ra) == len(ra) && digitsLen(rb) == len(rb) {
			if d := leadingInt(ra) - leadingInt(rb); d != 0 {
				return cmpSign(d)
			}
			continue
		}
		if c := strings.Compare(ra, rb); c != 0 {
			return c
		}
	}
	return cmpSign(len(a) - len(b))
}

// preRun is the leading run of digits, or of non-digits, of a non-empty s.
func preRun(s string) string {
	if n := digitsLen(s); n > 0 {
		return s[:n]
	}
	n := 1
	for n < len(s) && (s[n] < '0' || s[n] > '9') {
		n++
	}
	return s[:n]
}

func cmpSign(d int) int {
	switch {
	case d > 0:
		return 1
	case d < 0:
		return -1
	}
	return 0
}

// semver is a parsed major.minor.patch triple plus the pre-release suffix,
// without which a release candidate is indistinguishable from the release
// (aria.fm-8l18).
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
		// Kept verbatim; comparePre orders two of them.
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
