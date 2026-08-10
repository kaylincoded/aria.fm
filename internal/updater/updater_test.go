package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// addLinks appends release asset links named like the CI release job
// (.gitlab-ci.yml), with a DirectAssetURL under the generic registry —
// pickAsset prefers the direct URL, so assertions target that form.
func addLinks(r *gitlabRelease, names ...string) {
	for _, name := range names {
		r.Assets.Links = append(r.Assets.Links, struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		}{
			Name:           name,
			URL:            "https://gitlab.com/cmdly/aria.fm/-/releases/v0.6.6/downloads/" + name,
			DirectAssetURL: "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v0.6.6/" + name,
		})
	}
}

func wantAssetURL(name string) string {
	return "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v0.6.6/" + name
}

// env sets key to val (unset when val is ""), returning a restore func.
func env(t *testing.T, key, val string) func() {
	t.Helper()
	prev, ok := os.LookupEnv(key)
	if val == "" {
		os.Unsetenv(key)
	} else {
		os.Setenv(key, val)
	}
	return func() {
		if ok {
			os.Setenv(key, prev)
		} else {
			os.Unsetenv(key)
		}
	}
}

// TestPickAssetAppImageAmd64 pins aria.fm-bwq: under an AppImage install
// (APPIMAGE set), pickAsset must choose the x86_64 AppImage — the current
// release asset set has no bare 'linux' binary, and the tar.gz is excluded
// as an archive, so the generic .AppImage is the applyable asset. Linux
// only: the AppImage path is gated on GOOS=linux, so this runs on the
// linux CI host, not on darwin (whose behavior is covered by the real
// darwin test run).
func TestPickAssetAppImageAmd64(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImage install detection is linux-only")
	}
	defer env(t, "APPIMAGE", "/home/u/aria.fm-0.6.6.AppImage")()
	old := archMatch
	archMatch = "amd64"
	defer func() { archMatch = old }()

	var r gitlabRelease
	addLinks(&r,
		"aria-fm-v0.6.6-linux-x86_64.tar.gz",
		"aria.fm-0.6.6.AppImage",
		"aria.fm-0.6.6-arm64.AppImage",
	)
	if url := pickAsset(r); url != wantAssetURL("aria.fm-0.6.6.AppImage") {
		t.Fatalf("pickAsset (amd64 AppImage) = %q, want the x86_64 AppImage URL", url)
	}
}

// TestPickAssetAppImageArm64 is the aarch64 mirror: it must pick the
// arm64-named AppImage, not the generic x86_64 one.
func TestPickAssetAppImageArm64(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImage install detection is linux-only")
	}
	defer env(t, "APPIMAGE", "/home/u/aria.fm-0.6.6-arm64.AppImage")()
	old := archMatch
	archMatch = "arm64"
	defer func() { archMatch = old }()

	var r gitlabRelease
	addLinks(&r,
		"aria-fm-v0.6.6-linux-aarch64.tar.gz",
		"aria.fm-0.6.6.AppImage",
		"aria.fm-0.6.6-arm64.AppImage",
	)
	if url := pickAsset(r); url != wantAssetURL("aria.fm-0.6.6-arm64.AppImage") {
		t.Fatalf("pickAsset (arm64 AppImage) = %q, want the arm64 AppImage URL", url)
	}
}

// TestPickAssetBareLinux keeps the pre-AppImage contract for a bare-binary
// install (APPIMAGE unset): a name containing the GOOS that isn't an
// archive is still the applyable asset.
func TestPickAssetBareLinux(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pickAsset takes the installer branch on windows")
	}
	defer env(t, "APPIMAGE", "")()
	old := assetMatch
	assetMatch = "linux"
	defer func() { assetMatch = old }()

	var r gitlabRelease
	addLinks(&r, "aria-linux", "aria-fm-v0.6.6-linux-x86_64.tar.gz")
	if url := pickAsset(r); url != wantAssetURL("aria-linux") {
		t.Fatalf("pickAsset (bare linux) = %q, want the bare binary URL", url)
	}
}

// TestPickAssetBareLinuxNoBareAsset pins that a non-AppImage linux install
// with only AppImage assets in the release finds nothing: renaming an
// AppImage over a bare binary is not an apply strategy. Such installs are
// not distributed (AppImage is the direct-download artifact).
func TestPickAssetBareLinuxNoBareAsset(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pickAsset takes the installer branch on windows")
	}
	defer env(t, "APPIMAGE", "")()
	old := assetMatch
	assetMatch = "linux"
	defer func() { assetMatch = old }()

	var r gitlabRelease
	addLinks(&r, "aria-fm-v0.6.6-linux-x86_64.tar.gz", "aria.fm-0.6.6.AppImage")
	if url := pickAsset(r); url != "" {
		t.Fatalf("pickAsset (bare linux, AppImage-only release) = %q, want \"\"", url)
	}
}

