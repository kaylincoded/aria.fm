package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"aead.dev/minisign"
)

// The manifest decides which bytes get swapped over a running binary, so
// these cover the selection AND the refusal paths. An unsigned or tampered
// manifest is a redirection primitive for anyone who can write to the
// registry (aria.fm-x6ja).

func testManifest() manifest {
	return manifest{
		Schema: manifestSchema,
		Tag:    "v9.9.9",
		Artifacts: []manifestArtifact{
			{Name: "aria-fm-setup-v9.9.9.exe", OS: "windows", Arch: "amd64", Kind: "installer", Applyable: true, URL: "https://gitlab.com/cmdly/aria.fm/-/releases/v9.9.9/downloads/aria-fm-setup-v9.9.9.exe"},
			{Name: "aria.fm-9.9.9.AppImage", OS: "linux", Arch: "amd64", Kind: "appimage", Applyable: true, URL: "https://gitlab.com/cmdly/aria.fm/-/releases/v9.9.9/downloads/aria.fm-9.9.9.AppImage"},
			{Name: "aria.fm-9.9.9-arm64.AppImage", OS: "linux", Arch: "arm64", Kind: "appimage", Applyable: true, URL: "https://gitlab.com/cmdly/aria.fm/-/releases/v9.9.9/downloads/aria.fm-9.9.9-arm64.AppImage"},
			{Name: "aria-fm-v9.9.9-linux-x86_64.tar.gz", OS: "linux", Arch: "amd64", Kind: "tarball", Applyable: false},
			{Name: "aria-fm-v9.9.9-mac-arm64.dmg", OS: "darwin", Arch: "arm64", Kind: "dmg", Applyable: false},
			{Name: "aria-fm-v9.9.9-mac-universal.dmg", OS: "darwin", Arch: "universal", Kind: "dmg", Applyable: false},
		},
	}
}

func TestManifestSelectsByDeclaredFields(t *testing.T) {
	m := testManifest()
	cases := []struct {
		goos, goarch, kind string
		wantName           string
		wantApplyable      bool
		why                string
	}{
		{"linux", "amd64", "appimage", "aria.fm-9.9.9.AppImage", true, ""},
		{"linux", "arm64", "appimage", "aria.fm-9.9.9-arm64.AppImage", true,
			"an arm64 box must not be handed the x86_64 build"},
		{"windows", "amd64", "installer", "aria-fm-setup-v9.9.9.exe", true, ""},
		{"linux", "amd64", "tarball", "aria-fm-v9.9.9-linux-x86_64.tar.gz", false,
			"found, but renaming a tarball over a running binary is not an apply strategy"},
		{"darwin", "arm64", "dmg", "aria-fm-v9.9.9-mac-arm64.dmg", false,
			"found, and honestly unapplyable — which is what stops the silent no-op"},
		{"darwin", "amd64", "dmg", "aria-fm-v9.9.9-mac-universal.dmg", false,
			"universal matches any arch on the platform that declares it"},
	}
	for _, tc := range cases {
		t.Run(tc.goos+"/"+tc.goarch+"/"+tc.kind, func(t *testing.T) {
			a, found := m.selectArtifact(tc.goos, tc.goarch, tc.kind)
			if !found {
				t.Fatalf("nothing selected; expected %s. %s", tc.wantName, tc.why)
			}
			if a.Name != tc.wantName {
				t.Fatalf("selected %s, want %s. %s", a.Name, tc.wantName, tc.why)
			}
			if a.Applyable != tc.wantApplyable {
				t.Errorf("applyable = %v, want %v. %s", a.Applyable, tc.wantApplyable, tc.why)
			}
		})
	}
}

// A platform with no build at all is different from one whose build cannot be
// applied, and the caller reports both as no_asset — but only the second has
// something to point the user at.
func TestManifestSelectsNothingForAnUnknownPlatform(t *testing.T) {
	m := testManifest()
	if a, found := m.selectArtifact("freebsd", "amd64", "tarball"); found {
		t.Fatalf("selected %s for freebsd", a.Name)
	}
	// Right platform, wrong install shape.
	if a, found := m.selectArtifact("windows", "amd64", "appimage"); found {
		t.Fatalf("selected %s for a windows appimage, which does not exist", a.Name)
	}
}

// signedManifestServer serves a manifest and its signature, so the verify
// path runs for real rather than being stubbed.
func signedManifestServer(t *testing.T, m manifest, tamper bool) (*httptest.Server, minisign.PublicKey) {
	t.Helper()
	pub, priv, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	sig := minisign.Sign(priv, body)
	if tamper {
		// Change the bytes AFTER signing: the shape of a registry write by
		// someone without the key.
		body = append(body, ' ')
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".minisig") {
			_, _ = w.Write(sig)
			return
		}
		_, _ = w.Write(body)
	}))
	return srv, pub
}

func TestFetchManifestVerifies(t *testing.T) {
	srv, pub := signedManifestServer(t, testManifest(), false)
	defer srv.Close()

	key, _ := pub.MarshalText()
	restore := swapKeyAndURLChecks(t, string(key), srv)
	defer restore()

	got, err := fetchManifest(context.Background(), srv.URL+"/aria-fm-v9.9.9-manifest.json")
	if err != nil {
		t.Fatalf("fetchManifest: %v", err)
	}
	if got.Tag != "v9.9.9" || len(got.Artifacts) != 6 {
		t.Fatalf("parsed %+v", got)
	}
}

