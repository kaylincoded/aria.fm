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

// A linux tarball install (or distro package) cannot update itself in place,
// so it must report StatusNoAsset, never "up to date" while a newer release
// exists (aria.fm-dsvh, aria.fm-bubl).
//
// These drive CheckForUpdate end to end against a real HTTP server, on both
// the manifest path and the legacy pre-manifest path; the rest of the package
// tests pickAsset and selectArtifact one layer down.

// releaseServer stands up the endpoints CheckForUpdate reads: the GitLab
// releases list, and the release's signed manifest when one is published.
//
// buildManifest gets the server's own downloads base: a gitlab.com URL would
// be refused by the relaxed pins and also yield no_asset, hiding a wrong
// selection. A nil buildManifest publishes none, so the fetch 404s like any
// pre-manifest release.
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

// requireBareLinux skips where a tarball install cannot exist: installKind()
// answers from GOOS before it looks at $APPIMAGE.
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

// The manifest path: an AppImage this install cannot apply and a tarball
// declared applyable:false. An AppImage install would get StatusAvailable off
// the same release.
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

	info, err := CheckForUpdate(context.Background(), "v0.1.0", ChannelStable)
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	assertNoAsset(t, info, "v9.9.9")
}

// The legacy path: a pre-manifest release where name matching finds nothing
// a bare binary install can swap in.
func TestCheckForUpdateTarballInstallReportsNoAssetWithoutAManifest(t *testing.T) {
	requireBareLinux(t)

	// The key is real and the pins are relaxed even though no manifest is
	// published: the fallback must happen because the release has no
	// manifest, not because this build could not have verified one.
	srv, key := releaseServer(t, "v9.9.9",
		[]string{"aria.fm-9.9.9.AppImage", "aria-fm-v9.9.9-linux-x86_64.tar.gz"}, nil)
	defer swapKeyAndURLChecks(t, key, srv)()
	defer swapProjectAPI(t, srv.URL)()

	info, err := CheckForUpdate(context.Background(), "v0.1.0", ChannelStable)
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	assertNoAsset(t, info, "v9.9.9")
}

// assertNoAsset also checks Version: no_asset is only useful if the app can
// name and link the release the user is missing.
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