// TestUpdateTargetAppImage: under an AppImage, the apply target is the
// $APPIMAGE file (atomic rename over it), not the executable — which
// resolves into the read-only squashfs mount under /tmp/.mount_*.
func TestUpdateTargetAppImage(t *testing.T) {
	defer env(t, "APPIMAGE", "/opt/aria.fm-1.0.0.AppImage")()
	target, err := updateTarget()
	if err != nil {
		t.Fatalf("updateTarget: %v", err)
	}
	if target != "/opt/aria.fm-1.0.0.AppImage" {
		t.Fatalf("updateTarget under AppImage = %q, want the $APPIMAGE path", target)
	}
}

// TestUpdateTargetExecutable: outside an AppImage the target stays the
// running executable (symlink-resolved), i.e. the historical swap path.
func TestUpdateTargetExecutable(t *testing.T) {
	defer env(t, "APPIMAGE", "")()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	target, err := updateTarget()
	if err != nil {
		t.Fatalf("updateTarget: %v", err)
	}
	if target != exe {
		t.Fatalf("updateTarget = %q, want the running executable %q", target, exe)
	}
}

// TestPickAssetDarwinFindsNothing pins D8 of the macOS plan (aria.fm-tkl):
// on darwin, CheckForUpdate must quietly find nothing — pickAsset returns ""
// for the asset set the CI release job actually links, so Available stays
// false with no error surfaced. This is deliberate: applyMethod on darwin is
// "swap", and rename-over-executable would corrupt a .app bundle, so the day
// a release grows a darwin-named asset (e.g. a dmg) this test fails and
// forces a real .app update strategy instead of a silent bad swap.
func TestPickAssetDarwinFindsNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		// pickAsset branches on runtime.GOOS for windows (.exe installer),
		// bypassing assetMatch — the darwin scenario can't be simulated there.
		t.Skip("pickAsset takes the installer branch on windows")
	}
	old := assetMatch
	assetMatch = "darwin"
	defer func() { assetMatch = old }()

	// The exact asset-link names the CI release job creates (.gitlab-ci.yml).
	var r gitlabRelease
	for _, name := range []string{
		"aria-fm-v0.6.0-linux-x86_64.tar.gz",
		"aria.fm-0.6.0.AppImage",
		"aria-fm-setup-v0.6.0.exe",
	} {
		r.Assets.Links = append(r.Assets.Links, struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		}{Name: name, URL: "https://gitlab.com/cmdly/aria.fm/-/releases/v0.6.0/downloads/" + name})
	}

	if url := pickAsset(r); url != "" {
		t.Fatalf("pickAsset on darwin = %q, want \"\" — a darwin-matching release asset would be applied via rename-over-executable, corrupting the .app (plan D8)", url)
	}
}

func TestValidateAssetURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
		ok   bool
	}{
		{"real release download", "https://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-linux", true},
		{"real installer asset", "https://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-fm-setup-v0.5.4.exe", true},
		{"http scheme rejected", "http://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-linux", false},
		{"attacker host rejected", "https://evil.example/malware", false},
		{"attacker gitlab project rejected", "https://gitlab.com/attacker/evil/-/releases/v1/downloads/mal", false},
		{"gitlab host but foreign path rejected", "https://gitlab.com/cmdly/other-repo/-/releases/v1/downloads/x", false},
		{"empty url rejected", "", false},
		{"scheme-relative / no host rejected", "//gitlab.com/cmdly/aria.fm/x", false},
		{"path-traversal escaping project prefix rejected", "https://gitlab.com/cmdly/aria.fm/../attacker/x", false},
		{"raw generic-registry api url rejected", "https://gitlab.com/api/v4/projects/123/packages/generic/aria/v0.5.4/aria-fm-setup-v0.5.4.exe", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateAssetURL(c.url)
			if c.ok && err != nil {
				t.Errorf("validateAssetURL(%q) = %v, want nil", c.url, err)
			}
			if !c.ok && err == nil {
				t.Errorf("validateAssetURL(%q) = nil, want error", c.url)
			}
		})
	}
}