// A manifest whose bytes changed after signing must be refused. This is the
// whole reason it is signed.
func TestFetchManifestRefusesATamperedBody(t *testing.T) {
	srv, pub := signedManifestServer(t, testManifest(), true)
	defer srv.Close()

	key, _ := pub.MarshalText()
	restore := swapKeyAndURLChecks(t, string(key), srv)
	defer restore()

	if _, err := fetchManifest(context.Background(), srv.URL+"/aria-fm-v9.9.9-manifest.json"); err == nil {
		t.Fatal("accepted a manifest whose bytes changed after signing")
	}
}

// Signed with a different key than the build embeds: a compromised pipeline
// minting its own manifest.
func TestFetchManifestRefusesAForeignKey(t *testing.T) {
	srv, _ := signedManifestServer(t, testManifest(), false)
	defer srv.Close()

	otherPub, _, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := otherPub.MarshalText()
	restore := swapKeyAndURLChecks(t, string(key), srv)
	defer restore()

	if _, err := fetchManifest(context.Background(), srv.URL+"/aria-fm-v9.9.9-manifest.json"); err == nil {
		t.Fatal("accepted a manifest signed by a key this build does not trust")
	}
}

// A schema this build does not understand must fall back rather than guess at
// fields it cannot interpret.
func TestFetchManifestRefusesAnUnknownSchema(t *testing.T) {
	m := testManifest()
	m.Schema = manifestSchema + 99
	srv, pub := signedManifestServer(t, m, false)
	defer srv.Close()

	key, _ := pub.MarshalText()
	restore := swapKeyAndURLChecks(t, string(key), srv)
	defer restore()

	if _, err := fetchManifest(context.Background(), srv.URL+"/aria-fm-v9.9.9-manifest.json"); err == nil {
		t.Fatal("accepted a manifest from a newer schema")
	}
}

func TestInstallKindDistinguishesLinuxInstalls(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("install kinds only diverge on linux")
	}
	defer env(t, "APPIMAGE", "/opt/aria.fm.AppImage")()
	if got := installKind(); got != "appimage" {
		t.Errorf("installKind() = %q under $APPIMAGE, want appimage", got)
	}
	defer env(t, "APPIMAGE", "")()
	if got := installKind(); got != "tarball" {
		t.Errorf("installKind() = %q with no $APPIMAGE, want tarball", got)
	}
}

// swapKeyAndURLChecks points the verification key and the asset-URL pins at a
// test server for the duration of one test. The pins exist so an update can
// only come from this project's own releases; relaxing them here is the only
// way to exercise the verify path against a server we control.
func swapKeyAndURLChecks(t *testing.T, key string, srv *httptest.Server) func() {
	t.Helper()
	oldKey, oldHost, oldPrefix, oldScheme := updatePublicKey, assetHost, assetPathPrefix, assetScheme
	updatePublicKey = strings.TrimSpace(key)
	assetHost = strings.TrimPrefix(srv.URL, "http://")
	assetPathPrefix = "/"
	assetScheme = "http"
	return func() {
		updatePublicKey, assetHost, assetPathPrefix, assetScheme = oldKey, oldHost, oldPrefix, oldScheme
	}
}

func TestDownloadsBaseFromAnyLink(t *testing.T) {
	var r gitlabRelease
	addLinks(&r, "aria.fm-9.9.9.AppImage")
	got := downloadsBase(r)
	if !strings.HasSuffix(got, "/downloads") {
		t.Fatalf("downloadsBase = %q, want a .../downloads prefix", got)
	}
	if strings.Contains(got, "AppImage") {
		t.Fatalf("downloadsBase = %q kept the filename", got)
	}
}

// With a manifest, macOS stops being a silent no-op and becomes a declared,
// honest refusal. That is the actual close of aria.fm-dsvh: not "macOS can
// update" — it cannot yet, the dmg has no in-place strategy — but "macOS is
// told the truth", which is the part that cost users anything.
func TestMacOSGetsAnHonestAnswerRatherThanSilence(t *testing.T) {
	m := testManifest()

	a, found := m.selectArtifact("darwin", "arm64", "dmg")
	if !found {
		t.Fatal("the manifest does not describe the macOS build at all; " +
			"that is the silent case coming back")
	}
	if a.Applyable {
		t.Fatal("the dmg is marked applyable, but replacing an Apple-unsigned " +
			".app in place reintroduces the Gatekeeper failure")
	}
	// The distinction the whole bug turned on: found-and-unapplyable is a
	// different answer from not-found, and both differ from up-to-date.
	if _, foundBSD := m.selectArtifact("freebsd", "amd64", "tarball"); foundBSD {
		t.Fatal("selection is not actually matching on declared fields")
	}
}

// The legacy matcher must stay reachable: every tag through v0.7.3 predates
// manifests, and those releases have to keep updating.
func TestLegacyMatcherStillResolvesAnAppImageRelease(t *testing.T) {
	// An AppImage install is a linux-only shape: isAppImageInstall() checks
	// runtime.GOOS, so setting APPIMAGE elsewhere proves nothing — the guard
	// still says no and pickAsset takes a different branch entirely. Ran red
	// on darwin for exactly that reason before this guard existed.
	if runtime.GOOS != "linux" {
		t.Skipf("AppImage installs exist only on linux; runtime.GOOS is %s", runtime.GOOS)
	}
	defer env(t, "APPIMAGE", "/opt/aria.fm.AppImage")()
	oldAsset, oldArch := assetMatch, archMatch
	assetMatch, archMatch = "linux", "amd64"
	defer func() { assetMatch, archMatch = oldAsset, oldArch }()

	var r gitlabRelease
	addLinks(&r, "aria.fm-0.6.6.AppImage", "aria-fm-v0.6.6-linux-x86_64.tar.gz")
	if got := pickAsset(r); got == "" {
		t.Fatal("the legacy path stopped resolving a pre-manifest release")
	}
}
