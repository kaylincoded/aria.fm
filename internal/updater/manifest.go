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
// need not infer it from link names (aria.fm-bwq, aria.fm-dsvh), where a miss
// looks like "no newer release".
//
// Generated at signing time (scripts/release-manifest.sh) and signed with the
// same offline key as every artifact, so a compromised pipeline cannot mint
// one the updater accepts (aria.fm-x6ja).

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
	// Applyable false lets the app say "a newer release exists but this
	// install cannot update itself" instead of reporting it as current.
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
		// NOT "dmg": a disk image cannot be applied in place, so macOS
		// updates arrive as a zip of the .app (aria.fm-qcdr).
		return "zip"
	}
	if isAppImageInstall() {
		return "appimage"
	}
	return "tarball"
}

// fetchManifest downloads and verifies a release's manifest.
//
// There is no unsigned path: the manifest decides which bytes replace a
// running binary, so an unsigned one would let anyone who can write to the
// registry redirect the update.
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

	// Signature first: it is tiny, and its absence means the release predates
	// manifests (every tag through v0.7.3).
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

// manifestURL is where a release's manifest lives under its downloads prefix.
func manifestURL(tag, downloadsBase string) string {
	return downloadsBase + "/aria-fm-" + tag + "-manifest.json"
}

// resolveFromManifest reports the artifact URL this install should apply, and
// whether the release is applyable here at all.
//
// ok is false when there is no usable manifest, and the caller falls back to
// the legacy matcher. That includes a manifest that fails verification:
// refusing to update over a bad signature would hand an attacker a denial of
// service, and the fallback is still signature-checked.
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
		// Authoritative: absent means this platform got no build.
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
	// Which field carries the /downloads/ path depends on how the link was
	// created (direct_asset_url on live releases, url on CI's versioned
	// links), so check both.
	for _, l := range r.Assets.Links {
		for _, u := range []string{l.DirectAssetURL, l.URL} {
			if i := strings.LastIndex(u, "/downloads/"); i >= 0 {
				return u[:i+len("/downloads")]
			}
		}
	}
	return ""
}
