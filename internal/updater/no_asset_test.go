package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"aead.dev/minisign"
)

// A tarball install on linux — the shape you get from the .tar.gz asset, or
// from any distro package — cannot rename a new binary over itself the way an
// AppImage install can. The behaviour for that install is StatusNoAsset, and
// it has to survive: reporting "up to date" to a machine that a newer release
// exists for is the defect that hid the macOS updater for two releases
// (aria.fm-dsvh, aria.fm-bubl).
//
// Everything else in this package stops one layer short — pickAsset and
// selectArtifact are tested directly, so a CheckForUpdate that ignored them
// and returned StatusUpToDate would pass the whole suite. These two drive
// CheckForUpdate against a real HTTP server and read the status it actually
// reports, on both routes into it: the manifest path (the release declares
// the tarball unapplyable) and the legacy pre-manifest path (no manifest
// published, and name matching finds nothing to apply).

// releaseServer stands up the endpoints CheckForUpdate reads: the GitLab
// releases list, and the release's signed manifest when one is published.
//
// buildManifest is given the server's own downloads base so the manifest can
// name URLs on this server. That matters: an artifact URL pointing at the
// real gitlab.com would be refused by the relaxed asset pins, and a refusal
// also produces no_asset — so a regression that selected the wrong artifact
// would still look like a pass. Keeping the URLs reachable means a wrong
// selection comes back Available, and the test fails as it should.
//
// A nil buildManifest publishes no manifest at all: the manifest fetch 404s,
// which is exactly what every release through v0.7.3 looks like and what
// sends CheckForUpdate down the legacy matcher.
func releaseServer(t *testing.T, tag string, assetNames []string, buildManifest func(base string) manifest) (*httptest.Server, string) {
	t.Helper()

	pub, priv, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	var body, sig []byte

	downloads := "/-/releases/" + tag + "/downloads/"
	manifestPath := downloads + "aria-fm-" + tag + "-manifest.json"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			base := "http://" + r.Host + downloads
			links := make([]map[string]string, 0, len(assetNames))
			for _, n := range assetNames {
				links = append(links, map[string]string{
					"name":             n,
					"url":              base + n,
					"direct_asset_url": base + n,
				})
			}
			// Encoded as the API shapes it, not as the Go struct, so the
			// decode in CheckForUpdate is part of what is under test.
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"tag_name":    tag,
				"description": "release notes",
				"assets":      map[string]any{"links": links},
			}})
		case manifestPath:
			if body == nil {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case manifestPath + ".minisig":
			if sig == nil {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(sig)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	if buildManifest != nil {
		m := buildManifest(srv.URL + downloads)
		body, err = json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		sig = minisign.Sign(priv, body)
	}

	key, err := pub.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	return srv, string(key)
}

// swapProjectAPI points the releases lookup at a test server for one test.
// The seam is the reason projectAPI is a var; see the comment on it.
func swapProjectAPI(t *testing.T, base string) func() {
	t.Helper()
	old := projectAPI
	projectAPI = base
	return func() { projectAPI = old }
}

// requireBareLinux skips where a tarball install cannot exist. installKind()
// answers from GOOS before it looks at $APPIMAGE — darwin is "dmg" and
// windows is "installer" — so on any other platform this scenario would be
// testing a different install entirely and could pass for the wrong reason.
func requireBareLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skipf("a tarball install is a linux shape; runtime.GOOS is %s", runtime.GOOS)
	}
	t.Cleanup(env(t, "APPIMAGE", ""))
	if got := installKind(); got != "tarball" {
		t.Fatalf("installKind() = %q, want tarball — the fixture is not the install under test", got)
	}
}

// The manifest path: the release publishes an AppImage this install cannot
// apply and a tarball declared applyable:false. An AppImage install would get
// StatusAvailable off the same release, which is what makes this an assertion
// about the install rather than about the release being empty.
func TestCheckForUpdateTarballInstallReportsNoAsset(t *testing.T) {
	requireBareLinux(t)

	srv, key := releaseServer(t, "v9.9.9",
		[]string{"aria.fm-9.9.9.AppImage", "aria-fm-v9.9.9-linux-x86_64.tar.gz"},
		func(base string) manifest {
			return manifest{
				Schema: manifestSchema,
				Tag:    "v9.9.9",
				Artifacts: []manifestArtifact{
					{
						Name: "aria.fm-9.9.9.AppImage", OS: "linux", Arch: runtime.GOARCH,
						Kind: "appimage", Applyable: true, URL: base + "aria.fm-9.9.9.AppImage",
					},
					{
						Name: "aria-fm-v9.9.9-linux-x86_64.tar.gz", OS: "linux", Arch: runtime.GOARCH,
						Kind: "tarball", Applyable: false,
					},
				},
			}
		})
	defer swapKeyAndURLChecks(t, key, srv)()
	defer swapProjectAPI(t, srv.URL)()

	info, err := CheckForUpdate(context.Background(), "v0.1.0")
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	assertNoAsset(t, info, "v9.9.9")
}

// The legacy path: a pre-manifest release, so name matching decides. The
// release carries an AppImage and a tarball, and neither is something a bare
// binary install can swap in — pickAsset returns "" and the status has to
// come back no_asset rather than up_to_date.
func TestCheckForUpdateTarballInstallReportsNoAssetWithoutAManifest(t *testing.T) {
	requireBareLinux(t)

	// The key is real and the pins are relaxed even though no manifest is
	// published: the fallback must happen because the release has no
	// manifest, not because this build could not have verified one.
	srv, key := releaseServer(t, "v9.9.9",
		[]string{"aria.fm-9.9.9.AppImage", "aria-fm-v9.9.9-linux-x86_64.tar.gz"}, nil)
	defer swapKeyAndURLChecks(t, key, srv)()
	defer swapProjectAPI(t, srv.URL)()

	info, err := CheckForUpdate(context.Background(), "v0.1.0")
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	assertNoAsset(t, info, "v9.9.9")
}

// assertNoAsset holds the three claims together. The version is part of it:
// no_asset is only useful because the app can name the release the user is
// missing and link them to it, which an empty Version would leave it unable
// to do.
func assertNoAsset(t *testing.T, info *UpdateInfo, tag string) {
	t.Helper()
	if info.Status != StatusNoAsset {
		t.Errorf("Status = %q, want %q — a newer release this install cannot "+
			"apply must not report as anything else", info.Status, StatusNoAsset)
	}
	if info.Available {
		t.Error("Available = true, but nothing here can be downloaded and applied")
	}
	if info.Version != tag {
		t.Errorf("Version = %q, want %q — the prompt has no release to name without it", info.Version, tag)
	}
}
