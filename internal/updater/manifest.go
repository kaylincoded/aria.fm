package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"strings"

	"aead.dev/minisign"
)

// A release manifest declares what each published artifact IS, so the updater
// stops inferring it from the filename.
//
// Substring matching against link names has now shipped the same defect twice
// — aria.fm-bwq on linux, then aria.fm-dsvh on macOS — because the names are
// chosen by the release job and matched by the updater, and nothing ever
// related the two. Worse, a miss is indistinguishable from "no newer release"
// unless something says otherwise.
//
// The manifest is generated at signing time from the registry's own file
// listing (scripts/release-manifest.sh) and signed with the same offline key
// as every other artifact, so a compromised pipeline cannot mint one the
// updater accepts (aria.fm-x6ja).

// manifestSchema is the version this build understands. A newer release
// carrying a schema this build does not know falls back to the legacy
// matcher rather than guessing at fields it cannot interpret.
const manifestSchema = 1

// maxManifestSize caps the manifest fetch. It describes a handful of files;
// anything larger is not a manifest.
const maxManifestSize = 64 << 10

type manifest struct {
	Schema    int                `json:"schema"`
	Tag       string             `json:"tag"`
	Generated string             `json:"generated"`
	Artifacts []manifestArtifact `json:"artifacts"`
}

type manifestArtifact struct {
	Name string `json:"name"`
	OS   string `json:"os"`
	Arch string `json:"arch"`
	Kind string `json:"kind"`
	// Applyable false is a positive statement: the updater knows about this
	// artifact and cannot apply it. That is what lets the app say "a newer
	// release exists but this install cannot update itself" rather than
	// reporting the same thing as being current.
	Applyable bool   `json:"applyable"`
	URL       string `json:"url"`
	Sig       string `json:"sig"`
}

// installKind reports which artifact shape this install was made from, which
// is not derivable from GOOS alone: a linux box runs both AppImage and
// tarball installs, and only one of them can be updated in place.
func installKind() string {
	switch runtime.GOOS {
	case "windows":
		return "installer"
	case "darwin":
		// NOT "dmg". The install came from one, but a disk image cannot be
		// applied in place — it is read-only, and mounting one to copy out of
		// it is not an atomic replace. macOS updates arrive as a zip of the
		// .app (aria.fm-qcdr). A release that publishes only dmgs therefore
		// reports no applyable asset here, which is the honest answer rather
		// than a silent no-op.
		return "zip"
	}
	if isAppImageInstall() {
		return "appimage"
	}
	return "tarball"
}

// fetchManifest downloads and verifies a release's manifest.
//
// Verification is not optional and there is no unsigned path: the manifest
// decides which bytes get swapped over a running binary, so an unsigned one
// would be a redirection primitive for anyone who can write to the registry.
func fetchManifest(ctx context.Context, url string) (*manifest, error) {
	if updatePublicKey == "" {
		return nil, errNoVerifyKey
	}
	var pub minisign.PublicKey
	if err := pub.UnmarshalText([]byte(updatePublicKey)); err != nil {
		return nil, fmt.Errorf("updater: bad embedded verification key: %w", err)
	}
	if err := validateAssetURL(url); err != nil {
		return nil, err
	}
	sigURL := url + ".minisig"
	if err := validateAssetURL(sigURL); err != nil {
		return nil, err
	}

	// Signature first: it is tiny, and its absence means this release predates
	// manifests, which is the common case for every tag through v0.7.3.
	sig, err := fetchSmall(ctx, sigURL, maxSigSize)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch manifest signature: %w", err)
	}
	body, err := fetchSmall(ctx, url, maxManifestSize)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch manifest: %w", err)
	}
	if !minisign.Verify(pub, body, sig) {
		return nil, fmt.Errorf("updater: manifest signature mismatch")
	}

	var m manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("updater: parse manifest: %w", err)
	}
	if m.Schema != manifestSchema {
		return nil, fmt.Errorf("updater: manifest schema %d, this build understands %d", m.Schema, manifestSchema)
	}
	return &m, nil
}

// selectArtifact returns the entry describing this install, and whether one
// was found at all.
//
// Matching is on declared fields, never on the name. "universal" matches any
// arch on the platform that declares it, which is how the macOS build ships.
func (m *manifest) selectArtifact(goos, goarch, kind string) (manifestArtifact, bool) {
	for _, a := range m.Artifacts {
		if a.OS != goos || a.Kind != kind {
			continue
		}
		if a.Arch == goarch || a.Arch == "universal" {
			return a, true
		}
	}
	return manifestArtifact{}, false
}

// manifestURL is where a release's manifest lives, derived from any asset URL
// on that release so it follows whatever host and path the links use.
func manifestURL(tag, downloadsBase string) string {
	return downloadsBase + "/aria-fm-" + tag + "-manifest.json"
}

// resolveFromManifest reports the artifact URL this install should apply, and
// whether the release is applyable here at all.
//
// ok is false when there is no usable manifest — no signature published, a
// schema this build does not understand, a fetch failure. That is not an
// error worth surfacing: it means the release predates manifests, and the
// caller falls back to the legacy matcher. A manifest that IS present and
// fails verification is also ok=false, deliberately: falling back is no worse
// than the behaviour before manifests existed, and refusing to update at all
// because an attacker served a bad signature would hand them a denial of
// service.
func resolveFromManifest(ctx context.Context, r gitlabRelease) (url string, applyable bool, ok bool) {
	base := downloadsBase(r)
	if base == "" {
		return "", false, false
	}
	m, err := fetchManifest(ctx, manifestURL(r.TagName, base))
	if err != nil {
		log.Printf("updater: no usable manifest for %s (%v); falling back to name matching", r.TagName, err)
		return "", false, false
	}
	a, found := m.selectArtifact(runtime.GOOS, runtime.GOARCH, installKind())
	if !found {
		// The manifest is authoritative: it lists everything published, so
		// "not in it" means this platform got no build, not that the lookup
		// was wrong.
		return "", false, true
	}
	if !a.Applyable {
		return "", false, true
	}
	if err := validateAssetURL(a.URL); err != nil {
		log.Printf("updater: manifest names an unusable URL for %s: %v", a.Name, err)
		return "", false, true
	}
	return a.URL, true, true
}

// downloadsBase derives the /-/releases/<tag>/downloads prefix from any asset
// link on the release, so the manifest is looked for wherever the release's
// own assets live rather than at a hardcoded host.
func downloadsBase(r gitlabRelease) string {
	// Both fields, every link: which one carries the permanent
	// /-/releases/<tag>/downloads/ path depends on how the link was created.
	// On the live releases it is direct_asset_url; the versioned links that
	// CI creates put it in url. Checking only one silently finds nothing.
	for _, l := range r.Assets.Links {
		for _, u := range []string{l.DirectAssetURL, l.URL} {
			if i := strings.LastIndex(u, "/downloads/"); i >= 0 {
				return u[:i+len("/downloads")]
			}
		}
	}
	return ""
}
