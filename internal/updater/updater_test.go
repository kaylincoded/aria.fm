package updater

import (
	"runtime"
	"testing"
)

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
